package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
	"time"
)

type InspectionPlanRepository interface {
	BuildGovernanceOverview(context.Context, bool, *domain.ScopeFilter) (*domain.GovernanceOverview, error)
	GetGovernanceRiskWeights(context.Context) domain.RiskWeightsConfig
	SaveInspectionPlan(context.Context, *domain.InspectionPlan) (*domain.InspectionPlan, error)
	ListInspectionPlans(context.Context, *domain.ScopeFilter) ([]domain.InspectionPlan, error)
}
type InspectionPlanService struct {
	repo InspectionPlanRepository
	now  func() time.Time
}

func NewInspectionPlanService(repo InspectionPlanRepository) *InspectionPlanService {
	return &InspectionPlanService{repo: repo, now: time.Now}
}
func (s *InspectionPlanService) List(ctx context.Context, scope *domain.ScopeFilter) ([]domain.InspectionPlan, error) {
	if scope == nil {
		return nil, fmt.Errorf("inspection plan scope is required")
	}
	return s.repo.ListInspectionPlans(ctx, scope)
}
func (s *InspectionPlanService) Generate(ctx context.Context, month, actor string, coverage float64, seed int64, scope *domain.ScopeFilter) (*domain.InspectionPlan, error) {
	if scope == nil {
		return nil, fmt.Errorf("inspection plan scope is required")
	}
	if coverage <= 0 {
		coverage = 40
	}
	now := s.now()
	if seed == 0 {
		seed = now.UnixNano() % 1000000
	}
	ov, err := s.repo.BuildGovernanceOverview(ctx, false, scope)
	if err != nil {
		return nil, err
	}
	weights := s.repo.GetGovernanceRiskWeights(ctx)
	plan := domain.BuildInspectionPlan(ov, weights, domain.InspectionPlanMonth(month, now), actor, coverage, seed)
	if err := domain.ScopeInspectionPlanTargets(plan, ov, scope); err != nil {
		return nil, err
	}
	return s.repo.SaveInspectionPlan(ctx, plan)
}
