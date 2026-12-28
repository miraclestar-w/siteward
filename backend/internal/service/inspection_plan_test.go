package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"testing"
	"time"
)

type planFixture struct {
	InspectionPlanRepository
	err          error
	reads, saves int
	scope        *domain.ScopeFilter
	plan         *domain.InspectionPlan
}

func (f *planFixture) BuildGovernanceOverview(_ context.Context, _ bool, scope *domain.ScopeFilter) (*domain.GovernanceOverview, error) {
	f.reads++
	f.scope = scope
	return &domain.GovernanceOverview{Workplaces: []domain.WorkplaceRiskSummary{{LocationID: "room", HasDualCircuits: true}}}, f.err
}
func (f *planFixture) GetGovernanceRiskWeights(context.Context) domain.RiskWeightsConfig {
	return domain.DefaultRiskWeights()
}
func (f *planFixture) SaveInspectionPlan(_ context.Context, plan *domain.InspectionPlan) (*domain.InspectionPlan, error) {
	f.saves++
	f.plan = plan
	plan.ID = "plan"
	return plan, nil
}
func TestPlanServiceScopeDefaultsAndFailureBoundary(t *testing.T) {
	fixture := &planFixture{}
	svc := NewInspectionPlanService(fixture)
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 0, 0, 0, 77, time.UTC) }
	if _, err := svc.Generate(context.Background(), "", "reviewer", 0, 0, nil); err == nil || fixture.reads != 0 {
		t.Fatal("missing scope reached storage")
	}
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{"room": true}}
	plan, err := svc.Generate(context.Background(), "2026-12", "reviewer", 0, 0, scope)
	if err != nil || plan.TargetCoveragePct != 40 || plan.RandomSeed != 77 || plan.CreatedBy != "reviewer" || fixture.scope != scope || fixture.saves != 1 {
		t.Fatalf("plan defaults/scope: %+v %v", plan, err)
	}
	fixture.err = errors.New("overview failed")
	if _, err := svc.Generate(context.Background(), "2026-12", "reviewer", 50, 1, scope); err == nil || fixture.saves != 1 {
		t.Fatal("failed overview persisted a plan")
	}
}
