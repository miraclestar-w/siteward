package store

import (
	"testing"
	"time"

	"dcim/internal/domain"
)

func TestEvaluateEscalationTier_TiersAndSilence(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	policy := DefaultEscalationPolicy() // L1=3d, L2=7d, respect_silence=true

	locA := "loc-sh-01"
	locB := "loc-bj-01"
	activeSilences := []domain.MaintenanceWindow{
		{
			ID:         "mw-1",
			LocationID: &locA,
			Title:      "上海静安弱电间割接改造",
			StartAt:    now.Add(-2 * time.Hour),
			EndAt:      now.Add(4 * time.Hour),
		},
	}

	// 1. Overdue in silenced location -> suppressed as silenced
	silencedRec := domain.Rectification{
		ID:         "rec-1",
		Code:       "REC-001",
		LocationID: locA,
		DueDate:    "2026-12-10",
		Status:     "open",
	}
	ev1 := EvaluateEscalationTier(silencedRec, now, policy, activeSilences)
	if ev1.Tier != "silenced" {
		t.Fatalf("expected silenced tier for location inside maintenance window, got %q", ev1.Tier)
	}
	if ev1.SilenceTitle == "" {
		t.Fatalf("expected silence title to be populated")
	}

	// 2. Overdue 4 days in non-silenced location -> L1_remind
	l1Rec := domain.Rectification{
		ID:         "rec-2",
		Code:       "REC-002",
		LocationID: locB,
		DueDate:    "2026-12-19",
		Status:     "in_progress",
	}
	ev2 := EvaluateEscalationTier(l1Rec, now, policy, activeSilences)
	if ev2.Tier != "L1_remind" || ev2.OverdueDays != 4 {
		t.Fatalf("expected L1_remind with 4 overdue days, got tier=%q days=%d", ev2.Tier, ev2.OverdueDays)
	}

	// 3. Overdue 9 days -> L2_escalate
	l2Rec := domain.Rectification{
		ID:         "rec-3",
		Code:       "REC-003",
		LocationID: locB,
		DueDate:    "2026-12-14",
		Status:     "open",
	}
	ev3 := EvaluateEscalationTier(l2Rec, now, policy, activeSilences)
	if ev3.Tier != "L2_escalate" || ev3.OverdueDays != 9 {
		t.Fatalf("expected L2_escalate with 9 overdue days, got tier=%q days=%d", ev3.Tier, ev3.OverdueDays)
	}

	// 4. Verified rectification -> never escalated
	closedRec := domain.Rectification{
		ID:         "rec-4",
		Code:       "REC-004",
		LocationID: locB,
		DueDate:    "2026-12-01",
		Status:     "verified",
	}
	ev4 := EvaluateEscalationTier(closedRec, now, policy, activeSilences)
	if ev4.Tier != "none" {
		t.Fatalf("expected none for verified rectification, got %q", ev4.Tier)
	}
}

func TestBuiltInProvisioningPacks_ValidStructure(t *testing.T) {
	packs := BuiltInProvisioningPacks()
	if len(packs) < 3 {
		t.Fatalf("expected at least 3 built-in industry packs, got %d", len(packs))
	}
	validCats := map[string]bool{"network": true, "power": true, "access": true, "cabling": true, "comprehensive": true}
	for _, p := range packs {
		if p.PackID == "" || p.PackName == "" || len(p.Checklists) == 0 {
			t.Fatalf("invalid built-in pack metadata: %+v", p)
		}
		for _, c := range p.Checklists {
			if !validCats[c.Category] {
				t.Fatalf("pack %s checklist %s has invalid category %q", p.PackID, c.Code, c.Category)
			}
			if len(c.Items) == 0 {
				t.Fatalf("pack %s checklist %s has 0 items", p.PackID, c.Code)
			}
		}
	}
}
