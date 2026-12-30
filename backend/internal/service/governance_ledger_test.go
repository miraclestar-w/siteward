package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"strings"
	"testing"
	"time"
)

type overviewFixture struct {
	data               *domain.GovernanceOverviewData
	err                error
	reads, healthReads int
}

func (f *overviewFixture) LoadGovernanceOverview(context.Context, *domain.ScopeFilter) (*domain.GovernanceOverviewData, error) {
	f.reads++
	return f.data, f.err
}
func (f *overviewFixture) GetBackupHealth(context.Context) domain.BackupHealthSummary {
	f.healthReads++
	return domain.BackupHealthSummary{}
}
func TestOverviewServiceScopeProjectionAndHealthComposition(t *testing.T) {
	fixture := &overviewFixture{data: &domain.GovernanceOverviewData{Weights: domain.DefaultRiskWeights()}}
	svc := NewGovernanceOverviewService(fixture, fixture)
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC) }
	if _, err := svc.Get(context.Background(), false, nil); err == nil || fixture.reads != 0 {
		t.Fatal("missing scope reached repository")
	}
	scope := &domain.ScopeFilter{Restricted: false}
	built, err := svc.Build(context.Background(), false, scope)
	if err != nil || built.BackupHealth != nil || fixture.healthReads != 0 {
		t.Fatal("snapshot projection unexpectedly attached backup health")
	}
	got, err := svc.Get(context.Background(), true, scope)
	if err != nil || got.BackupHealth == nil || !got.TelemetryEnabled || fixture.healthReads != 1 {
		t.Fatalf("overview composition: %+v %v", got, err)
	}
	sentinel := errors.New("facts unavailable")
	fixture.err = sentinel
	if _, err := svc.Get(context.Background(), false, scope); !errors.Is(err, sentinel) || fixture.healthReads != 1 {
		t.Fatal("projection failure triggered supplemental read")
	}
}

type ledgerFixture struct {
	GovernanceLedgerRepository
	rooms       map[string]string
	lookupError error
	lookups     []string
	imports     int
	parsed      []domain.CircuitImportRow
	warnings    []string
	writeError  error
	scope       *domain.ScopeFilter
	location    string
}

func (f *ledgerFixture) ResolveRoomIDByCode(_ context.Context, code string) (string, error) {
	f.lookups = append(f.lookups, code)
	if f.lookupError != nil {
		return "", f.lookupError
	}
	if room := f.rooms[strings.ToUpper(code)]; room != "" {
		return room, nil
	}
	return "", errors.New("no rows in result set")
}
func (f *ledgerFixture) ImportCircuitRows(_ context.Context, rows []domain.CircuitImportRow, warnings []string) (int, []string, error) {
	f.imports++
	f.parsed = rows
	f.warnings = warnings
	return len(rows), warnings, f.writeError
}
func (f *ledgerFixture) CreateVendor(context.Context, *domain.Vendor) error      { return f.writeError }
func (f *ledgerFixture) CreateCircuit(context.Context, *domain.Circuit) error    { return f.writeError }
func (f *ledgerFixture) CreateZone(context.Context, *domain.WorkplaceZone) error { return f.writeError }
func (f *ledgerFixture) ListCircuits(_ context.Context, location string, scope *domain.ScopeFilter) ([]domain.Circuit, error) {
	f.scope = scope
	f.location = location
	return []domain.Circuit{}, nil
}

func TestLedgerImportChecksWholeBatchBeforeWrites(t *testing.T) {
	fixture := &ledgerFixture{rooms: map[string]string{"A": "allowed", "B": "hidden"}}
	svc := NewGovernanceLedgerService(fixture, nil)
	policy := CircuitImportPolicy{Restricted: true, Authorize: func(room string) bool { return room == "allowed" }}
	var denied *LedgerScopeError
	if _, _, err := svc.ImportCSV(context.Background(), "A,Carrier,LINE-A,primary\nB,Carrier,LINE-B,backup", policy); !errors.As(err, &denied) {
		t.Fatalf("expected scope failure: %v", err)
	}
	if fixture.imports != 0 {
		t.Fatal("batch partially wrote before scope validation")
	}
	count, warnings, err := svc.ImportCSV(context.Background(), "location_code,carrier,circuit_code,role\nA,Carrier,LINE-A,unknown\nbad", policy)
	if err != nil || count != 1 || len(warnings) != 1 || fixture.parsed[0].Role != "backup" || fixture.parsed[0].BandwidthMbps != 100 || fixture.parsed[0].Status != "active" {
		t.Fatalf("CSV defaults/warnings: %d %v %v %+v", count, warnings, err, fixture.parsed)
	}
	// The same parsed rows used by Excel must go through the same all-batch scope gate.
	policy.ForbiddenPrefix = "导入表格包含非管辖职场: "
	if _, _, err := svc.ImportRows(context.Background(), []domain.CircuitImportRow{{LocationCode: "B"}}, nil, policy); !errors.As(err, &denied) || !strings.Contains(err.Error(), policy.ForbiddenPrefix) {
		t.Fatalf("Excel row policy: %v", err)
	}
	if fixture.imports != 1 {
		t.Fatal("unauthorized Excel rows reached importer")
	}
}

func TestLedgerImportLookupFailuresCannotBypassScope(t *testing.T) {
	fixture := &ledgerFixture{lookupError: errors.New("database unavailable")}
	svc := NewGovernanceLedgerService(fixture, nil)
	policy := CircuitImportPolicy{Restricted: true, Authorize: func(string) bool { return false }}
	if _, _, err := svc.ImportCSV(context.Background(), "A,Carrier,LINE,primary", policy); err == nil || fixture.imports != 0 {
		t.Fatal("failed scope lookup proceeded to write")
	}
	fixture.lookupError = nil
	if _, _, err := svc.ImportCSV(context.Background(), "UNKNOWN,Carrier,LINE,primary", policy); err != nil || fixture.imports != 1 {
		t.Fatal("unknown code did not retain importer warning behavior")
	}
	policy.Authorize = nil
	if _, _, err := svc.ImportCSV(context.Background(), "A,Carrier,LINE,primary", policy); err == nil || fixture.imports != 1 {
		t.Fatal("missing scope policy reached importer")
	}
}

func TestLedgerPassesFiltersAndRunsFollowUpOnlyAfterSuccess(t *testing.T) {
	fixture := &ledgerFixture{}
	changes := []string{}
	svc := NewGovernanceLedgerService(fixture, func(actor, reason string) { changes = append(changes, actor+":"+reason) })
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{"allowed": true}}
	if _, err := svc.ListCircuits(context.Background(), "allowed", scope); err != nil || fixture.scope != scope || fixture.location != "allowed" {
		t.Fatal("scope/filter was lost")
	}
	if err := svc.CreateVendor(context.Background(), &domain.Vendor{}, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateCircuit(context.Background(), &domain.Circuit{}, "owner"); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateZone(context.Background(), &domain.WorkplaceZone{}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(changes, ",") != "reviewer:vendor_created,owner:circuit_created" {
		t.Fatalf("follow-up: %v", changes)
	}
	fixture.writeError = errors.New("write failed")
	if err := svc.CreateVendor(context.Background(), &domain.Vendor{}, "reviewer"); err == nil || len(changes) != 2 {
		t.Fatal("failed write triggered follow-up")
	}
}
