package service_test

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/report"
	"dcim/internal/service"
	"dcim/internal/store"
	"dcim/internal/testpg"
	"fmt"
	"testing"
	"time"
)

func TestLiveIncidentMonthlyReportArchiveAndEvidence(t *testing.T) {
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
	var room string
	code := fmt.Sprintf("REPORT-%d", time.Now().UnixNano())
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Synthetic report fixture','room') RETURNING id::text`, code).Scan(&room); err != nil {
		t.Fatal(err)
	}
	key := "report-fixture:" + room
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, statement := range []struct {
			sql   string
			value any
		}{{`DELETE FROM audit_logs WHERE diff->>'scope'=$1`, key}, {`DELETE FROM monthly_report_snapshots WHERE scope_key=$1`, key}, {`DELETE FROM incidents WHERE location_id::text=$1`, room}, {`DELETE FROM locations WHERE id::text=$1`, room}} {
			if _, err := pg.Pool.Exec(cleanup, statement.sql, statement.value); err != nil {
				t.Errorf("cleanup fixture: %v", err)
			}
		}
	}()
	incidents := service.NewIncidentService(pg, nil)
	current := time.Now()
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	month := current.In(location).Format("2006-01")
	for _, item := range []struct {
		title   string
		started time.Time
	}{{"Current incident", current}, {"Previous incident", time.Date(current.In(location).Year(), current.In(location).Month(), 1, 0, 0, 0, 0, location).Add(-time.Hour)}} {
		if err := incidents.Create(ctx, &domain.Incident{LocationID: room, Title: item.title, Severity: "p3", Category: "circuit_outage", StartedAt: item.started, RootCause: "Synthetic cause"}, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{room: true}}
	reports := service.NewMonthlyReportService(pg, report.Renderer{}, nil)
	built, err := reports.Build(ctx, month, key, scope)
	if err != nil || len(built.RecentIncidents) != 1 || built.RecentIncidents[0].Title != "Current incident" || built.Markdown == "" || built.ScopeKey != key {
		t.Fatalf("month/scope report: %+v %v", built, err)
	}
	archived, err := reports.Archive(ctx, month, "fixture", key, scope)
	if err != nil || archived.ScopeKey != key || archived.Version != 1 || archived.Markdown == "" {
		t.Fatalf("archive: %+v %v", archived, err)
	}
	snapshots, err := reports.ListSnapshots(ctx, key, scope)
	if err != nil || len(snapshots) != 1 || snapshots[0].ID != archived.ID {
		t.Fatalf("archive readback: %+v %v", snapshots, err)
	}
	_, raw, err := reports.ExportEvidence(ctx, month, "fixture", key, scope)
	if err != nil || len(raw) == 0 {
		t.Fatalf("evidence export: %d %v", len(raw), err)
	}
	var audits int
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='export_evidence_bundle' AND diff->>'scope'=$1`, key).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("export audit: %d %v", audits, err)
	}
}
