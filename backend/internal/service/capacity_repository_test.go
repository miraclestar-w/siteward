package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"testing"
)

type capacityFixture struct {
	err     error
	filters []string
}

func (f *capacityFixture) ListLocationsTree(context.Context) ([]*domain.Location, []*domain.Location, error) {
	return nil, []*domain.Location{{ID: "allowed", Code: "A", Name: "Allowed"}, {ID: "hidden", Code: "B", Name: "Hidden"}}, f.err
}
func (f *capacityFixture) ListRacks(_ context.Context, filter string) ([]domain.Rack, error) {
	f.filters = append(f.filters, filter)
	return []domain.Rack{{ID: "rack-a", RoomID: "allowed", UHeight: 10, RatedPowerW: 1000}, {ID: "rack-b", RoomID: "hidden", UHeight: 42, RatedPowerW: 5000}}, nil
}
func (f *capacityFixture) ListDevices(_ context.Context, room, rack string) ([]domain.Device, error) {
	f.filters = append(f.filters, room, rack)
	return []domain.Device{{ID: "tower-a", RoomID: "allowed", ProfileID: "tower"}, {ID: "tower-b", RoomID: "hidden", ProfileID: "tower"}}, nil
}
func (*capacityFixture) ListProfiles(context.Context) ([]domain.DeviceProfile, error) {
	return []domain.DeviceProfile{{ID: "tower", FormFactor: "tower", WeightKG: 20}}, nil
}

func TestCapacityServiceScopeAndFilter(t *testing.T) {
	fixture := &capacityFixture{}
	svc := NewCapacityService(fixture)
	allow := func(room string) bool { return room == "allowed" }
	summary, err := svc.Summary(context.Background(), "allowed", allow)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Rooms) != 1 || len(summary.Racks) != 1 || summary.Totals.TotalU != 10 || summary.Totals.FloorDeviceCount != 1 || summary.Totals.FloorWeightKG != 20 {
		t.Fatalf("scope leaked into summary: %+v", summary)
	}
	if len(fixture.filters) != 3 || fixture.filters[0] != "allowed" || fixture.filters[1] != "allowed" || fixture.filters[2] != "" {
		t.Fatalf("repository filters: %v", fixture.filters)
	}
	rec, err := svc.Recommend(context.Background(), PlacementRequest{UHeight: 2, PowerW: 100, MountFace: "front", FullDepth: true}, allow)
	if err != nil {
		t.Fatal(err)
	}
	if rec.MatchedCount != 1 || len(rec.Recommendations) != 1 || rec.Recommendations[0].RoomID != "allowed" || rec.Recommendations[0].SuggestedStartU != 1 {
		t.Fatalf("scope leaked into recommendations: %+v", rec)
	}
	empty, err := svc.Summary(context.Background(), "hidden", allow)
	if err != nil || len(empty.Rooms) != 0 || len(empty.Racks) != 0 || empty.Totals.FloorDeviceCount != 0 {
		t.Fatalf("unauthorized filter leaked: %+v %v", empty, err)
	}
}

func TestCapacityServiceFailsClosedAndPreservesErrors(t *testing.T) {
	sentinel := errors.New("repository unavailable")
	svc := NewCapacityService(&capacityFixture{err: sentinel})
	if _, err := svc.Summary(context.Background(), "", nil); err == nil {
		t.Fatal("missing authorization accepted")
	}
	if _, err := svc.Summary(context.Background(), "", func(string) bool { return true }); !errors.Is(err, sentinel) {
		t.Fatalf("repository error lost: %v", err)
	}
}

func TestRecommendPlacementUsesUnionForProjectedU(t *testing.T) {
	rackID := "rack"
	start := 1
	racks := []domain.Rack{{ID: rackID, RoomID: "room", UHeight: 10, RatedPowerW: 1000}}
	profiles := map[string]domain.DeviceProfile{"rear": {USize: 2}}
	devices := []domain.Device{{RackID: &rackID, UPosition: &start, MountFace: "rear", ProfileID: "rear"}}
	request := PlacementRequest{UHeight: 2, MountFace: "front", FullDepth: false}
	rec := RecommendPlacement(map[string]string{"room": "Room"}, racks, devices, profiles, request)
	if rec.MatchedCount != 1 || rec.Recommendations[0].SuggestedStartU != 1 || rec.Recommendations[0].ProjectedUPct != 20 {
		t.Fatalf("front placement double-counted rear occupancy: %+v", rec)
	}
	request.FullDepth = true
	rec = RecommendPlacement(map[string]string{"room": "Room"}, racks, devices, profiles, request)
	if rec.MatchedCount != 1 || rec.Recommendations[0].SuggestedStartU != 3 || rec.Recommendations[0].ProjectedUPct != 40 {
		t.Fatalf("full-depth placement overlapped rear occupancy: %+v", rec)
	}
}

func TestRecommendPlacementCountsBeforeLimit(t *testing.T) {
	racks := make([]domain.Rack, 12)
	for i := range racks {
		racks[i] = domain.Rack{ID: "rack", RoomID: "room", UHeight: 42, RatedPowerW: 1000}
	}
	rec := RecommendPlacement(map[string]string{"room": "Room"}, racks, nil, nil, PlacementRequest{UHeight: 2, MountFace: "front", FullDepth: true})
	if rec.MatchedCount != 12 || len(rec.Recommendations) != 10 {
		t.Fatalf("limit changed match count: %+v", rec)
	}
}
