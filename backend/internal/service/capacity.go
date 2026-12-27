package service

import (
	"dcim/internal/domain"
	"fmt"
	"math"
	"sort"
	"strings"
)

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func extractFreeBlocks(occupied []bool, uHeight int) ([]domain.FreeUBlock, int) {
	var blocks []domain.FreeUBlock
	maxRun := 0
	runStart := 0
	for u := 1; u <= uHeight; u++ {
		if !occupied[u] {
			if runStart == 0 {
				runStart = u
			}
		} else if runStart > 0 {
			size := u - runStart
			blocks = append(blocks, domain.FreeUBlock{StartU: runStart, EndU: u - 1, SizeU: size})
			if size > maxRun {
				maxRun = size
			}
			runStart = 0
		}
	}
	if runStart > 0 {
		size := uHeight - runStart + 1
		blocks = append(blocks, domain.FreeUBlock{StartU: runStart, EndU: uHeight, SizeU: size})
		if size > maxRun {
			maxRun = size
		}
	}
	if blocks == nil {
		blocks = []domain.FreeUBlock{}
	}
	return blocks, maxRun
}

type rackSlotOccupancy struct {
	front []bool
	rear  []bool
	both  []bool
}

func isPowerSupplyCategory(category string) bool {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "ups", "pdu", "ups_battery":
		return true
	default:
		return false
	}
}

func computeRackCapacity(rack domain.Rack, roomName string, devs []domain.Device, profMap map[string]domain.DeviceProfile) (domain.RackCapacityItem, rackSlotOccupancy) {
	uHeight := rack.UHeight
	if uHeight <= 0 {
		uHeight = 42
	}
	ratedPower := rack.RatedPowerW
	if ratedPower <= 0 {
		ratedPower = 5000
	}
	maxLoadKG := rack.MaxLoadKG
	if maxLoadKG <= 0 {
		maxLoadKG = 1000
	}

	frontOcc := make([]bool, uHeight+1)
	rearOcc := make([]bool, uHeight+1)
	usedPower := 0
	usedWeightKG := 0.0
	devCount := 0

	for _, d := range devs {
		if d.RackID == nil || *d.RackID != rack.ID {
			continue
		}
		devCount++
		prof := profMap[d.ProfileID]
		// Exclude power distribution/supply infrastructure (UPS/PDU/Battery) whose rated_power_w
		// represents output capacity rather than IT load consumption.
		if prof.RatedPowerW > 0 && !isPowerSupplyCategory(prof.Category) {
			usedPower += prof.RatedPowerW
		}
		if prof.WeightKG > 0 {
			usedWeightKG += prof.WeightKG
		} else if d.WeightKG > 0 {
			usedWeightKG += d.WeightKG
		}
		if d.UPosition == nil || *d.UPosition <= 0 {
			continue
		}
		face := strings.ToLower(strings.TrimSpace(d.MountFace))
		if face == "side" || face == "room" {
			continue
		}
		uSize := int(math.Ceil(prof.USize))
		if uSize < 1 {
			uSize = 1
		}
		startU := *d.UPosition
		endU := startU + uSize - 1
		if startU < 1 {
			startU = 1
		}
		if endU > uHeight {
			endU = uHeight
		}
		for u := startU; u <= endU; u++ {
			if prof.IsFullDepth {
				frontOcc[u] = true
				rearOcc[u] = true
			} else if face == "rear" {
				rearOcc[u] = true
			} else {
				frontOcc[u] = true
			}
		}
	}

	bothOcc := make([]bool, uHeight+1)
	usedU := 0
	for u := 1; u <= uHeight; u++ {
		if frontOcc[u] || rearOcc[u] {
			bothOcc[u] = true
			usedU++
		}
	}
	freeU := uHeight - usedU
	if freeU < 0 {
		freeU = 0
	}
	freePower := ratedPower - usedPower
	if freePower < 0 {
		freePower = 0
	}
	usedWeightKG = round1(usedWeightKG)
	freeWeightKG := round1(maxLoadKG - usedWeightKG)
	if freeWeightKG < 0 {
		freeWeightKG = 0
	}

	fullBlocks, maxFull := extractFreeBlocks(bothOcc, uHeight)
	_, maxFront := extractFreeBlocks(frontOcc, uHeight)
	_, maxRear := extractFreeBlocks(rearOcc, uHeight)

	uPct := round1(float64(usedU) * 100 / float64(uHeight))
	pPct := round1(float64(usedPower) * 100 / float64(ratedPower))
	wPct := round1(usedWeightKG * 100 / maxLoadKG)

	risk := "healthy"
	var reasons []string
	if uPct >= 90 {
		risk = "critical"
		reasons = append(reasons, fmt.Sprintf("U 位占用 %.1f%%", uPct))
	} else if uPct >= 75 {
		risk = "warning"
		reasons = append(reasons, fmt.Sprintf("U 位占用 %.1f%%", uPct))
	}
	if pPct >= 90 {
		risk = "critical"
		reasons = append(reasons, fmt.Sprintf("电力负载 %.1f%%", pPct))
	} else if pPct >= 75 {
		if risk != "critical" {
			risk = "warning"
		}
		reasons = append(reasons, fmt.Sprintf("电力负载 %.1f%%", pPct))
	}
	if wPct >= 95 {
		risk = "critical"
		reasons = append(reasons, fmt.Sprintf("承重负载 %.1f%% (%.0f/%.0fkg)", wPct, usedWeightKG, maxLoadKG))
	} else if wPct >= 80 {
		if risk != "critical" {
			risk = "warning"
		}
		reasons = append(reasons, fmt.Sprintf("承重负载 %.1f%% (%.0f/%.0fkg)", wPct, usedWeightKG, maxLoadKG))
	}
	if maxFull == 0 && risk == "healthy" {
		risk = "warning"
		reasons = append(reasons, "无全深连续空 U")
	}

	item := domain.RackCapacityItem{
		RackID:               rack.ID,
		RackCode:             rack.Code,
		RackName:             rack.Name,
		RoomID:               rack.RoomID,
		RoomName:             roomName,
		UHeight:              uHeight,
		UsedU:                usedU,
		FreeU:                freeU,
		UUtilizationPct:      uPct,
		MaxContiguousFreeU:   maxFull,
		FrontMaxContiguousU:  maxFront,
		RearMaxContiguousU:   maxRear,
		FreeBlocks:           fullBlocks,
		RatedPowerW:          ratedPower,
		UsedPowerW:           usedPower,
		FreePowerW:           freePower,
		PowerUtilizationPct:  pPct,
		MaxLoadKG:            maxLoadKG,
		UsedWeightKG:         usedWeightKG,
		FreeWeightKG:         freeWeightKG,
		WeightUtilizationPct: wPct,
		DeviceCount:          devCount,
		RiskLevel:            risk,
		RiskReasons:          reasons,
	}
	return item, rackSlotOccupancy{front: frontOcc, rear: rearOcc, both: bothOcc}
}

