package report

import (
	"dcim/internal/domain"
	"fmt"
	"strings"
)

func RenderMonthlyReportMarkdown(rep *domain.MonthlyReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 多城市职场基础设施治理月报（%s）\n\n", rep.Month)
	fmt.Fprintf(&b, "> 生成时间：%s | 90 天滚动飞检覆盖率：**%.1f%%**\n\n", rep.GeneratedAt.Format("2006-01-02 15:04"), rep.RollingCoveragePct)

	b.WriteString("## 一、 飞检与验收执行情况\n\n| 编号 | 职场 | 类型 | 模板 | 状态 | 得分 |\n| :--- | :--- | :--- | :--- | :--- | :--- |\n")
	for _, i := range rep.CompletedInspections {
		sc := i.ScoreLabel()
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", i.Code, i.LocationName, i.InspectionType, i.TemplateName, i.Status, sc)
	}

	b.WriteString("\n## 二、 逾期未闭环整改清单\n\n")
	if len(rep.OverdueRectifications) == 0 {
		b.WriteString("- 本月无逾期未闭环整改项。\n")
	} else {
		b.WriteString("| 整改单 | 职场 | 风险 | 问题描述 | 责任人/供应商 | 截止日期 |\n| :--- | :--- | :--- | :--- | :--- | :--- |\n")
		for _, r := range rep.OverdueRectifications {
			resp := r.OwnerName
			if r.VendorName != "" {
				resp = fmt.Sprintf("%s / %s", r.OwnerName, r.VendorName)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", r.Code, r.LocationName, strings.ToUpper(r.RiskLevel), r.Title, resp, r.DueDate)
		}
	}

	b.WriteString("\n## 三、 故障复盘与同类隐患摘要\n\n")
	for _, inc := range rep.RecentIncidents {
		fmt.Fprintf(&b, "- **[%s · %s] %s（%s）**：中断 %d 分钟，影响 %d 工位；根因：%s；改进：%s\n",
			inc.Code, strings.ToUpper(inc.Severity), inc.Title, inc.LocationName, inc.DowntimeMinutes, inc.AffectedWorkstations, inc.RootCause, inc.ActionItems)
	}

	b.WriteString("\n## 四、 需本部协调推进事项\n\n")
	if len(rep.HQEscalations) == 0 {
		b.WriteString("- 暂无需要本部跨部门升级协调事项。\n")
	} else {
		for _, item := range rep.HQEscalations {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	return b.String()
}

// ScanAndEscalateOverdueRectifications atomically marks overdue open rectifications as escalated_to_hq=true
// (using Asia/Shanghai calendar date), records audit entries, and returns both newly escalated items and
// open items due within the next 48 hours for proactive reminders.
