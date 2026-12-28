package service

import (
	"context"
	"dcim/internal/domain"
)

type NetBoxProfileConverter interface {
	Convert([]byte, string) (domain.DeviceProfile, string, error)
}
type ImportedProfileRepository interface {
	UpsertImportedProfile(context.Context, string, *domain.DeviceProfile) (domain.DeviceProfile, bool, error)
}
type NetBoxImportService struct {
	repo      ImportedProfileRepository
	converter NetBoxProfileConverter
}

func NewNetBoxImportService(repo ImportedProfileRepository, converter NetBoxProfileConverter) *NetBoxImportService {
	return &NetBoxImportService{repo: repo, converter: converter}
}

type NetBoxConversionError struct{ error }

func (e *NetBoxConversionError) Unwrap() error { return e.error }

type NetBoxImportResult struct {
	Profile domain.DeviceProfile
	YAML    string
	Created bool
}

func (s *NetBoxImportService) Import(ctx context.Context, actor, yaml, category string, preview bool) (NetBoxImportResult, error) {
	converted, output, err := s.converter.Convert([]byte(yaml), category)
	if err != nil {
		return NetBoxImportResult{}, &NetBoxConversionError{err}
	}
	if preview {
		return NetBoxImportResult{Profile: converted, YAML: output}, nil
	}
	saved, created, err := s.repo.UpsertImportedProfile(ctx, actor, &converted)
	if err != nil {
		return NetBoxImportResult{}, err
	}
	return NetBoxImportResult{Profile: saved, YAML: output, Created: created}, nil
}
