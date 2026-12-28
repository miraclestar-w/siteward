package report

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"dcim/internal/domain"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type BundleFileEntry struct {
	Name string
	Data []byte
}

func EncodeSafeCSVBytes(header []string, rows [][]string) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Excel CJK compatibility
	cw := csv.NewWriter(&buf)
	_ = cw.Write(header)
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = domain.SanitizeCSVCell(cell)
		}
		_ = cw.Write(safe)
	}
	cw.Flush()
	return buf.Bytes()
}

func BuildEvidenceBundleZIP(month, actor, scopeKey string, files []BundleFileEntry) ([]byte, error) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)

	var manifest strings.Builder
	manifest.WriteString("# SiteWard Compliance Evidence Bundle SHA-256 Manifest\n")
	fmt.Fprintf(&manifest, "# Month: %s\n", month)
	fmt.Fprintf(&manifest, "# ExportedBy: %s\n", actor)
	fmt.Fprintf(&manifest, "# Scope: %s\n", scopeKey)
	fmt.Fprintf(&manifest, "# GeneratedAtUTC: %s\n\n", time.Now().UTC().Format(time.RFC3339))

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
		fmt.Fprintf(&manifest, "%s  %s  (%d bytes)\n", hex.EncodeToString(sum[:]), f.Name, len(f.Data))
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

func BuildMonthlyEvidenceBundle(rep *domain.MonthlyReport, actor string) ([]byte, error) {
	inspections := rep.CompletedInspections
	rectItems := rep.OverdueRectifications
	incidents := rep.RecentIncidents
	var insRows [][]string
	for _, ins := range inspections {
		score := ins.ScoreLabel()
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
		return nil, err
	}
	printHTML := []byte(RenderMonthlyReportPrintHTML(rep, false))
	files := []BundleFileEntry{
		{Name: "report.json", Data: repJSON},
		{Name: "report.md", Data: []byte(rep.Markdown)},
		{Name: "report-print.html", Data: printHTML},
		{
			Name: "inspections.csv",
			Data: EncodeSafeCSVBytes(
				[]string{"巡检编号", "职场/机房", "模板", "类型", "状态", "巡检人", "计划日期", "得分", "通过数", "缺陷数", "完成时间", "总结"},
				insRows,
			),
		},
		{
			Name: "rectifications.csv",
			Data: EncodeSafeCSVBytes(
				[]string{"整改编号", "职场/机房", "问题标题", "风险等级", "状态", "是否逾期", "责任人", "服务商", "截止日期", "提交人", "复验人", "整改说明", "复验结论", "创建时间"},
				rectRows,
			),
		},
		{
			Name: "incidents.csv",
			Data: EncodeSafeCSVBytes(
				[]string{"故障编号", "职场/机房", "故障标题", "级别", "分类", "运营商", "关联设备", "中断分钟", "影响工位", "开始时间", "恢复时间", "根因分析", "改进措施"},
				incRows,
			),
		},
	}

	zipBytes, err := BuildEvidenceBundleZIP(rep.Month, actor, rep.ScopeKey, files)
	if err != nil {
		return nil, err
	}

	return zipBytes, nil
}
