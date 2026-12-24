package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerEvidenceBundleRoutes(anyAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/governance/reports/monthly/evidence-bundle.zip", anyAuth(s.handleExportMonthlyEvidenceBundle))
}

type bundleFileEntry struct {
	Name string
	Data []byte
}

func encodeSafeCSVBytes(header []string, rows [][]string) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Excel CJK compatibility
	cw := csv.NewWriter(&buf)
	_ = cw.Write(header)
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = sanitizeCSVCell(cell)
		}
		_ = cw.Write(safe)
	}
	cw.Flush()
	return buf.Bytes()
}

func buildEvidenceBundleZIP(month, actor, scopeKey string, files []bundleFileEntry) ([]byte, error) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)

	var manifest strings.Builder
	manifest.WriteString("# SiteWard Compliance Evidence Bundle SHA-256 Manifest\n")
	manifest.WriteString(fmt.Sprintf("# Month: %s\n", month))
	manifest.WriteString(fmt.Sprintf("# ExportedBy: %s\n", actor))
	manifest.WriteString(fmt.Sprintf("# Scope: %s\n", scopeKey))
	manifest.WriteString(fmt.Sprintf("# GeneratedAtUTC: %s\n\n", time.Now().UTC().Format(time.RFC3339)))

	for _, f := range files {
		w, err := zw.Create(f.Name)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(f.Data); err != nil {
			_ = zw.Close()
			return nil, err
		}
		sum := sha256.Sum256(f.Data)
		manifest.WriteString(fmt.Sprintf("%s  %s  (%d bytes)\n", hex.EncodeToString(sum[:]), f.Name, len(f.Data)))
	}

	mw, err := zw.Create("MANIFEST.sha256")
	if err != nil {
		_ = zw.Close()
		return nil, err
	}
	if _, err := mw.Write([]byte(manifest.String())); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return zipBuf.Bytes(), nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) handleExportMonthlyEvidenceBundle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	reqMonth := strings.TrimSpace(r.URL.Query().Get("month"))

	rep, err := s.pg.BuildMonthlyReport(ctx, reqMonth, scope)
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle.report", err)
		return
	}
	rep.ScopeKey = s.reportScopeKey(c)

	inspections, err := s.pg.ListInspections(ctx, "", scope)
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle.inspections", err)
		return
	}
	var rectItems []domain.Rectification
	if c.Role == "vendor" {
		if c.VendorID != "" {
			rectItems, err = s.pg.ListRectifications(ctx, "", "", c.VendorID, scope)
		}
	} else {
		rectItems, err = s.pg.ListRectifications(ctx, "", "", "", scope)
	}
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle.rectifications", err)
		return
	}
	incidents, err := s.pg.ListIncidents(ctx, "", "", "", "", "", scope)
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle.incidents", err)
		return
	}

	// Build CSV payloads filtered to the target month (YYYY-MM) where timestamps exist,
	// while keeping currently open/overdue rectifications in the compliance audit ledger.
	monthPrefix := rep.Month
	var insRows [][]string
	for _, ins := range inspections {
		if monthPrefix != "" && !strings.HasPrefix(ins.ScheduledDate, monthPrefix) &&
			!strings.HasPrefix(ins.CreatedAt.Format("2006-01"), monthPrefix) {
			continue
		}
		score := ""
		if ins.ScorePct != nil {
			score = fmt.Sprintf("%.1f%%", *ins.ScorePct)
		}
		completed := ""
		if ins.CompletedAt != nil {
			completed = ins.CompletedAt.Format(time.RFC3339)
		}
		insRows = append(insRows, []string{
			ins.Code,
			ins.LocationName,
			ins.TemplateName,
			ins.InspectionType,
			ins.Status,
			ins.Inspector,
			ins.ScheduledDate,
			score,
			strconv.Itoa(ins.PassCount),
			strconv.Itoa(ins.FailCount),
			completed,
			ins.Summary,
		})
	}

	var rectRows [][]string
	for _, it := range rectItems {
		if monthPrefix != "" && it.Status == "verified" &&
			!strings.HasPrefix(it.CreatedAt.Format("2006-01"), monthPrefix) &&
			!strings.HasPrefix(it.DueDate, monthPrefix) {
			continue
		}
		overdue := "否"
		if it.IsOverdue {
			overdue = "是"
		}
		rectRows = append(rectRows, []string{
			it.Code,
			it.LocationName,
			it.Title,
			it.RiskLevel,
			it.Status,
			overdue,
			it.OwnerName,
			it.VendorName,
			it.DueDate,
			derefStr(it.SubmittedBy),
			derefStr(it.VerifiedBy),
			it.FixNotes,
			it.VerifyNotes,
			it.CreatedAt.Format(time.RFC3339),
		})
	}

	var incRows [][]string
	for _, inc := range incidents {
		if monthPrefix != "" && !strings.HasPrefix(inc.StartedAt.Format("2006-01"), monthPrefix) {
			continue
		}
		recAt := ""
		if inc.RecoveredAt != nil {
			recAt = inc.RecoveredAt.Format(time.RFC3339)
		}
		incRows = append(incRows, []string{
			inc.Code,
			inc.LocationName,
			inc.Title,
			inc.Severity,
			inc.Category,
			inc.Carrier,
			inc.DeviceName,
			strconv.Itoa(inc.DowntimeMinutes),
			strconv.Itoa(inc.AffectedWorkstations),
			inc.StartedAt.Format(time.RFC3339),
			recAt,
			inc.RootCause,
			inc.ActionItems,
		})
	}

	repJSON, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle.marshal", err)
		return
	}
	printHTML := []byte(store.RenderMonthlyReportPrintHTML(rep, false))
	files := []bundleFileEntry{
		{Name: "report.json", Data: repJSON},
		{Name: "report.md", Data: []byte(rep.Markdown)},
		{Name: "report-print.html", Data: printHTML},
		{
			Name: "inspections.csv",
			Data: encodeSafeCSVBytes(
				[]string{"巡检编号", "职场/机房", "模板", "类型", "状态", "巡检人", "计划日期", "得分", "通过数", "缺陷数", "完成时间", "总结"},
				insRows,
			),
		},
		{
			Name: "rectifications.csv",
			Data: encodeSafeCSVBytes(
				[]string{"整改编号", "职场/机房", "问题标题", "风险等级", "状态", "是否逾期", "责任人", "服务商", "截止日期", "提交人", "复验人", "整改说明", "复验结论", "创建时间"},
				rectRows,
			),
		},
		{
			Name: "incidents.csv",
			Data: encodeSafeCSVBytes(
				[]string{"故障编号", "职场/机房", "故障标题", "级别", "分类", "运营商", "关联设备", "中断分钟", "影响工位", "开始时间", "恢复时间", "根因分析", "改进措施"},
				incRows,
			),
		},
	}

	zipBytes, err := buildEvidenceBundleZIP(rep.Month, c.Username, rep.ScopeKey, files)
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle.zip", err)
		return
	}

	s.pg.RecordAudit(ctx, c.Username, "export_evidence_bundle", "monthly_report", rep.Month, map[string]any{
		"month":          rep.Month,
		"scope":          rep.ScopeKey,
		"inspections":    len(insRows),
		"rectifications": len(rectRows),
		"incidents":      len(incRows),
		"zip_bytes":      len(zipBytes),
	})

	filename := fmt.Sprintf("siteward-evidence-bundle-%s.zip", rep.Month)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(zipBytes)
}
