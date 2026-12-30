package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
	"strings"
)

type GovernanceLedgerRepository interface {
	ListVendors(context.Context, *domain.ScopeFilter) ([]domain.Vendor, error)
	CreateVendor(context.Context, *domain.Vendor) error
	ListCircuits(context.Context, string, *domain.ScopeFilter) ([]domain.Circuit, error)
	CreateCircuit(context.Context, *domain.Circuit) error
	ListZones(context.Context, string, *domain.ScopeFilter) ([]domain.WorkplaceZone, error)
	CreateZone(context.Context, *domain.WorkplaceZone) error
	ResolveRoomIDByCode(context.Context, string) (string, error)
	ImportCircuitRows(context.Context, []domain.CircuitImportRow, []string) (int, []string, error)
}

type GovernanceLedgerService struct {
	repo    GovernanceLedgerRepository
	changed WorkflowChanged
}

func NewGovernanceLedgerService(repo GovernanceLedgerRepository, changed WorkflowChanged) *GovernanceLedgerService {
	return &GovernanceLedgerService{repo: repo, changed: changed}
}
func (s *GovernanceLedgerService) ListVendors(ctx context.Context, scope *domain.ScopeFilter) ([]domain.Vendor, error) {
	return s.repo.ListVendors(ctx, scope)
}
func (s *GovernanceLedgerService) CreateVendor(ctx context.Context, vendor *domain.Vendor, actor string) error {
	if err := s.repo.CreateVendor(ctx, vendor); err != nil {
		return err
	}
	if s.changed != nil {
		s.changed(actor, "vendor_created")
	}
	return nil
}
func (s *GovernanceLedgerService) ListCircuits(ctx context.Context, location string, scope *domain.ScopeFilter) ([]domain.Circuit, error) {
	return s.repo.ListCircuits(ctx, location, scope)
}
func (s *GovernanceLedgerService) CreateCircuit(ctx context.Context, circuit *domain.Circuit, actor string) error {
	if err := s.repo.CreateCircuit(ctx, circuit); err != nil {
		return err
	}
	if s.changed != nil {
		s.changed(actor, "circuit_created")
	}
	return nil
}
func (s *GovernanceLedgerService) ListZones(ctx context.Context, location string, scope *domain.ScopeFilter) ([]domain.WorkplaceZone, error) {
	return s.repo.ListZones(ctx, location, scope)
}
func (s *GovernanceLedgerService) CreateZone(ctx context.Context, zone *domain.WorkplaceZone) error {
	return s.repo.CreateZone(ctx, zone)
}

type CircuitImportPolicy struct {
	Restricted      bool
	Authorize       func(string) bool
	ForbiddenPrefix string
}
type LedgerScopeError struct{ Message string }

func (e *LedgerScopeError) Error() string { return e.Message }

func (s *GovernanceLedgerService) ImportCSV(ctx context.Context, raw string, policy CircuitImportPolicy) (int, []string, error) {
	parsed, warnings := domain.ParseCircuitsCSV(raw)
	return s.ImportRows(ctx, parsed, warnings, policy)
}

// ImportRows performs all scope checks before starting the existing partial-upsert batch.
// CSV and Excel share this policy; unknown room codes retain their import warnings.
func (s *GovernanceLedgerService) ImportRows(ctx context.Context, parsed []domain.CircuitImportRow, warnings []string, policy CircuitImportPolicy) (int, []string, error) {
	if policy.Restricted {
		if policy.Authorize == nil {
			return 0, warnings, &LedgerScopeError{Message: "导入范围校验不能为空"}
		}
		for _, row := range parsed {
			room, err := s.repo.ResolveRoomIDByCode(ctx, row.LocationCode)
			if err != nil {
				if strings.Contains(err.Error(), "no rows") {
					continue
				}
				return 0, warnings, fmt.Errorf("resolve circuit import room: %w", err)
			}
			if !policy.Authorize(room) {
				prefix := policy.ForbiddenPrefix
				if prefix == "" {
					prefix = "导入数据包含非管辖职场: "
				}
				return 0, warnings, &LedgerScopeError{Message: prefix + row.LocationCode}
			}
		}
	}
	return s.repo.ImportCircuitRows(ctx, parsed, warnings)
}
