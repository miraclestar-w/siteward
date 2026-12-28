package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"testing"
)

type incidentFixture struct {
	IncidentRepository
	err     error
	writes  int
	lookups int
	saved   domain.Incident
}

func (f *incidentFixture) ResolveRoomIDByCode(_ context.Context, code string) (string, error) {
	f.lookups++
	if code == "missing" {
		return "", errors.New("no rows")
	}
	return "room", nil
}
func (f *incidentFixture) CreateIncident(_ context.Context, incident *domain.Incident) error {
	f.writes++
	f.saved = *incident
	incident.ID = "incident"
	return f.err
}
func TestIncidentExternalNormalizationAndAuthorization(t *testing.T) {
	fixture := &incidentFixture{}
	changes := 0
	svc := NewIncidentService(fixture, func(string, string) { changes++ })
	input := domain.ExternalIncidentInput{LocationCode: "ROOM", Title: "Synthetic incident", Severity: "unknown", Source: "adapter", RootCause: "cause"}
	result, err := svc.ImportExternal(context.Background(), input, "actor", func(room string) bool { return room == "room" })
	if err != nil || result.ID != "incident" || fixture.saved.Severity != "p3" || fixture.saved.Category != "circuit_outage" || fixture.saved.RootCause != "[adapter] cause" || fixture.saved.CreatedBy != "actor" || changes != 0 {
		t.Fatalf("external: %+v %v", result, err)
	}
	var scopeError *IncidentScopeError
	if _, err := svc.ImportExternal(context.Background(), input, "actor", func(string) bool { return false }); !errors.As(err, &scopeError) || fixture.writes != 1 {
		t.Fatal("unauthorized external write")
	}
	input.LocationCode = "missing"
	var inputError *IncidentInputError
	if _, err := svc.ImportExternal(context.Background(), input, "actor", func(string) bool { return true }); !errors.As(err, &inputError) || fixture.writes != 1 {
		t.Fatal("unknown code reached persistence")
	}
	input.LocationID = "explicit"
	lookups := fixture.lookups
	if _, err := svc.ImportExternal(context.Background(), input, "actor", func(room string) bool { return room == "explicit" }); err != nil || fixture.lookups != lookups {
		t.Fatal("explicit location did not override code")
	}
	fixture.err = errors.New("write failed")
	if err := svc.Create(context.Background(), &domain.Incident{CreatedBy: "forged"}, "reviewer"); err == nil || changes != 0 || fixture.saved.CreatedBy != "reviewer" {
		t.Fatal("failed create triggered follow-up or trusted forged actor")
	}
	fixture.err = nil
	if err := svc.Create(context.Background(), &domain.Incident{}, "reviewer"); err != nil || changes != 1 {
		t.Fatal("successful manual create omitted follow-up")
	}
}

type monthlyFixture struct {
	MonthlyReportRepository
	err                     error
	loads, saves, audits    int
	savedMarkdown, scopeKey string
}

func (f *monthlyFixture) LoadMonthlyReport(_ context.Context, month string, scope *domain.ScopeFilter) (*domain.MonthlyReport, error) {
	f.loads++
	return &domain.MonthlyReport{Month: "2026-12", RecentIncidents: []domain.Incident{{ID: "incident"}}}, f.err
}
func (f *monthlyFixture) SaveMonthlyReportSnapshotScoped(_ context.Context, rep *domain.MonthlyReport, actor, key string, scope *domain.ScopeFilter) (*domain.MonthlyReportSnapshot, error) {
	f.saves++
	f.savedMarkdown = rep.Markdown
	f.scopeKey = key
	return &domain.MonthlyReportSnapshot{Markdown: rep.Markdown, ScopeKey: key}, f.err
}
func (f *monthlyFixture) RecordAudit(context.Context, string, string, string, string, any) {
	f.audits++
}

type rendererFixture struct {
	MonthlyReportRenderer
	err           error
	markdownCalls int
}

func (f *rendererFixture) Markdown(*domain.MonthlyReport) string {
	f.markdownCalls++
	return "rendered markdown"
}
func (f *rendererFixture) EvidenceBundle(*domain.MonthlyReport, string) ([]byte, error) {
	return []byte("synthetic ZIP"), f.err
}
func TestMonthlyReportRenderingArchiveAndAuditBoundaries(t *testing.T) {
	repo := &monthlyFixture{}
	renderer := &rendererFixture{}
	changes := 0
	svc := NewMonthlyReportService(repo, renderer, func(string, string) { changes++ })
	if _, err := svc.Build(context.Background(), "2026-12", "scope", nil); err == nil || repo.loads != 0 {
		t.Fatal("missing scope reached persistence")
	}
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{"room": true}}
	snapshot, err := svc.Archive(context.Background(), "2026-12", "actor", "scope", scope)
	if err != nil || snapshot.Markdown != "rendered markdown" || repo.scopeKey != "scope" || changes != 1 {
		t.Fatalf("archive: %+v %v", snapshot, err)
	}
	renderer.err = errors.New("render failed")
	if _, _, err := svc.ExportEvidence(context.Background(), "2026-12", "actor", "scope", scope); err == nil || repo.audits != 0 {
		t.Fatal("failed rendering recorded a successful export")
	}
	renderer.err = nil
	rep, raw, err := svc.ExportEvidence(context.Background(), "2026-12", "actor", "scope", scope)
	if err != nil || rep.ScopeKey != "scope" || len(raw) == 0 || repo.audits != 1 {
		t.Fatal("successful export omitted scope/audit")
	}
	repo.err = errors.New("load failed")
	calls := renderer.markdownCalls
	if _, err := svc.Archive(context.Background(), "2026-12", "actor", "scope", scope); err == nil || changes != 1 || renderer.markdownCalls != calls || repo.saves != 1 {
		t.Fatal("load failure rendered or archived")
	}
}