func chooseBestFitBlock(blocks []domain.FreeUBlock, reqU int) (domain.FreeUBlock, bool) {
	var best domain.FreeUBlock
	found := false
	for _, b := range blocks {
		if b.SizeU < reqU {
			continue
		}
		// Best-fit prefers the smallest contiguous block that fits (minimizes fragmentation),
		// breaking ties toward lower U positions (heavier equipment closer to bottom).
		if !found || b.SizeU < best.SizeU || (b.SizeU == best.SizeU && b.StartU < best.StartU) {
			best = b
			found = true
		}
	}
	return best, found
}

// BuildCapacitySummary aggregates only rooms already authorized by the caller.
func BuildCapacitySummary(roomMap map[string]*domain.Location, racks []domain.Rack, devices []domain.Device, profMap map[string]domain.DeviceProfile) domain.CapacitySummaryResponse {
	roomAgg := make(map[string]*domain.RoomCapacitySummary, len(roomMap))
	for id, rm := range roomMap {
		roomAgg[id] = &domain.RoomCapacitySummary{
			RoomID:   id,
			RoomCode: rm.Code,
			RoomName: rm.Name,
		}
	}

	resp := domain.CapacitySummaryResponse{
		Rooms: []domain.RoomCapacitySummary{},
		Racks: []domain.RackCapacityItem{},
	}

	for _, rk := range racks {
		rm, ok := roomMap[rk.RoomID]
		if !ok {
			continue
		}
		item, _ := computeRackCapacity(rk, rm.Name, devices, profMap)
		resp.Racks = append(resp.Racks, item)

		agg := roomAgg[rk.RoomID]
		agg.RackCount++
		agg.TotalU += item.UHeight
		agg.UsedU += item.UsedU
		agg.FreeU += item.FreeU
		agg.RatedPowerW += item.RatedPowerW
		agg.UsedPowerW += item.UsedPowerW
		agg.FreePowerW += item.FreePowerW
		agg.MaxLoadKG = round1(agg.MaxLoadKG + item.MaxLoadKG)
		agg.UsedWeightKG = round1(agg.UsedWeightKG + item.UsedWeightKG)
		if item.RiskLevel == "critical" {
			agg.CriticalRacks++
		} else if item.RiskLevel == "warning" {
			agg.WarningRacks++
		}

		resp.Totals.RackCount++
		resp.Totals.TotalU += item.UHeight
		resp.Totals.UsedU += item.UsedU
		resp.Totals.FreeU += item.FreeU
		resp.Totals.RatedPowerW += item.RatedPowerW
		resp.Totals.UsedPowerW += item.UsedPowerW
		resp.Totals.FreePowerW += item.FreePowerW
		resp.Totals.MaxLoadKG = round1(resp.Totals.MaxLoadKG + item.MaxLoadKG)
		resp.Totals.UsedWeightKG = round1(resp.Totals.UsedWeightKG + item.UsedWeightKG)
		if item.RiskLevel == "critical" {
			resp.Totals.CriticalRacks++
		} else if item.RiskLevel == "warning" {
			resp.Totals.WarningRacks++
		}
	}

	// Count floor-standing / tower / room-mounted equipment (outside racks) per room
	for _, d := range devices {
		agg, ok := roomAgg[d.RoomID]
		if !ok {
			continue
		}
		if d.RackID != nil && strings.TrimSpace(*d.RackID) != "" {
			continue
		}
		prof := profMap[d.ProfileID]
		ff := prof.FormFactor
		if ff == "" {
			ff = d.FormFactor
		}
		w := prof.WeightKG
		if w <= 0 {
			w = d.WeightKG
		}
		if ff == "tower" || ff == "floor_cabinet" || (strings.EqualFold(d.MountFace, "room") && w > 0) {
			agg.FloorDeviceCount++
			agg.FloorWeightKG = round1(agg.FloorWeightKG + w)
			resp.Totals.FloorDeviceCount++
			resp.Totals.FloorWeightKG = round1(resp.Totals.FloorWeightKG + w)
		}
	}

	for _, agg := range roomAgg {
		if agg.TotalU > 0 {
			agg.UUtilizationPct = round1(float64(agg.UsedU) * 100 / float64(agg.TotalU))
		}
		if agg.RatedPowerW > 0 {
			agg.PowerUtilizationPct = round1(float64(agg.UsedPowerW) * 100 / float64(agg.RatedPowerW))
		}
		resp.Rooms = append(resp.Rooms, *agg)
	}
	resp.Totals.RoomCount = len(resp.Rooms)
	if resp.Totals.TotalU > 0 {
		resp.Totals.UUtilizationPct = round1(float64(resp.Totals.UsedU) * 100 / float64(resp.Totals.TotalU))
	}
	if resp.Totals.RatedPowerW > 0 {
		resp.Totals.PowerUtilizationPct = round1(float64(resp.Totals.UsedPowerW) * 100 / float64(resp.Totals.RatedPowerW))
	}

	sort.Slice(resp.Rooms, func(i, j int) bool {
		return resp.Rooms[i].RoomCode < resp.Rooms[j].RoomCode
	})
	sort.Slice(resp.Racks, func(i, j int) bool {
		if resp.Racks[i].PowerUtilizationPct != resp.Racks[j].PowerUtilizationPct {
			return resp.Racks[i].PowerUtilizationPct > resp.Racks[j].PowerUtilizationPct
		}
		return resp.Racks[i].UUtilizationPct > resp.Racks[j].UUtilizationPct
	})

	return resp
}

