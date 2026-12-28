package domain

import (
	"strings"
	"testing"
	"time"
)

func TestCircuitImportMeasurementTimes(t *testing.T) {
	rows, warnings := ParseCircuitsCSV("\ufeff" + `location_code,carrier,circuit_code,role,bandwidth_mbps,status,last_failover_sec,last_failover_tested,last_failover_imported_at
S,C,A,primary,1000,active,0,2025-01-01T00:15:20.125+08:00,2026-01-01T00:00:00Z
S,C,B,backup,500,degraded,0.025,,2026-01-01T00:00:00Z
S,C,C,backup
S,C,D,backup,500,active,1.2,2025-01-01 00:15:20`)
	if len(warnings) != 0 || len(rows) != 4 {
		t.Fatalf("unexpected rows or warnings: %+v %v", rows, warnings)
	}
	tested := time.Date(2024, 12, 31, 16, 15, 20, 125000000, time.UTC)
	if rows[0].LastFailoverSec == nil || *rows[0].LastFailoverSec != 0 || rows[0].LastFailoverTested == nil || !rows[0].LastFailoverTested.Equal(tested) {
		t.Fatalf("explicit zero or measured time was lost: %+v", rows[0])
	}
	if rows[1].LastFailoverSec == nil || *rows[1].LastFailoverSec != 0.025 || rows[1].LastFailoverTested != nil || rows[2].LastFailoverSec != nil || rows[2].LastFailoverTested != nil {
		t.Fatalf("undated and missing measurements must remain distinct: %+v", rows[1:3])
	}
	if rows[3].LastFailoverTested == nil || !rows[3].LastFailoverTested.Equal(tested.Truncate(time.Second)) {
		t.Fatalf("Shanghai wall clock parsed incorrectly: %+v", rows[3])
	}
}

func TestCircuitImportRejectsInvalidMeasurements(t *testing.T) {
	for _, pair := range []string{"-1", "NaN", "+Inf", "bad", "2.1,2025-02-30 00:00:00", ",2025-01-01T00:00:00Z", "2.1,2999-01-01T00:00:00Z"} {
		rows, warnings := ParseCircuitsCSV("S,C,A,primary,1000,active," + pair + "\nS,C,B,backup")
		if len(rows) != 1 || rows[0].CircuitCode != "B" || len(warnings) != 1 || !strings.Contains(warnings[0], "第 1 行") {
			t.Fatalf("bad pair %q was not rejected in isolation: %+v %v", pair, rows, warnings)
		}
	}
}
