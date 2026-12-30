import type { JSONMap } from './infra'

export interface Vendor {
  id: string
  code: string
  name: string
  service_type: string
  contact_name: string
  contact_phone: string
  sla_hours: number
  attrs: JSONMap
}

export interface Circuit {
  id: string
  location_id: string
  location_code?: string
  location_name?: string
  vendor_id?: string
  vendor_name?: string
  carrier: string
  circuit_code: string
  role: 'primary' | 'backup' | 'dedicated'
  bandwidth_mbps: number
  gateway_device_id?: string
  gateway_device_name?: string
  gateway_interface: string
  contract_expire?: string
  last_failover_sec?: number
  last_failover_tested?: string
  last_failover_imported_at?: string
  status: string
}

export interface WorkplaceZone {
  id: string
  location_id: string
  location_name?: string
  name: string
  workstation_count: number
  ups_device_id?: string
  ups_device_name?: string
  target_runtime_min: number
  actual_runtime_min?: number
}

export interface ChecklistItemSpec {
  key: string
  category: string
  title: string
  target: string
  method: string
  pass_criteria: string
  require_photo: boolean
  require_criteria?: boolean
  metric_unit?: string
}

export interface ChecklistTemplate {
  id: string
  code: string
  name: string
  category: string
  version: number
  status: 'draft' | 'approved' | 'archived'
  description: string
  items: ChecklistItemSpec[]
  created_by: string
  approved_by?: string
  approved_at?: string
}

export interface BuiltinChecklistImportResult {
  inserted_count: number
  skipped_count: number
  total_builtin: number
  items: ChecklistTemplate[]
}

export interface InspectionItem {
  id: string
  inspection_id: string
  item_key: string
  category: string
  title: string
  target: string
  method: string
  pass_criteria: string
  require_photo: boolean
  result: 'pending' | 'pass' | 'fail' | 'na'
  measured_value: string
  scanned_code: string
  notes: string
  photo_urls: string[]
}

export interface Inspection {
  id: string
  code: string
  location_id: string
  location_name?: string
  template_id: string
  template_name?: string
  inspection_type: 'spot_check' | 'acceptance' | 'recheck'
  schedule_reason: string
  status: 'scheduled' | 'in_progress' | 'completed'
  inspector: string
  scheduled_date: string
  completed_at?: string
  score_pct?: number | null
  summary: string
  pass_count?: number
  fail_count?: number
  total_count?: number
  items?: InspectionItem[]
}

export interface RectificationTransition {
  id: string
  rectification_id: string
  from_status: string
  to_status: string
  actor: string
  notes: string
  evidence_urls: string[]
  created_at: string
}

export interface Rectification {
  id: string
  code: string
  location_id: string
  location_name?: string
  inspection_id?: string
  device_id?: string
  device_name?: string
  title: string
  description: string
  impact_scope: string
  risk_level: 'low' | 'medium' | 'high' | 'critical'
  owner_name: string
  vendor_id?: string
  vendor_name?: string
  due_date: string
  is_overdue: boolean
  verify_criteria: string
  status: 'open' | 'in_progress' | 'submitted' | 'verified' | 'rejected'
  fix_notes: string
  fix_evidence_urls: string[]
  submitted_by?: string
  verified_by?: string
  verify_notes: string
  escalated_to_hq: boolean
  created_at: string
  transitions?: RectificationTransition[]
}

export interface Incident {
  id: string
  code: string
  location_id: string
  location_name?: string
  device_id?: string
  device_name?: string
  vendor_id?: string
  vendor_name?: string
  title: string
  severity: 'p1' | 'p2' | 'p3' | 'p4'
  category: string
  carrier: string
  device_model: string
  affected_workstations: number
  started_at: string
  recovered_at?: string
  downtime_minutes: number
  root_cause: string
  action_items: string
  hq_coordination_note: string
}

export interface WorkplaceRiskSummary {
  location_id: string
  primary_room_id?: string
  location_type?: string
  room_count?: number
  city_name: string
  code: string
  name: string
  risk_score: number
  risk_tier: 'critical' | 'high' | 'medium' | 'low'
  open_rectifications: number
  overdue_count: number
  incidents_90d: number
  last_inspected_date?: string
  days_since_inspect: number
  has_dual_circuits: boolean
  is_recently_renovated?: boolean
  site_event_type?: string
  rack_count: number
  device_count: number
  schedule_recommendation: string
}

