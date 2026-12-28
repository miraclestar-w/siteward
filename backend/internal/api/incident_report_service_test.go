package api

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/report"
	"dcim/internal/service"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type httpIncidentFixture struct {
	service.IncidentRepository
	writes int
	vendor string
	scope  *domain.ScopeFilter
}

func (f *httpIncidentFixture) CreateIncident(context.Context, *domain.Incident) error {
	f.writes++
	return nil
}
func (*httpIncidentFixture) ResolveRoomIDByCode(_ context.Context, code string) (string, error) {
	if code == "missing" {
		return "", errors.New("no rows")
	}
	return "hidden", nil
}
func (f *httpIncidentFixture) ListIncidents(_ context.Context, a, b, c, vendor, e string, scope *domain.ScopeFilter) ([]domain.Incident, error) {
	f.vendor = vendor
	f.scope = scope
	return []domain.Incident{}, nil
}
func TestIncidentHTTPPreservesScopeAndExternalErrorMapping(t *testing.T) {
	fixture := &httpIncidentFixture{}
	server := &Server{incidents: service.NewIncidentService(fixture, nil)}
	claims := &Claims{UserID: "owner", Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
	denied := httptest.NewRecorder()
	server.handleCreateIncident(denied, workflowRequest(http.MethodPost, "", `{"location_id":"hidden"}`, claims))
	if denied.Code != http.StatusForbidden || fixture.writes != 0 {
		t.Fatal("manual incident bypassed scope")
	}
	for _, test := range []struct {
		body   string
		status int
	}{{`{"location_code":"missing"}`, http.StatusBadRequest}, {`{"location_code":"hidden"}`, http.StatusForbidden}, {`{"location_id":"allowed","location_code":"missing"}`, http.StatusCreated}} {
		response := httptest.NewRecorder()
		server.handleIngestExternalIncident(response, workflowRequest(http.MethodPost, "", test.body, claims))
		if response.Code != test.status {
			t.Fatalf("external HTTP %d want %d: %s", response.Code, test.status, response.Body.String())
		}
	}
	if fixture.writes != 1 {
		t.Fatalf("external write count=%d", fixture.writes)
	}
	vendor := &Claims{Username: "vendor", Role: "vendor", VendorID: "vendor-a"}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/governance/incidents?vendor_id=other", nil)
	request = request.WithContext(context.WithValue(request.Context(), claimsCtxKey, vendor))
	server.handleListIncidents(httptest.NewRecorder(), request)
	if fixture.vendor != "vendor-a" || fixture.scope == nil || fixture.scope.VendorID != "vendor-a" {
		t.Fatal("query overrode supplier identity")
	}
}

type httpMonthlyFixture struct {
	service.MonthlyReportRepository
	scope  *domain.ScopeFilter
	key    string
	audits int
}

func (f *httpMonthlyFixture) LoadMonthlyReport(_ context.Context, month string, scope *domain.ScopeFilter) (*domain.MonthlyReport, error) {
	f.scope = scope
	return &domain.MonthlyReport{Month: "2026-12"}, nil
}
func (f *httpMonthlyFixture) ListMonthlyReportSnapshotsScoped(_ context.Context, key string, scope *domain.ScopeFilter) ([]domain.MonthlyReportSnapshot, error) {
	f.key = key
	return []domain.MonthlyReportSnapshot{}, nil
}
func (f *httpMonthlyFixture) RecordAudit(context.Context, string, string, string, string, any) {
	f.audits++
}
func TestMonthlyHTTPFormatsScopesAndEvidenceHeaders(t *testing.T) {
	fixture := &httpMonthlyFixture{}
	server := &Server{reports: service.NewMonthlyReportService(fixture, report.Renderer{}, nil)}
	claims := &Claims{UserID: "owner", Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
	for _, format := range []struct{ query, content string }{{"", "application/json"}, {"?format=markdown", "text/markdown"}, {"?format=pdf&autoprint=0", "text/html"}} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/governance/reports/monthly"+format.query, nil)
		request = request.WithContext(context.WithValue(request.Context(), claimsCtxKey, claims))
		response := httptest.NewRecorder()
		server.handleMonthlyReport(response, request)
		if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), format.content) || fixture.scope == nil || !fixture.scope.Restricted || !fixture.scope.AllowsLocation("allowed") || fixture.scope.AllowsLocation("hidden") {
			t.Fatalf("report format/scope: %d %s %+v", response.Code, response.Header().Get("Content-Type"), fixture.scope)
		}
	}
	evidence := httptest.NewRecorder()
	server.handleExportMonthlyEvidenceBundle(evidence, workflowRequest(http.MethodGet, "", "", claims))
	if evidence.Code != http.StatusOK || evidence.Header().Get("Content-Type") != "application/zip" || evidence.Header().Get("Cache-Control") != "private, no-store" || evidence.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" || fixture.audits != 1 {
		t.Fatalf("evidence response: %d %v", evidence.Code, evidence.Header())
	}
	server.handleListReportSnapshots(httptest.NewRecorder(), workflowRequest(http.MethodGet, "", "", claims))
	if fixture.key != "site_owner:owner" {
		t.Fatalf("owner archive scope=%q", fixture.key)
	}
	server.handleListReportSnapshots(httptest.NewRecorder(), workflowRequest(http.MethodGet, "", "", &Claims{Role: "reviewer", Username: "reviewer"}))
	if fixture.key != "" {
		t.Fatal("reviewer archive behavior changed")
	}
}
