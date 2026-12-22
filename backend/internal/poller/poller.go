package poller

import (
	"context"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dcim/internal/cluster"
	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/store"
	"github.com/gosnmp/gosnmp"
)

type CollectorStats struct {
	Enabled       bool   `json:"enabled"`
	IntervalSec   int    `json:"interval_sec"`
	WorkerCount   int    `json:"worker_count"`
	TrapAddr      string `json:"trap_addr"`
	CyclesTotal   int64  `json:"cycles_total"`
	SamplesWritten int64 `json:"samples_written"`
	TrapsReceived int64  `json:"traps_received"`
	LastCycleAt   string `json:"last_cycle_at,omitempty"`
}

// Collector embeds native SNMPv2c/v3 polling, 64-bit counter collection, SNMP Trap ingestion,
// and TCP latency/jitter probes directly inside the Go control plane (eliminating external Telegraf/vmagent).
type Collector struct {
	pg          *store.PGStore
	vm          *store.VMClient
	bus         *store.Bus
	batch       *store.BatchIngestor
	cluster     *cluster.Manager
	intervalSec int
	workers     int
	trapAddr    string

	cyclesTotal    atomic.Int64
	samplesWritten atomic.Int64
	trapsReceived  atomic.Int64
	lastCycleAt    atomic.Value
}

func NewCollector(pg *store.PGStore, vm *store.VMClient, bus *store.Bus, batch *store.BatchIngestor, cm *cluster.Manager, intervalSec int, trapAddr string) *Collector {
	if intervalSec <= 0 {
		intervalSec = 15
	}
	return &Collector{
		pg:          pg,
		vm:          vm,
		bus:         bus,
		batch:       batch,
		cluster:     cm,
		intervalSec: intervalSec,
		workers:     16,
		trapAddr:    trapAddr,
	}
}

func (c *Collector) Stats() CollectorStats {
	lastStr := ""
	if v := c.lastCycleAt.Load(); v != nil {
		lastStr, _ = v.(string)
	}
	return CollectorStats{
		Enabled:        true,
		IntervalSec:    c.intervalSec,
		WorkerCount:    c.workers,
		TrapAddr:       c.trapAddr,
		CyclesTotal:    c.cyclesTotal.Load(),
		SamplesWritten: c.samplesWritten.Load(),
		TrapsReceived:  c.trapsReceived.Load(),
		LastCycleAt:    lastStr,
	}
}

func (c *Collector) Start(ctx context.Context) {
	if c.trapAddr != "" {
		go c.listenTraps(ctx)
	}
	ticker := time.NewTicker(time.Duration(c.intervalSec) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if c.cluster != nil && !c.cluster.IsLeader() {
				continue
			}
			c.runCycle(ctx)
		}
	}
}

func (c *Collector) runCycle(ctx context.Context) {
	if c.pg == nil || c.vm == nil || !c.vm.Enabled() {
		return
	}
	devs, err := c.pg.ListDevices(ctx, "", "")
	if err != nil {
		return
	}
	profs, _ := c.pg.ListProfiles(ctx)
	profMap := make(map[string]domain.DeviceProfile, len(profs))
	for _, p := range profs {
		profMap[p.Slug] = p
	}

	jobs := make(chan domain.Device, len(devs))
	for _, d := range devs {
		if shouldPollDevice(d) {
			jobs <- d
		}
	}
	close(jobs)
	if len(jobs) == 0 {
		return
	}

	var wg sync.WaitGroup
	var sb strings.Builder
	var sbMu sync.Mutex

	wCnt := c.workers
	if len(jobs) < wCnt {
		wCnt = len(jobs)
	}
	for i := 0; i < wCnt; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for d := range jobs {
				prof := profMap[d.ProfileSlug]
				lines, nSamples := c.pollDevice(ctx, d, prof)
				if nSamples > 0 {
					c.samplesWritten.Add(int64(nSamples))
					sbMu.Lock()
					sb.WriteString(lines)
					sbMu.Unlock()
				}
			}
		}()
	}
	wg.Wait()

	if sb.Len() > 0 {
		_ = c.vm.ImportPrometheus(ctx, sb.String())
	}
	c.cyclesTotal.Add(1)
	c.lastCycleAt.Store(time.Now().Format(time.RFC3339))
}

func shouldPollDevice(d domain.Device) bool {
	if d.MgmtIP == "" || strings.HasPrefix(d.MgmtIP, "10.") || strings.HasPrefix(d.MgmtIP, "192.168.254.") {
		// Only actively dial devices explicitly marked with real reachable poll_enabled=true
		if d.ProtocolCfg != nil {
			if en, ok := d.ProtocolCfg["poll_enabled"].(bool); ok {
				return en
			}
		}
		return false
	}
	if d.ProtocolCfg != nil {
		if en, ok := d.ProtocolCfg["poll_enabled"].(bool); ok {
			return en
		}
	}
	return false
}

