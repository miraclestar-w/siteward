package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
	"strings"
)

// RectificationRepository retains transitions, vendor guards and four-eyes verification inside PG transactions.
type RectificationRepository interface {
	GetRectificationScope(context.Context, string) (string, string, error)
	ListRectifications(context.Context, string, string, string, *domain.ScopeFilter) ([]domain.Rectification, error)
	CreateRectification(context.Context, *domain.Rectification) error
	StartRectification(context.Context, string, string, string, string) error
	SubmitRectification(context.Context, string, string, string, string, []string) error
	VerifyRectification(context.Context, string, string, string, string) error
	GetRectificationActionSummary(context.Context, string) (*domain.RectificationActionSummary, error)
	RecordRectificationReminder(context.Context, string, string, string, string) error
	RecordAudit(context.Context, string, string, string, string, any)
}

// GovernanceNotifier is separate from workflow persistence so notification delivery is replaceable.
type GovernanceNotifier interface {
	DispatchAlertNotificationByActor(context.Context, string, string, string, string, string) (*domain.NotificationDispatchReport, error)
}

type RectificationService struct {
	repo     RectificationRepository
	notifier GovernanceNotifier
	changed  WorkflowChanged
}

func NewRectificationService(repo RectificationRepository, notifier GovernanceNotifier, changed WorkflowChanged) *RectificationService {
	return &RectificationService{repo: repo, notifier: notifier, changed: changed}
}
func (s *RectificationService) onChange(actor, reason string) {
	if s.changed != nil {
		s.changed(actor, reason)
	}
}
func (s *RectificationService) GetRectificationScope(ctx context.Context, id string) (string, string, error) {
	return s.repo.GetRectificationScope(ctx, id)
}
func (s *RectificationService) ListRectifications(ctx context.Context, status, location, vendor string, scope *domain.ScopeFilter) ([]domain.Rectification, error) {
	return s.repo.ListRectifications(ctx, status, location, vendor, scope)
}
func (s *RectificationService) CreateRectification(ctx context.Context, rec *domain.Rectification, actor string) error {
	rec.CreatedBy = actor
	return s.repo.CreateRectification(ctx, rec)
}
func (s *RectificationService) StartRectification(ctx context.Context, id, actor, vendorGuard, notes string, isVendor bool) error {
	if isVendor && vendorGuard == "" {
		return fmt.Errorf("forbidden: 仅本司整改单可接单")
	}
	return s.repo.StartRectification(ctx, id, actor, vendorGuard, notes)
}
func (s *RectificationService) SubmitRectification(ctx context.Context, id, actor, vendorGuard, notes string, evidence []string, isVendor bool) error {
	if isVendor && vendorGuard == "" {
		return fmt.Errorf("forbidden: 无权提交非本司整改单")
	}
	return s.repo.SubmitRectification(ctx, id, actor, vendorGuard, notes, evidence)
}
func (s *RectificationService) VerifyRectification(ctx context.Context, id, actor, decision, notes string) error {
	if err := s.repo.VerifyRectification(ctx, id, actor, decision, notes); err != nil {
		return err
	}
	s.onChange(actor, "rectification_"+decision)
	return nil
}

func (s *RectificationService) dispatchNotification(ctx context.Context, title, body, severity, channel, actor string) (*domain.NotificationDispatchReport, error) {
	if s.notifier == nil {
		return nil, fmt.Errorf("notification delivery unavailable")
	}
	return s.notifier.DispatchAlertNotificationByActor(ctx, title, body, severity, channel, actor)
}

const MaxBatchRectificationIDs = 100

type BatchRectificationRequest struct {
	IDs    []string
	Action string
	Notes  string
}
type BatchValidationError struct{ error }

func (e *BatchValidationError) Unwrap() error { return e.error }

