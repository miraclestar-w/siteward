package simulator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"dcim/internal/cluster"
	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/store"
)

// Engine generates realistic DCIM telemetry using the EXACT SAME 64-bit counter metric contract
// as real Telegraf edge collectors (`dcim_if_in_octets_total`, `dcim_if_out_octets_total`, labels `device_id` & `if_name`).
// Runs ONLY on the elected HA Leader node; drill flags are stored in PostgreSQL so multi-node LB works seamlessly.
type Engine struct {
	pg         *store.PGStore
	vm         *store.VMClient
	bus        *store.Bus
	cluster    *cluster.Manager
	webhookURL string

	mu         sync.Mutex
	backfilled bool
	inOctets   map[string]float64
	outOctets  map[string]float64
}

func NewEngine(pg *store.PGStore, vm *store.VMClient, bus *store.Bus, cm *cluster.Manager, webhookURL string) *Engine {
	return &Engine{
		pg:         pg,
		vm:         vm,
		bus:        bus,
		cluster:    cm,
		webhookURL: webhookURL,
		inOctets:   make(map[string]float64),
		outOctets:  make(map[string]float64),
	}
}

func (e *Engine) Start(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	select {
	case <-ctx.Done():
		return
	case <-time.After(1500 * time.Millisecond):
	}
	e.step(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.step(ctx)
		}
	}
}

func (e *Engine) step(ctx context.Context) {
	if !e.cluster.IsLeader() {
		return
	}
	// 1. Leader-only idempotent Webhook notification dispatcher for ALL warning/critical events
	if e.webhookURL != "" {
		if pending, err := e.pg.ClaimUnnotifiedEvents(ctx, 20); err == nil {
			for i := range pending {
				go e.dispatchWebhook(&pending[i])
			}
		}
	}

	devs, err := e.pg.ListDevices(ctx, "", "")
	if err != nil || len(devs) == 0 {
		return
	}
	ifaces, err := e.pg.ListInterfaces(ctx, "")
	if err != nil {
		return
	}
	ifByDev := make(map[string][]domain.Interface)
	for _, i := range ifaces {
		ifByDev[i.DeviceID] = append(ifByDev[i.DeviceID], i)
	}

	flags, _ := e.pg.GetSimulatorState(ctx)

	e.mu.Lock()
	needBackfill := !e.backfilled
	e.backfilled = true
	e.mu.Unlock()

	if needBackfill {
		slog.Info("leader backfilling 50m counter telemetry in micro-batches", "component", "simulator", "node_id", e.cluster.NodeID())
		now := time.Now()
		var batch strings.Builder
		stepCount := 0
		for minsAgo := 50; minsAgo >= 0; minsAgo -= 2 {
			ts := now.Add(-time.Duration(minsAgo) * time.Minute)
			e.appendMetrics(&batch, devs, ifByDev, ts, 120.0, flags, minsAgo == 18 || minsAgo == 28)
			stepCount++
			if stepCount%4 == 0 || minsAgo == 0 {
				if err := e.vm.ImportPrometheus(ctx, batch.String()); err != nil {
					slog.Warn("simulator backfill vm import warning", "component", "simulator", "error", err)
				}
				batch.Reset()
			}
		}
		e.ensureRecentFluctuationEvents(ctx, devs, ifByDev, now)
		runtime.GC()
		debug.FreeOSMemory()
	}

	var live strings.Builder
	e.appendMetrics(&live, devs, ifByDev, time.Now(), 10.0, flags, false)
	if err := e.vm.ImportPrometheus(ctx, live.String()); err != nil {
		slog.Warn("simulator live vm import warning", "component", "simulator", "error", err)
	}
}

// BackfillDemoTelemetry seeds 45m of realistic waves & keeps live demo metrics refreshing every 15s
// so power, env temp/humidity, water leak, and traffic curves never expire while demo mode is running.
func (e *Engine) BackfillDemoTelemetry(ctx context.Context) {
	if e.vm == nil || !e.vm.Enabled() || e.pg == nil {
		return
	}
	for i := 0; i < 25; i++ {
		if e.cluster.IsLeader() {
			e.step(ctx)
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.step(ctx)
		}
	}
}

