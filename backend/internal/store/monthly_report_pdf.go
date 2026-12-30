package store

import (
	"dcim/internal/domain"
	"dcim/internal/report"
)

func RenderMonthlyReportPrintHTML(rep *domain.MonthlyReport, autoPrint bool) string {
	return report.RenderMonthlyReportPrintHTML(rep, autoPrint)
}
