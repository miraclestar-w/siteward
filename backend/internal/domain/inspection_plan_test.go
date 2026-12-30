package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestInspectionPlanMandatoryPriorityAndDeterministicSampling(t *testing.T) {
	overview := &GovernanceOverview{Workplaces: []WorkplaceRiskSummary{{LocationID: "overdue", OverdueCount: 1, HasDualCircuits: true}, {LocationID: "renovated", IsRecentlyRenovated: true, HasDualCircuits: true}, {LocationID: "incident", Incidents90d: 1, HasDualCircuits: true}, {LocationID: "single"}, {LocationID: "random-a", HasDualCircuits: true}, {LocationID: "random-b", HasDualCircuits: true}}}
	weights := DefaultRiskWeights()
	plan := BuildInspectionPlan(overview, weights, "2026-12", "reviewer", 50, 77)
	if len(plan.Items) != 4 || len(plan.CandidatePool) != 2 || plan.Items[0].SelectionReason != "overdue" || plan.Items[1].SelectionReason != "renovated" || plan.Items[2].SelectionReason != "incident" || plan.Items[3].SelectionReason != "single_circuit" {
		t.Fatalf("mandatory selection: %+v", plan)
	}
	first := BuildInspectionPlan(overview, weights, "2026-12", "reviewer", 100, 77)
	second := BuildInspectionPlan(overview, weights, "2026-12", "reviewer", 100, 77)
	if !reflect.DeepEqual(first, second) || len(first.Items) != 6 || first.Items[4].SelectionReason != "random_sample" {
		t.Fatal("fixed seed selection changed")
	}
	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	if InspectionPlanMonth("invalid", now) != "2027-01" || InspectionPlanMonth("2026-12", now) != "2026-12" {
		t.Fatal("Shanghai month normalization changed")
	}
}

func TestGroupedPlanTargetUsesAuthorizedPrimaryRoom(t *testing.T) {
	overview := &GovernanceOverview{Workplaces: []WorkplaceRiskSummary{{LocationID: "site", PrimaryRoomID: "room-a"}}}
	plan := &InspectionPlan{Items: []InspectionPlanItem{{LocationID: "site"}}}
	scope := &ScopeFilter{Restricted: true, Locations: map[string]bool{"room-a": true}}
	if err := ScopeInspectionPlanTargets(plan, overview, scope); err != nil || plan.Items[0].LocationID != "room-a" {
		t.Fatal("grouped target escaped scope")
	}
	forbidden := &InspectionPlan{Items: []InspectionPlanItem{{LocationID: "unrelated"}}}
	if err := ScopeInspectionPlanTargets(forbidden, overview, scope); err == nil {
		t.Fatal("unknown plan target was authorized")
	}
}