type PlacementRequest struct {
	UHeight   int
	PowerW    int
	WeightKG  float64
	MountFace string
	FullDepth bool
	RoomID    string
}

// RecommendPlacement ranks racks only within the caller-authorized room set.
func RecommendPlacement(roomNameByID map[string]string, racks []domain.Rack, devices []domain.Device, profMap map[string]domain.DeviceProfile, request PlacementRequest) domain.CapacityRecommendResponse {
	uHeight, powerW, weightKG := request.UHeight, request.PowerW, request.WeightKG
	mountFace, fullDepth := request.MountFace, request.FullDepth
	var recs []domain.RackPlacementRecommendation
	for _, rk := range racks {
		roomName, ok := roomNameByID[rk.RoomID]
		if !ok {
			continue
		}
		item, occ := computeRackCapacity(rk, roomName, devices, profMap)
		if item.FreePowerW < powerW {
			continue
		}
		if weightKG > 0 && item.FreeWeightKG < weightKG {
			continue
		}
		var candidateBlocks []domain.FreeUBlock
		if fullDepth {
			candidateBlocks = item.FreeBlocks
		} else if mountFace == "rear" {
			candidateBlocks, _ = extractFreeBlocks(occ.rear, item.UHeight)
		} else {
			candidateBlocks, _ = extractFreeBlocks(occ.front, item.UHeight)
		}

		block, fits := chooseBestFitBlock(candidateBlocks, uHeight)
		if !fits {
			continue
		}

		projPowerPct := round1(float64(item.UsedPowerW+powerW) * 100 / float64(item.RatedPowerW))
		projectedUsed := item.UsedU
		for u := block.StartU; u < block.StartU+uHeight; u++ {
			if !occ.front[u] && !occ.rear[u] {
				projectedUsed++
			}
		}
		projUPct := round1(float64(projectedUsed) * 100 / float64(item.UHeight))
		projWeightPct := round1((item.UsedWeightKG + weightKG) * 100 / item.MaxLoadKG)
		remPower := item.RatedPowerW - (item.UsedPowerW + powerW)

		// Score 0-100: reward low projected power utilization (thermal/power balance),
		// low projected U utilization, low weight concentration, and tight best-fit block match.
		powerScore := math.Max(0, 100-projPowerPct) * 0.50
		spaceScore := math.Max(0, 100-projUPct) * 0.25
		weightScore := math.Max(0, 100-projWeightPct) * 0.10
		wasteU := block.SizeU - uHeight
		fitScore := math.Max(0, 15-float64(wasteU)*0.6)
		score := int(math.Round(powerScore + spaceScore + weightScore + fitScore))
		if score > 100 {
			score = 100
		}

		reason := fmt.Sprintf("U%d~U%d 连续空槽（所属空段 %dU），上架后电力 %.1f%%、U位 %.1f%%、承重 %.1f%%",
			block.StartU, block.StartU+uHeight-1, block.SizeU, projPowerPct, projUPct, projWeightPct)

		recs = append(recs, domain.RackPlacementRecommendation{
			RackID:               item.RackID,
			RackCode:             item.RackCode,
			RackName:             item.RackName,
			RoomID:               item.RoomID,
			RoomName:             item.RoomName,
			SuggestedStartU:      block.StartU,
			SuggestedEndU:        block.StartU + uHeight - 1,
			BlockSizeU:           block.SizeU,
			ProjectedUPct:        projUPct,
			ProjectedPowerPct:    projPowerPct,
			ProjectedWeightPct:   projWeightPct,
			RemainingPowerAfterW: remPower,
			Score:                score,
			Reason:               reason,
		})
	}

	sort.Slice(recs, func(i, j int) bool {
		if recs[i].Score != recs[j].Score {
			return recs[i].Score > recs[j].Score
		}
		return recs[i].RemainingPowerAfterW > recs[j].RemainingPowerAfterW
	})
	matched := len(recs)
	if len(recs) > 10 {
		recs = recs[:10]
	}
	if recs == nil {
		recs = []domain.RackPlacementRecommendation{}
	}

	resp := domain.CapacityRecommendResponse{
		MatchedCount:    matched,
		Recommendations: recs,
	}
	resp.Request.UHeight = uHeight
	resp.Request.PowerW = powerW
	resp.Request.WeightKG = weightKG
	resp.Request.MountFace = mountFace
	resp.Request.FullDepth = fullDepth
	resp.Request.RoomID = request.RoomID
	return resp
}
