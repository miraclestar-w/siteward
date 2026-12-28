package service_test

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/service"
	"dcim/internal/store"
	"dcim/internal/testpg"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLiveLedgerImportScopePersistenceAndOverview(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg, err := store.NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", store.DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	code := fmt.Sprintf("LEDGER-%d", time.Now().UnixNano())
	var allowed, hidden string
	for _, fixture := range []struct {
		code string
		id   *string
	}{{code + "-A", &allowed}, {code + "-B", &hidden}} {
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Synthetic ledger fixture','room') RETURNING id::text`, fixture.code).Scan(fixture.id); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		ids := []string{allowed, hidden}
		if _, err := pg.Pool.Exec(cleanup, `DELETE FROM circuits WHERE location_id::text=ANY($1)`, ids); err != nil {
			t.Errorf("cleanup circuits: %v", err)
		}
		if _, err := pg.Pool.Exec(cleanup, `DELETE FROM locations WHERE id::text=ANY($1)`, ids); err != nil {
			t.Errorf("cleanup locations: %v", err)
		}
	}()
	ledger := service.NewGovernanceLedgerService(pg, nil)
	policy := service.CircuitImportPolicy{Restricted: true, Authorize: func(room string) bool { return room == allowed }}
	applied, warnings, err := ledger.ImportCSV(ctx, code+"-A,Carrier,LINE-1,primary,1000", policy)
	if err != nil || applied != 1 || len(warnings) != 0 {
		t.Fatalf("first import: %d %v %v", applied, warnings, err)
	}
	if _, _, err := ledger.ImportCSV(ctx, code+"-A,Carrier,LINE-2,backup\n"+code+"-B,Carrier,HIDDEN,primary", policy); err == nil {
		t.Fatal("accepted cross-scope batch")
	}
	var count int
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM circuits WHERE location_id::text=ANY($1)`, []string{allowed, hidden}).Scan(&count); err != nil || count != 1 {
		t.Fatalf("denied batch partially persisted: %d %v", count, err)
	}
	applied, warnings, err = ledger.ImportCSV(ctx, code+"-A,Carrier,LINE-3,backup\nUNKNOWN,Carrier,UNKNOWN,primary\nbad", policy)
	if err != nil || applied != 1 || len(warnings) != 2 {
		t.Fatalf("partial import warnings: %d %v %v", applied, warnings, err)
	}
	if !strings.Contains(strings.Join(warnings, " "), "未找到职场编码") {
		t.Fatalf("missing unknown-room warning: %v", warnings)
	}
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{allowed: true}}
	circuits, err := ledger.ListCircuits(ctx, allowed, scope)
	if err != nil || len(circuits) != 2 {
		t.Fatalf("readback: %+v %v", circuits, err)
	}
	overview, err := service.NewGovernanceOverviewService(pg, pg).Get(ctx, false, scope)
	if err != nil || overview.TotalWorkplaces != 1 || overview.Workplaces[0].LocationID != allowed || !overview.Workplaces[0].HasDualCircuits || overview.BackupHealth == nil {
		t.Fatalf("real overview: %+v %v", overview, err)
	}

	// Location codes are unique as written. Distinct rooms can differ only by case.
	upper, lower := code+"-A", strings.ToLower(code+"-A")
	if _, err := pg.Pool.Exec(ctx, `UPDATE locations SET code=$1 WHERE id=$2`, lower, hidden); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ledger.ImportCSV(ctx, upper+",Carrier,LINE-4,primary\n"+lower+",Carrier,HIDDEN,backup", policy); err == nil {
		t.Fatal("case-distinct room was not checked against its own scope")
	}
	applied, warnings, err = ledger.ImportCSV(ctx, upper+",Carrier,LINE-5,primary\n"+code+"-a,Carrier,AMBIGUOUS,backup", policy)
	if err != nil || applied != 1 || len(warnings) != 1 || !strings.Contains(warnings[0], "不唯一") {
		t.Fatalf("exact and ambiguous codes: %d %v %v", applied, warnings, err)
	}
	var assigned string
	if err := pg.Pool.QueryRow(ctx, `SELECT location_id::text FROM circuits WHERE location_id::text=ANY($1) AND circuit_code='LINE-5'`, []string{allowed, hidden}).Scan(&assigned); err != nil || assigned != allowed {
		t.Fatalf("write did not use the authorized room: %q %v", assigned, err)
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM circuits WHERE location_id::text=ANY($1)`, []string{allowed, hidden}).Scan(&count); err != nil || count != 3 {
		t.Fatalf("unexpected extra circuit persisted: %d %v", count, err)
	}
}
