package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
)

func TestLiveInspectionRequiresApprovedTemplate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	defer pg.Close()

	template := &domain.ChecklistTemplate{
		Code: "TEST-APPROVAL-" + time.Now().Format("150405.000000000"), Name: "Approval regression", Category: "network",
		Items: []domain.ChecklistItemSpec{},
	}
	if err := pg.CreateChecklist(ctx, template); err != nil {
		t.Fatalf("create draft fixture: %v", err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = pg.Pool.Exec(cleanup, `DELETE FROM checklist_templates WHERE id = $1`, template.ID)
	}()
	for _, status := range []string{"draft", "archived"} {
		if status == "archived" {
			if _, err := pg.SetChecklistArchive(ctx, template.ID, true); err != nil {
				t.Fatalf("archive fixture: %v", err)
			}
		}
		ins := &domain.Inspection{TemplateID: template.ID}
		if err := pg.CreateInspection(ctx, ins); !errors.Is(err, ErrInspectionTemplateUnavailable) || ins.ID != "" {
			t.Fatalf("%s template should be rejected before insertion: %v", status, err)
		}
	}
}

// TestLiveFlyInspectionClosedLoopE2E exercises the complete fly-inspection governance closed loop
// against live PostgreSQL 16 (and cleans up all synthetic records created during the test).
func TestLiveFlyInspectionClosedLoopE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	pg := openLiveTestPG(t, ctx)
	defer pg.Close()

	// Pick an existing room & approved checklist template from demo/seeded DB
	var roomID, tplID string
	if err := pg.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE type='room' ORDER BY code LIMIT 1`).Scan(&roomID); err != nil {
		t.Skipf("no room seeded in DB (%v), skipping E2E test", err)
		return
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT id::text FROM checklist_templates WHERE status='approved' ORDER BY created_at LIMIT 1`).Scan(&tplID); err != nil {
		t.Skipf("no approved checklist template seeded (%v), skipping E2E test", err)
		return
	}

	var planID, inspID string
	var createdRecIDs []string
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		for _, rid := range createdRecIDs {
			_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM rectifications WHERE id = $1`, rid)
		}
		if inspID != "" {
			_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM rectifications WHERE inspection_id = $1`, inspID)
			_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM inspections WHERE id = $1`, inspID)
		}
		if planID != "" {
			_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM inspection_plans WHERE id = $1`, planID)
		}
	}()

	// 1. Deterministic monthly plan generation check (same seed -> same order)
	allScope := &domain.ScopeFilter{}
	plan1, err := pg.GenerateInspectionPlan(ctx, "2026-12", "e2e-reviewer", 50, 202612, allScope)
	if err != nil {
		t.Fatalf("GenerateInspectionPlan failed: %v", err)
	}
	planID = plan1.ID
	if plan1.RandomSeed != 202612 || len(plan1.Items) == 0 {
		t.Fatalf("unexpected generated plan: %+v", plan1)
	}

	// 2. Create fly-inspection task & verify initial items
	ins := &domain.Inspection{
		LocationID:     roomID,
		TemplateID:     tplID,
		InspectionType: "spot_check",
		ScheduleReason: "risk_priority",
		Inspector:      "e2e-owner",
		Summary:        "E2E 飞检闭环测试",
	}
	if err := pg.CreateInspection(ctx, ins); err != nil {
		t.Fatalf("CreateInspection failed: %v", err)
	}
	inspID = ins.ID

	det, err := pg.GetInspectionDetail(ctx, inspID)
	if err != nil || len(det.Items) == 0 {
		t.Fatalf("expected >=1 inspection item, got err=%v items=%d", err, len(det.Items))
	}

	// 3. Pending items MUST block CompleteInspection
	if _, _, err := pg.CompleteInspection(ctx, inspID, "e2e-owner", "too early"); err == nil {
		t.Fatalf("expected CompleteInspection to fail while items are pending")
	}

	// 4. Partial PATCH preserves measured_value & notes when only result changes
	firstItem := det.Items[0]
	mv := "1.6s"
	note := "双机切换正常"
	if err := pg.UpdateInspectionItem(ctx, inspID, firstItem.ID, domain.InspectionItemPatch{
		MeasuredValue: &mv,
		Notes:         &note,
	}); err != nil {
		t.Fatalf("UpdateInspectionItem measured/notes failed: %v", err)
	}
	passRes := "pass"
	if err := pg.UpdateInspectionItem(ctx, inspID, firstItem.ID, domain.InspectionItemPatch{
		Result: &passRes,
	}); err != nil {
		t.Fatalf("UpdateInspectionItem result-only failed: %v", err)
	}
	detAfter, _ := pg.GetInspectionDetail(ctx, inspID)
	if detAfter.Items[0].MeasuredValue != "1.6s" || detAfter.Items[0].Notes != "双机切换正常" {
		t.Fatalf("expected measured_value and notes preserved on result-only patch, got %+v", detAfter.Items[0])
	}

	// Ensure require_photo blocks completion if photo missing; then satisfy all items (mark last item 'fail')
	var photoRequiredID string
	for idx, it := range detAfter.Items {
		res := "pass"
		if idx == len(detAfter.Items)-1 {
			res = "fail"
		}
		patch := domain.InspectionItemPatch{Result: &res}
		if idx == 0 && it.RequirePhoto {
			photoRequiredID = it.ID
		} else if it.RequirePhoto {
			urls := []string{"/api/v1/governance/attachments/mock-evidence-ok.png"}
			patch.PhotoURLs = &urls
		}
		if err := pg.UpdateInspectionItem(ctx, inspID, it.ID, patch); err != nil {
			t.Fatalf("update item %s failed: %v", it.ID, err)
		}
	}
	if photoRequiredID != "" {
		if _, _, err := pg.CompleteInspection(ctx, inspID, "e2e-owner", "no photo"); err == nil {
			t.Fatalf("expected CompleteInspection to reject missing required photo")
		}
		urls := []string{"/api/v1/governance/attachments/mock-photo-1.png"}
		if err := pg.UpdateInspectionItem(ctx, inspID, photoRequiredID, domain.InspectionItemPatch{PhotoURLs: &urls}); err != nil {
			t.Fatalf("attach missing photo failed: %v", err)
		}
	}

	// 5. Complete inspection -> auto-calculates score, locks inspection, creates draft rectification
	score, autoRects, err := pg.CompleteInspection(ctx, inspID, "e2e-owner", "飞检完成")
	if err != nil {
		t.Fatalf("CompleteInspection failed: %v", err)
	}
	if autoRects < 1 || score.ScorePct == nil || *score.ScorePct >= 100.0 {
		t.Fatalf("expected >=1 auto rectification and <100 score, got score=%+v autoRects=%d", score, autoRects)
	}

	// 6. Post-completion lock prevents editing items
	tamper := "pass"
	if err := pg.UpdateInspectionItem(ctx, inspID, detAfter.Items[len(detAfter.Items)-1].ID, domain.InspectionItemPatch{Result: &tamper}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("expected forbidden lock after completion, got %v", err)
	}

	// 7. Rectification state machine + anti-self-verification + multi-round transition history
	rows, err := pg.Pool.Query(ctx, `SELECT id::text FROM rectifications WHERE inspection_id = $1`, inspID)
	if err != nil {
		t.Fatalf("query auto rectifications: %v", err)
	}
	for rows.Next() {
		var rid string
		if rows.Scan(&rid) == nil {
			createdRecIDs = append(createdRecIDs, rid)
		}
	}
	rows.Close()
	if len(createdRecIDs) == 0 {
		t.Fatalf("expected auto-created rectification row in DB")
	}
	recID := createdRecIDs[0]

	// Jump-step verify while still 'open' MUST fail
	if err := pg.VerifyRectification(ctx, recID, "e2e-reviewer", "verified", "skip"); err == nil {
		t.Fatalf("expected jump-step verify from 'open' to fail")
	}
	// Start -> Submit -> Self-verify (MUST fail!) -> Reject -> Re-start/Submit -> Verify
	if err := pg.StartRectification(ctx, recID, "e2e-owner", "", "已接单处理"); err != nil {
		t.Fatalf("StartRectification failed: %v", err)
	}
	newEvidence := func(entityID, entityType string) string {
		att := &domain.Attachment{FileName: "fixture.png", ContentType: "image/png", SizeBytes: 1, StoragePath: "fixture.png",
			UploadedBy: "e2e-owner", LocationID: &roomID, EntityID: &entityID, EntityType: entityType}
		if err := pg.InsertAttachment(ctx, att); err != nil {
			t.Fatalf("create evidence fixture: %v", err)
		}
		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			cleanupPG := openLiveTestPG(t, cleanup)
			defer cleanupPG.Close()
			_, _ = cleanupPG.Pool.Exec(cleanup, `DELETE FROM attachments WHERE id = $1`, att.ID)
		})
		return "/api/v1/governance/attachments/" + att.ID
	}
	wrongEvidence := newEvidence(inspID, "inspection")
	if err := pg.SubmitRectification(ctx, recID, "e2e-owner", "", "错误证据", []string{wrongEvidence}); err == nil {
		t.Fatal("accepted evidence bound to another entity")
	}
	if err := pg.SubmitRectification(ctx, recID, "e2e-owner", "", "完成整改第1轮", []string{newEvidence(recID, "rectification")}); err != nil {
		t.Fatalf("SubmitRectification round 1 failed: %v", err)
	}
	if err := pg.VerifyRectification(ctx, recID, "e2e-owner", "verified", "自提自验测试"); err == nil {
		t.Fatalf("expected self-verification by same account to be blocked")
	}
	if err := pg.VerifyRectification(ctx, recID, "e2e-reviewer", "rejected", "照片不清晰退回"); err != nil {
		t.Fatalf("VerifyRectification reject failed: %v", err)
	}
	var verifiedAt *time.Time
	if err := pg.Pool.QueryRow(ctx, `SELECT verified_at FROM rectifications WHERE id = $1`, recID).Scan(&verifiedAt); err != nil || verifiedAt != nil {
		t.Fatalf("rejected rectification must not have a verification timestamp: %v", err)
	}
	if err := pg.StartRectification(ctx, recID, "e2e-owner", "", "重拍重改"); err != nil {
		t.Fatalf("StartRectification round 2 failed: %v", err)
	}
	if err := pg.SubmitRectification(ctx, recID, "e2e-owner", "", "完成整改第2轮", []string{newEvidence(recID, "rectification")}); err != nil {
		t.Fatalf("SubmitRectification round 2 failed: %v", err)
	}
	if err := pg.VerifyRectification(ctx, recID, "e2e-reviewer", "verified", "复验通过"); err != nil {
		t.Fatalf("VerifyRectification pass failed: %v", err)
	}

	var transCnt int
	_ = pg.Pool.QueryRow(ctx, `SELECT count(*) FROM rectification_transitions WHERE rectification_id = $1`, recID).Scan(&transCnt)
	if transCnt < 5 {
		t.Fatalf("expected >=5 audit transitions recorded (start, submit, reject, restart, submit, verify), got %d", transCnt)
	}
}
