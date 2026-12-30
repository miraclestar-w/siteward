package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
)

type MonthlyReportRepository interface {
	LoadMonthlyReport(context.Context, string, *domain.ScopeFilter) (*domain.MonthlyReport, error)
	SaveMonthlyReportSnapshotScoped(context.Context, *domain.MonthlyReport, string, string, *domain.ScopeFilter) (*domain.MonthlyReportSnapshot, error)
	ListMonthlyReportSnapshotsScoped(context.Context, string, *domain.ScopeFilter) ([]domain.MonthlyReportSnapshot, error)
	RecordAudit(context.Context, string, string, string, string, any)
}
type MonthlyReportRenderer interface {
	Markdown(*domain.MonthlyReport) string
	PrintHTML(*domain.MonthlyReport, bool) string
	EvidenceBundle(*domain.MonthlyReport, string) ([]byte, error)
}
type MonthlyReportService struct {
	repo     MonthlyReportRepository
	renderer MonthlyReportRenderer
	changed  WorkflowChanged
}

func NewMonthlyReportService(repo MonthlyReportRepository, renderer MonthlyReportRenderer, changed WorkflowChanged) *MonthlyReportService {
	return &MonthlyReportService{repo: repo, renderer: renderer, changed: changed}
}
func (s *MonthlyReportService) Build(ctx context.Context, month, scopeKey string, scope *domain.ScopeFilter) (*domain.MonthlyReport, error) {
	if scope == nil {
		return nil, fmt.Errorf("monthly report scope is required")
	}
	rep, err := s.repo.LoadMonthlyReport(ctx, month, scope)
	if err != nil {
		return nil, err
	}
	rep.ScopeKey = scopeKey
	rep.Markdown = s.renderer.Markdown(rep)
	return rep, nil
}
func (s *MonthlyReportService) PrintHTML(rep *domain.MonthlyReport, autoPrint bool) string {
	return s.renderer.PrintHTML(rep, autoPrint)
}
func (s *MonthlyReportService) Archive(ctx context.Context, month, actor, scopeKey string, scope *domain.ScopeFilter) (*domain.MonthlyReportSnapshot, error) {
	rep, err := s.Build(ctx, month, scopeKey, scope)
	if err != nil {
		return nil, err
	}
	snap, err := s.repo.SaveMonthlyReportSnapshotScoped(ctx, rep, actor, scopeKey, scope)
	if err != nil {
		return nil, err
	}
	if s.changed != nil {
		s.changed(actor, "monthly_report_archived")
	}
	return snap, nil
}
func (s *MonthlyReportService) ListSnapshots(ctx context.Context, scopeKey string, scope *domain.ScopeFilter) ([]domain.MonthlyReportSnapshot, error) {
	if scope == nil {
		return nil, fmt.Errorf("monthly report scope is required")
	}
	return s.repo.ListMonthlyReportSnapshotsScoped(ctx, scopeKey, scope)
}
func (s *MonthlyReportService) ExportEvidence(ctx context.Context, month, actor, scopeKey string, scope *domain.ScopeFilter) (*domain.MonthlyReport, []byte, error) {
	rep, err := s.Build(ctx, month, scopeKey, scope)
	if err != nil {
		return nil, nil, err
	}
	raw, err := s.renderer.EvidenceBundle(rep, actor)
	if err != nil {
		return nil, nil, err
	}
	s.repo.RecordAudit(ctx, actor, "export_evidence_bundle", "monthly_report", rep.Month, map[string]any{"month": rep.Month, "scope": rep.ScopeKey, "inspections": len(rep.CompletedInspections), "rectifications": len(rep.OverdueRectifications), "incidents": len(rep.RecentIncidents), "zip_bytes": len(raw)})
	return rep, raw, nil
}
