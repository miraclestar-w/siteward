package store

import (
	"testing"
)

func TestExcelWorkbookRenderAndCircuitRoundTrip(t *testing.T) {
	sheets := []ExcelSheetSpec{
		{
			Name:    "职场总览",
			Headers: []string{"职场编码", "职场名称"},
			Rows:    [][]any{{"ROOM-BJ-A3F", "北京市 · 3F 核心机房"}},
		},
		{
			Name:    "专线台账",
			Headers: []string{"location_code", "carrier", "circuit_code", "role", "bandwidth_mbps", "status", "last_failover_sec"},
			Rows: [][]any{
				{"ROOM-BJ-A3F", "中国电信", "CT-BJ-9001", "primary", 1000, "active", 1.8},
				{"ROOM-SH-2F", "中国联通", "CU-SH-9002", "backup", 500, "degraded", 4.2},
			},
		},
	}

	raw, err := RenderExcelWorkbook(sheets)
	if err != nil {
		t.Fatalf("RenderExcelWorkbook failed: %v", err)
	}
	if len(raw) < 1000 {
		t.Fatalf("expected non-empty xlsx payload, got %d bytes", len(raw))
	}

	parsed, errs := ParseCircuitsExcel(raw)
	if len(errs) != 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}
	if len(parsed) != 2 {
		t.Fatalf("expected 2 parsed circuit rows, got %d", len(parsed))
	}
	if parsed[0].CircuitCode != "CT-BJ-9001" || parsed[0].BandwidthMbps != 1000 {
		t.Fatalf("unexpected first parsed row: %+v", parsed[0])
	}
	if parsed[1].Role != "backup" || parsed[1].Status != "degraded" || parsed[1].LastFailoverSec == nil || *parsed[1].LastFailoverSec != 4.2 {
		t.Fatalf("unexpected second parsed row: %+v", parsed[1])
	}
}
