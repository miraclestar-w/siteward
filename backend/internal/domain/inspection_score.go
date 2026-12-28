package domain

import (
	"fmt"
	"math"
)

// InspectionScore deliberately distinguishes an unscored inspection from zero passes.
type InspectionScore struct {
	ScorePct        *float64
	ApplicableCount int
}

func ScoreInspection(passed, failed int) InspectionScore {
	n := passed + failed
	if n == 0 {
		return InspectionScore{}
	}
	value := math.Round(float64(passed)*1000/float64(n)) / 10
	return InspectionScore{ScorePct: &value, ApplicableCount: n}
}

func (score InspectionScore) Status() string {
	if score.ScorePct == nil {
		return "no_sample"
	}
	return "scored"
}

// Legacy all-NA sheets stored 100%. Leave the archive untouched, but never
// use that value for current analytics or when reading the item breakdown.
func (ins *Inspection) ExcludeEmptyScore() {
	if ins.Status == "completed" && ins.PassCount+ins.FailCount == 0 {
		ins.ScorePct = nil
	}
}

// ScoreLabel is shared by report, evidence, Wiki and chart exports. Missing
// source rows cannot establish that every check was genuinely inapplicable.
func (ins Inspection) ScoreLabel() string {
	if ins.ScorePct != nil {
		return fmt.Sprintf("%.1f%%", *ins.ScorePct)
	}
	if ins.TotalCount == 0 || ins.PassCount+ins.FailCount > 0 {
		return "口径未知"
	}
	return "无有效样本"
}
