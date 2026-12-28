package domain

import "time"

// GovernanceTrendPoint represents a single bucket on the governance compliance & risk time-series chart.
type GovernanceTrendPoint struct {
	Date                 string   `json:"date"`
	SampleCount          int      `json:"sample_count"`
	CompliancePct        *float64 `json:"compliance_pct"`
	AvgRiskScore         float64  `json:"avg_risk_score"`
	OpenRectifications   int      `json:"open_rectifications"`
	OverdueCount         int      `json:"overdue_count"`
	InspectionsCompleted int      `json:"inspections_completed"`
	IncidentsCount       int      `json:"incidents_count"`
}

// GovernanceAnnotation represents a Grafana-style vertical timeline annotation overlaid on trend charts.
type GovernanceAnnotation struct {
	ID           string `json:"id"`
	Date         string `json:"date"` // YYYY-MM-DD bucket matching trend axis
	OccurredAt   string `json:"occurred_at"`
	Category     string `json:"category"` // inspection | rectification | incident | maintenance
	Severity     string `json:"severity"` // info | warning | critical
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	LocationID   string `json:"location_id,omitempty"`
	LocationName string `json:"location_name,omitempty"`
	EntityID     string `json:"entity_id,omitempty"`
}

// GovernanceEscalationSummary aggregates silence-aware escalation tiers for the overview banner.
type GovernanceEscalationSummary struct {
	PolicyEnabled      bool `json:"policy_enabled"`
	L1OverdueDays      int  `json:"l1_overdue_days"`
	L2OverdueDays      int  `json:"l2_overdue_days"`
	ActiveSilenceCount int  `json:"active_silence_count"`
	SilencedCount      int  `json:"silenced_count"`
	L1RemindCount      int  `json:"l1_remind_count"`
	L2EscalateCount    int  `json:"l2_escalate_count"`
}

// GovernanceAnalyticsResponse powers the Grafana-inspired Governance Overview visualizations.
type GovernanceAnalyticsResponse struct {
	WindowDays        int                         `json:"window_days"`
	City              string                      `json:"city"`
	Trend             []GovernanceTrendPoint      `json:"trend"`
	Annotations       []GovernanceAnnotation      `json:"annotations"`
	ComplianceSpark   []*float64                  `json:"compliance_spark"`
	OverdueSpark      []float64                   `json:"overdue_spark"`
	IncidentsSpark    []float64                   `json:"incidents_spark"`
	RiskScoreSpark    []float64                   `json:"risk_score_spark"`
	RiskDistribution  map[string]int              `json:"risk_distribution"`
	CategoryBreakdown map[string]int              `json:"category_breakdown"`
	EscalationSummary GovernanceEscalationSummary `json:"escalation_summary"`
	GeneratedAt       time.Time                   `json:"generated_at"`
}

// GovernanceEscalationPolicy controls silence-aware overdue rectification escalation tiers.
type GovernanceEscalationPolicy struct {
	ID                        string    `json:"id"`
	Enabled                   bool      `json:"enabled"`
	L1OverdueDays             int       `json:"l1_overdue_days"`
	L2OverdueDays             int       `json:"l2_overdue_days"`
	L2CCRole                  string    `json:"l2_cc_role"`
	RespectMaintenanceSilence bool      `json:"respect_maintenance_silence"`
	UpdatedBy                 string    `json:"updated_by"`
	UpdatedAt                 time.Time `json:"updated_at"`
}

// RectificationEscalationItem captures the live escalation/silence evaluation of a rectification.
type RectificationEscalationItem struct {
	RectificationID string `json:"rectification_id"`
	Code            string `json:"code"`
	Title           string `json:"title"`
	LocationID      string `json:"location_id"`
	LocationName    string `json:"location_name"`
	OwnerName       string `json:"owner_name"`
	RiskLevel       string `json:"risk_level"`
	DueDate         string `json:"due_date"`
	OverdueDays     int    `json:"overdue_days"`
	Status          string `json:"status"`
	Tier            string `json:"tier"` // none | L1_remind | L2_escalate | silenced
	TierLabel       string `json:"tier_label"`
	SilenceTitle    string `json:"silence_title,omitempty"`
	SilenceUntil    string `json:"silence_until,omitempty"`
}

// GovernanceSnapshot stores a frozen read-only point-in-time snapshot of governance state.
type GovernanceSnapshot struct {
	ID         string     `json:"id"`
	ShareToken string     `json:"share_token"`
	Title      string     `json:"title"`
	ScopeCity  string     `json:"scope_city"`
	WindowDays int        `json:"window_days"`
	CreatedBy  string     `json:"created_by"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	Payload    JSONMap    `json:"payload,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// ProvisioningBundle is a Grafana-style declarative JSON pack for checklists & governance policies.
type ProvisioningBundle struct {
	SchemaVersion    string                      `json:"schema_version"`
	PackID           string                      `json:"pack_id,omitempty"`
	PackName         string                      `json:"pack_name"`
	Description      string                      `json:"description"`
	Industry         string                      `json:"industry,omitempty"`
	ExportedAt       time.Time                   `json:"exported_at"`
	ExportedBy       string                      `json:"exported_by,omitempty"`
	EscalationPolicy *GovernanceEscalationPolicy `json:"escalation_policy,omitempty"`
	Checklists       []ChecklistTemplate         `json:"checklists"`
}
