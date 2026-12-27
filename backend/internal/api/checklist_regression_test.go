package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"dcim/internal/domain"
	"dcim/internal/service"
	"dcim/internal/store"
	"dcim/internal/testpg"
)

func TestChecklistNormalizationRepeatedKeyCollision(t *testing.T) {
	if os.Getenv("SITEWARD_KEY_COLLISION_CHILD") == "true" {
		tpl := &domain.ChecklistTemplate{Name: "Collision fixture", Category: "network", Items: []domain.ChecklistItemSpec{
			{Key: "03", Title: "One"}, {Key: "03-3", Title: "Two"}, {Key: "03", Title: "Three"},
		}}
		if err := normalizeAndValidateChecklist(tpl); err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, item := range tpl.Items {
			if item.Key == "" || seen[item.Key] {
				t.Fatalf("key is empty or duplicated: %q", item.Key)
			}
			seen[item.Key] = true
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestChecklistNormalizationRepeatedKeyCollision$")
	cmd.Env = append(os.Environ(), "SITEWARD_KEY_COLLISION_CHILD=true", "GORACE=atexit_sleep_ms=0")
	output, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatal("checklist normalization failed to terminate on repeated key collisions")
	}
	if err != nil {
		t.Fatalf("collision regression: %v\n%s", err, output)
	}
}

func TestLiveChecklistApprovalReturnsNotFoundAndConflict(t *testing.T) {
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
	template := &domain.ChecklistTemplate{Code: "HTTP-APPROVAL-" + time.Now().Format("150405.000000000"), Name: "Approval fixture", Category: "network", Items: []domain.ChecklistItemSpec{{Key: "01", Title: "One"}}}
	if err := pg.CreateChecklist(ctx, template); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := pg.Pool.Exec(cleanup, `DELETE FROM checklist_templates WHERE id=$1`, template.ID); err != nil {
			t.Errorf("cleanup template: %v", err)
		}
	}()
	if err := pg.ApproveChecklist(ctx, template.ID, "original-reviewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SetChecklistArchive(ctx, template.ID, true); err != nil {
		t.Fatal(err)
	}
	server := &Server{pg: pg, checklists: service.NewChecklistService(pg, nil)}
	for _, test := range []struct {
		name   string
		id     string
		status int
	}{
		{"unknown", "00000000-0000-0000-0000-000000000000", http.StatusNotFound},
		{"archived", template.ID, http.StatusConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/governance/checklists/"+test.id+"/approve", nil)
			req.SetPathValue("id", test.id)
			req = req.WithContext(context.WithValue(ctx, claimsCtxKey, &Claims{Username: "late-reviewer", Role: "reviewer"}))
			response := httptest.NewRecorder()
			server.handleApproveChecklist(response, req)
			if response.Code != test.status {
				t.Fatalf("expected HTTP %d, got %d: %s", test.status, response.Code, response.Body.String())
			}
		})
	}
}
