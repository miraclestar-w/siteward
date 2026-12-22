//go:build !nodemo

package store

import (
	"context"
	"math"
	"time"

	"dcim/internal/domain"
)

// SeedEnhancementDemoData populates cables, patch panels, A/B power feeds, 95th reports, ISP anomaly samples, sync jobs & printers idempotently.
func (s *PGStore) SeedEnhancementDemoData(ctx context.Context) error {
	_ = s.SyncLocationLtreePaths(ctx)

	var cnt int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM cables`).Scan(&cnt); err != nil || cnt > 0 {
		return err
	}

	roomIDByCode := make(map[string]string)
	rRows, _ := s.Pool.Query(ctx, `SELECT code, id::text FROM locations WHERE type = 'room'`)
	for rRows.Next() {
		var code, id string
		if rRows.Scan(&code, &id) == nil {
			roomIDByCode[code] = id
		}
	}
	rRows.Close()

	devByName := make(map[string]string)
	dRows, _ := s.Pool.Query(ctx, `SELECT name, id::text FROM devices`)
	for dRows.Next() {
		var n, id string
		if dRows.Scan(&n, &id) == nil {
			devByName[n] = id
		}
	}
	dRows.Close()

	// Seed cables + patch ports if core switches exist
	sw1 := devByName["BJ-A3F-SW01"]
	sw2 := devByName["BJ-A3F-SW02"]
	upsA := devByName["BJ-A3F-UPS01"]
	if sw1 != "" && sw2 != "" {
		lenM := 3.5
		_ = s.CreateCable(ctx, &domain.Cable{
			Label: "CAB-BJ-TRK-01", CableType: "fiber_sm", Color: "#38bdf8",
			ADeviceID: sw1, APortName: "XGigabitEthernet0/0/1",
			BDeviceID: sw2, BPortName: "XGigabitEthernet0/0/1",
			LengthM: &lenM, VerifiedInField: true, Notes: "核心上联主链路",
		})
		_ = s.CreateCable(ctx, &domain.Cable{
			Label: "CAB-BJ-TRK-02", CableType: "dac", Color: "#10b981",
			ADeviceID: sw1, APortName: "XGigabitEthernet0/0/2",
			BDeviceID: sw2, BPortName: "XGigabitEthernet0/0/2",
			LengthM: &lenM, VerifiedInField: false, Notes: "待现场复核标签",
		})
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO patch_ports (device_id, port_name, face, peer_port_label, cable_label)
			VALUES ($1,'P-01','front','工区 3F-001','CAB-BJ-TRK-01'),($1,'P-01','rear','SW01 Gi0/0/1','CAB-BJ-TRK-01')
			ON CONFLICT DO NOTHING`, sw1)
	}

	// Seed A/B Power Feeds (deliberately seed BJ-A3F-SW01 on pseudo-redundant single UPS!)
	if sw1 != "" && upsA != "" {
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, circuit_breaker)
			VALUES ($1,'A',$2,'QF-A1'),($1,'B',$2,'QF-A2')
			ON CONFLICT DO NOTHING`, sw1, upsA)
	}
	if sw2 != "" && upsA != "" {
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, circuit_breaker)
			VALUES ($1,'A',$2,'QF-B1')
			ON CONFLICT DO NOTHING`, sw2, upsA)
	}

	// Seed 95th percentile reports for existing circuits
	_, _, curMonth := ShanghaiMonthBounds("")
	cRows, _ := s.Pool.Query(ctx, `SELECT id::text, bandwidth_mbps, role FROM circuits`)
	for cRows.Next() {
		var cid, role string
		var bw int
		if cRows.Scan(&cid, &bw, &role) == nil {
			factor := 0.68
			if role == "backup" {
				factor = 0.24
			}
			samples := []float64{float64(bw) * factor, float64(bw) * (factor + 0.14), float64(bw) * (factor - 0.08), float64(bw) * (factor + 0.03), float64(bw) * (factor - 0.02)}
			rawPk, p95 := Calculate95thPeak(samples)
			util := math.Round((p95/float64(bw))*1000) / 10
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO circuit_peak95_reports (circuit_id, month, raw_peak_mbps, peak95_mbps, committed_mbps, utilization_pct, sample_count)
				VALUES ($1,$2,$3,$4,$5,$6,8640) ON CONFLICT DO NOTHING`, cid, curMonth, rawPk, p95, bw, util)
		}
	}
	cRows.Close()

	// Seed ISP on_anomaly minute summaries (1 normal compact + 1 anomalous with second-level raw evidence)
	if bjA := roomIDByCode["ROOM-BJ-A3F"]; bjA != "" {
		_, _ = s.IngestISPMinute(ctx, bjA, nil, "114.114.114.114", time.Now().Add(-5*time.Minute), 12.4, 15.2, 1.8, 0, nil)
		_, _ = s.IngestISPMinute(ctx, bjA, nil, "223.5.5.5", time.Now().Add(-2*time.Minute), 118.5, 240.0, 26.4, 5.0, []any{
			map[string]any{"sec": "14:04:10", "rtt_ms": 240.0, "loss": 1},
			map[string]any{"sec": "14:04:22", "rtt_ms": 142.0, "loss": 0},
		})
	}

	// Seed Sync Job Runs & Peripheral Printers
	_, _ = s.RecordSyncJobRun(ctx, "zabbix_ups_sync", "zabbix", "success", 12, 0, "同步 12 个城市 UPS 负载与电池指标完成")
	_, _ = s.RecordSyncJobRun(ctx, "ha_temp_sync", "home_assistant", "partial", 14, 1, "深圳 4F 传感器接口超时，已保留上次成功水位线")

	if bjA := roomIDByCode["ROOM-BJ-A3F"]; bjA != "" {
		_ = s.CreatePrinter(ctx, &domain.PeripheralPrinter{
			LocationID: bjA, Name: "BJ-A3F-PRT01 (行政打印)", Model: "HP LaserJet M428fdn",
			IPAddress: "10.10.3.180", FaultCount30d: 4, JamCount30d: 3, OfflineMinutes30d: 25, AvailabilityPct: 98.9, Status: "warning",
		})
	}
	if sh := roomIDByCode["ROOM-SH-2F"]; sh != "" {
		_ = s.CreatePrinter(ctx, &domain.PeripheralPrinter{
			LocationID: sh, Name: "SH-2F-PRT01 (合同打印)", Model: "Canon iR-ADV C3525",
			IPAddress: "10.20.2.181", FaultCount30d: 1, JamCount30d: 1, OfflineMinutes30d: 0, AvailabilityPct: 99.8, Status: "online",
		})
	}

	return nil
}
