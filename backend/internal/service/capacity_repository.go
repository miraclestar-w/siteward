package service

import (
	"context"
	"dcim/internal/domain"
	"fmt"
)

// CapacityRepository is the read-only persistence port required by capacity use cases.
// PGStore implements it without a dependency on service.
type CapacityRepository interface {
	ListLocationsTree(context.Context) ([]*domain.Location, []*domain.Location, error)
	ListRacks(context.Context, string) ([]domain.Rack, error)
	ListDevices(context.Context, string, string) ([]domain.Device, error)
	ListProfiles(context.Context) ([]domain.DeviceProfile, error)
}

type CapacityService struct{ repo CapacityRepository }

func NewCapacityService(repo CapacityRepository) *CapacityService {
	return &CapacityService{repo: repo}
}

type capacityData struct {
	rooms    map[string]*domain.Location
	racks    []domain.Rack
	devices  []domain.Device
	profiles map[string]domain.DeviceProfile
}

// authorize is mandatory: the service fails closed if the adapter omits its scope policy.
func (s *CapacityService) load(ctx context.Context, roomFilter string, authorize func(string) bool) (capacityData, error) {
	data := capacityData{}
	if authorize == nil {
		return data, fmt.Errorf("capacity room authorization is required")
	}
	_, rooms, err := s.repo.ListLocationsTree(ctx)
	if err != nil {
		return data, fmt.Errorf("load capacity rooms: %w", err)
	}
	data.racks, err = s.repo.ListRacks(ctx, roomFilter)
	if err != nil {
		return data, fmt.Errorf("load capacity racks: %w", err)
	}
	data.devices, err = s.repo.ListDevices(ctx, roomFilter, "")
	if err != nil {
		return data, fmt.Errorf("load capacity devices: %w", err)
	}
	profiles, err := s.repo.ListProfiles(ctx)
	if err != nil {
		return data, fmt.Errorf("load capacity profiles: %w", err)
	}
	data.profiles = make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		data.profiles[p.ID] = p
	}
	data.rooms = make(map[string]*domain.Location, len(rooms))
	for _, room := range rooms {
		if authorize(room.ID) && (roomFilter == "" || room.ID == roomFilter) {
			data.rooms[room.ID] = room
		}
	}
	return data, nil
}

func (s *CapacityService) Summary(ctx context.Context, roomFilter string, authorize func(string) bool) (domain.CapacitySummaryResponse, error) {
	data, err := s.load(ctx, roomFilter, authorize)
	if err != nil {
		return domain.CapacitySummaryResponse{}, err
	}
	return BuildCapacitySummary(data.rooms, data.racks, data.devices, data.profiles), nil
}

func (s *CapacityService) Recommend(ctx context.Context, request PlacementRequest, authorize func(string) bool) (domain.CapacityRecommendResponse, error) {
	data, err := s.load(ctx, request.RoomID, authorize)
	if err != nil {
		return domain.CapacityRecommendResponse{}, err
	}
	names := make(map[string]string, len(data.rooms))
	for id, room := range data.rooms {
		names[id] = room.Name
	}
	return RecommendPlacement(names, data.racks, data.devices, data.profiles, request), nil
}
