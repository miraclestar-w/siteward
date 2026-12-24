package api

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"dcim/internal/domain"
)

// FreeUBlock represents a contiguous range of available rack U positions (1-indexed, inclusive).
type FreeUBlock struct {
	StartU int `json:"start_u"`
	EndU   int `json:"end_u"`
	SizeU  int `json:"size_u"`
}

// RackCapacityItem summarizes space and power utilization for a single rack.
type RackCapacityItem struct {
	RackID               string       `json:"rack_id"`
	RackCode             string       `json:"rack_code"`
	RackName             string       `json:"rack_name"`
	RoomID               string       `json:"room_id"`
	RoomName             string       `json:"room_name"`
	UHeight              int          `json:"u_height"`
	UsedU                int          `json:"used_u"`
	FreeU                int          `json:"free_u"`
	UUtilizationPct      float64      `json:"u_utilization_pct"`
	MaxContiguousFreeU   int          `json:"max_contiguous_free_u"`
	FrontMaxContiguousU  int          `json:"front_max_contiguous_u"`
	RearMaxContiguousU   int          `json:"rear_max_contiguous_u"`
	FreeBlocks           []FreeUBlock `json:"free_blocks"`
	RatedPowerW          int          `json:"rated_power_w"`
	UsedPowerW           int          `json:"used_power_w"`
	FreePowerW           int          `json:"free_power_w"`
	PowerUtilizationPct  float64      `json:"power_utilization_pct"`
	MaxLoadKG            float64      `json:"max_load_kg"`
	UsedWeightKG         float64      `json:"used_weight_kg"`
	FreeWeightKG         float64      `json:"free_weight_kg"`
	WeightUtilizationPct float64      `json:"weight_utilization_pct"`
	DeviceCount          int          `json:"device_count"`
	RiskLevel            string       `json:"risk_level"` // healthy | warning | critical
	RiskReasons          []string     `json:"risk_reasons,omitempty"`
}

// RoomCapacitySummary aggregates capacity metrics per room.
type RoomCapacitySummary struct {
	RoomID              string  `json:"room_id"`
	RoomCode            string  `json:"room_code"`
	RoomName            string  `json:"room_name"`
	RackCount           int     `json:"rack_count"`
	TotalU              int     `json:"total_u"`
	UsedU               int     `json:"used_u"`
	FreeU               int     `json:"free_u"`
	UUtilizationPct     float64 `json:"u_utilization_pct"`
	RatedPowerW         int     `json:"rated_power_w"`
	UsedPowerW          int     `json:"used_power_w"`
	FreePowerW          int     `json:"free_power_w"`
	PowerUtilizationPct float64 `json:"power_utilization_pct"`
	MaxLoadKG           float64 `json:"max_load_kg"`
	UsedWeightKG        float64 `json:"used_weight_kg"`
	FloorDeviceCount    int     `json:"floor_device_count"`
	FloorWeightKG       float64 `json:"floor_weight_kg"`
	CriticalRacks       int     `json:"critical_racks"`
	WarningRacks        int     `json:"warning_racks"`
}

// CapacitySummaryResponse is returned by GET /api/v1/capacity/summary.
type CapacitySummaryResponse struct {
	Totals struct {
		RoomCount           int     `json:"room_count"`
		RackCount           int     `json:"rack_count"`
		TotalU              int     `json:"total_u"`
		UsedU               int     `json:"used_u"`
		FreeU               int     `json:"free_u"`
		UUtilizationPct     float64 `json:"u_utilization_pct"`
		RatedPowerW         int     `json:"rated_power_w"`
		UsedPowerW          int     `json:"used_power_w"`
		FreePowerW          int     `json:"free_power_w"`
		PowerUtilizationPct float64 `json:"power_utilization_pct"`
		MaxLoadKG           float64 `json:"max_load_kg"`
		UsedWeightKG        float64 `json:"used_weight_kg"`
		FloorDeviceCount    int     `json:"floor_device_count"`
		FloorWeightKG       float64 `json:"floor_weight_kg"`
		CriticalRacks       int     `json:"critical_racks"`
		WarningRacks        int     `json:"warning_racks"`
	} `json:"totals"`
	Rooms []RoomCapacitySummary `json:"rooms"`
	Racks []RackCapacityItem    `json:"racks"`
}

