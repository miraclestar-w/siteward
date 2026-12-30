package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
	"time"
)

type GovernanceOverviewRepository interface {
	LoadGovernanceOverview(context.Context, *domain.ScopeFilter) (*domain.GovernanceOverviewData, error)
}
type BackupHealthReader interface {
	GetBackupHealth(context.Context) domain.BackupHealthSummary
}

// GovernanceOverviewService composes persistence facts, the shared risk projection and optional backup health.
type GovernanceOverviewService struct {
	repo   GovernanceOverviewRepository
	backup BackupHealthReader
	now    func() time.Time
}

func NewGovernanceOverviewService(repo GovernanceOverviewRepository, backup BackupHealthReader) *GovernanceOverviewService {
	return &GovernanceOverviewService{repo: repo, backup: backup, now: time.Now}
}
func (s *GovernanceOverviewService) Build(ctx context.Context, telemetryEnabled bool, scope *domain.ScopeFilter) (*domain.GovernanceOverview, error) {
	return s.BuildCity(ctx, telemetryEnabled, scope, "")
}
func (s *GovernanceOverviewService) BuildCity(ctx context.Context, telemetryEnabled bool, scope *domain.ScopeFilter, city string) (*domain.GovernanceOverview, error) {
	if scope == nil {
		return nil, fmt.Errorf("governance scope is required")
	}
	data, err := s.repo.LoadGovernanceOverview(ctx, scope)
	if err != nil {
		return nil, err
	}
	return domain.BuildGovernanceOverview(data, telemetryEnabled, data.ScopeForCity(scope, city), s.now()), nil
}
func (s *GovernanceOverviewService) Get(ctx context.Context, telemetryEnabled bool, scope *domain.ScopeFilter) (*domain.GovernanceOverview, error) {
	overview, err := s.Build(ctx, telemetryEnabled, scope)
	if err != nil {
		return nil, err
	}
	if s.backup != nil {
		health := s.backup.GetBackupHealth(ctx)
		overview.BackupHealth = &health
	}
	return overview, nil
}
