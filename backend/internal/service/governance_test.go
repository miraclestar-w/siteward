package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"strings"
	"testing"
)

type workflowAudit struct {
	action string
	diff   any
}
type checklistFixture struct {
	ChecklistRepository
	err      error
	writes   int
	audits   []workflowAudit
	inserted int
}

func (f *checklistFixture) CreateChecklist(_ context.Context, tpl *domain.ChecklistTemplate) error {
	f.writes++
	if f.err != nil {
		return f.err
	}
	tpl.ID = "template"
	tpl.Version = 1
	return nil
}
func (f *checklistFixture) ApproveChecklist(context.Context, string, string) error { return f.err }
func (f *checklistFixture) ImportBuiltinChecklists(context.Context, string) (domain.BuiltinChecklistImportResult, error) {
	return domain.BuiltinChecklistImportResult{InsertedCount: f.inserted, TotalBuiltin: 4}, f.err
}
func (f *checklistFixture) RecordAudit(_ context.Context, actor, action, entity, id string, diff any) {
	f.audits = append(f.audits, workflowAudit{action: action, diff: diff})
}

func TestChecklistValidationAndAuditAfterPersistence(t *testing.T) {
	fixture := &checklistFixture{}
	svc := NewChecklistService(fixture, nil)
	invalid := &domain.ChecklistTemplate{Name: " ", Items: []domain.ChecklistItemSpec{{Title: "Item"}}}
	var validation *ChecklistValidationError
	if err := svc.CreateChecklist(context.Background(), invalid, "reviewer"); !errors.As(err, &validation) {
		t.Fatalf("validation classification: %v", err)
	}
	if fixture.writes != 0 || len(fixture.audits) != 0 {
		t.Fatal("invalid checklist reached persistence")
	}
	valid := &domain.ChecklistTemplate{Name: " Template ", Category: "network", CreatedBy: "forged", Items: []domain.ChecklistItemSpec{{Key: "03", Title: " One "}, {Key: "03-3", Title: "Two"}, {Key: "03", Title: "Three"}}}
	if err := svc.CreateChecklist(context.Background(), valid, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if valid.CreatedBy != "reviewer" || valid.Name != "Template" || valid.Items[0].Title != "One" {
		t.Fatalf("metadata normalization: %+v", valid)
	}
	keys := map[string]bool{}
	for _, item := range valid.Items {
		if item.Key == "" || keys[item.Key] {
			t.Fatalf("duplicate key: %q", item.Key)
		}
		keys[item.Key] = true
	}
	if len(fixture.audits) != 1 || fixture.audits[0].action != "create_checklist" || fixture.audits[0].diff.(map[string]any)["item_count"] != 3 {
		t.Fatalf("audit: %+v", fixture.audits)
	}
	sentinel := errors.New("persistence rejected")
	fixture.err = sentinel
	if err := svc.CreateChecklist(context.Background(), valid, "reviewer"); !errors.Is(err, sentinel) {
		t.Fatalf("lost persistence error: %v", err)
	}
	if len(fixture.audits) != 1 {
		t.Fatal("failed persistence created a success audit")
	}
}

func TestChecklistFollowUpOnlyOnSuccessfulChanges(t *testing.T) {
	fixture := &checklistFixture{err: domain.ErrChecklistNotDraft}
	changes := []string{}
	svc := NewChecklistService(fixture, func(actor, reason string) { changes = append(changes, actor+":"+reason) })
	if err := svc.ApproveChecklist(context.Background(), "archived", "reviewer"); !errors.Is(err, domain.ErrChecklistNotDraft) {
		t.Fatalf("approval error: %v", err)
	}
	if len(changes) != 0 {
		t.Fatal("failed approval triggered follow-up")
	}
	fixture.err = nil
	if _, err := svc.ImportBuiltinChecklists(context.Background(), "reviewer"); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 || len(fixture.audits) != 0 {
		t.Fatal("idempotent import triggered duplicate effects")
	}
	fixture.inserted = 4
	if _, err := svc.ImportBuiltinChecklists(context.Background(), "reviewer"); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0] != "reviewer:checklist_builtin_imported" || len(fixture.audits) != 1 {
		t.Fatalf("import effects: %v %+v", changes, fixture.audits)
	}
}

type inspectionFixture struct {
	InspectionRepository
	err        error
	reads      int
	inspectors []string
}

