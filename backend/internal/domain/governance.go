package domain

import (
	"sort"
	"time"
)

type Vendor struct {
	ID           string    `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	ServiceType  string    `json:"service_type"` // carrier | ups_power | network_hw | cabling | access_security | integrated
	ContactName  string    `json:"contact_name"`
	ContactPhone string    `json:"contact_phone"`
	SLAHours     int       `json:"sla_hours"`
	Attrs        JSONMap   `json:"attrs"`
	CreatedAt    time.Time `json:"created_at"`
}

type Circuit struct {
	ID                     string     `json:"id"`
	LocationID             string     `json:"location_id"`
	LocationCode           string     `json:"location_code,omitempty"`
	LocationName           string     `json:"location_name,omitempty"`
	VendorID               *string    `json:"vendor_id,omitempty"`
	VendorName             string     `json:"vendor_name,omitempty"`
	Carrier                string     `json:"carrier"`
	CircuitCode            string     `json:"circuit_code"`
	Role                   string     `json:"role"` // primary | backup | dedicated
	BandwidthMbps          int        `json:"bandwidth_mbps"`
	GatewayDeviceID        *string    `json:"gateway_device_id,omitempty"`
	GatewayDeviceName      string     `json:"gateway_device_name,omitempty"`
	GatewayInterface       string     `json:"gateway_interface"`
	ContractExpire         *string    `json:"contract_expire,omitempty"`
	LastFailoverSec        *float64   `json:"last_failover_sec,omitempty"`
	LastFailoverTested     *time.Time `json:"last_failover_tested,omitempty"`
	LastFailoverImportedAt *time.Time `json:"last_failover_imported_at,omitempty"`
	Status                 string     `json:"status"`
	Attrs                  JSONMap    `json:"attrs"`
}

type WorkplaceZone struct {
	ID               string  `json:"id"`
	LocationID       string  `json:"location_id"`
	LocationName     string  `json:"location_name,omitempty"`
	Name             string  `json:"name"`
	WorkstationCount int     `json:"workstation_count"`
	UPSDeviceID      *string `json:"ups_device_id,omitempty"`
	UPSDeviceName    string  `json:"ups_device_name,omitempty"`
	TargetRuntimeMin int     `json:"target_runtime_min"`
	ActualRuntimeMin *int    `json:"actual_runtime_min,omitempty"`
	Attrs            JSONMap `json:"attrs"`
}

type ChecklistItemSpec struct {
	Key             string `json:"key"`
	Category        string `json:"category"`
	Title           string `json:"title"`
	Target          string `json:"target"`
	Method          string `json:"method"`
	PassCriteria    string `json:"pass_criteria"`
	RequirePhoto    bool   `json:"require_photo"`
	RequireCriteria bool   `json:"require_criteria,omitempty"`
	MetricUnit      string `json:"metric_unit,omitempty"`
}

type ChecklistTemplate struct {
	ID          string              `json:"id"`
	Code        string              `json:"code"`
	Name        string              `json:"name"`
	Category    string              `json:"category"`
	Version     int                 `json:"version"`
	Status      string              `json:"status"` // draft | approved | archived
	Description string              `json:"description"`
	Items       []ChecklistItemSpec `json:"items"`
	CreatedBy   string              `json:"created_by"`
	ApprovedBy  *string             `json:"approved_by,omitempty"`
	ApprovedAt  *time.Time          `json:"approved_at,omitempty"`
	CreatedAt   time.Time           `json:"created_at"`
}

type InspectionItem struct {
	ID            string    `json:"id"`
	InspectionID  string    `json:"inspection_id"`
	ItemKey       string    `json:"item_key"`
	Category      string    `json:"category"`
	Title         string    `json:"title"`
	Target        string    `json:"target"`
	Method        string    `json:"method"`
	PassCriteria  string    `json:"pass_criteria"`
	RequirePhoto  bool      `json:"require_photo"`
	Result        string    `json:"result"` // pending | pass | fail | na
	MeasuredValue string    `json:"measured_value"`
	ScannedCode   string    `json:"scanned_code"`
	Notes         string    `json:"notes"`
	PhotoURLs     []string  `json:"photo_urls"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type InspectionItemPatch struct {
	Result          *string   `json:"result"`
	MeasuredValue   *string   `json:"measured_value"`
	ScannedCode     *string   `json:"scanned_code"`
	Notes           *string   `json:"notes"`
	PhotoURLs       *[]string `json:"photo_urls"`                  // Append and deduplicate; an empty array preserves existing photos.
	RemovePhotoURLs *[]string `json:"remove_photo_urls,omitempty"` // Explicit removals take precedence over additions.
}

type Inspection struct {
	ID             string           `json:"id"`
	Code           string           `json:"code"`
	LocationID     string           `json:"location_id"`
	LocationName   string           `json:"location_name,omitempty"`
	TemplateID     string           `json:"template_id"`
	TemplateName   string           `json:"template_name,omitempty"`
	InspectionType string           `json:"inspection_type"` // spot_check | acceptance | recheck
	ScheduleReason string           `json:"schedule_reason"`
	Status         string           `json:"status"` // scheduled | in_progress | completed
	Inspector      string           `json:"inspector"`
	ScheduledDate  string           `json:"scheduled_date"`
	CompletedAt    *time.Time       `json:"completed_at,omitempty"`
	ScorePct       *float64         `json:"score_pct,omitempty"`
	Summary        string           `json:"summary"`
	PassCount      int              `json:"pass_count,omitempty"`
	FailCount      int              `json:"fail_count,omitempty"`
	TotalCount     int              `json:"total_count,omitempty"`
	Items          []InspectionItem `json:"items,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
}

type Rectification struct {
	ID               string                    `json:"id"`
	Code             string                    `json:"code"`
	LocationID       string                    `json:"location_id"`
	LocationName     string                    `json:"location_name,omitempty"`
	InspectionID     *string                   `json:"inspection_id,omitempty"`
	InspectionItemID *string                   `json:"inspection_item_id,omitempty"`
	DeviceID         *string                   `json:"device_id,omitempty"`
	DeviceName       string                    `json:"device_name,omitempty"`
	Title            string                    `json:"title"`
	Description      string                    `json:"description"`
	ImpactScope      string                    `json:"impact_scope"`
	RiskLevel        string                    `json:"risk_level"` // low | medium | high | critical
	OwnerName        string                    `json:"owner_name"`
	VendorID         *string                   `json:"vendor_id,omitempty"`
	VendorName       string                    `json:"vendor_name,omitempty"`
	DueDate          string                    `json:"due_date"`
	IsOverdue        bool                      `json:"is_overdue"`
	VerifyCriteria   string                    `json:"verify_criteria"`
	Status           string                    `json:"status"` // open | in_progress | submitted | verified | rejected
	FixNotes         string                    `json:"fix_notes"`
	FixEvidenceURLs  []string                  `json:"fix_evidence_urls"`
	SubmittedBy      *string                   `json:"submitted_by,omitempty"`
	SubmittedAt      *time.Time                `json:"submitted_at,omitempty"`
	VerifiedBy       *string                   `json:"verified_by,omitempty"`
	VerifiedAt       *time.Time                `json:"verified_at,omitempty"`
	VerifyNotes      string                    `json:"verify_notes"`
	EscalatedToHQ    bool                      `json:"escalated_to_hq"`
	CreatedBy        string                    `json:"created_by"`
	CreatedAt        time.Time                 `json:"created_at"`
	Transitions      []RectificationTransition `json:"transitions,omitempty"`
}

type RectificationTransition struct {
	ID              string    `json:"id"`
	RectificationID string    `json:"rectification_id"`
	FromStatus      string    `json:"from_status"`
	ToStatus        string    `json:"to_status"`
	Actor           string    `json:"actor"`
	Notes           string    `json:"notes"`
	EvidenceURLs    []string  `json:"evidence_urls"`
	CreatedAt       time.Time `json:"created_at"`
}

type Incident struct {
	ID                   string     `json:"id"`
	Code                 string     `json:"code"`
	LocationID           string     `json:"location_id"`
	LocationName         string     `json:"location_name,omitempty"`
	DeviceID             *string    `json:"device_id,omitempty"`
	DeviceName           string     `json:"device_name,omitempty"`
	CircuitID            *string    `json:"circuit_id,omitempty"`
	VendorID             *string    `json:"vendor_id,omitempty"`
	VendorName           string     `json:"vendor_name,omitempty"`
	ZoneID               *string    `json:"zone_id,omitempty"`
	ProfileID            *string    `json:"profile_id,omitempty"`
	RelatedEventID       *int64     `json:"related_event_id,omitempty"`
	Title                string     `json:"title"`
	Severity             string     `json:"severity"` // p1 | p2 | p3 | p4
	Category             string     `json:"category"`
	Carrier              string     `json:"carrier"`
	DeviceModel          string     `json:"device_model"`
	AffectedWorkstations int        `json:"affected_workstations"`
	StartedAt            time.Time  `json:"started_at"`
	RecoveredAt          *time.Time `json:"recovered_at,omitempty"`
	DowntimeMinutes      int        `json:"downtime_minutes"`
	RootCause            string     `json:"root_cause"`
	ActionItems          string     `json:"action_items"`
	HQCoordinationNote   string     `json:"hq_coordination_note"`
	CreatedBy            string     `json:"created_by"`
	CreatedAt            time.Time  `json:"created_at"`
}

type WorkplaceRiskSummary struct {
	LocationID             string  `json:"location_id"`
	PrimaryRoomID          string  `json:"primary_room_id,omitempty"`
	LocationType           string  `json:"location_type,omitempty"`
	RoomCount              int     `json:"room_count,omitempty"`
	CityName               string  `json:"city_name"`
	Code                   string  `json:"code"`
	Name                   string  `json:"name"`
	RiskScore              int     `json:"risk_score"`
	RiskTier               string  `json:"risk_tier"` // critical | high | medium | low
	OpenRectifications     int     `json:"open_rectifications"`
	OverdueCount           int     `json:"overdue_count"`
	Incidents90d           int     `json:"incidents_90d"`
	LastInspectedDate      *string `json:"last_inspected_date,omitempty"`
	DaysSinceInspect       int     `json:"days_since_inspect"`
	HasDualCircuits        bool    `json:"has_dual_circuits"`
	IsRecentlyRenovated    bool    `json:"is_recently_renovated"`
	SiteEventType          string  `json:"site_event_type,omitempty"`
	RackCount              int     `json:"rack_count"`
	DeviceCount            int     `json:"device_count"`
	ScheduleRecommendation string  `json:"schedule_recommendation"`
}

type ScopeFilter struct {
	Restricted bool
	Locations  map[string]bool
	VendorID   string
}

func (f *ScopeFilter) AllowsLocation(locID string) bool {
	if f == nil || !f.Restricted {
		return true
	}
	return locID != "" && f.Locations[locID]
}

// LocationIDs returns a stable authorization set, excluding disabled entries.
func (f *ScopeFilter) LocationIDs() []string {
	ids := make([]string, 0)
	if f != nil {
		for id, allowed := range f.Locations {
			if allowed {
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

type RiskWeightsConfig struct {
	Overdue       int `json:"overdue"`
	HighRisk      int `json:"high_risk"`
	Incident      int `json:"incident"`
	Stale90d      int `json:"stale_90d"`
	Stale60d      int `json:"stale_60d"`
	SingleCircuit int `json:"single_circuit"`
	Renovated     int `json:"renovated"`
}

type InspectionPlanItem struct {
	ID              string  `json:"id"`
	PlanID          string  `json:"plan_id"`
	LocationID      string  `json:"location_id"`
	SiteName        string  `json:"site_name"`
	SelectionReason string  `json:"selection_reason"`
	RiskScore       int     `json:"risk_score"`
	InspectionID    *string `json:"inspection_id,omitempty"`
}

type InspectionPlan struct {
	ID                string               `json:"id"`
	Code              string               `json:"code"`
	Month             string               `json:"month"`
	TargetCoveragePct float64              `json:"target_coverage_pct"`
	RandomSeed        int64                `json:"random_seed"`
	RiskWeights       RiskWeightsConfig    `json:"risk_weights"`
	CandidatePool     []string             `json:"candidate_pool"`
	CreatedBy         string               `json:"created_by"`
	CreatedAt         time.Time            `json:"created_at"`
	Items             []InspectionPlanItem `json:"items"`
}

type GovernanceOverview struct {
	TotalWorkplaces       int                    `json:"total_workplaces"`
	HighRiskWorkplaces    int                    `json:"high_risk_workplaces"`
	RollingCoveragePct    float64                `json:"rolling_coverage_pct"`
	OpenRectifications    int                    `json:"open_rectifications"`
	OverdueRectifications int                    `json:"overdue_rectifications"`
	PendingVerifyCount    int                    `json:"pending_verify_count"`
	Incidents90d          int                    `json:"incidents_90d"`
	TelemetryEnabled      bool                   `json:"telemetry_enabled"`
	BackupHealth          *BackupHealthSummary   `json:"backup_health,omitempty"`
	Workplaces            []WorkplaceRiskSummary `json:"workplaces"`
}

type AccessAuditMatch struct {
	BadgeHolder string `json:"badge_holder"`
	Department  string `json:"department"`
	Reason      string `json:"reason"`
}

type AccessAuditResult struct {
	TotalBadgeHolders int                `json:"total_badge_holders"`
	TotalDeparted     int                `json:"total_departed"`
	ViolationCount    int                `json:"violation_count"`
	Violations        []AccessAuditMatch `json:"violations"`
}

type MonthlyReport struct {
	Month                 string          `json:"month"`
	Version               int             `json:"version,omitempty"`
	ScopeKey              string          `json:"scope_key,omitempty"`
	Archived              bool            `json:"archived,omitempty"`
	GeneratedAt           time.Time       `json:"generated_at"`
	RollingCoveragePct    float64         `json:"rolling_coverage_pct"`
	CompletedInspections  []Inspection    `json:"completed_inspections"`
	OverdueRectifications []Rectification `json:"overdue_rectifications"`
	RecentIncidents       []Incident      `json:"recent_incidents"`
	HQEscalations         []string        `json:"hq_escalations"`
	Markdown              string          `json:"markdown"`
}

type MonthlyReportSnapshot struct {
	ID          string    `json:"id"`
	Month       string    `json:"month"`
	Version     int       `json:"version"`
	ScopeKey    string    `json:"scope_key"`
	GeneratedBy string    `json:"generated_by"`
	Title       string    `json:"title"`
	Markdown    string    `json:"markdown"`
	StatsJSON   JSONMap   `json:"stats_json"`
	CreatedAt   time.Time `json:"created_at"`
}

type Attachment struct {
	ID          string    `json:"id"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	StoragePath string    `json:"-"`
	UploadedBy  string    `json:"uploaded_by"`
	LocationID  *string   `json:"location_id,omitempty"`
	EntityType  string    `json:"entity_type,omitempty"`
	EntityID    *string   `json:"entity_id,omitempty"`
	VendorID    *string   `json:"vendor_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type AlertRulesConfig struct {
	ID              string    `json:"id"`
	DingTalkWebhook string    `json:"dingtalk_webhook"`
	DingTalkEnabled bool      `json:"dingtalk_enabled"`
	WeComWebhook    string    `json:"wecom_webhook"`
	WeComEnabled    bool      `json:"wecom_enabled"`
	FeishuWebhook   string    `json:"feishu_webhook"`
	FeishuEnabled   bool      `json:"feishu_enabled"`
	ThrottleMinutes int       `json:"throttle_minutes"`
	NotifyOnRecover bool      `json:"notify_on_recover"`
	UpdatedBy       string    `json:"updated_by"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ISPMinuteSummary struct {
	ID           int64     `json:"id"`
	LocationID   string    `json:"location_id"`
	LocationName string    `json:"location_name,omitempty"`
	CircuitID    *string   `json:"circuit_id,omitempty"`
	Target       string    `json:"target"`
	BucketMinute time.Time `json:"bucket_minute"`
	AvgLatencyMs float64   `json:"avg_latency_ms"`
	MaxLatencyMs float64   `json:"max_latency_ms"`
	JitterStdMs  float64   `json:"jitter_std_ms"`
	LossPct      float64   `json:"loss_pct"`
	IsAnomaly    bool      `json:"is_anomaly"`
	RawSamples   []any     `json:"raw_samples,omitempty"`
}

type CircuitPeak95Report struct {
	ID             string    `json:"id"`
	CircuitID      string    `json:"circuit_id"`
	CircuitCode    string    `json:"circuit_code,omitempty"`
	Carrier        string    `json:"carrier,omitempty"`
	LocationName   string    `json:"location_name,omitempty"`
	Month          string    `json:"month"`
	RawPeakMbps    float64   `json:"raw_peak_mbps"`
	Peak95Mbps     float64   `json:"peak95_mbps"`
	CommittedMbps  int       `json:"committed_mbps"`
	UtilizationPct float64   `json:"utilization_pct"`
	SampleCount    int       `json:"sample_count"`
	CalculatedAt   time.Time `json:"calculated_at"`
}

type SyncJobRun struct {
	ID                   string     `json:"id"`
	JobKey               string     `json:"job_key"`
	Source               string     `json:"source"`
	Status               string     `json:"status"` // success | partial | failed
	RecordsOK            int        `json:"records_ok"`
	RecordsFailed        int        `json:"records_failed"`
	WatermarkTs          *time.Time `json:"watermark_ts,omitempty"`
	LastSuccessWatermark *time.Time `json:"last_success_watermark,omitempty"`
	Message              string     `json:"message"`
	StartedAt            time.Time  `json:"started_at"`
	FinishedAt           *time.Time `json:"finished_at,omitempty"`
}

type MaintenanceWindow struct {
	ID         string    `json:"id"`
	LocationID *string   `json:"location_id,omitempty"`
	DeviceID   *string   `json:"device_id,omitempty"`
	Title      string    `json:"title"`
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
}

type Cable struct {
	ID              string    `json:"id"`
	Label           string    `json:"label"`
	CableType       string    `json:"cable_type"`
	Color           string    `json:"color"`
	ADeviceID       string    `json:"a_device_id"`
	ADeviceName     string    `json:"a_device_name,omitempty"`
	APortName       string    `json:"a_port_name"`
	BDeviceID       string    `json:"b_device_id"`
	BDeviceName     string    `json:"b_device_name,omitempty"`
	BPortName       string    `json:"b_port_name"`
	LengthM         *float64  `json:"length_m,omitempty"`
	VerifiedInField bool      `json:"verified_in_field"`
	Notes           string    `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
}

type PatchPort struct {
	ID            string `json:"id"`
	DeviceID      string `json:"device_id"`
	DeviceName    string `json:"device_name,omitempty"`
	PortName      string `json:"port_name"`
	Face          string `json:"face"` // front | rear
	PeerPortLabel string `json:"peer_port_label"`
	CableLabel    string `json:"cable_label"`
}

type PowerFeed struct {
	ID             string  `json:"id"`
	DeviceID       string  `json:"device_id"`
	DeviceName     string  `json:"device_name,omitempty"`
	FeedSlot       string  `json:"feed_slot"` // A | B
	UpstreamUPSID  *string `json:"upstream_ups_id,omitempty"`
	UpstreamUPS    string  `json:"upstream_ups_name,omitempty"`
	UpstreamPDUID  *string `json:"upstream_pdu_id,omitempty"`
	CircuitBreaker string  `json:"circuit_breaker"`
}

type PowerRedundancyFinding struct {
	DeviceID     string `json:"device_id"`
	DeviceName   string `json:"device_name"`
	LocationName string `json:"location_name"`
	FeedAUPS     string `json:"feed_a_ups"`
	FeedBUPS     string `json:"feed_b_ups"`
	Status       string `json:"status"` // redundant | single_feed | pseudo_redundant
	Detail       string `json:"detail"`
}

type PeripheralPrinter struct {
	ID                string    `json:"id"`
	LocationID        string    `json:"location_id"`
	LocationName      string    `json:"location_name,omitempty"`
	Name              string    `json:"name"`
	Model             string    `json:"model"`
	IPAddress         string    `json:"ip_address"`
	FaultCount30d     int       `json:"fault_count_30d"`
	JamCount30d       int       `json:"jam_count_30d"`
	OfflineMinutes30d int       `json:"offline_minutes_30d"`
	AvailabilityPct   float64   `json:"availability_pct"`
	Status            string    `json:"status"`
	LastCheckedAt     time.Time `json:"last_checked_at"`
}

type MonthlyDurationStat struct {
	Category         string `json:"category"`
	LocationName     string `json:"location_name"`
	EventCount       int    `json:"event_count"`
	TotalMinutes     int    `json:"total_minutes"`
	MaxSingleMinutes int    `json:"max_single_minutes"`
}

// BuiltinChecklistImportResult summarizes an idempotent import of starter checklist templates.
type BuiltinChecklistImportResult struct {
	InsertedCount int                 `json:"inserted_count"`
	SkippedCount  int                 `json:"skipped_count"`
	TotalBuiltin  int                 `json:"total_builtin"`
	Items         []ChecklistTemplate `json:"items"`
}
