package domain

import (
	"fmt"
	"strings"
)

// RunAccessAudit compares active door access badge holders (by employee ID or name) against departed staff.
func RunAccessAudit(badgeLines, departedLines []string) AccessAuditResult {
	depTokens := make(map[string]bool)
	depCount := 0
	for _, raw := range departedLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		depCount++
		// Support "E1001, 李四" or "E1001 李四" or "李四"
		for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
			tok := strings.ToLower(strings.TrimSpace(part))
			if tok != "" {
				depTokens[tok] = true
			}
		}
	}
	res := AccessAuditResult{TotalDeparted: depCount}
	for _, raw := range badgeLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		res.TotalBadgeHolders++
		parts := strings.Split(line, ",")
		holder := strings.TrimSpace(parts[0])
		dept := ""
		if len(parts) > 1 {
			dept = strings.TrimSpace(parts[1])
		}
		empID := ""
		if len(parts) > 2 {
			empID = strings.TrimSpace(parts[2])
		}
		matched := false
		// Prefer exact Employee ID match when provided, fallback to name/token match
		if empID != "" && depTokens[strings.ToLower(empID)] {
			matched = true
		} else {
			for _, tok := range strings.Fields(holder) {
				if depTokens[strings.ToLower(tok)] {
					matched = true
					break
				}
			}
		}
		if matched {
			label := holder
			if empID != "" {
				label = fmt.Sprintf("%s (%s)", holder, empID)
			}
			res.Violations = append(res.Violations, AccessAuditMatch{
				BadgeHolder: label,
				Department:  dept,
				Reason:      "员工已离职但门禁权限未回收",
			})
		}
	}
	res.ViolationCount = len(res.Violations)
	return res
}
