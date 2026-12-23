package store

import (
	"fmt"
	"html"
	"strings"

	"dcim/internal/domain"
)

// RenderMonthlyReportPrintHTML renders a self-contained A4 printable HTML document
// with full CJK typography, KPI summary cards, structured tables, and automatic print/PDF styles.
// Zero third-party PDF dependencies; works natively in any browser "Save as PDF" dialog.
func RenderMonthlyReportPrintHTML(rep *domain.MonthlyReport, autoPrint bool) string {
	esc := html.EscapeString
	var b strings.Builder

	totalDowntime := 0
	totalWorkstations := 0
	for _, inc := range rep.RecentIncidents {
		totalDowntime += inc.DowntimeMinutes
		totalWorkstations += inc.AffectedWorkstations
	}

	b.WriteString(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>SiteWard 职场基础设施治理月报 - `)
	b.WriteString(esc(rep.Month))
	b.WriteString(`</title>
<style>
  @page { size: A4 portrait; margin: 14mm 14mm 16mm 14mm; }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    padding: 24px;
    background: #f4f6fa;
    color: #0f172a;
    font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif;
    font-size: 12.5px;
    line-height: 1.55;
    -webkit-print-color-adjust: exact;
    print-color-adjust: exact;
  }
  .toolbar {
    max-width: 820px;
    margin: 0 auto 14px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 14px;
    background: #0f172a;
    color: #e2e8f0;
    border-radius: 8px;
    font-size: 12px;
  }
  .toolbar button {
    background: #38bdf8;
    color: #082f49;
    border: none;
    border-radius: 6px;
    padding: 6px 14px;
    font-weight: 600;
    cursor: pointer;
    font-size: 12px;
  }
  .sheet {
    max-width: 820px;
    margin: 0 auto;
    background: #ffffff;
    border: 1px solid #e2e8f0;
    border-radius: 10px;
    padding: 28px 32px;
    box-shadow: 0 8px 24px rgba(15, 23, 42, 0.06);
  }
  .header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    border-bottom: 2px solid #0f172a;
    padding-bottom: 14px;
    margin-bottom: 18px;
  }
  .brand { font-size: 11px; letter-spacing: 0.14em; text-transform: uppercase; color: #0284c7; font-weight: 700; }
  h1 { margin: 4px 0 6px; font-size: 21px; color: #0f172a; }
  .meta { color: #475569; font-size: 11.5px; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .kpi-grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 10px;
    margin-bottom: 20px;
  }
  .kpi {
    border: 1px solid #e2e8f0;
    border-top: 3px solid #0284c7;
    border-radius: 6px;
    padding: 10px 12px;
    background: #f8fafc;
  }
  .kpi.ok { border-top-color: #10b981; }
  .kpi.warn { border-top-color: #f59e0b; }
  .kpi.bad { border-top-color: #f43f5e; }
  .kpi-label { font-size: 11px; color: #64748b; }
  .kpi-val { font-size: 20px; font-weight: 700; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; margin-top: 2px; color: #0f172a; }
  .kpi-sub { font-size: 10.5px; color: #64748b; margin-top: 2px; }
  h2 {
    font-size: 14px;
    margin: 20px 0 8px;
    padding-left: 8px;
    border-left: 3px solid #0284c7;
    color: #0f172a;
    page-break-after: avoid;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 11.5px;
    margin-bottom: 8px;
  }
  th, td {
    border: 1px solid #e2e8f0;
    padding: 6px 8px;
    text-align: left;
    vertical-align: top;
  }
  th {
    background: #f1f5f9;
    color: #334155;
    font-weight: 600;
  }
  tr { page-break-inside: avoid; }
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .badge {
    display: inline-block;
    padding: 1px 6px;
    border-radius: 4px;
    font-size: 10.5px;
    font-weight: 600;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }
  .b-crit { background: #ffe4e6; color: #be123c; }
  .b-high { background: #fef3c7; color: #b45309; }
  .b-ok { background: #d1fae5; color: #047857; }
  .b-info { background: #e0f2fe; color: #0369a1; }
  .empty {
    padding: 10px 12px;
    border: 1px dashed #cbd5e1;
    border-radius: 6px;
    color: #64748b;
    background: #f8fafc;
  }
  ul.escalations { margin: 6px 0; padding-left: 18px; }
  ul.escalations li { margin-bottom: 5px; }
  .footer {
    margin-top: 24px;
    padding-top: 10px;
    border-top: 1px solid #e2e8f0;
    display: flex;
    justify-content: space-between;
    font-size: 10.5px;
    color: #64748b;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }
  @media print {
    body { background: #ffffff; padding: 0; }
    .toolbar { display: none !important; }
    .sheet { border: none; box-shadow: none; padding: 0; max-width: none; }
  }
</style>
</head>
<body>
<div class="toolbar">
  <span>SiteWard 治理月报 A4 打印视图 · 请在打印对话框选择「另存为 PDF」以完整保留中文与表格排版</span>
  <button onclick="window.print()">打印 / 另存为 PDF</button>
</div>
<div class="sheet">
  <div class="header">
    <div>
      <div class="brand">SITEWARD INFRASTRUCTURE GOVERNANCE</div>
      <h1>多城市职场基础设施治理月报（`)
	b.WriteString(esc(rep.Month))
	b.WriteString(`）</h1>
      <div class="meta">生成时间：`)
	b.WriteString(esc(rep.GeneratedAt.Format("2006-01-02 15:04")))
	if rep.ScopeKey != "" {
		b.WriteString(` · 数据范围：`)
		b.WriteString(esc(rep.ScopeKey))
	}
	b.WriteString(`</div>
    </div>
    <div class="meta" style="text-align:right">
      <div>文档类型：月度审计报告</div>
      <div>状态：实时聚合快照</div>
    </div>
  </div>
`)

	covClass := "ok"
	if rep.RollingCoveragePct < 70 {
		covClass = "bad"
	} else if rep.RollingCoveragePct < 85 {
		covClass = "warn"
	}
	overdueClass := "ok"
	if len(rep.OverdueRectifications) > 0 {
		overdueClass = "bad"
	}
	incClass := "ok"
	if len(rep.RecentIncidents) > 0 {
		incClass = "warn"
	}

	fmt.Fprintf(&b, `  <div class="kpi-grid">
    <div class="kpi %s">
      <div class="kpi-label">90 天滚动飞检覆盖率</div>
      <div class="kpi-val">%.1f%%</div>
      <div class="kpi-sub">目标 ≥ 85.0%%</div>
    </div>
    <div class="kpi">
      <div class="kpi-label">本月已完成飞检 / 验收</div>
      <div class="kpi-val">%d</div>
      <div class="kpi-sub">含专项飞检与新职场验收</div>
    </div>
    <div class="kpi %s">
      <div class="kpi-label">逾期未闭环整改项</div>
      <div class="kpi-val">%d</div>
      <div class="kpi-sub">本部升级事项 %d 项</div>
    </div>
    <div class="kpi %s">
      <div class="kpi-label">故障复盘 / 累计中断</div>
      <div class="kpi-val">%d 起</div>
      <div class="kpi-sub">累计 %d 分钟 · %d 工位</div>
    </div>
  </div>
`, covClass, rep.RollingCoveragePct, len(rep.CompletedInspections), overdueClass, len(rep.OverdueRectifications), len(rep.HQEscalations), incClass, len(rep.RecentIncidents), totalDowntime, totalWorkstations)

	// Section 1: Inspections
	b.WriteString(`  <h2>一、 飞检与验收执行情况</h2>`)
	if len(rep.CompletedInspections) == 0 {
		b.WriteString(`<div class="empty">本月暂无已归档的飞检或验收记录。</div>`)
	} else {
		b.WriteString(`<table><thead><tr><th>编号</th><th>职场</th><th>类型</th><th>检查模板</th><th>状态</th><th>合规得分</th></tr></thead><tbody>`)
		for _, i := range rep.CompletedInspections {
			sc := "-"
			if i.ScorePct != nil {
				sc = fmt.Sprintf("%.1f%%", *i.ScorePct)
			}
			fmt.Fprintf(&b, `<tr><td class="mono">%s</td><td>%s</td><td>%s</td><td>%s</td><td><span class="badge b-info">%s</span></td><td class="mono">%s</td></tr>`,
				esc(i.Code), esc(i.LocationName), esc(i.InspectionType), esc(i.TemplateName), esc(i.Status), esc(sc))
		}
		b.WriteString(`</tbody></table>`)
	}

	// Section 2: Overdue rectifications
	b.WriteString(`  <h2>二、 逾期未闭环整改清单</h2>`)
	if len(rep.OverdueRectifications) == 0 {
		b.WriteString(`<div class="empty">本月无逾期未闭环整改项。</div>`)
	} else {
		b.WriteString(`<table><thead><tr><th>整改单号</th><th>职场</th><th>风险等级</th><th>问题描述</th><th>责任人 / 供应商</th><th>截止日期</th></tr></thead><tbody>`)
		for _, r := range rep.OverdueRectifications {
			resp := r.OwnerName
			if r.VendorName != "" {
				resp = fmt.Sprintf("%s / %s", r.OwnerName, r.VendorName)
			}
			bCls := "b-high"
			if strings.EqualFold(r.RiskLevel, "critical") {
				bCls = "b-crit"
			}
			fmt.Fprintf(&b, `<tr><td class="mono">%s</td><td>%s</td><td><span class="badge %s">%s</span></td><td>%s</td><td>%s</td><td class="mono">%s</td></tr>`,
				esc(r.Code), esc(r.LocationName), bCls, esc(strings.ToUpper(r.RiskLevel)), esc(r.Title), esc(resp), esc(r.DueDate))
		}
		b.WriteString(`</tbody></table>`)
	}

	// Section 3: Incidents
	b.WriteString(`  <h2>三、 故障复盘与同类隐患摘要</h2>`)
	if len(rep.RecentIncidents) == 0 {
		b.WriteString(`<div class="empty">本月无故障复盘记录。</div>`)
	} else {
		b.WriteString(`<table><thead><tr><th>编号 / 级别</th><th>职场与标题</th><th>影响评估</th><th>根因分析</th><th>改进措施</th></tr></thead><tbody>`)
		for _, inc := range rep.RecentIncidents {
			bCls := "b-high"
			if strings.EqualFold(inc.Severity, "p1") || strings.EqualFold(inc.Severity, "p2") {
				bCls = "b-crit"
			}
			fmt.Fprintf(&b, `<tr><td class="mono">%s<br/><span class="badge %s">%s</span></td><td><strong>%s</strong><br/><span style="color:#64748b">%s</span></td><td class="mono">中断 %d 分钟<br/>%d 工位</td><td>%s</td><td>%s</td></tr>`,
				esc(inc.Code), bCls, esc(strings.ToUpper(inc.Severity)), esc(inc.Title), esc(inc.LocationName), inc.DowntimeMinutes, inc.AffectedWorkstations, esc(inc.RootCause), esc(inc.ActionItems))
		}
		b.WriteString(`</tbody></table>`)
	}

	// Section 4: HQ escalations
	b.WriteString(`  <h2>四、 需本部协调推进事项</h2>`)
	if len(rep.HQEscalations) == 0 {
		b.WriteString(`<div class="empty">暂无需要本部跨部门升级协调事项。</div>`)
	} else {
		b.WriteString(`<ul class="escalations">`)
		for _, item := range rep.HQEscalations {
			fmt.Fprintf(&b, `<li>%s</li>`, esc(item))
		}
		b.WriteString(`</ul>`)
	}

	fmt.Fprintf(&b, `  <div class="footer">
    <span>SiteWard Workplace Infrastructure Governance</span>
    <span>Report Month: %s · Generated %s</span>
  </div>
</div>`, esc(rep.Month), esc(rep.GeneratedAt.Format("2006-01-02 15:04:05")))

	if autoPrint {
		b.WriteString(`<script>window.addEventListener('load',function(){setTimeout(function(){window.print()},260)});</script>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}