// RackPlacementRecommendation suggests a specific rack and starting U slot for new equipment.
type RackPlacementRecommendation struct {
	RackID               string  `json:"rack_id"`
	RackCode             string  `json:"rack_code"`
	RackName             string  `json:"rack_name"`
	RoomID               string  `json:"room_id"`
	RoomName             string  `json:"room_name"`
	SuggestedStartU      int     `json:"suggested_start_u"`
	SuggestedEndU        int     `json:"suggested_end_u"`
	BlockSizeU           int     `json:"block_size_u"`
	ProjectedUPct        float64 `json:"projected_u_pct"`
	ProjectedPowerPct    float64 `json:"projected_power_pct"`
	ProjectedWeightPct   float64 `json:"projected_weight_pct"`
	RemainingPowerAfterW int     `json:"remaining_power_after_w"`
	Score                int     `json:"score"`
	Reason               string  `json:"reason"`
}

// CapacityRecommendResponse is returned by GET /api/v1/capacity/recommend.
type CapacityRecommendResponse struct {
	Request struct {
		UHeight   int     `json:"u_height"`
		PowerW    int     `json:"power_w"`
		WeightKG  float64 `json:"weight_kg"`
		MountFace string  `json:"mount_face"`
		FullDepth bool    `json:"full_depth"`
		RoomID    string  `json:"room_id,omitempty"`
	} `json:"request"`
	MatchedCount    int                           `json:"matched_count"`
	Recommendations []RackPlacementRecommendation `json:"recommendations"`
}

