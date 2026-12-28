package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dcim/internal/domain"
	"dcim/internal/service"
)

type incompleteChecklistRepository struct{ service.ChecklistRepository }

func (incompleteChecklistRepository) SetChecklistArchive(context.Context, string, bool) (*domain.ChecklistTemplate, error) {
	return nil, fmt.Errorf("%w（01）", domain.ErrChecklistIncomplete)
}

func TestRestoreIncompleteChecklistReturnsConflict(t *testing.T) {
	server := &Server{checklists: service.NewChecklistService(incompleteChecklistRepository{}, nil)}
	response := httptest.NewRecorder()
	server.handleArchiveChecklist(response, workflowRequest(http.MethodPost, "fixture", `{"archived":false}`, &Claims{Username: "reviewer", Role: "reviewer"}))
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), domain.ErrChecklistIncomplete.Error()) {
		t.Fatalf("unexpected restore response: %d %s", response.Code, response.Body.String())
	}
}
