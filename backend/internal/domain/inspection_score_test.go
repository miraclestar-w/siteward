package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestScoreInspection(t *testing.T) {
	empty := ScoreInspection(0, 0)
	if empty.ScorePct != nil || empty.Status() != "no_sample" || empty.ApplicableCount != 0 {
		t.Fatal("empty sample should have no grade")
	}
	for _, tc := range []struct {
		pass, fail int
		pct        float64
	}{{0, 1, 0}, {2, 1, 66.7}, {4, 0, 100}} {
		got := ScoreInspection(tc.pass, tc.fail)
		if got.ScorePct == nil || *got.ScorePct != tc.pct || got.ApplicableCount != tc.pass+tc.fail || got.Status() != "scored" {
			t.Errorf("unexpected grade for %+v: %+v", tc, got)
		}
	}
}

func TestLegacyInspectionAndTrendGaps(t *testing.T) {
	old := 100.0
	archived := Inspection{Status: "completed", TotalCount: 3, ScorePct: &old}
	archived.ExcludeEmptyScore()
	if archived.ScorePct != nil || old != 100 {
		t.Fatal("all-NA archive still contributes a score")
	}
	failed := Inspection{Status: "completed", FailCount: 1, ScorePct: ScoreInspection(0, 1).ScorePct}
	failed.ExcludeEmptyScore()
	if failed.ScorePct == nil || *failed.ScorePct != 0 {
		t.Fatal("zero is a valid score")
	}
	raw, err := json.Marshal(GovernanceAnalyticsResponse{Trend: []GovernanceTrendPoint{{}, {CompliancePct: failed.ScorePct, SampleCount: 1}}, ComplianceSpark: []*float64{nil, failed.ScorePct}})
	if err != nil || !strings.Contains(string(raw), `"compliance_spark":[null,0]`) || !strings.Contains(string(raw), `"compliance_pct":null`) {
		t.Fatalf("invalid trend payload: %s %v", raw, err)
	}
}

func TestArchiveScoreLabels(t *testing.T) {
	zero := 0.0
	for _, tc := range []struct {
		ins  Inspection
		want string
	}{
		{Inspection{}, "口径未知"},
		{Inspection{TotalCount: 2}, "无有效样本"},
		{Inspection{TotalCount: 1, PassCount: 1}, "口径未知"},
		{Inspection{TotalCount: 1, FailCount: 1, ScorePct: &zero}, "0.0%"},
	} {
		if got := tc.ins.ScoreLabel(); got != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
}
