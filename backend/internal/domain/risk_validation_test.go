package domain

import (
	"errors"
	"testing"
)

func TestRiskWeightsValidationAndBoundedLegacyScores(t *testing.T) {
	values := []RiskWeightsConfig{{Overdue: -1}, {HighRisk: -1}, {Incident: -1}, {Stale90d: -1}, {Stale60d: -1}, {SingleCircuit: -1}, {Renovated: -1}}
	for _, weights := range values {
		var validation *RiskWeightsValidationError
		if err := ValidateRiskWeights(weights); !errors.As(err, &validation) {
			t.Fatalf("negative weights accepted: %+v %v", weights, err)
		}
	}
	if err := ValidateRiskWeights(DefaultRiskWeights()); err != nil {
		t.Fatal(err)
	}
	if score, _, _ := CalculateWorkplaceRiskScoreWithWeights(0, 1, 0, 10, true, false, RiskWeightsConfig{HighRisk: -10}); score != 0 {
		t.Fatalf("negative legacy contribution = %d, want zero", score)
	}
	maximum := int(^uint(0) >> 1)
	cases := []struct {
		overdue, high, incidents, days int
		weights                        RiskWeightsConfig
	}{{0, 1, 0, 10, RiskWeightsConfig{HighRisk: -10}}, {1, 1, 1, 100, RiskWeightsConfig{Overdue: maximum, HighRisk: maximum, Incident: maximum, Stale90d: maximum, SingleCircuit: maximum, Renovated: maximum}}, {maximum, maximum, maximum, maximum, DefaultRiskWeights()}}
	for _, test := range cases {
		score, _, _ := CalculateWorkplaceRiskScoreWithWeights(test.overdue, test.high, test.incidents, test.days, false, true, test.weights)
		if score < 0 || score > 100 {
			t.Fatalf("out-of-range score %d", score)
		}
	}
	score, _, _ := CalculateWorkplaceRiskScoreWithWeights(0, maximum, 0, 10, true, false, RiskWeightsConfig{HighRisk: maximum})
	if score != 100 {
		t.Fatal("large positive risks overflowed or lost saturation")
	}
}
