package service

import (
	"testing"

	"dcim/internal/domain"
)

func TestComputeRackCapacityAndBestFit(t *testing.T) {
	rackID := "rk-1"
	u1, u3, u6 := 1, 3, 6
	rack := domain.Rack{
		ID:          rackID,
		RoomID:      "rm-1",
		Code:        "A01",
		Name:        "核心柜 A01",
		UHeight:     10,
		RatedPowerW: 4000,
	}
	profiles := map[string]domain.DeviceProfile{
		"p-full":  {ID: "p-full", Category: "server", USize: 2, IsFullDepth: true, RatedPowerW: 1500},
		"p-front": {ID: "p-front", Category: "switch", USize: 1, IsFullDepth: false, RatedPowerW: 400},
		"p-rear":  {ID: "p-rear", Category: "patch_panel", USize: 2, IsFullDepth: false, RatedPowerW: 300},
		"p-ups":   {ID: "p-ups", Category: "ups", USize: 2, IsFullDepth: true, RatedPowerW: 10000},
	}
	u8 := 8
	devs := []domain.Device{
		{ID: "d1", RackID: &rackID, UPosition: &u1, MountFace: "front", ProfileID: "p-full"},  // U1-U2 front+rear
		{ID: "d2", RackID: &rackID, UPosition: &u3, MountFace: "front", ProfileID: "p-front"}, // U3 front only
		{ID: "d3", RackID: &rackID, UPosition: &u6, MountFace: "rear", ProfileID: "p-rear"},   // U6-U7 rear only
		{ID: "d4", RackID: &rackID, UPosition: &u8, MountFace: "front", ProfileID: "p-ups"},   // U8-U9 UPS (occupies U, not IT load)
	}

	item, occ := computeRackCapacity(rack, "北京机房", devs, profiles)
	if item.UsedU != 7 || item.FreeU != 3 {
		t.Fatalf("expected usedU=7 freeU=3, got used=%d free=%d", item.UsedU, item.FreeU)
	}
	if item.UsedPowerW != 2200 || item.FreePowerW != 1800 {
		t.Fatalf("expected usedPower=2200 (excluding UPS output rating) freePower=1800, got used=%d free=%d", item.UsedPowerW, item.FreePowerW)
	}
	// Full depth free blocks: U4-U5 (2U), U10 (1U)
	if item.MaxContiguousFreeU != 2 || len(item.FreeBlocks) != 2 {
		t.Fatalf("unexpected full depth blocks: %+v max=%d", item.FreeBlocks, item.MaxContiguousFreeU)
	}
	// Front-only free blocks: U4-U7 (4U), U10 (1U) because d3 is rear-only
	frontBlocks, frontMax := extractFreeBlocks(occ.front, 10)
	if frontMax != 4 || len(frontBlocks) != 2 || frontBlocks[0].StartU != 4 {
		t.Fatalf("unexpected front blocks: %+v max=%d", frontBlocks, frontMax)
	}
	// Rear-only free blocks: U3-U5 (3U), U10 (1U)
	rearBlocks, rearMax := extractFreeBlocks(occ.rear, 10)
	if rearMax != 3 || len(rearBlocks) != 2 || rearBlocks[0].StartU != 3 {
		t.Fatalf("unexpected rear blocks: %+v max=%d", rearBlocks, rearMax)
	}

	// Best-fit for 2U full-depth should pick U4-U5 (size 2)
	best, ok := chooseBestFitBlock(item.FreeBlocks, 2)
	if !ok || best.StartU != 4 || best.SizeU != 2 {
		t.Fatalf("expected best-fit U4-U5 (size 2), got %+v ok=%v", best, ok)
	}
	// Best-fit for 3U full-depth should not fit
	if _, ok := chooseBestFitBlock(item.FreeBlocks, 3); ok {
		t.Fatal("expected 3U full-depth not to fit")
	}
}

func TestComputeRackCapacityWeightRisk(t *testing.T) {
	rackID := "rk-heavy"
	u1, u5 := 1, 5
	rack := domain.Rack{
		ID:          rackID,
		RoomID:      "rm-1",
		Code:        "B01",
		Name:        "重型电池与计算柜 B01",
		UHeight:     42,
		RatedPowerW: 10000,
		MaxLoadKG:   600,
	}
	profiles := map[string]domain.DeviceProfile{
		"p-bat": {ID: "p-bat", Category: "ups_battery", USize: 4, IsFullDepth: true, WeightKG: 300},
		"p-srv": {ID: "p-srv", Category: "server", USize: 2, IsFullDepth: true, RatedPowerW: 800, WeightKG: 280},
	}
	devs := []domain.Device{
		{ID: "d1", RackID: &rackID, UPosition: &u1, MountFace: "front", ProfileID: "p-bat"},
		{ID: "d2", RackID: &rackID, UPosition: &u5, MountFace: "front", ProfileID: "p-srv"},
	}
	item, _ := computeRackCapacity(rack, "核心机房", devs, profiles)
	if item.UsedWeightKG != 580 || item.FreeWeightKG != 20 {
		t.Fatalf("expected usedWeight=580 freeWeight=20, got used=%.1f free=%.1f", item.UsedWeightKG, item.FreeWeightKG)
	}
	if item.RiskLevel != "critical" {
		t.Fatalf("expected critical risk for >=95%% weight utilization (%.1f%%), got %s", item.WeightUtilizationPct, item.RiskLevel)
	}
}