func (e *Engine) ensureRecentFluctuationEvents(ctx context.Context, devs []domain.Device, ifByDev map[string][]domain.Interface, now time.Time) {
	var recentCnt int
	if err := e.pg.Pool.QueryRow(ctx, `
		SELECT count(*) FROM events
		WHERE occurred_at >= now() - interval '40 minutes'
		  AND severity IN ('warning', 'critical')`).Scan(&recentCnt); err != nil || recentCnt >= 3 {
		return
	}
	findCat := func(cats ...string) *domain.Device {
		for i := range devs {
			for _, c := range cats {
				if devs[i].Category == c {
					return &devs[i]
				}
			}
		}
		if len(devs) > 0 {
			return &devs[0]
		}
		return nil
	}
	sw := findCat("switch", "router")
	th := findCat("temp_humi")
	ups := findCat("ups")
	if sw != nil {
		var ifID *string
		ifName := "25GE1/0/1"
		if ifs := ifByDev[sw.ID]; len(ifs) > 0 {
			ifID = &ifs[0].ID
			ifName = ifs[0].Name
		}
		_, _ = e.pg.Pool.Exec(ctx, `
			INSERT INTO events (occurred_at, location_id, device_id, device_name, interface_id, if_name, event_type, severity, source, summary, detail)
			VALUES ($1,$2,$3,$4,$5,$6,'link_flap','warning','baseline_detector',$7,'{"flaps":4,"window_sec":120}'::jsonb),
			       ($8,$2,$3,$4,$5,$6,'traffic_spike','critical','baseline_detector',$9,'{"peak_pct":182,"baseline_mbps":420}'::jsonb)`,
			now.Add(-29*time.Minute), sw.RoomID, sw.ID, sw.Name, ifID, ifName,
			fmt.Sprintf("%s %s 链路短时震荡 4 次（已自愈保持观察）", sw.Name, ifName),
			now.Add(-18*time.Minute),
			fmt.Sprintf("%s %s 入向流量突发 +182%%（触发峰值波动标记）", sw.Name, ifName))
	}
	if th != nil {
		_, _ = e.pg.Pool.Exec(ctx, `
			INSERT INTO events (occurred_at, location_id, device_id, device_name, event_type, severity, source, summary, detail)
			VALUES ($1,$2,$3,$4,'temp_high','warning','env_threshold',$5,'{"temp_c":27.8,"threshold_c":26.0}'::jsonb)`,
			now.Add(-8*time.Minute), th.RoomID, th.ID, th.Name,
			fmt.Sprintf("%s 回风通道温度短时偏高至 27.8°C", th.Name))
	} else if ups != nil {
		_, _ = e.pg.Pool.Exec(ctx, `
			INSERT INTO events (occurred_at, location_id, device_id, device_name, event_type, severity, source, summary, detail)
			VALUES ($1,$2,$3,$4,'ups_overload','warning','ups_poll',$5,'{"load_pct":78.4}'::jsonb)`,
			now.Add(-8*time.Minute), ups.RoomID, ups.ID, ups.Name,
			fmt.Sprintf("%s 负载短时攀升至 78.4%%", ups.Name))
	}
}