export interface MonthlyReportSnapshot {
  id: string
  month: string
  version: number
  scope_key: string
  generated_by: string
  title: string
  markdown: string
  stats_json: JSONMap
  created_at: string
}

export interface InspectionPlanItem {
  id: string
  plan_id: string
  location_id: string
  site_name: string
  selection_reason: string
  risk_score: number
  inspection_id?: string
}

export interface InspectionPlan {
  id: string
  code: string
  month: string
  target_coverage_pct: number
  random_seed: number
  candidate_pool: string[]
  created_by: string
  created_at: string
  items: InspectionPlanItem[]
}

export interface BackupHealthSummary {
  last_backup_at?: string
  last_backup_by?: string
  last_backup_size_bytes?: number
  last_backup_encrypted?: boolean
  last_backup_mode?: string
  days_since_backup: number
  status: 'healthy' | 'warning' | 'overdue' | 'never'
  auto_backup_enabled: boolean
  auto_backup_interval_hours?: number
  offsite_s3_enabled?: boolean
  last_drill_at?: string
  last_drill_status?: string
}

export interface GovernanceOverview {
  total_workplaces: number
  high_risk_workplaces: number
  rolling_coverage_pct: number
  open_rectifications: number
  overdue_rectifications: number
  pending_verify_count: number
  incidents_90d: number
  telemetry_enabled: boolean
  backup_health?: BackupHealthSummary
  workplaces: WorkplaceRiskSummary[]
}

export interface AccessAuditResult {
  total_badge_holders: number
  total_departed: number
  violation_count: number
  violations: { badge_holder: string; department: string; reason: string }[]
}

export interface MonthlyReport {
  month: string
  generated_at: string
  rolling_coverage_pct: number
  completed_inspections: Inspection[]
  overdue_rectifications: Rectification[]
  recent_incidents: Incident[]
  hq_escalations: string[]
  markdown: string
}

export interface MonthlyDurationStat {
  category: string
  location_name: string
  event_count: number
  total_minutes: number
  max_single_minutes: number
}

export interface GovernanceTrendPoint {
  date: string
  compliance_pct: number | null
  sample_count?: number
  avg_risk_score: number
  open_rectifications: number
  overdue_count: number
  inspections_completed: number
  incidents_count: number
}

export interface GovernanceAnnotation {
  id: string
  date: string
  occurred_at: string
  category: 'inspection' | 'rectification' | 'incident' | 'maintenance'
  severity: 'info' | 'warning' | 'critical'
  title: string
  detail: string
  location_id?: string
  location_name?: string
  entity_id?: string
}

export interface GovernanceEscalationSummary {
  policy_enabled: boolean
  l1_overdue_days: number
  l2_overdue_days: number
  active_silence_count: number
  silenced_count: number
  l1_remind_count: number
  l2_escalate_count: number
}

export interface GovernanceAnalyticsResponse {
  window_days: number
  city: string
  trend: GovernanceTrendPoint[]
  annotations: GovernanceAnnotation[]
  compliance_spark: (number | null)[]
  overdue_spark: number[]
  incidents_spark: number[]
  risk_score_spark: number[]
  risk_distribution: Record<string, number>
  category_breakdown: Record<string, number>
  escalation_summary: GovernanceEscalationSummary
  generated_at: string
}

export interface GovernanceEscalationPolicy {
  id: string
  enabled: boolean
  l1_overdue_days: number
  l2_overdue_days: number
  l2_cc_role: string
  respect_maintenance_silence: boolean
  updated_by: string
  updated_at: string
}

export interface RectificationEscalationItem {
  rectification_id: string
  code: string
  title: string
  location_id: string
  location_name: string
  owner_name: string
  risk_level: string
  due_date: string
  overdue_days: number
  status: string
  tier: 'none' | 'L1_remind' | 'L2_escalate' | 'silenced'
  tier_label: string
  silence_title?: string
  silence_until?: string
}

export interface GovernanceSnapshot {
  id: string
  share_token: string
  title: string
  scope_city: string
  window_days: number
  created_by: string
  expires_at?: string
  payload?: {
    overview?: GovernanceOverview
    analytics?: GovernanceAnalyticsResponse
  }
  created_at: string
}

export interface ProvisioningBundle {
  schema_version: string
  pack_id?: string
  pack_name: string
  description: string
  industry?: string
  exported_at: string
  exported_by?: string
  escalation_policy?: GovernanceEscalationPolicy
  checklists: ChecklistTemplate[]
}
