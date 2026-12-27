package domain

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
