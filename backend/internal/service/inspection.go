package service

import (
	"context"
	"dcim/internal/domain"
)

// InspectionRepository owns atomic item updates, completion scoring, and automatic rectifications.
type InspectionRepository interface {
	ListInspections(context.Context, string, *domain.ScopeFilter) ([]domain.Inspection, error)
	CreateInspection(context.Context, *domain.Inspection) error
	GetInspectionDetail(context.Context, string) (*domain.Inspection, error)
	UpdateInspectionItem(context.Context, string, string, domain.InspectionItemPatch) error
	CompleteInspection(context.Context, string, string, string) (domain.InspectionScore, int, error)
}
type InspectionService struct {
	repo    InspectionRepository
	changed WorkflowChanged
}

func NewInspectionService(repo InspectionRepository, changed WorkflowChanged) *InspectionService {
	return &InspectionService{repo: repo, changed: changed}
}
func (s *InspectionService) ListInspections(ctx context.Context, location string, scope *domain.ScopeFilter) ([]domain.Inspection, error) {
	return s.repo.ListInspections(ctx, location, scope)
}
func (s *InspectionService) GetInspectionDetail(ctx context.Context, id string) (*domain.Inspection, error) {
	return s.repo.GetInspectionDetail(ctx, id)
}
func (s *InspectionService) CreateInspection(ctx context.Context, inspection *domain.Inspection, actor string) (*domain.Inspection, error) {
	if inspection.Inspector == "" {
		inspection.Inspector = actor
	}
	if err := s.repo.CreateInspection(ctx, inspection); err != nil {
		return nil, err
	}
	// Preserve the existing best-effort readback contract after the creation transaction.
	detail, _ := s.repo.GetInspectionDetail(ctx, inspection.ID)
	return detail, nil
}
func (s *InspectionService) UpdateInspectionItem(ctx context.Context, id, item string, patch domain.InspectionItemPatch) error {
	return s.repo.UpdateInspectionItem(ctx, id, item, patch)
}
func (s *InspectionService) CompleteInspection(ctx context.Context, id, actor, summary string) (domain.InspectionScore, int, error) {
	score, autoRects, err := s.repo.CompleteInspection(ctx, id, actor, summary)
	if err == nil && s.changed != nil {
		s.changed(actor, "inspection_completed")
	}
	return score, autoRects, err
}
