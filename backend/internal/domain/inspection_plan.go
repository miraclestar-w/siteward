package domain

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

func InspectionPlanMonth(month string, now time.Time) string {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		location = time.FixedZone("CST", 8*3600)
	}
	now = now.In(location)
	if parsed, err := time.ParseInLocation("2006-01", month, location); err == nil {
		now = parsed
	}
	return now.Format("2006-01")
}
func BuildInspectionPlan(ov *GovernanceOverview, weights RiskWeightsConfig, normMonth, actor string, targetCoveragePct float64, seed int64) *InspectionPlan {
	var mandatory []InspectionPlanItem
	var candidateSites []WorkplaceRiskSummary
	candidateNames := make([]string, 0)
	for _, ws := range ov.Workplaces {
		reason := ""
		switch {
		case ws.OverdueCount > 0 || ws.RiskTier == "critical":
			reason = "overdue"
		case ws.IsRecentlyRenovated:
			reason = "renovated"
		case ws.Incidents90d > 0:
			reason = "incident"
		case !ws.HasDualCircuits:
			reason = "single_circuit"
		}
		if reason != "" {
			mandatory = append(mandatory, InspectionPlanItem{
				LocationID:      ws.LocationID,
				SiteName:        fmt.Sprintf("%s · %s", ws.CityName, ws.Name),
				SelectionReason: reason,
				RiskScore:       ws.RiskScore,
			})
		} else {
			candidateSites = append(candidateSites, ws)
			candidateNames = append(candidateNames, fmt.Sprintf("%s·%s(%d分)", ws.CityName, ws.Name, ws.RiskScore))
		}
	}

	targetTotal := int(math.Ceil(float64(len(ov.Workplaces)) * targetCoveragePct / 100.0))
	if targetTotal < len(mandatory) {
		targetTotal = len(mandatory)
	}
	rng := rand.New(rand.NewSource(seed))
	perm := rng.Perm(len(candidateSites))
	needRandom := targetTotal - len(mandatory)
	selected := append([]InspectionPlanItem{}, mandatory...)
	for i := 0; i < len(perm) && i < needRandom; i++ {
		ws := candidateSites[perm[i]]
		selected = append(selected, InspectionPlanItem{
			LocationID:      ws.LocationID,
			SiteName:        fmt.Sprintf("%s · %s", ws.CityName, ws.Name),
			SelectionReason: "random_sample",
			RiskScore:       ws.RiskScore,
		})
	}
	plan := &InspectionPlan{
		Month:             normMonth,
		TargetCoveragePct: targetCoveragePct,
		RandomSeed:        seed,
		RiskWeights:       weights,
		CandidatePool:     candidateNames,
		CreatedBy:         actor,
		Items:             selected,
	}
	return plan
}

// ScopeInspectionPlanTargets keeps grouped workplace plans actionable for a room-scoped caller.
// A grouped site's structural identity does not grant permission to that whole site.
func ScopeInspectionPlanTargets(plan *InspectionPlan, overview *GovernanceOverview, scope *ScopeFilter) error {
	if scope == nil || !scope.Restricted {
		return nil
	}
	primary := make(map[string]string, len(overview.Workplaces))
	for _, workplace := range overview.Workplaces {
		primary[workplace.LocationID] = workplace.PrimaryRoomID
	}
	for index := range plan.Items {
		item := &plan.Items[index]
		if scope.AllowsLocation(item.LocationID) {
			continue
		}
		room := primary[item.LocationID]
		if !scope.AllowsLocation(room) {
			return fmt.Errorf("inspection plan contains an unauthorized location")
		}
		item.LocationID = room
	}
	return nil
}
