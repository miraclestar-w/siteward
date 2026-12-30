package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestGovernanceProjectionScopeRiskCoverageAndInputIsolation(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-90 * 24 * time.Hour)
	data := &GovernanceOverviewData{Weights: DefaultRiskWeights(), Workplaces: []WorkplaceRiskFacts{
		{Summary: WorkplaceRiskSummary{LocationID: "site", PrimaryRoomID: "other", OpenRectifications: 3, OverdueCount: 1, Incidents90d: 2, HasDualCircuits: true}, OpenHigh: 1, LastInspection: &recent, ChildRoomIDs: []string{"other", "allowed"}},
		{Summary: WorkplaceRiskSummary{LocationID: "hidden", OpenRectifications: 9, HasDualCircuits: true}},
	}, Pending: []PendingVerification{{LocationID: "allowed", VendorID: "vendor-a"}, {LocationID: "hidden", VendorID: "vendor-b"}, {LocationID: "elsewhere", VendorID: "vendor-a"}}}
	original := data.Workplaces[0].Summary
	scope := &ScopeFilter{Restricted: true, Locations: map[string]bool{"allowed": true}}
	overview := BuildGovernanceOverview(data, true, scope, now)
	if overview.TotalWorkplaces != 1 || overview.Workplaces[0].PrimaryRoomID != "allowed" || overview.OpenRectifications != 3 || overview.OverdueRectifications != 1 || overview.Incidents90d != 2 || overview.PendingVerifyCount != 1 {
		t.Fatalf("scope/projection: %+v", overview)
	}
	if overview.Workplaces[0].DaysSinceInspect != 90 || overview.Workplaces[0].RiskScore != 84 || overview.Workplaces[0].RiskTier != "critical" || overview.RollingCoveragePct != 100 || !overview.TelemetryEnabled {
		t.Fatalf("risk/coverage: %+v", overview)
	}
	if !reflect.DeepEqual(original, data.Workplaces[0].Summary) {
		t.Fatal("projection mutated persistence input")
	}
	scope.VendorID = "vendor-a"
	if got := BuildGovernanceOverview(data, false, scope, now).PendingVerifyCount; got != 1 {
		t.Fatalf("vendor pending count=%d", got)
	}
	empty := BuildGovernanceOverview(data, false, &ScopeFilter{Restricted: true, Locations: map[string]bool{}}, now)
	if len(empty.Workplaces) != 0 || empty.TotalWorkplaces != 0 || empty.RollingCoveragePct != 0 || empty.PendingVerifyCount != 0 {
		t.Fatalf("empty scope leaked: %+v", empty)
	}
}

func TestGovernanceProjectionCoverageBoundaryAndSorting(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	day90, day91 := now.Add(-90*24*time.Hour), now.Add(-91*24*time.Hour)
	data := &GovernanceOverviewData{Weights: DefaultRiskWeights(), Workplaces: []WorkplaceRiskFacts{
		{Summary: WorkplaceRiskSummary{LocationID: "low", HasDualCircuits: true}, LastInspection: &day90},
		{Summary: WorkplaceRiskSummary{LocationID: "high", OverdueCount: 1}, LastInspection: &day91},
		{Summary: WorkplaceRiskSummary{LocationID: "never", HasDualCircuits: true}},
	}}
	overview := BuildGovernanceOverview(data, false, nil, now)
	if overview.RollingCoveragePct != 33.3 || overview.Workplaces[0].LocationID != "high" || overview.HighRiskWorkplaces != 1 {
		t.Fatalf("coverage/sort: %+v", overview)
	}
	for _, row := range overview.Workplaces {
		if row.LocationID == "never" && (row.DaysSinceInspect != 999 || row.LastInspectedDate != nil) {
			t.Fatalf("never inspected: %+v", row)
		}
	}
}

func TestCityScopeIntersectsRoomAndVendorGrants(t *testing.T) {
	data := &GovernanceOverviewData{Weights: DefaultRiskWeights(), Workplaces: []WorkplaceRiskFacts{
		{Summary: WorkplaceRiskSummary{LocationID: "site", CityName: "A", PrimaryRoomID: "first"}, ChildRoomIDs: []string{"first", "second"}},
		{Summary: WorkplaceRiskSummary{LocationID: "other", CityName: "B"}, ChildRoomIDs: []string{"third"}},
	}, Pending: []PendingVerification{{LocationID: "second", VendorID: "v"}, {LocationID: "first", VendorID: "v"}, {LocationID: "third", VendorID: "v"}, {LocationID: "second", VendorID: "other"}}}
	grants := &ScopeFilter{Restricted: true, Locations: map[string]bool{"second": true, "third": true}, VendorID: "v"}
	scope := data.ScopeForCity(grants, "A")
	if scope.VendorID != "v" || !reflect.DeepEqual(scope.LocationIDs(), []string{"second"}) || !grants.AllowsLocation("third") {
		t.Fatalf("invalid scope: %+v", scope)
	}
	ov := BuildGovernanceOverview(data, false, scope, time.Now())
	if ov.TotalWorkplaces != 1 || ov.PendingVerifyCount != 1 || ov.Workplaces[0].PrimaryRoomID != "second" {
		t.Fatalf("unexpected snapshot: %+v", ov)
	}
	if all := data.ScopeForCity(nil, "A"); !reflect.DeepEqual(all.LocationIDs(), []string{"first", "second", "site"}) {
		t.Fatalf("missing room: %+v", all)
	}
	if absent := data.ScopeForCity(nil, "unknown"); !absent.Restricted || len(absent.Locations) > 0 {
		t.Fatal("unknown city should select nothing")
	}
	if data.ScopeForCity(grants, "all") != grants {
		t.Fatal("all cities should keep original grants")
	}
}