func (f *inspectionFixture) CreateInspection(_ context.Context, ins *domain.Inspection) error {
	f.inspectors = append(f.inspectors, ins.Inspector)
	ins.ID = "inspection"
	return f.err
}
func (f *inspectionFixture) GetInspectionDetail(context.Context, string) (*domain.Inspection, error) {
	f.reads++
	return &domain.Inspection{ID: "inspection", LocationID: "room"}, nil
}
func (f *inspectionFixture) CompleteInspection(context.Context, string, string, string) (domain.InspectionScore, int, error) {
	return domain.ScoreInspection(3, 1), 1, f.err
}

func TestInspectionActorReadbackAndCompletionEffects(t *testing.T) {
	fixture := &inspectionFixture{}
	changes := []string{}
	svc := NewInspectionService(fixture, func(actor, reason string) { changes = append(changes, actor+":"+reason) })
	result, err := svc.CreateInspection(context.Background(), &domain.Inspection{}, "owner")
	if err != nil || result.ID != "inspection" || fixture.inspectors[0] != "owner" || fixture.reads != 1 {
		t.Fatalf("create: %+v %v", result, err)
	}
	if _, err := svc.CreateInspection(context.Background(), &domain.Inspection{Inspector: "assigned"}, "owner"); err != nil || fixture.inspectors[1] != "assigned" {
		t.Fatal("explicit inspector was overwritten")
	}
	fixture.err = domain.ErrInspectionTemplateUnavailable
	if _, err := svc.CreateInspection(context.Background(), &domain.Inspection{}, "owner"); !errors.Is(err, domain.ErrInspectionTemplateUnavailable) || fixture.reads != 2 {
		t.Fatal("failed create performed readback")
	}
	if _, _, err := svc.CompleteInspection(context.Background(), "inspection", "owner", "done"); err == nil || len(changes) != 0 {
		t.Fatal("failed completion triggered Wiki follow-up")
	}
	fixture.err = nil
	score, rects, err := svc.CompleteInspection(context.Background(), "inspection", "owner", "done")
	if err != nil || score.ScorePct == nil || *score.ScorePct != 75 || score.ApplicableCount != 4 || rects != 1 || len(changes) != 1 || changes[0] != "owner:inspection_completed" {
		t.Fatalf("completion: %+v %d %v %v", score, rects, err, changes)
	}
}

type rectificationFixture struct {
	RectificationRepository
	records      map[string]*domain.RectificationActionSummary
	verifyErrors map[string]error
	verified     []string
	reminded     []string
	audits       []workflowAudit
	guards       []string
	reads        int
}

func (f *rectificationFixture) GetRectificationActionSummary(_ context.Context, id string) (*domain.RectificationActionSummary, error) {
	f.reads++
	if rec := f.records[id]; rec != nil {
		return rec, nil
	}
	return nil, errors.New("no rows")
}
func (f *rectificationFixture) VerifyRectification(_ context.Context, id, actor, decision, notes string) error {
	f.verified = append(f.verified, id)
	return f.verifyErrors[id]
}
func (f *rectificationFixture) RecordRectificationReminder(_ context.Context, id, status, actor, notes string) error {
	f.reminded = append(f.reminded, id)
	return nil
}
func (f *rectificationFixture) RecordAudit(_ context.Context, actor, action, entity, id string, diff any) {
	f.audits = append(f.audits, workflowAudit{action: action, diff: diff})
}
func (f *rectificationFixture) StartRectification(_ context.Context, id, actor, guard, notes string) error {
	f.guards = append(f.guards, guard)
	return nil
}
func (f *rectificationFixture) SubmitRectification(_ context.Context, id, actor, guard, notes string, evidence []string) error {
	f.guards = append(f.guards, guard)
	return nil
}

type notifierFixture struct {
	calls int
	body  string
	err   error
}

func (f *notifierFixture) DispatchAlertNotificationByActor(_ context.Context, title, body, severity, channel, actor string) (*domain.NotificationDispatchReport, error) {
	f.calls++
	f.body = body
	return &domain.NotificationDispatchReport{TotalSent: 1, Results: []domain.NotificationChannelResult{{Sent: true}}}, f.err
}
func newRectificationFixture() *rectificationFixture {
	return &rectificationFixture{records: map[string]*domain.RectificationActionSummary{
		"good":   {ID: "good", Code: "GOOD", Title: "Allowed repair", LocationID: "room", Status: "submitted"},
		"self":   {ID: "self", Code: "SELF", LocationID: "room", Status: "submitted"},
		"hidden": {ID: "hidden", Code: "HIDDEN", Title: "Hidden repair", LocationID: "other", Status: "submitted"},
		"closed": {ID: "closed", Code: "CLOSED", LocationID: "room", Status: "verified"},
	}, verifyErrors: map[string]error{"self": errors.New("提交人与复验核销人不能为同一账号")}}
}

