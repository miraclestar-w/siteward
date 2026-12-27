package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
	"strings"
)

// ChecklistRepository retains the atomic persistence and version allocation boundary.
type ChecklistRepository interface {
	ListChecklists(context.Context) ([]domain.ChecklistTemplate, error)
	CreateChecklist(context.Context, *domain.ChecklistTemplate) error
	UpdateChecklistDraft(context.Context, string, *domain.ChecklistTemplate) (*domain.ChecklistTemplate, error)
	CloneChecklist(context.Context, string, string, string, string, string) (*domain.ChecklistTemplate, error)
	SetChecklistArchive(context.Context, string, bool) (*domain.ChecklistTemplate, error)
	DeleteChecklistDraft(context.Context, string) error
	ApproveChecklist(context.Context, string, string) error
	ImportBuiltinChecklists(context.Context, string) (domain.BuiltinChecklistImportResult, error)
	RecordAudit(context.Context, string, string, string, string, any)
}

type ChecklistService struct {
	repo    ChecklistRepository
	changed WorkflowChanged
}

func NewChecklistService(repo ChecklistRepository, changed WorkflowChanged) *ChecklistService {
	return &ChecklistService{repo: repo, changed: changed}
}
func (s *ChecklistService) onChange(actor, reason string) {
	if s.changed != nil {
		s.changed(actor, reason)
	}
}
func (s *ChecklistService) ListChecklists(ctx context.Context) ([]domain.ChecklistTemplate, error) {
	return s.repo.ListChecklists(ctx)
}

func (s *ChecklistService) CreateChecklist(ctx context.Context, tpl *domain.ChecklistTemplate, actor string) error {
	if err := NormalizeAndValidateChecklist(tpl); err != nil {
		return &ChecklistValidationError{err}
	}
	tpl.CreatedBy = actor
	if err := s.repo.CreateChecklist(ctx, tpl); err != nil {
		return err
	}
	s.repo.RecordAudit(ctx, actor, "create_checklist", "checklist_template", tpl.ID, map[string]any{"code": tpl.Code, "version": tpl.Version, "item_count": len(tpl.Items)})
	return nil
}
func (s *ChecklistService) UpdateChecklistDraft(ctx context.Context, id string, tpl *domain.ChecklistTemplate, actor string) (*domain.ChecklistTemplate, error) {
	if err := NormalizeAndValidateChecklist(tpl); err != nil {
		return nil, &ChecklistValidationError{err}
	}
	updated, err := s.repo.UpdateChecklistDraft(ctx, id, tpl)
	if err != nil {
		return nil, err
	}
	s.repo.RecordAudit(ctx, actor, "update_checklist", "checklist_template", updated.ID, map[string]any{"code": updated.Code, "version": updated.Version, "item_count": len(updated.Items)})
	return updated, nil
}
func (s *ChecklistService) CloneChecklist(ctx context.Context, id, mode, code, name, actor string) (*domain.ChecklistTemplate, error) {
	cloned, err := s.repo.CloneChecklist(ctx, id, strings.TrimSpace(mode), code, name, actor)
	if err != nil {
		return nil, err
	}
	s.repo.RecordAudit(ctx, actor, "clone_checklist", "checklist_template", cloned.ID, map[string]any{"source_id": id, "mode": mode, "code": cloned.Code, "version": cloned.Version})
	return cloned, nil
}
func (s *ChecklistService) SetChecklistArchive(ctx context.Context, id string, archived bool, actor string) (*domain.ChecklistTemplate, error) {
	updated, err := s.repo.SetChecklistArchive(ctx, id, archived)
	if err != nil {
		return nil, err
	}
	s.repo.RecordAudit(ctx, actor, "archive_checklist", "checklist_template", updated.ID, map[string]any{"archived": archived, "status": updated.Status})
	s.onChange(actor, "checklist_archived")
	return updated, nil
}
func (s *ChecklistService) DeleteChecklistDraft(ctx context.Context, id, actor string) error {
	if err := s.repo.DeleteChecklistDraft(ctx, id); err != nil {
		return err
	}
	s.repo.RecordAudit(ctx, actor, "delete_checklist", "checklist_template", id, nil)
	return nil
}
func (s *ChecklistService) ApproveChecklist(ctx context.Context, id, actor string) error {
	if err := s.repo.ApproveChecklist(ctx, id, actor); err != nil {
		return err
	}
	s.onChange(actor, "checklist_approved")
	return nil
}
func (s *ChecklistService) ImportBuiltinChecklists(ctx context.Context, actor string) (domain.BuiltinChecklistImportResult, error) {
	result, err := s.repo.ImportBuiltinChecklists(ctx, actor)
	if err != nil {
		return result, err
	}
	if result.InsertedCount > 0 {
		s.repo.RecordAudit(ctx, actor, "import_builtin_checklists", "checklist_template", "", map[string]any{"inserted_count": result.InsertedCount, "skipped_count": result.SkippedCount, "total_builtin": result.TotalBuiltin})
		s.onChange(actor, "checklist_builtin_imported")
	}
	return result, nil
}

// ChecklistValidationError distinguishes user input failures from persistence errors.
type ChecklistValidationError struct{ error }

func (e *ChecklistValidationError) Unwrap() error { return e.error }

func NormalizeAndValidateChecklist(tpl *domain.ChecklistTemplate) error {
	tpl.Code = strings.TrimSpace(tpl.Code)
	tpl.Name = strings.TrimSpace(tpl.Name)
	tpl.Description = strings.TrimSpace(tpl.Description)
	if tpl.Name == "" {
		return fmt.Errorf("模板名称不能为空")
	}
	if tpl.Code == "" {
		tpl.Code = fmt.Sprintf("CHK-%d", len(tpl.Items))
	}
	switch tpl.Category {
	case "network", "power", "access", "cabling", "comprehensive":
	case "":
		tpl.Category = "comprehensive"
	default:
		return fmt.Errorf("不支持的模板分类: %s", tpl.Category)
	}
	if len(tpl.Items) == 0 {
		return fmt.Errorf("验收标准模板至少需要 1 条检查项")
	}
	seenKeys := make(map[string]bool, len(tpl.Items))
	for i := range tpl.Items {
		it := &tpl.Items[i]
		it.Title = strings.TrimSpace(it.Title)
		it.Target = strings.TrimSpace(it.Target)
		it.Method = strings.TrimSpace(it.Method)
		it.PassCriteria = strings.TrimSpace(it.PassCriteria)
		it.MetricUnit = strings.TrimSpace(it.MetricUnit)
		if it.Title == "" {
			return fmt.Errorf("第 %d 条检查项标题不能为空", i+1)
		}
		if strings.TrimSpace(it.Category) == "" {
			it.Category = tpl.Category
		}
		key := strings.TrimSpace(it.Key)
		if key == "" || seenKeys[key] {
			key = fmt.Sprintf("%02d", i+1)
			suffix := len(seenKeys) + 1
			for seenKeys[key] {
				key = fmt.Sprintf("%02d-%d", i+1, suffix)
				suffix++
			}
		}
		it.Key = key
		seenKeys[key] = true
	}
	return nil
}
