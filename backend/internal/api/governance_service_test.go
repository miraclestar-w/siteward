package api

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/service"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type httpInspectionRepository struct {
	service.InspectionRepository
	updates     int
	completions int
}

func (*httpInspectionRepository) GetInspectionDetail(_ context.Context, id string) (*domain.Inspection, error) {
	if id == "missing" {
		return nil, errors.New("no rows")
	}
	room := "allowed"
	if id == "hidden" {
		room = "hidden"
	}
	return &domain.Inspection{ID: id, LocationID: room}, nil
}
func (f *httpInspectionRepository) UpdateInspectionItem(context.Context, string, string, domain.InspectionItemPatch) error {
	f.updates++
	return nil
}
func (f *httpInspectionRepository) CompleteInspection(context.Context, string, string, string) (domain.InspectionScore, int, error) {
	f.completions++
	return domain.ScoreInspection(4, 1), 1, nil
}

func workflowRequest(method, id, body string, claims *Claims) *http.Request {
	request := httptest.NewRequest(method, "/api/v1/governance/fixture", strings.NewReader(body))
	request.SetPathValue("id", id)
	request.SetPathValue("itemId", "item")
	return request.WithContext(context.WithValue(request.Context(), claimsCtxKey, claims))
}

func TestInspectionHTTPAuthorizationPrecedesMutationAndBodyDecode(t *testing.T) {
	for _, test := range []struct {
		name, id, body string
		status         int
	}{
		{"allowed", "allowed", `{"result":"pass"}`, http.StatusOK},
		{"other location", "hidden", `{"result":"pass"}`, http.StatusForbidden},
		{"missing", "missing", `{"result":"pass"}`, http.StatusNotFound},
		{"unauthorized malformed body", "hidden", `{`, http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &httpInspectionRepository{}
			server := &Server{inspections: service.NewInspectionService(repo, nil)}
			claims := &Claims{Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
			response := httptest.NewRecorder()
			server.handleUpdateInspectionItem(response, workflowRequest(http.MethodPatch, test.id, test.body, claims))
			if response.Code != test.status {
				t.Fatalf("HTTP %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			want := 0
			if test.status == http.StatusOK {
				want = 1
			}
			if repo.updates != want {
				t.Fatalf("updates=%d want=%d", repo.updates, want)
			}
		})
	}
	repo := &httpInspectionRepository{}
	server := &Server{inspections: service.NewInspectionService(repo, nil)}
	claims := &Claims{Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
	response := httptest.NewRecorder()
	server.handleCompleteInspection(response, workflowRequest(http.MethodPost, "hidden", `{"summary":"done"}`, claims))
	if response.Code != http.StatusForbidden || repo.completions != 0 {
		t.Fatal("unauthorized completion reached repository")
	}
}

type httpRectificationRepository struct {
	service.RectificationRepository
	starts  int
	submits int
}

func (*httpRectificationRepository) GetRectificationScope(_ context.Context, id string) (string, string, error) {
	room := "allowed"
	if id == "hidden" {
		room = "hidden"
	}
	return room, "vendor-a", nil
}
func (f *httpRectificationRepository) StartRectification(_ context.Context, id, actor, guard, notes string) error {
	f.starts++
	if guard != "" && guard != "vendor-a" {
		return errors.New("forbidden: wrong vendor")
	}
	return nil
}
func (f *httpRectificationRepository) SubmitRectification(_ context.Context, id, actor, guard, notes string, evidence []string) error {
	f.submits++
	if guard != "" && guard != "vendor-a" {
		return errors.New("forbidden: wrong vendor")
	}
	return nil
}

func TestRectificationHTTPPreservesLocationAndVendorGuards(t *testing.T) {
	for _, test := range []struct {
		name, id, role, vendor string
		status, calls          int
	}{
		{"owner outside scope", "hidden", "site_owner", "", http.StatusForbidden, 0},
		{"vendor without identity", "allowed", "vendor", "", http.StatusForbidden, 0},
		{"other vendor", "allowed", "vendor", "vendor-b", http.StatusForbidden, 1},
		{"assigned vendor", "allowed", "vendor", "vendor-a", http.StatusOK, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &httpRectificationRepository{}
			server := &Server{rectifications: service.NewRectificationService(repo, nil, nil)}
			claims := &Claims{Username: "actor", Role: test.role, VendorID: test.vendor, SiteScopes: []string{"allowed"}}
			start := httptest.NewRecorder()
			server.handleStartRectification(start, workflowRequest(http.MethodPost, test.id, `{"notes":"start"}`, claims))
			submit := httptest.NewRecorder()
			server.handleSubmitRectification(submit, workflowRequest(http.MethodPost, test.id, `{"fix_notes":"done","fix_evidence_urls":[]}`, claims))
			if start.Code != test.status || submit.Code != test.status || repo.starts != test.calls || repo.submits != test.calls {
				t.Fatalf("start=%d submit=%d calls=%d/%d", start.Code, submit.Code, repo.starts, repo.submits)
			}
		})
	}
}

type httpChecklistRepository struct {
	service.ChecklistRepository
	writes int
}

func (f *httpChecklistRepository) CreateChecklist(context.Context, *domain.ChecklistTemplate) error {
	f.writes++
	return nil
}
func TestChecklistHTTPValidationRemainsBadRequest(t *testing.T) {
	repo := &httpChecklistRepository{}
	server := &Server{checklists: service.NewChecklistService(repo, nil)}
	response := httptest.NewRecorder()
	server.handleCreateChecklist(response, workflowRequest(http.MethodPost, "", `{"name":"","items":[]}`, &Claims{Username: "reviewer", Role: "reviewer"}))
	if response.Code != http.StatusBadRequest || repo.writes != 0 || !strings.Contains(response.Body.String(), "模板名称不能为空") {
		t.Fatalf("validation response: %d %s", response.Code, response.Body.String())
	}
}
