package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"dcim/internal/domain"
	"dcim/internal/testpg"
)

func TestLiveCircuitFailoverImportAndExcelExport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pg, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	code := fmt.Sprintf("FAILOVER-%d", time.Now().UnixNano())
	var roomID string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Test room','room') RETURNING id`, code).Scan(&roomID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pg.Pool.Exec(ctx, `DELETE FROM locations WHERE id=$1`, roomID); err != nil {
			t.Error(err)
		}
	}()
	importA := func(measurement string) domain.Circuit {
		t.Helper()
		count, warnings, err := pg.ImportCircuitsCSV(ctx, code+",Carrier,A,primary,1000,active"+measurement)
		if err != nil || len(warnings) != 0 || count != 1 {
			t.Fatalf("import: %d %v %v", count, warnings, err)
		}
		lines, err := pg.ListCircuits(ctx, roomID, nil)
		if err != nil || len(lines) != 1 {
			t.Fatalf("read: %+v %v", lines, err)
		}
		return lines[0]
	}
	initial := importA(",0,2024-08-16T16:12:01.123+08:00,2024-10-16T16:12:01.123+08:00")
	tested := time.Date(2024, 8, 16, 8, 12, 1, 123000000, time.UTC)
	if initial.LastFailoverSec == nil || *initial.LastFailoverSec != 0 || initial.LastFailoverTested == nil || !initial.LastFailoverTested.Equal(tested) ||
		initial.LastFailoverImportedAt == nil || time.Since(*initial.LastFailoverImportedAt).Abs() > time.Minute {
		t.Fatalf("test and upload times must be independent: %+v", initial)
	}
	if _, err := pg.Pool.Exec(ctx, `UPDATE circuits SET attrs=attrs || '{"note":"keep"}' WHERE id=$1`, initial.ID); err != nil {
		t.Fatal(err)
	}
	unchanged := importA("")
	if unchanged.LastFailoverSec == nil || *unchanged.LastFailoverSec != 0 || unchanged.LastFailoverTested == nil || !unchanged.LastFailoverTested.Equal(tested) ||
		unchanged.LastFailoverImportedAt == nil || !unchanged.LastFailoverImportedAt.Equal(*initial.LastFailoverImportedAt) {
		t.Fatalf("metadata-only import overwrote the observation: %+v", unchanged)
	}
	undated := importA(",0.025")
	if undated.LastFailoverSec == nil || *undated.LastFailoverSec != 0.025 || undated.LastFailoverTested != nil || undated.LastFailoverImportedAt == nil || undated.Attrs["note"] != "keep" {
		t.Fatalf("legacy import retained an unrelated test date or lost attributes: %+v", undated)
	}
	count, warnings, err := pg.ImportCircuitsCSV(ctx, code+",Carrier,B,backup,500,active,0,2024-08-16T08:12:01.123Z\n"+code+",Carrier,C,backup")
	if err != nil || count != 2 || len(warnings) != 0 {
		t.Fatalf("second batch: %d %v %v", count, warnings, err)
	}
	book, err := pg.BuildFullExcelWorkbook(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, warnings := ParseCircuitsExcel(book)
	if len(warnings) != 0 {
		t.Fatalf("exported data failed to parse: %v", warnings)
	}
	own := map[string]CircuitImportRow{}
	for _, row := range rows {
		if row.LocationCode == code {
			own[row.CircuitCode] = row
		}
	}
	if len(own) != 3 || own["A"].LastFailoverSec == nil || *own["A"].LastFailoverSec != 0.025 || own["A"].LastFailoverTested != nil ||
		own["B"].LastFailoverSec == nil || *own["B"].LastFailoverSec != 0 || own["B"].LastFailoverTested == nil || !own["B"].LastFailoverTested.Equal(tested) ||
		own["C"].LastFailoverSec != nil || own["C"].LastFailoverTested != nil {
		t.Fatalf("Excel lost measurement state: %+v", own)
	}
}
