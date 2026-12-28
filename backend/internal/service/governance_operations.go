package service

import (
	"context"
	"dcim/internal/domain"
	"strings"
)

type GovernanceOperationsRepository interface {
	SaveAccessAuditRecord(context.Context, *string, string, domain.AccessAuditResult)
	GetGovernanceRiskWeights(context.Context) domain.RiskWeightsConfig
	SaveGovernanceRiskWeights(context.Context, string, domain.RiskWeightsConfig) error
}
type GovernanceOperationsService struct {
	repo GovernanceOperationsRepository
}

func NewGovernanceOperationsService(repo GovernanceOperationsRepository) *GovernanceOperationsService {
	return &GovernanceOperationsService{repo: repo}
}
func (s *GovernanceOperationsService) Audit(ctx context.Context, location *string, actor, badges, departed string) domain.AccessAuditResult {
	result := domain.RunAccessAudit(strings.Split(badges, "\n"), strings.Split(departed, "\n"))
	s.repo.SaveAccessAuditRecord(ctx, location, actor, result)
	return result
}
func (s *GovernanceOperationsService) GetWeights(ctx context.Context) domain.RiskWeightsConfig {
	return s.repo.GetGovernanceRiskWeights(ctx)
}
func (s *GovernanceOperationsService) SaveWeights(ctx context.Context, actor string, weights domain.RiskWeightsConfig) error {
	if err := domain.ValidateRiskWeights(weights); err != nil {
		return err
	}
	return s.repo.SaveGovernanceRiskWeights(ctx, actor, weights)
}
