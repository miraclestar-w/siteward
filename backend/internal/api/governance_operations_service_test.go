package api

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/service"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type httpOperationsFixture struct {
	service.GovernanceOperationsRepository
	audits  int
	weights domain.RiskWeightsConfig
	actor   string
}

func (f *httpOperationsFixture) SaveAccessAuditRecord(context.Context, *string, string, domain.AccessAuditResult) {
	f.audits++
}
func (f *httpOperationsFixture) GetGovernanceRiskWeights(context.Context) domain.RiskWeightsConfig {
	return f.weights
}
func (f *httpOperationsFixture) SaveGovernanceRiskWeights(_ context.Context, actor string, weights domain.RiskWeightsConfig) error {
	f.actor = actor
	f.weights = weights
	return nil
}
func TestOperationsHTTPAuditScopeAndSettingsShape(t *testing.T) {
	repo := &httpOperationsFixture{}
	server := &Server{operations: service.NewGovernanceOperationsService(repo)}
	claims := &Claims{Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
	denied := httptest.NewRecorder()
	server.handleAccessAudit(denied, workflowRequest(http.MethodPost, "", `{"location_id":"hidden","badge_text":"Example,E1","departed_text":"E1"}`, claims))
	if denied.Code != http.StatusForbidden || repo.audits != 0 {
		t.Fatal("out-of-scope audit persisted")
	}
	allowed := httptest.NewRecorder()
	server.handleAccessAudit(allowed, workflowRequest(http.MethodPost, "", `{"location_id":"allowed","badge_text":"Example,Ops,E1","departed_text":"E1"}`, claims))
	if allowed.Code != http.StatusOK || repo.audits != 1 {
		t.Fatal("authorized audit failed")
	}
	saved := httptest.NewRecorder()
	server.handleSaveGovernanceSettings(saved, workflowRequest(http.MethodPut, "", `{"risk_weights":{"overdue":25}}`, &Claims{Username: "admin", Role: "admin"}))
	if saved.Code != http.StatusOK || repo.actor != "admin" || repo.weights.Overdue != 25 || repo.weights.Incident != 0 {
		t.Fatal("settings payload changed")
	}
	read := httptest.NewRecorder()
	server.handleGetGovernanceSettings(read, workflowRequest(http.MethodGet, "", "", claims))
	var response struct {
		RiskWeights domain.RiskWeightsConfig `json:"risk_weights"`
	}
	if err := json.Unmarshal(read.Body.Bytes(), &response); err != nil || response.RiskWeights.Overdue != 25 {
		t.Fatal("settings response shape changed")
	}
}

type httpNetboxConverter struct{ err error }

func (f *httpNetboxConverter) Convert([]byte, string) (domain.DeviceProfile, string, error) {
	return domain.DeviceProfile{Slug: "sample"}, "canonical", f.err
}

type httpNetboxRepo struct {
	err     error
	created bool
	writes  int
}

func (f *httpNetboxRepo) UpsertImportedProfile(context.Context, string, *domain.DeviceProfile) (domain.DeviceProfile, bool, error) {
	f.writes++
	return domain.DeviceProfile{Slug: "sample"}, f.created, f.err
}
func TestNetBoxHTTPPreviewCreatedUpdatedAndConflict(t *testing.T) {
	converter := &httpNetboxConverter{}
	repo := &httpNetboxRepo{created: true}
	server := &Server{netbox: service.NewNetBoxImportService(repo, converter)}
	admin := &Claims{Username: "admin", Role: "admin"}
	preview := httptest.NewRecorder()
	server.handleImportNetBoxProfile(preview, workflowRequest(http.MethodPost, "", `{"yaml_text":"input","preview":true}`, admin))
	var body map[string]any
	json.Unmarshal(preview.Body.Bytes(), &body)
	if preview.Code != http.StatusOK || repo.writes != 0 || body["yaml"] != "canonical" || body["created"] != nil {
		t.Fatal("preview contract changed")
	}
	for _, created := range []bool{true, false} {
		repo.created = created
		response := httptest.NewRecorder()
		server.handleImportNetBoxProfile(response, workflowRequest(http.MethodPost, "", `{"yaml_text":"input"}`, admin))
		want := http.StatusOK
		if created {
			want = http.StatusCreated
		}
		if response.Code != want {
			t.Fatalf("import HTTP %d want %d", response.Code, want)
		}
	}
	conflict := &domain.ProfileConflictError{Message: "conflict", Conflicts: []domain.ProfileUConflict{{RackID: "rack"}}}
	repo.err = conflict
	response := httptest.NewRecorder()
	server.handleImportNetBoxProfile(response, workflowRequest(http.MethodPost, "", `{"yaml_text":"input"}`, admin))
	var returned domain.ProfileConflictError
	json.Unmarshal(response.Body.Bytes(), &returned)
	if response.Code != http.StatusConflict || returned.Message != "conflict" || len(returned.Conflicts) != 1 {
		t.Fatal("409 conflict envelope changed")
	}
	converter.err = conflict
	response = httptest.NewRecorder()
	server.handleImportNetBoxProfile(response, workflowRequest(http.MethodPost, "", `{"yaml_text":"input"}`, admin))
	if response.Code != http.StatusBadRequest {
		t.Fatal("conversion error was mapped to persistence conflict")
	}
}

func TestNegativeRiskWeightHTTPReturnsBadRequest(t *testing.T) {
	repo := &httpOperationsFixture{weights: domain.DefaultRiskWeights()}
	server := &Server{operations: service.NewGovernanceOperationsService(repo)}
	response := httptest.NewRecorder()
	server.handleSaveGovernanceSettings(response, workflowRequest(http.MethodPut, "", `{"risk_weights":{"high_risk":-10}}`, &Claims{Username: "admin", Role: "admin"}))
	if response.Code != http.StatusBadRequest || repo.weights != domain.DefaultRiskWeights() || repo.actor != "" {
		t.Fatalf("negative weight write: %d %s", response.Code, response.Body.String())
	}
}