func (s *Server) registerCapacityRoutes(anyAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/capacity/summary", anyAuth(s.handleCapacitySummary))
	s.mux.HandleFunc("GET /api/v1/capacity/recommend", anyAuth(s.handleCapacityRecommend))
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func extractFreeBlocks(occupied []bool, uHeight int) ([]FreeUBlock, int) {
	var blocks []FreeUBlock
	maxRun := 0
	runStart := 0
	for u := 1; u <= uHeight; u++ {
		if !occupied[u] {
			if runStart == 0 {
				runStart = u
			}
		} else if runStart > 0 {
			size := u - runStart
			blocks = append(blocks, FreeUBlock{StartU: runStart, EndU: u - 1, SizeU: size})
			if size > maxRun {
				maxRun = size
			}
			runStart = 0
		}
	}
	if runStart > 0 {
		size := uHeight - runStart + 1
		blocks = append(blocks, FreeUBlock{StartU: runStart, EndU: uHeight, SizeU: size})
		if size > maxRun {
			maxRun = size
		}
	}
	if blocks == nil {
		blocks = []FreeUBlock{}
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

func computeRackCapacity(rack domain.Rack, roomName string, devs []domain.Device, profMap map[string]domain.DeviceProfile) (RackCapacityItem, rackSlotOccupancy) {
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

	item := RackCapacityItem{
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

func chooseBestFitBlock(blocks []FreeUBlock, reqU int) (FreeUBlock, bool) {
	var best FreeUBlock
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

func (s *Server) handleCapacitySummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomFilter := strings.TrimSpace(r.URL.Query().Get("room_id"))
	if roomFilter != "" && !s.canAccessRoom(ctx, c, roomFilter) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: no access to requested room"})
		return
	}

	_, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeInternalError(w, "capacity.summary.rooms", err)
		return
	}
	racks, err := s.pg.ListRacks(ctx, roomFilter)
	if err != nil {
		writeInternalError(w, "capacity.summary.racks", err)
		return
	}
	devices, err := s.pg.ListDevices(ctx, roomFilter, "")
	if err != nil {
		writeInternalError(w, "capacity.summary.devices", err)
		return
	}
	profiles, err := s.pg.ListProfiles(ctx)
	if err != nil {
		writeInternalError(w, "capacity.summary.profiles", err)
		return
	}

	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.ID] = p
	}
	roomMap := make(map[string]*domain.Location, len(rooms))
	for _, rm := range rooms {
		if s.canAccessRoom(ctx, c, rm.ID) && (roomFilter == "" || rm.ID == roomFilter) {
			roomMap[rm.ID] = rm
		}
	}

	roomAgg := make(map[string]*RoomCapacitySummary, len(roomMap))
	for id, rm := range roomMap {
		roomAgg[id] = &RoomCapacitySummary{
			RoomID:   id,
			RoomCode: rm.Code,
			RoomName: rm.Name,
		}
	}

	resp := CapacitySummaryResponse{
		Rooms: []RoomCapacitySummary{},
		Racks: []RackCapacityItem{},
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

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCapacityRecommend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	q := r.URL.Query()

	uHeight := 2
	if raw := strings.TrimSpace(q.Get("u_height")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 48 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "u_height must be between 1 and 48"})
			return
		}
		uHeight = n
	}
	powerW := 500
	if raw := strings.TrimSpace(q.Get("power_w")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 50000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "power_w must be between 0 and 50000"})
			return
		}
		powerW = n
	}
	weightKG := 0.0
	if raw := strings.TrimSpace(q.Get("weight_kg")); raw != "" {
		wVal, err := strconv.ParseFloat(raw, 64)
		if err != nil || wVal < 0 || wVal > 5000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "weight_kg must be between 0 and 5000"})
			return
		}
		weightKG = round1(wVal)
	}
	mountFace := strings.ToLower(strings.TrimSpace(q.Get("mount_face")))
	if mountFace == "" {
		mountFace = "front"
	}
	if mountFace != "front" && mountFace != "rear" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mount_face must be front or rear"})
		return
	}
	fullDepth := true
	if raw := strings.TrimSpace(q.Get("full_depth")); raw != "" {
		fullDepth = strings.EqualFold(raw, "true") || raw == "1"
	}
	roomFilter := strings.TrimSpace(q.Get("room_id"))
	if roomFilter != "" && !s.canAccessRoom(ctx, c, roomFilter) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: no access to requested room"})
		return
	}

	_, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeInternalError(w, "capacity.recommend.rooms", err)
		return
	}
	racks, err := s.pg.ListRacks(ctx, roomFilter)
	if err != nil {
		writeInternalError(w, "capacity.recommend.racks", err)
		return
	}
	devices, err := s.pg.ListDevices(ctx, roomFilter, "")
	if err != nil {
		writeInternalError(w, "capacity.recommend.devices", err)
		return
	}
	profiles, err := s.pg.ListProfiles(ctx)
	if err != nil {
		writeInternalError(w, "capacity.recommend.profiles", err)
		return
	}

	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.ID] = p
	}
	roomNameByID := make(map[string]string, len(rooms))
	for _, rm := range rooms {
		if s.canAccessRoom(ctx, c, rm.ID) && (roomFilter == "" || rm.ID == roomFilter) {
			roomNameByID[rm.ID] = rm.Name
		}
	}

	var recs []RackPlacementRecommendation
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
		var candidateBlocks []FreeUBlock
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
		projUPct := round1(float64(item.UsedU+uHeight) * 100 / float64(item.UHeight))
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

		recs = append(recs, RackPlacementRecommendation{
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
		recs = []RackPlacementRecommendation{}
	}

	resp := CapacityRecommendResponse{
		MatchedCount:    matched,
		Recommendations: recs,
	}
	resp.Request.UHeight = uHeight
	resp.Request.PowerW = powerW
	resp.Request.WeightKG = weightKG
	resp.Request.MountFace = mountFace
	resp.Request.FullDepth = fullDepth
	resp.Request.RoomID = roomFilter
	writeJSON(w, http.StatusOK, resp)
}