func TestBatchRectificationPartialResultsPreserveScopeAndFourEyes(t *testing.T) {
	fixture := newRectificationFixture()
	changed := []string{}
	svc := NewRectificationService(fixture, nil, func(actor, reason string) { changed = append(changed, reason) })
	response, err := svc.BatchRectifications(context.Background(), "reviewer", func(room string) bool { return room == "room" }, BatchRectificationRequest{IDs: []string{" good ", "hidden", "missing", "self", "good"}, Action: " VERIFY_APPROVE "})
	if err != nil {
		t.Fatal(err)
	}
	if response.Action != "verify_approve" || response.Total != 4 || response.Succeeded != 1 || response.Skipped != 3 || len(response.Results) != 4 {
		t.Fatalf("partial result: %+v", response)
	}
	if strings.Join(fixture.verified, ",") != "good,self" {
		t.Fatalf("unauthorized/missing item reached mutation: %v", fixture.verified)
	}
	if response.Results[1].Error != "无权操作非管辖职场整改单" || response.Results[2].Error != "整改单不存在" || !strings.Contains(response.Results[3].Error, "同一账号") {
		t.Fatalf("per-item errors: %+v", response.Results)
	}
	if len(changed) != 1 || changed[0] != "rectification_batch_verified" || len(fixture.audits) != 1 {
		t.Fatal("successful batch effects missing")
	}
}

func TestBatchRemindNotifiesOnlyAuthorizedOpenItems(t *testing.T) {
	fixture := newRectificationFixture()
	notifier := &notifierFixture{}
	svc := NewRectificationService(fixture, notifier, nil)
	response, err := svc.BatchRectifications(context.Background(), "reviewer", func(room string) bool { return room == "room" }, BatchRectificationRequest{IDs: []string{"good", "hidden", "closed"}, Action: "remind"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Succeeded != 1 || response.Skipped != 2 || !response.NotificationSent || notifier.calls != 1 || strings.Join(fixture.reminded, ",") != "good" {
		t.Fatalf("reminder outcomes: %+v", response)
	}
	if !strings.Contains(notifier.body, "Allowed repair") || strings.Contains(notifier.body, "Hidden repair") || strings.Contains(notifier.body, "CLOSED") {
		t.Fatalf("notification leaked unauthorized/closed records: %s", notifier.body)
	}
	notifier.err = errors.New("delivery unavailable")
	response, err = svc.BatchRectifications(context.Background(), "reviewer", func(string) bool { return true }, BatchRectificationRequest{IDs: []string{"good"}, Action: "remind"})
	if err != nil || response.NotificationSent || response.Succeeded != 1 || response.NotificationDetail != "delivery unavailable" {
		t.Fatalf("delivery failure lost business results: %+v %v", response, err)
	}
}

func TestBatchRejectsInvalidInputBeforeRepositoryCalls(t *testing.T) {
	fixture := newRectificationFixture()
	svc := NewRectificationService(fixture, nil, nil)
	requests := []BatchRectificationRequest{{Action: "invalid", IDs: []string{"good"}}, {Action: "remind", IDs: make([]string, 101)}, {Action: "remind", IDs: []string{" "}}, {Action: "remind", IDs: []string{"good"}}}
	for _, request := range requests {
		var validation *BatchValidationError
		if _, err := svc.BatchRectifications(context.Background(), "reviewer", nil, request); !errors.As(err, &validation) {
			t.Fatalf("invalid request accepted: %+v %v", request, err)
		}
	}
	if fixture.reads != 0 {
		t.Fatal("invalid batch touched repository")
	}
}

func TestVendorIdentityCannotBecomeAnEmptyGuard(t *testing.T) {
	fixture := newRectificationFixture()
	svc := NewRectificationService(fixture, nil, nil)
	if err := svc.StartRectification(context.Background(), "good", "vendor", "", "notes", true); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatal("empty vendor identity allowed start")
	}
	if err := svc.SubmitRectification(context.Background(), "good", "vendor", "", "notes", nil, true); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatal("empty vendor identity allowed submit")
	}
	if len(fixture.guards) != 0 {
		t.Fatal("empty vendor guard reached repository")
	}
	if err := svc.StartRectification(context.Background(), "good", "vendor", "vendor-id", "notes", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SubmitRectification(context.Background(), "good", "reviewer", "", "notes", nil, false); err != nil {
		t.Fatal(err)
	}
	if strings.Join(fixture.guards, ",") != "vendor-id," {
		t.Fatalf("guards: %v", fixture.guards)
	}
}