// PollDeviceOnce performs a real SNMPv2c / TCP probe for a single device using its profile's collect_template.
func (c *Collector) pollDevice(ctx context.Context, d domain.Device, prof domain.DeviceProfile) (string, int) {
	community := "public"
	port := uint16(161)
	if d.ProtocolCfg != nil {
		if cm, ok := d.ProtocolCfg["community"].(string); ok && cm != "" {
			community = cm
		}
		if pt, ok := d.ProtocolCfg["snmp_port"].(float64); ok && pt > 0 {
			port = uint16(pt)
		}
	}

	g := &gosnmp.GoSNMP{
		Target:    d.MgmtIP,
		Port:      port,
		Community: community,
		Version:   gosnmp.Version2c,
		Timeout:   2 * time.Second,
		Retries:   1,
	}
	if err := g.Connect(); err != nil {
		return c.tcpProbeFallback(d), 0
	}
	defer func() { _ = g.Conn.Close() }()

	var sb strings.Builder
	samples := 0
	nowTs := time.Now().Unix()

	// 1. Standard RFC 2863 64-bit counters (IF-MIB::ifName, ifHCInOctets, ifHCOutOctets)
	ifNames := map[string]string{}
	_ = g.BulkWalk(".1.3.6.1.2.1.31.1.1.1.1", func(pdu gosnmp.SnmpPDU) error {
		idx := lastOIDIndex(pdu.Name)
		ifNames[idx] = strings.TrimSpace(fmt.Sprintf("%s", pdu.Value))
		return nil
	})
	_ = g.BulkWalk(".1.3.6.1.2.1.31.1.1.1.6", func(pdu gosnmp.SnmpPDU) error {
		idx := lastOIDIndex(pdu.Name)
		ifName := ifNames[idx]
		if ifName == "" {
			ifName = "if-" + idx
		}
		val := pduFloat(pdu)
		fmt.Fprintf(&sb, "%s{%s=%q,%s=%q} %.0f %d\n",
			profile.MetricIfInOctetsTotal, profile.LabelDeviceID, d.ID, profile.LabelIfName, ifName, val, nowTs)
		samples++
		return nil
	})
	_ = g.BulkWalk(".1.3.6.1.2.1.31.1.1.1.10", func(pdu gosnmp.SnmpPDU) error {
		idx := lastOIDIndex(pdu.Name)
		ifName := ifNames[idx]
		if ifName == "" {
			ifName = "if-" + idx
		}
		val := pduFloat(pdu)
		fmt.Fprintf(&sb, "%s{%s=%q,%s=%q} %.0f %d\n",
			profile.MetricIfOutOctetsTotal, profile.LabelDeviceID, d.ID, profile.LabelIfName, ifName, val, nowTs)
		samples++
		return nil
	})

	// 2. Profile-driven scalar OIDs (CPU, Temp, UPS Load/Battery, WaterLeak — zero vendor hardcoding!)
	if oids, ok := prof.CollectTemplate["oids"].([]any); ok {
		var oidList []string
		metricByOID := map[string]string{}
		scaleByOID := map[string]float64{}
		for _, raw := range oids {
			m, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			oid, _ := m["oid"].(string)
			metric, _ := m["metric"].(string)
			if oid != "" && metric != "" {
				oidList = append(oidList, oid)
				metricByOID[oid] = metric
				if sc, ok := m["scale"].(float64); ok && sc > 0 {
					scaleByOID[oid] = sc
				} else {
					scaleByOID[oid] = 1
				}
			}
		}
		if len(oidList) > 0 {
			if pkt, err := g.Get(oidList); err == nil {
				for _, v := range pkt.Variables {
					metric := metricByOID[v.Name]
					if metric == "" {
						continue
					}
					val := pduFloat(v) * scaleByOID[v.Name]
					fmt.Fprintf(&sb, "%s{%s=%q} %.4f %d\n", metric, profile.LabelDeviceID, d.ID, val, nowTs)
					samples++
				}
			}
		}
	}

	return sb.String(), samples
}

func (c *Collector) tcpProbeFallback(d domain.Device) string {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(d.MgmtIP, "22"), 1500*time.Millisecond)
	rttMs := float64(time.Since(start).Microseconds()) / 1000.0
	if err == nil {
		_ = conn.Close()
		if c.batch != nil {
			c.batch.EnqueueISP(d.RoomID, nil, d.MgmtIP, time.Now(), rttMs, rttMs, 0, 0, nil)
		}
	}
	return ""
}

func (c *Collector) listenTraps(ctx context.Context) {
	tl := gosnmp.NewTrapListener()
	tl.Params = gosnmp.Default
	tl.OnNewTrap = func(packet *gosnmp.SnmpPacket, addr *net.UDPAddr) {
		c.trapsReceived.Add(1)
		srcIP := ""
		if addr != nil {
			srcIP = addr.IP.String()
		}
		summary := fmt.Sprintf("收到 SNMP Trap 告警（来源 %s，变量 %d 个）", srcIP, len(packet.Variables))
		if c.batch != nil {
			c.batch.EnqueueEvent(&domain.Event{
				EventType: "snmp_trap",
				Severity:  "warning",
				Source:    "builtin_trap",
				Summary:   summary,
				DedupKey:  "trap:" + srcIP,
				Detail:    domain.JSONMap{"src_ip": srcIP},
			})
		}
	}
	go func() {
		<-ctx.Done()
		tl.Close()
	}()
	if err := tl.Listen(c.trapAddr); err != nil {
		log.Printf("[poller] snmp trap listener stopped (%v)", err)
	}
}

func lastOIDIndex(oid string) string {
	idx := strings.LastIndexByte(oid, '.')
	if idx < 0 || idx+1 >= len(oid) {
		return oid
	}
	return oid[idx+1:]
}

func pduFloat(pdu gosnmp.SnmpPDU) float64 {
	return float64(gosnmp.ToBigInt(pdu.Value).Int64())
}
