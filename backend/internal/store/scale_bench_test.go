package store

import (
	"fmt"
	"testing"
	"time"

	"dcim/internal/domain"
	"github.com/nakabonne/tstorage"
)

func BenchmarkEmbeddedTSDBInsert1000Samples(b *testing.B) {
	dir := b.TempDir()
	db, err := NewEmbeddedTSDB(dir)
	if err != nil {
		b.Fatalf("open tsdb: %v", err)
	}
	defer func() { _ = db.Close() }()

	rows := make([]tstorage.Row, 1000)
	for i := range rows {
		rows[i] = tstorage.Row{
			Metric: "dcim_if_in_octets_total",
			Labels: []tstorage.Label{
				{Name: "device_id", Value: fmt.Sprintf("dev-%03d", i/20)},
				{Name: "if_name", Value: fmt.Sprintf("GE1/0/%d", (i%20)+1)},
			},
			DataPoint: tstorage.DataPoint{Timestamp: 1700000000, Value: float64(i * 1024)},
		}
	}

	// Warm label index once (steady-state series writes)
	if err := db.InsertRows(rows); err != nil {
		b.Fatalf("warmup: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ts := int64(1700000001 + i)
		for j := range rows {
			rows[j].Timestamp = ts
			rows[j].Value += 50000
		}
		if err := db.InsertRows(rows); err != nil {
			b.Fatalf("insert: %v", err)
		}
	}
}

func BenchmarkDeduplicateEventBatch200Storm(b *testing.B) {
	batch := make([]*domain.Event, 200)
	now := time.Now()
	for i := range batch {
		batch[i] = &domain.Event{
			OccurredAt: now,
			DeviceName: fmt.Sprintf("SW-%02d", i%10),
			EventType:  "link_flap",
			Severity:   "warning",
			Source:     "snmp",
			Summary:    "port flap",
			DedupKey:   fmt.Sprintf("dev-%02d:GE1/0/%d:down", i%10, i%2),
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = DeduplicateEventBatch(batch)
	}
}

func BenchmarkRenderExcelWorkbook6Sheets(b *testing.B) {
	rows := make([][]any, 200)
	for i := range rows {
		rows[i] = []any{"ROOM-BJ-A3F", "RK-01", fmt.Sprintf("DEV-%03d", i), "Huawei", "CE6865", "10.11.1.10", "TAG-001", (i % 40) + 1, "online"}
	}
	sheets := []ExcelSheetSpec{
		{Name: "职场总览", Headers: []string{"职场编码", "职场名称", "机柜数", "设备数", "专线条数", "近期改造"}, Rows: rows[:16]},
		{Name: "机柜设备", Headers: []string{"职场编码", "机柜", "设备名称", "厂商", "型号", "管理IP", "资产标签", "U位", "状态"}, Rows: rows},
		{Name: "专线台账", Headers: []string{"location_code", "carrier", "circuit_code", "role", "bandwidth_mbps", "status", "last_failover_sec"}, Rows: [][]any{{"ROOM-BJ-A3F", "中国电信", "CT-001", "primary", 1000, "active", 1.5}}},
		{Name: "整改流水", Headers: []string{"单号", "职场", "标题"}, Rows: [][]any{{"REC-001", "ROOM-BJ-A3F", "整改样例"}}},
		{Name: "故障复盘", Headers: []string{"编号", "职场", "标题"}, Rows: [][]any{{"INC-001", "ROOM-BJ-A3F", "故障样例"}}},
		{Name: "QA库", Headers: []string{"编号", "分类", "问题"}, Rows: [][]any{{"QA-001", "network", "排查步骤"}}},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := RenderExcelWorkbook(sheets); err != nil {
			b.Fatalf("render xlsx: %v", err)
		}
	}
}

func BenchmarkEmbeddedTSDBQueryRange720Steps(b *testing.B) {
	dir := b.TempDir()
	db, err := NewEmbeddedTSDB(dir)
	if err != nil {
		b.Fatalf("open tsdb: %v", err)
	}
	defer func() { _ = db.Close() }()

	baseTs := int64(1700000000)
	// Seed 2,000 samples across 10 interfaces (200 points each @ 15s intervals -> 50 minutes)
	var rows []tstorage.Row
	for s := 0; s < 10; s++ {
		for k := 0; k < 200; k++ {
			rows = append(rows, tstorage.Row{
				Metric: "dcim_if_in_octets_total",
				Labels: []tstorage.Label{
					{Name: "device_id", Value: "dev-bench"},
					{Name: "if_name", Value: fmt.Sprintf("25GE1/0/%d", s+1)},
				},
				DataPoint: tstorage.DataPoint{Timestamp: baseTs + int64(k*15), Value: float64(1000000 + k*125000)},
			})
		}
	}
	if err := db.InsertRows(rows); err != nil {
		b.Fatalf("seed tsdb: %v", err)
	}
	start := time.Unix(baseTs+60, 0)
	end := time.Unix(baseTs+60+719*5, 0) // 720 buckets @ 5s step

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pts, err := db.QueryRange(`sum(rate(dcim_if_in_octets_total{device_id="dev-bench"}[30s])) * 8 / 1e6`, start, end, 5)
		if err != nil || len(pts) == 0 {
			b.Fatalf("query range failed: err=%v len=%d", err, len(pts))
		}
	}
}
