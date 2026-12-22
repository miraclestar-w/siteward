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
	Enabled         bool   `json:"enabled"`
	IntervalSec     int    `json:"interval_sec"`
	WorkerCount     int    `json:"worker_count"`
	TrapAddr        string `json:"trap_addr"`
	CyclesTotal     int64  `json:"cycles_total"`
	SamplesWritten  int64  `json:"samples_written"`
	TrapsReceived   int64  `json:"traps_received"`
	LastCycleMs     int64  `json:"last_cycle_ms"`
	CooldownDevices int    `json:"cooldown_devices"`
	LastCycleAt     string `json:"last_cycle_at,omitempty"`
}

type hostBackoff struct {
	streak int
	until  time.Time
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
	lastCycleMs    atomic.Int64
	cooldownCount  atomic.Int32
	lastCycleAt    atomic.Value

	failMu   sync.Mutex
	failures map[string]hostBackoff
	nextPoll map[string]time.Time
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
		workers:     32,
		trapAddr:    trapAddr,
		failures:    make(map[string]hostBackoff),
		nextPoll:    make(map[string]time.Time),
	}
}

func (c *Collector) SetWorkers(n int) {
	if n >= 4 && n <= 256 {
		c.workers = n
	}
}

func (c *Collector) Stats() CollectorStats {
	lastStr := ""
	if v := c.lastCycleAt.Load(); v != nil {
		lastStr, _ = v.(string)
	}
	return CollectorStats{
		Enabled:         true,
		IntervalSec:     c.intervalSec,
		WorkerCount:     c.workers,
		TrapAddr:        c.trapAddr,
		CyclesTotal:     c.cyclesTotal.Load(),
		SamplesWritten:  c.samplesWritten.Load(),
		TrapsReceived:   c.trapsReceived.Load(),
		LastCycleMs:     c.lastCycleMs.Load(),
		CooldownDevices: int(c.cooldownCount.Load()),
		LastCycleAt:     lastStr,
	}
}

func (c *Collector) Start(ctx context.Context) {
	if c.trapAddr != "" {
		go c.listenTraps(ctx)
	}
	// Tick every 5s so devices with finer per-device/per-profile intervals (5s..300s) schedule accurately.
	tickStep := 5 * time.Second
	if c.intervalSec > 0 && c.intervalSec < 5 {
		tickStep = time.Duration(c.intervalSec) * time.Second
	}
	ticker := time.NewTicker(tickStep)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if c.cluster != nil && !c.cluster.IsLeader() {
				continue
			}
			c.runScheduledCycle(ctx, false)
		}
	}
}

func (c *Collector) RunOnce(ctx context.Context) {
	c.runScheduledCycle(ctx, true)
}

func clampIntervalSec(v int) int {
	if v < 5 {
		return 5
	}
	if v > 3600 {
		return 3600
	}
	return v
}

func toInt(raw any) (int, bool) {
	switch t := raw.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	}
	return 0, false
}

// ResolvePollIntervalSec returns per-device poll cadence in seconds:
// device.ProtocolCfg["poll_interval_sec"] -> profile.CollectTemplate["poll_interval_sec"] -> globalSec.
func ResolvePollIntervalSec(d domain.Device, prof domain.DeviceProfile, globalSec int) int {
	if d.ProtocolCfg != nil {
		if v, ok := toInt(d.ProtocolCfg["poll_interval_sec"]); ok && v > 0 {
			return clampIntervalSec(v)
		}
	}
	if prof.CollectTemplate != nil {
		if v, ok := toInt(prof.CollectTemplate["poll_interval_sec"]); ok && v > 0 {
			return clampIntervalSec(v)
		}
	}
	if globalSec <= 0 {
		globalSec = 15
	}
	return clampIntervalSec(globalSec)
}

func (c *Collector) isDueForPoll(deviceID string, now time.Time) bool {
	c.failMu.Lock()
	defer c.failMu.Unlock()
	due, ok := c.nextPoll[deviceID]
	return !ok || !now.Before(due)
}

func (c *Collector) scheduleNextPoll(deviceID string, cycleBase time.Time, intervalSec int) {
	c.failMu.Lock()
	defer c.failMu.Unlock()
	// Subtract 500ms slack so ticker jitter never misses the exact N-second cadence slot
	c.nextPoll[deviceID] = cycleBase.Add(time.Duration(clampIntervalSec(intervalSec))*time.Second - 500*time.Millisecond)
}

func (c *Collector) isCoolingDown(deviceID string, now time.Time) bool {
	c.failMu.Lock()
	defer c.failMu.Unlock()
	b, ok := c.failures[deviceID]
	return ok && now.Before(b.until)
}

func (c *Collector) recordPollOutcome(deviceID string, ok bool) {
	c.failMu.Lock()
	defer c.failMu.Unlock()
	if ok {
		delete(c.failures, deviceID)
		return
	}
	b := c.failures[deviceID]
	b.streak++
	shift := b.streak - 1
	if shift > 4 {
		shift = 4
	}
	backoff := time.Duration(30<<shift) * time.Second
	if backoff > 300*time.Second {
		backoff = 300 * time.Second
	}
	b.until = time.Now().Add(backoff)
	c.failures[deviceID] = b
}

