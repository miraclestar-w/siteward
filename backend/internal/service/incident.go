package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
)

type IncidentRepository interface {
	ListIncidents(context.Context, string, string, string, string, string, *domain.ScopeFilter) ([]domain.Incident, error)
	CreateIncident(context.Context, *domain.Incident) error
	ResolveRoomIDByCode(context.Context, string) (string, error)
}
type IncidentService struct {
	repo    IncidentRepository
	changed WorkflowChanged
}

func NewIncidentService(repo IncidentRepository, changed WorkflowChanged) *IncidentService {
	return &IncidentService{repo: repo, changed: changed}
}
func (s *IncidentService) List(ctx context.Context, category, carrier, model, vendor, profile string, scope *domain.ScopeFilter) ([]domain.Incident, error) {
	return s.repo.ListIncidents(ctx, category, carrier, model, vendor, profile, scope)
}
func (s *IncidentService) Create(ctx context.Context, incident *domain.Incident, actor string) error {
	incident.CreatedBy = actor
	if err := s.repo.CreateIncident(ctx, incident); err != nil {
		return err
	}
	if s.changed != nil {
		s.changed(actor, "incident_created")
	}
	return nil
}

type IncidentInputError struct{ error }

func (e *IncidentInputError) Unwrap() error { return e.error }

type IncidentScopeError struct{ error }

func (e *IncidentScopeError) Unwrap() error { return e.error }
func (s *IncidentService) ImportExternal(ctx context.Context, input domain.ExternalIncidentInput, actor string, authorize func(string) bool) (*domain.Incident, error) {
	locID := input.LocationID
	if locID == "" && input.LocationCode != "" {
		resolved, err := s.repo.ResolveRoomIDByCode(ctx, input.LocationCode)
		if err != nil {
			return nil, &IncidentInputError{fmt.Errorf("unknown location_code")}
		}
		locID = resolved
	}
	if authorize == nil || !authorize(locID) {
		return nil, &IncidentScopeError{fmt.Errorf("无权为非管辖职场推送故障记录")}
	}
	sev := input.Severity
	if sev != "p1" && sev != "p2" && sev != "p3" && sev != "p4" {
		sev = "p3"
	}
	cat := input.Category
	if cat == "" {
		cat = "circuit_outage"
	}
	rootCause := input.RootCause
	if input.Source != "" {
		rootCause = "[" + input.Source + "] " + rootCause
	}
	inc := &domain.Incident{
		LocationID:           locID,
		Title:                input.Title,
		Severity:             sev,
		Category:             cat,
		Carrier:              input.Carrier,
		DeviceModel:          input.DeviceModel,
		AffectedWorkstations: input.AffectedWorkstations,
		DowntimeMinutes:      input.DowntimeMinutes,
		RootCause:            rootCause,
		ActionItems:          input.ActionItems,
		CreatedBy:            actor,
	}
	if err := s.repo.CreateIncident(ctx, inc); err != nil {
		return nil, err
	}
	// External ingestion keeps its existing behavior: no manual-entry Wiki follow-up.
	return inc, nil
}