func (e *Engine) appendMetrics(b *strings.Builder, devs []domain.Device, ifByDev map[string][]domain.Interface, ts time.Time, deltaSec float64, flags map[string]bool, historicalSpike bool) {
	leakOn := flags["water_leak"]
	flapOn := flags["link_flap"]
	upsBat := flags["ups_battery"]
	spikeOn := flags["traffic_spike"] || historicalSpike

	tsMs := ts.UnixMilli()
	wave := math.Sin(float64(ts.Unix()) / 900.0)

	e.mu.Lock()
	defer e.mu.Unlock()

	for idx, d := range devs {
		seed := float64((idx*17)%100) / 100.0
		switch d.Category {
		case "switch", "firewall", "router":
			cpu := 22.0 + 14.0*seed + 6.0*wave + rand.Float64()*3.0
			temp := 34.0 + 6.0*seed + rand.Float64()*1.2
			fmt.Fprintf(b, "dcim_dev_cpu_pct{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, cpu, tsMs)
			fmt.Fprintf(b, "dcim_dev_temp_c{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, temp, tsMs)
			fmt.Fprintf(b, "dcim_dev_power_w{%s=%q} %.1f %d\n", profile.LabelDeviceID, d.ID, float64(d.RatedPowerW)*0.62, tsMs)

			// Skip SNMP/poller-managed interfaces so simulated counters never collide with real poller writes.
			if polled, ok := d.ProtocolCfg["poll_enabled"].(bool); ok && polled {
				continue
			}

			for _, ifc := range ifByDev[d.ID] {
				operVal := 1.0
				if ifc.OperStatus != "up" {
					operVal = 2.0
				}
				if flapOn && d.Name == "BJ-A3F-SW01" && strings.Contains(ifc.Name, "XGigabitEthernet0/0/1") {
					operVal = 2.0
				}
				var inBps, outBps float64
				if operVal == 1.0 {
					base := float64(ifc.SpeedMbps) * 1e6 * (0.002 + 0.003*seed + 0.001*wave)
					if ifc.PortCategory == "sfp_plus" || ifc.PortCategory == "sfp28" || ifc.PortCategory == "qsfp28" {
						base = float64(ifc.SpeedMbps) * 1e6 * (0.008 + 0.006*seed + 0.003*wave)
						if spikeOn && strings.HasSuffix(ifc.Name, "/1") {
							base *= 2.45
						}
						rxDbm := -4.2 - seed*1.8 + (rand.Float64()-0.5)*0.3
						fmt.Fprintf(b, "%s{%s=%q,%s=%q} %.2f %d\n",
							profile.MetricIfOpticalRxDbm, profile.LabelDeviceID, d.ID, profile.LabelIfName, ifc.Name, rxDbm, tsMs)
					}
					inBps = math.Max(0, base*(0.90+rand.Float64()*0.20))
					outBps = math.Max(0, inBps*(0.65+rand.Float64()*0.15))
				}
				// Advance monotonic 64-bit byte counters (matching real SNMP IF-MIB::ifHCInOctets / ifHCOutOctets)
				key := d.ID + "|" + ifc.Name
				e.inOctets[key] += (inBps / 8.0) * deltaSec
				e.outOctets[key] += (outBps / 8.0) * deltaSec

				fmt.Fprintf(b, "%s{%s=%q,%s=%q} %.0f %d\n",
					profile.MetricIfInOctetsTotal, profile.LabelDeviceID, d.ID, profile.LabelIfName, ifc.Name, e.inOctets[key], tsMs)
				fmt.Fprintf(b, "%s{%s=%q,%s=%q} %.0f %d\n",
					profile.MetricIfOutOctetsTotal, profile.LabelDeviceID, d.ID, profile.LabelIfName, ifc.Name, e.outOctets[key], tsMs)
				fmt.Fprintf(b, "%s{%s=%q,%s=%q} %.0f %d\n",
					profile.MetricIfOperStatus, profile.LabelDeviceID, d.ID, profile.LabelIfName, ifc.Name, operVal, tsMs)
			}

		case "server":
			cpu := 28.0 + 35.0*seed + 8.0*wave + rand.Float64()*4.0
			pwr := float64(d.RatedPowerW) * (0.36 + 0.22*seed + 0.04*wave)
			fmt.Fprintf(b, "dcim_dev_cpu_pct{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, cpu, tsMs)
			fmt.Fprintf(b, "dcim_dev_power_w{%s=%q} %.1f %d\n", profile.LabelDeviceID, d.ID, pwr, tsMs)

		case "ups":
			loadPct := 38.0 + 18.0*seed + 4.0*wave + rand.Float64()*1.5
			inV := 228.5 + rand.Float64()*2.0
			outV := 220.0 + (rand.Float64()-0.5)*0.4
			batPct := 100.0
			mode := 1.0
			runtimeMin := 48.0 - 8.0*seed
			if upsBat && d.Name == "BJ-A3F-UPS01" {
				inV = 0
				batPct = 82.0
				mode = 2.0
				runtimeMin = 34.0
			}
			fmt.Fprintf(b, "dcim_ups_load_pct{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, loadPct, tsMs)
			fmt.Fprintf(b, "dcim_ups_battery_pct{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, batPct, tsMs)
			fmt.Fprintf(b, "dcim_ups_input_v{%s=%q} %.1f %d\n", profile.LabelDeviceID, d.ID, inV, tsMs)
			fmt.Fprintf(b, "dcim_ups_output_v{%s=%q} %.1f %d\n", profile.LabelDeviceID, d.ID, outV, tsMs)
			fmt.Fprintf(b, "dcim_ups_runtime_min{%s=%q} %.1f %d\n", profile.LabelDeviceID, d.ID, runtimeMin, tsMs)
			fmt.Fprintf(b, "dcim_ups_source_mode{%s=%q} %.0f %d\n", profile.LabelDeviceID, d.ID, mode, tsMs)

		case "pdu":
			curr := 9.2 + 5.5*seed + 1.2*wave + rand.Float64()*0.4
			fmt.Fprintf(b, "dcim_pdu_current_a{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, curr, tsMs)
			fmt.Fprintf(b, "dcim_dev_power_w{%s=%q} %.1f %d\n", profile.LabelDeviceID, d.ID, curr*220.0, tsMs)

		case "temp_humi":
			baseTemp := 22.8 + 2.2*seed + 0.6*wave
			if strings.HasPrefix(d.Name, "SH-") {
				baseTemp = 27.3 + 0.5*wave
			}
			humi := 45.0 + 7.0*seed + 1.8*wave
			fmt.Fprintf(b, "dcim_env_temp_c{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, baseTemp, tsMs)
			fmt.Fprintf(b, "dcim_env_humi_pct{%s=%q} %.2f %d\n", profile.LabelDeviceID, d.ID, humi, tsMs)

		case "water_leak":
			val := 0.0
			if leakOn && strings.HasPrefix(d.Name, "BJ-A3F-WL01") {
				val = 1.0
			}
			fmt.Fprintf(b, "dcim_env_water_leak{%s=%q} %.0f %d\n", profile.LabelDeviceID, d.ID, val, tsMs)
		}
	}
}

// TriggerDrill persists drill state into PostgreSQL so ANY HA node (Leader or Follower) can accept the API call
// and the elected Leader immediately reflects it in VictoriaMetrics + NATS.
func (e *Engine) TriggerDrill(ctx context.Context, kind, actor string) (*domain.Event, error) {
	devs, err := e.pg.ListDevices(ctx, "", "")
	if err != nil {
		return nil, err
	}
	findByPrefix := func(prefix string) *domain.Device {
		for i := range devs {
			if strings.HasPrefix(devs[i].Name, prefix) {
				return &devs[i]
			}
		}
		return nil
	}

	if kind == "reset" {
		for _, k := range []string{"water_leak", "link_flap", "ups_battery", "traffic_spike"} {
			_ = e.pg.SetSimulatorState(ctx, k, false, actor)
		}
		_ = e.pg.ResolveDrillEvents(ctx)
		if sw := findByPrefix("BJ-A3F-SW01"); sw != nil {
			_ = e.pg.UpdateDeviceStatus(ctx, sw.ID, "online")
			if ifaces, err := e.pg.ListInterfaces(ctx, sw.ID); err == nil {
				for _, ifc := range ifaces {
					if strings.Contains(ifc.Name, "XGigabitEthernet0/0/1") {
						_ = e.pg.UpdateInterfaceOperStatus(ctx, ifc.ID, "up")
					}
				}
			}
			_ = e.bus.Publish("dcim.events.room."+sw.RoomID, store.BusMessage{
				Type: "status", Payload: domain.JSONMap{"room_id": sw.RoomID, "device_id": sw.ID, "status": "online"}, NodeID: e.cluster.NodeID(),
			})
		}
		if wl := findByPrefix("BJ-A3F-WL01"); wl != nil {
			_ = e.pg.UpdateDeviceStatus(ctx, wl.ID, "online")
			_ = e.bus.Publish("dcim.events.room."+wl.RoomID, store.BusMessage{
				Type: "status", Payload: domain.JSONMap{"room_id": wl.RoomID, "device_id": wl.ID, "status": "online"}, NodeID: e.cluster.NodeID(),
			})
		}
		if ups := findByPrefix("BJ-A3F-UPS01"); ups != nil {
			_ = e.pg.UpdateDeviceStatus(ctx, ups.ID, "online")
		}
		_ = e.bus.Publish("dcim.events.drill", store.BusMessage{Type: "drill_reset", Payload: domain.JSONMap{"status": "normal"}, NodeID: e.cluster.NodeID()})
		return nil, nil
	}

	var ev *domain.Event
	var targetRoomID string
	switch kind {
	case "water_leak":
		_ = e.pg.SetSimulatorState(ctx, "water_leak", true, actor)
		wl := findByPrefix("BJ-A3F-WL01")
		if wl == nil {
			return nil, fmt.Errorf("water leak sensor not found")
		}
		targetRoomID = wl.RoomID
		_ = e.pg.UpdateDeviceStatus(ctx, wl.ID, "critical")
		ev = &domain.Event{
			LocationID: &wl.RoomID, DeviceID: &wl.ID, DeviceName: wl.Name,
			EventType: "water_leak", Severity: "critical", Source: "simulator_drill",
			Summary: "[演练 MQTT] 北京总部 A 栋 3F 精密空调下方触发水浸告警！（已进入 Leader Webhook 队列）",
			Detail:  domain.JSONMap{"zone": "精密空调下方", "rope_status": "wet", "protocol": "mqtt"},
		}
	case "link_flap":
		_ = e.pg.SetSimulatorState(ctx, "link_flap", true, actor)
		sw := findByPrefix("BJ-A3F-SW01")
		if sw == nil {
			return nil, fmt.Errorf("switch not found")
		}
		targetRoomID = sw.RoomID
		_ = e.pg.UpdateDeviceStatus(ctx, sw.ID, "warning")
		var ifID *string
		ifName := "XGigabitEthernet0/0/1"
		if ifaces, err := e.pg.ListInterfaces(ctx, sw.ID); err == nil {
			for _, ifc := range ifaces {
				if strings.Contains(ifc.Name, "XGigabitEthernet0/0/1") {
					id := ifc.ID
					ifID = &id
					ifName = ifc.Name
					_ = e.pg.UpdateInterfaceOperStatus(ctx, ifc.ID, "down")
					break
				}
			}
		}
		ev = &domain.Event{
			LocationID: &sw.RoomID, DeviceID: &sw.ID, DeviceName: sw.Name, InterfaceID: ifID, IfName: ifName,
			EventType: "link_down", Severity: "critical", Source: "simulator_drill",
			Summary: fmt.Sprintf("[演练 SNMP Trap] %s %s 发生链路中断 (ifOperStatus=down)", sw.Name, ifName),
			Detail:  domain.JSONMap{"trap_oid": ".1.3.6.1.6.3.1.1.5.3", "interface": ifName},
		}
	case "ups_battery":
		_ = e.pg.SetSimulatorState(ctx, "ups_battery", true, actor)
		ups := findByPrefix("BJ-A3F-UPS01")
		if ups == nil {
			return nil, fmt.Errorf("ups not found")
		}
		targetRoomID = ups.RoomID
		_ = e.pg.UpdateDeviceStatus(ctx, ups.ID, "critical")
		ev = &domain.Event{
			LocationID: &ups.RoomID, DeviceID: &ups.ID, DeviceName: ups.Name,
			EventType: "ups_on_battery", Severity: "critical", Source: "simulator_drill",
			Summary: "[演练 UPS Trap] BJ-A3F-UPS01 市电输入中断，已切换至电池供电（预计备电 34 分钟）",
			Detail:  domain.JSONMap{"input_v": 0, "battery_pct": 82, "runtime_min": 34},
		}
	case "traffic_spike":
		_ = e.pg.SetSimulatorState(ctx, "traffic_spike", true, actor)
		sw := findByPrefix("BJ-A3F-SW01")
		if sw == nil {
			return nil, fmt.Errorf("switch not found")
		}
		targetRoomID = sw.RoomID
		ev = &domain.Event{
			LocationID: &sw.RoomID, DeviceID: &sw.ID, DeviceName: sw.Name,
			EventType: "traffic_spike", Severity: "warning", Source: "simulator_drill",
			Summary: "[演练基线检测] BJ-A3F-SW01 上行口流量突增 +165%，触发异常波动记录",
			Detail:  domain.JSONMap{"multiplier": 2.65},
		}
	default:
		return nil, fmt.Errorf("unsupported drill kind: %s", kind)
	}

	if err := e.pg.InsertEvent(ctx, ev); err != nil {
		return nil, err
	}
	if e.cluster.IsLeader() {
		go e.step(context.Background())
	}
	_ = e.bus.Publish("dcim.events.room."+targetRoomID, store.BusMessage{
		Type:    "event",
		Payload: ev,
		NodeID:  e.cluster.NodeID(),
	})
	return ev, nil
}

func (e *Engine) dispatchWebhook(ev *domain.Event) {
	if err := store.ValidateOutboundURL(e.webhookURL); err != nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"msgtype": "text",
		"text":    map[string]string{"content": fmt.Sprintf("[DCIM %s] %s", strings.ToUpper(ev.Severity), ev.Summary)},
		"event":   ev,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.webhookURL, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := store.OutboundHTTPClient().Do(req)
	if err == nil {
		defer func() { _ = resp.Body.Close() }()
		store.DrainAndClose(resp)
	}
}