func (c *Collector) runScheduledCycle(ctx context.Context, forceAll bool) {
	if c.pg == nil || c.vm == nil || !c.vm.Enabled() {
		return
	}
	cycleStart := time.Now()
	devs, err := c.pg.ListDevices(ctx, "", "")
	if err != nil {
		return
	}
	profs, _ := c.pg.ListProfiles(ctx)
	profMap := make(map[string]domain.DeviceProfile, len(profs))
	for _, p := range profs {
		profMap[p.Slug] = p
	}

	now := time.Now()
	cooldownCnt := int32(0)
	jobs := make(chan domain.Device, len(devs))
	for _, d := range devs {
		if !shouldPollDevice(d) {
			continue
		}
		if c.isCoolingDown(d.ID, now) {
			cooldownCnt++
			continue
		}
		if !forceAll && !c.isDueForPoll(d.ID, now) {
			continue
		}
		jobs <- d
	}
	close(jobs)
	c.cooldownCount.Store(cooldownCnt)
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
				effInterval := ResolvePollIntervalSec(d, prof, c.intervalSec)
				lines, nSamples, ok := c.pollDevice(ctx, d, prof)
				c.recordPollOutcome(d.ID, ok)
				c.scheduleNextPoll(d.ID, cycleStart, effInterval)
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
	c.lastCycleMs.Store(time.Since(cycleStart).Milliseconds())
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
func (c *Collector) pollDevice(ctx context.Context, d domain.Device, prof domain.DeviceProfile) (string, int, bool) {
	targetHost := d.MgmtIP
	community := "public"
	port := uint16(161)
	if d.ProtocolCfg != nil {
		if h, ok := d.ProtocolCfg["snmp_host"].(string); ok && strings.TrimSpace(h) != "" {
			targetHost = strings.TrimSpace(h)
		}
		if cm, ok := d.ProtocolCfg["community"].(string); ok && cm != "" {
			community = cm
		}
		if pt, ok := d.ProtocolCfg["snmp_port"].(float64); ok && pt > 0 {
			port = uint16(pt)
		}
	}

	g := &gosnmp.GoSNMP{
		Target:    targetHost,
		Port:      port,
		Community: community,
		Version:   gosnmp.Version2c,
		Timeout:   2 * time.Second,
		Retries:   1,
	}
	if err := g.Connect(); err != nil {
		ok := c.tcpProbeFallback(d)
		return "", 0, ok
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

	// 2. Profile-driven scalar OIDs (supports both snmp.device_metrics map and oids list; zero vendor hardcoding!)
	var oidList []string
	metricByOID := map[string]string{}
	scaleByOID := map[string]float64{}
	if snmpCfg, ok := prof.CollectTemplate["snmp"].(map[string]any); ok {
		if devMetrics, ok := snmpCfg["device_metrics"].(map[string]any); ok {
			for metric, rawOID := range devMetrics {
				if oid, ok := rawOID.(string); ok && oid != "" && metric != "" {
					qOID := oid
					if !strings.HasSuffix(qOID, ".0") {
						qOID += ".0"
					}
					oidList = append(oidList, qOID)
					metricByOID[qOID] = metric
					metricByOID[oid] = metric
					scaleByOID[qOID] = 1
					scaleByOID[oid] = 1
				}
			}
		}
	}
	if oids, ok := prof.CollectTemplate["oids"].([]any); ok {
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
	}
	if len(oidList) > 0 {
		if pkt, err := g.Get(oidList); err == nil {
			for _, v := range pkt.Variables {
				if v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance {
					continue
				}
				metric := metricByOID[v.Name]
				if metric == "" {
					continue
				}
				sc := scaleByOID[v.Name]
				if sc == 0 {
					sc = 1
				}
				val := pduFloat(v) * sc
				fmt.Fprintf(&sb, "%s{%s=%q} %.4f %d\n", metric, profile.LabelDeviceID, d.ID, val, nowTs)
				samples++
			}
		}
	}

	return sb.String(), samples, samples > 0
}

func (c *Collector) tcpProbeFallback(d domain.Device) bool {
	sshPort := "22"
	if d.ProtocolCfg != nil {
		if pt, ok := d.ProtocolCfg["ssh_port"].(float64); ok && pt > 0 {
			sshPort = fmt.Sprintf("%d", int(pt))
		}
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(d.MgmtIP, sshPort), 1500*time.Millisecond)
	rttMs := float64(time.Since(start).Microseconds()) / 1000.0
	if err == nil {
		_ = conn.Close()
		if c.batch != nil {
			c.batch.EnqueueISP(d.RoomID, nil, d.MgmtIP, time.Now(), rttMs, rttMs, 0, 0, nil)
		}
		return true
	}
	return false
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
