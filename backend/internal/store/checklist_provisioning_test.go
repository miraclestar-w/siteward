package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"dcim/internal/domain"
)

func TestLiveProvisioningRollsBackChecklistChanges(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	original := newChecklistRegressionTemplate(t, pg, ctx)
	first := *original
	first.Name = "Changed by import"
	first.Status = "approved"
	empty := first
	empty.Items = nil
	second := first
	second.Version++
	second.Items = []domain.ChecklistItemSpec{{Key: "02", PassCriteria: "【待填 条件】"}}
	for _, tc := range []struct {
		name   string
		bundle domain.ProvisioningBundle
	}{
		{"empty approved checklist", domain.ProvisioningBundle{Checklists: []domain.ChecklistTemplate{empty}}},
		{"unfinished second checklist", domain.ProvisioningBundle{Checklists: []domain.ChecklistTemplate{first, second}}},
		{"invalid policy text", domain.ProvisioningBundle{Checklists: []domain.ChecklistTemplate{first}, EscalationPolicy: &domain.GovernanceEscalationPolicy{L2CCRole: "invalid\x00role"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count, changed, err := pg.ImportProvisioningBundle(ctx, &tc.bundle, "fixture")
			if err == nil || count != 0 || changed {
				t.Errorf("failed import returned count=%d changed=%t err=%v", count, changed, err)
			}
			if tc.bundle.EscalationPolicy == nil && !errors.Is(err, domain.ErrChecklistIncomplete) {
				t.Errorf("expected incomplete criteria error, got %v", err)
			}
			stored, err := pg.GetChecklist(ctx, original.ID)
			if err != nil || stored.Name != original.Name || stored.Status != original.Status {
				t.Fatalf("failed import changed existing checklist: %+v, %v", stored, err)
			}
		})
	}
}

func TestLiveProvisioningApprovalFollowsImportedStatus(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	for _, status := range []string{"approved", "draft"} {
		tpl.Status = status
		bundle := domain.ProvisioningBundle{Checklists: []domain.ChecklistTemplate{*tpl}}
		count, _, err := pg.ImportProvisioningBundle(ctx, &bundle, "fixture")
		if err != nil || count != 1 {
			t.Fatalf("import %s: count=%d err=%v", status, count, err)
		}
		if _, err := pg.SetChecklistArchive(ctx, tpl.ID, true); err != nil {
			t.Fatal(err)
		}
		restored, err := pg.SetChecklistArchive(ctx, tpl.ID, false)
		if err != nil || restored.Status != status || (restored.ApprovedAt != nil) != (status == "approved") {
			t.Fatalf("restore after %s import: %+v, %v", status, restored, err)
		}
		if status == "approved" {
			if _, _, err := pg.ImportProvisioningBundle(ctx, &bundle, "repeat"); err != nil {
				t.Fatal(err)
			}
			repeated, err := pg.GetChecklist(ctx, tpl.ID)
			if err != nil || repeated.ApprovedBy == nil || *repeated.ApprovedBy != "fixture" || repeated.ApprovedAt == nil || !repeated.ApprovedAt.Equal(*restored.ApprovedAt) {
				t.Fatalf("repeat import replaced approval: %+v, %v", repeated, err)
			}
		}
	}
}

func TestLiveIncompleteChecklistRemainsArchived(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	if _, err := pg.Pool.Exec(ctx, `UPDATE checklist_templates SET status='archived', approved_by='fixture', approved_at=now(),
		items='[{"key":"01","require_criteria":true,"pass_criteria":""}]' WHERE id=$1`, tpl.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SetChecklistArchive(ctx, tpl.ID, false); !errors.Is(err, domain.ErrChecklistIncomplete) {
		t.Fatalf("expected incomplete criteria error, got %v", err)
	}
	stored, err := pg.GetChecklist(ctx, tpl.ID)
	if err != nil || stored.Status != "archived" {
		t.Fatalf("unexpected checklist after restore: %+v, %v", stored, err)
	}
}

func TestLiveLegacyEmptyChecklistCannotCreateInspection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	if _, err := pg.Pool.Exec(ctx, `UPDATE checklist_templates SET items='null'::jsonb,status='approved' WHERE id=$1`, tpl.ID); err != nil {
		t.Fatal(err)
	}
	list, err := pg.ListChecklists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range list {
		if row.ID == tpl.ID {
			if row.Items == nil {
				t.Fatal("legacy items must be an array")
			}
			if err := pg.CreateInspection(ctx, &domain.Inspection{TemplateID: tpl.ID}); !errors.Is(err, ErrInspectionTemplateUnavailable) {
				t.Fatalf("empty template: %v", err)
			}
			return
		}
	}
	t.Fatal("legacy template missing")
}