func DedupeNonEmptyIDs(raw []string, limit int) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, id := range raw {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// BatchRectifications produces per-item outcomes and sends one notification for successful reminders.
// Scope authorization is mandatory; individual transactions remain owned by the repository.
func (s *RectificationService) BatchRectifications(ctx context.Context, actor string, authorize func(string) bool, request BatchRectificationRequest) (domain.BatchRectificationResponse, error) {
	action := strings.ToLower(strings.TrimSpace(request.Action))
	invalid := func(message string) (domain.BatchRectificationResponse, error) {
		return domain.BatchRectificationResponse{}, &BatchValidationError{fmt.Errorf("%s", message)}
	}
	if action != "verify_approve" && action != "remind" {
		return invalid("action 必须为 verify_approve 或 remind")
	}
	if len(request.IDs) > MaxBatchRectificationIDs {
		return invalid(fmt.Sprintf("单次批量操作最多支持 %d 条整改单", MaxBatchRectificationIDs))
	}
	ids := DedupeNonEmptyIDs(request.IDs, MaxBatchRectificationIDs)
	if len(ids) == 0 {
		return invalid("请至少选择一条整改单")
	}
	if authorize == nil {
		return invalid("整改单范围校验不能为空")
	}
	notes := strings.TrimSpace(request.Notes)
	results := make([]domain.BatchRectificationItemResult, 0, len(ids))
	succeeded := 0
	remindedLines := make([]string, 0)

	for _, id := range ids {
		rec, err := s.repo.GetRectificationActionSummary(ctx, id)
		if err != nil {
			results = append(results, domain.BatchRectificationItemResult{ID: id, OK: false, Error: "整改单不存在"})
			continue
		}
		if !authorize(rec.LocationID) {
			results = append(results, domain.BatchRectificationItemResult{ID: id, Code: rec.Code, OK: false, Error: "无权操作非管辖职场整改单"})
			continue
		}

		switch action {
		case "verify_approve":
			vNote := notes
			if vNote == "" {
				vNote = "批量复验通过，闭环"
			}
			if err := s.repo.VerifyRectification(ctx, id, actor, "verified", vNote); err != nil {
				results = append(results, domain.BatchRectificationItemResult{ID: id, Code: rec.Code, OK: false, Status: rec.Status, Error: err.Error()})
				continue
			}
			succeeded++
			results = append(results, domain.BatchRectificationItemResult{ID: id, Code: rec.Code, OK: true, Status: "verified"})

		case "remind":
			if rec.Status == "verified" {
				results = append(results, domain.BatchRectificationItemResult{ID: id, Code: rec.Code, OK: false, Status: rec.Status, Error: "已闭环整改单无需催办"})
				continue
			}
			rNote := notes
			if rNote == "" {
				rNote = "管理员批量催办，请尽快完成现场整改并上传凭证"
			}
			if err := s.repo.RecordRectificationReminder(ctx, id, rec.Status, actor, "催办提醒: "+rNote); err != nil {
				results = append(results, domain.BatchRectificationItemResult{ID: id, Code: rec.Code, Status: rec.Status, Error: err.Error()})
				continue
			}
			succeeded++
			owner := rec.OwnerName
			if owner == "" {
				owner = "未指定"
			}
			remindedLines = append(remindedLines, fmt.Sprintf("- [%s] %s（%s / 责任人:%s / 截止:%s）", rec.Code, rec.Title, rec.LocationName, owner, rec.DueDate))
			results = append(results, domain.BatchRectificationItemResult{ID: id, Code: rec.Code, OK: true, Status: rec.Status})
		}
	}

	notifSent := false
	notifDetail := ""
	if action == "remind" && len(remindedLines) > 0 {
		msgTitle := fmt.Sprintf("SiteWard 整改单批量催办（%d 项）", len(remindedLines))
		msgBody := fmt.Sprintf("发起人：%s\n备注：%s\n\n待闭环整改清单：\n%s", actor, notes, strings.Join(remindedLines, "\n"))
		if rep, err := s.dispatchNotification(ctx, msgTitle, msgBody, "warning", "", actor); err == nil && rep != nil {
			notifSent = rep.TotalSent > 0
			notifDetail = fmt.Sprintf("渠道发送成功 %d / %d", rep.TotalSent, len(rep.Results))
		} else if err != nil {
			notifDetail = err.Error()
		}
		s.repo.RecordAudit(ctx, actor, "rectification_batch_remind", "rectification", "", map[string]any{
			"total": len(ids), "succeeded": succeeded, "notification_sent": notifSent, "notes": notes,
		})
	} else if action == "verify_approve" && succeeded > 0 {
		s.onChange(actor, "rectification_batch_verified")
		s.repo.RecordAudit(ctx, actor, "rectification_batch_verify", "rectification", "", map[string]any{
			"total": len(ids), "succeeded": succeeded, "skipped": len(ids) - succeeded, "notes": notes,
		})
	}

	return domain.BatchRectificationResponse{Action: action, Total: len(ids), Succeeded: succeeded, Skipped: len(ids) - succeeded, NotificationSent: notifSent, NotificationDetail: notifDetail, Results: results}, nil
}
