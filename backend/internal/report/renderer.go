package report

import "dcim/internal/domain"

type Renderer struct{}

func (Renderer) Markdown(rep *domain.MonthlyReport) string { return RenderMonthlyReportMarkdown(rep) }
func (Renderer) PrintHTML(rep *domain.MonthlyReport, autoPrint bool) string {
	return RenderMonthlyReportPrintHTML(rep, autoPrint)
}
func (Renderer) EvidenceBundle(rep *domain.MonthlyReport, actor string) ([]byte, error) {
	return BuildMonthlyEvidenceBundle(rep, actor)
}
