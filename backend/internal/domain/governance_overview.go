package domain

import (
	"math"
	"sort"
	"time"
)

// WorkplaceRiskFacts contains aggregated persistence facts before scope selection and scoring.
type WorkplaceRiskFacts struct {
	Summary        WorkplaceRiskSummary
	OpenHigh       int
	LastInspection *time.Time
	ChildRoomIDs   []string
}
type PendingVerification struct {
	LocationID string
	VendorID   string
}
type GovernanceOverviewData struct {
	Weights    RiskWeightsConfig
	Workplaces []WorkplaceRiskFacts
	Pending    []PendingVerification
}

// ScopeForCity intersects a city with the authorized locations. A room grant
// never implies access to the site itself or to sibling rooms.
func (data *GovernanceOverviewData) ScopeForCity(scope *ScopeFilter, city string) *ScopeFilter {
	if city == "" || city == "all" {
		return scope
	}
	filter := &ScopeFilter{Restricted: true, Locations: make(map[string]bool)}
	if scope != nil {
		filter.VendorID = scope.VendorID
	}
	for _, site := range data.Workplaces {
		if site.Summary.CityName != city {
			continue
		}
		if id := site.Summary.LocationID; scope.AllowsLocation(id) {
			filter.Locations[id] = true
		}
		for _, id := range site.ChildRoomIDs {
			if scope.AllowsLocation(id) {
				filter.Locations[id] = true
			}
		}
	}
	return filter
}

// BuildGovernanceOverview is shared by HTTP services and compatibility report/Wiki callers.
func BuildGovernanceOverview(data *GovernanceOverviewData, telemetryEnabled bool, scope *ScopeFilter, now time.Time) *GovernanceOverview {
	ov := &GovernanceOverview{TelemetryEnabled: telemetryEnabled, Workplaces: make([]WorkplaceRiskSummary, 0)}
	weights := data.Weights
	covered90d := 0
	for _, facts := range data.Workplaces {
		ws, openHigh, lastInsp, childRoomIDs := facts.Summary, facts.OpenHigh, facts.LastInspection, facts.ChildRoomIDs
		if scope != nil && scope.Restricted {
			matched := scope.AllowsLocation(ws.LocationID)
			if !matched {
				for _, rid := range childRoomIDs {
					if scope.AllowsLocation(rid) {
						matched = true
						ws.PrimaryRoomID = rid
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		if lastInsp != nil {
			ds := lastInsp.Format("2006-01-02")
			ws.LastInspectedDate = &ds
			ws.DaysSinceInspect = int(now.Sub(*lastInsp).Hours() / 24)
			if ws.DaysSinceInspect <= 90 {
				covered90d++
			}
		} else {
			ws.DaysSinceInspect = 999
		}

		ws.RiskScore, ws.RiskTier, ws.ScheduleRecommendation = CalculateWorkplaceRiskScoreWithWeights(
			ws.OverdueCount, openHigh, ws.Incidents90d, ws.DaysSinceInspect, ws.HasDualCircuits, ws.IsRecentlyRenovated, weights,
		)
		ov.Workplaces = append(ov.Workplaces, ws)
		ov.TotalWorkplaces++
		if ws.RiskTier == "critical" || ws.RiskTier == "high" {
			ov.HighRiskWorkplaces++
		}
		ov.OpenRectifications += ws.OpenRectifications
		ov.OverdueRectifications += ws.OverdueCount
		ov.Incidents90d += ws.Incidents90d
	}
	if ov.TotalWorkplaces > 0 {
		ov.RollingCoveragePct = math.Round((float64(covered90d)/float64(ov.TotalWorkplaces))*1000) / 10
	}

	for _, pending := range data.Pending {
		lid, vid := pending.LocationID, pending.VendorID
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" && vid != scope.VendorID {
				continue
			}
			if !scope.AllowsLocation(lid) {
				continue
			}
		}
		ov.PendingVerifyCount++
	}

	sort.Slice(ov.Workplaces, func(i, j int) bool {
		return ov.Workplaces[i].RiskScore > ov.Workplaces[j].RiskScore
	})
	return ov
}
