package domain

import "math"

func DefaultRiskWeights() RiskWeightsConfig {
	return RiskWeightsConfig{
		Overdue:       25,
		HighRisk:      15,
		Incident:      12,
		Stale90d:      20,
		Stale60d:      10,
		SingleCircuit: 10,
		Renovated:     18,
	}
}

// CalculateWorkplaceRiskScore computes a deterministic 0-100 risk score using default weights.
func CalculateWorkplaceRiskScore(overdueRects, openHighRects, incidents90d, daysSinceInspect int, hasDualCircuits bool) (int, string, string) {
	return CalculateWorkplaceRiskScoreWithWeights(overdueRects, openHighRects, incidents90d, daysSinceInspect, hasDualCircuits, false, DefaultRiskWeights())
}

// CalculateWorkplaceRiskScoreWithWeights computes a 0-100 risk score with configurable weights & renovation signal.
func CalculateWorkplaceRiskScoreWithWeights(
	overdueRects, openHighRects, incidents90d, daysSinceInspect int,
	hasDualCircuits, isRenovated bool,
	w RiskWeightsConfig,
) (int, string, string) {
	score := overdueRects*w.Overdue + openHighRects*w.HighRisk + incidents90d*w.Incident
	if daysSinceInspect >= 90 {
		score += w.Stale90d
	} else if daysSinceInspect >= 60 {
		score += w.Stale60d
	} else if daysSinceInspect > 30 {
		score += int(math.Min(15, float64(daysSinceInspect-30)*0.4))
	}
	if !hasDualCircuits {
		score += w.SingleCircuit
	}
	if isRenovated {
		score += w.Renovated
	}
	if score > 100 {
		score = 100
	}

	tier := "low"
	rec := "低风险 · 纳入随机抽检池"
	switch {
	case score >= 65 || overdueRects > 0:
		tier = "critical"
		rec = "本月必检（存在逾期/重大隐患）"
	case isRenovated:
		tier = "high"
		rec = "本月验收（刚完成改造/新开场）"
	case score >= 40:
		tier = "high"
		rec = "优先飞检（近期故障或高危未闭环）"
	case daysSinceInspect >= 60:
		tier = "medium"
		rec = "建议轮巡（超 60 天未检查）"
	case score >= 20:
		tier = "medium"
		rec = "常规跟进"
	}
	return score, tier, rec
}
