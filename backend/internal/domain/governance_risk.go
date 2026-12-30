package domain

import (
	"fmt"
	"math"
)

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

type RiskWeightsValidationError struct{ Field string }

func (e *RiskWeightsValidationError) Error() string {
	return fmt.Sprintf("风险权重不能为负数: %s", e.Field)
}
func ValidateRiskWeights(w RiskWeightsConfig) error {
	for _, value := range []struct {
		name   string
		weight int
	}{{"overdue", w.Overdue}, {"high_risk", w.HighRisk}, {"incident", w.Incident}, {"stale_90d", w.Stale90d}, {"stale_60d", w.Stale60d}, {"single_circuit", w.SingleCircuit}, {"renovated", w.Renovated}} {
		if value.weight < 0 {
			return &RiskWeightsValidationError{Field: value.name}
		}
	}
	return nil
}

// Saturate each nonnegative contribution before multiplying to avoid integer overflow.
func riskContribution(count, weight int) int {
	if count <= 0 || weight <= 0 {
		return 0
	}
	if weight >= 100 || count > 100/weight {
		return 100
	}
	return count * weight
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
	score := riskContribution(overdueRects, w.Overdue) + riskContribution(openHighRects, w.HighRisk) + riskContribution(incidents90d, w.Incident)
	if daysSinceInspect >= 90 {
		score += riskContribution(1, w.Stale90d)
	} else if daysSinceInspect >= 60 {
		score += riskContribution(1, w.Stale60d)
	} else if daysSinceInspect > 30 {
		score += int(math.Min(15, float64(daysSinceInspect-30)*0.4))
	}
	if !hasDualCircuits {
		score += riskContribution(1, w.SingleCircuit)
	}
	if isRenovated {
		score += riskContribution(1, w.Renovated)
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
