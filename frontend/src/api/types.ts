export type JSONMap = Record<string, unknown>

export interface Location {
  id: string
  parent_id?: string
  type: 'city' | 'building' | 'floor' | 'room'
  code: string
  name: string
  geo_lat?: number
  geo_lng?: number
  floorplan_cfg: JSONMap
  attrs: JSONMap
  rack_count?: number
  device_count?: number
  alert_count?: number
  avg_temp_c?: number
  total_power_kw?: number
  children?: Location[]
}

export interface PortGroupSpec {
  group: string
  prefix: string
  start: number
  count: number
  rows: number
  port_category: string
  speed_mbps: number
}

export interface DeviceProfile {
  id: string
  slug: string
  category: string
  vendor: string
  model: string
  u_size: number
  is_full_depth: boolean
  rated_power_w: number
  specs: JSONMap
  front_image_url: string
  rear_image_url: string
  port_layout: PortGroupSpec[]
  collect_template: JSONMap
  custom_schema: JSONMap
}

export interface InterfaceItem {
  id: string
  device_id: string
  name: string
  if_index: number
  port_category: string
  speed_mbps: number
  admin_status: string
  oper_status: string
  mac_address: string
  ip_addresses: string[]
  vlan_info: JSONMap
  description: string
  peer_interface_id?: string
  peer_label: string
  peer_device_id?: string
  peer_device_name?: string
  peer_device_ip?: string
  peer_device_model?: string
  peer_port_name?: string
  cable_type: string
  cable_color: string
  attrs: JSONMap
  in_bps?: number
  out_bps?: number
  optical_rx_dbm?: number
}

export interface Device {
  id: string
  room_id: string
  rack_id?: string
  u_position?: number
  mount_face: string
  room_pos_x: number
  room_pos_y: number
  profile_id: string
  profile_slug?: string
  category?: string
  vendor?: string
  model?: string
  u_size?: number
  rated_power_w?: number
  front_image_url?: string
  name: string
  asset_tag: string
  serial_number: string
  mgmt_ip: string
  protocol_cfg: JSONMap
  status: 'online' | 'warning' | 'critical' | 'offline' | 'maintenance' | 'unknown'
  version: number
  attrs: JSONMap
  profile?: DeviceProfile
  interfaces?: InterfaceItem[]
  updated_at: string
}

export interface Rack {
  id: string
  room_id: string
  code: string
  name: string
  u_height: number
  width_mm: number
  depth_mm: number
  rated_power_w: number
  pos_x: number
  pos_y: number
  pos_z: number
  rotation_deg: number
  attrs: JSONMap
  used_u?: number
  est_power_w?: number
  device_count?: number
  devices?: Device[]
}

export interface EventItem {
  id: number
  occurred_at: string
  resolved_at?: string
  location_id?: string
  device_id?: string
  device_name?: string
  interface_id?: string
  if_name?: string
  event_type: string
  severity: 'info' | 'warning' | 'critical'
  source: string
  summary: string
  detail: JSONMap
  acked_by?: string
  acked_at?: string
  dedup_key?: string
  hit_count?: number
  suppressed?: boolean
}

export interface ConfigSnapshot {
  id: string
  device_id: string
  version_ref: string
  captured_at: string
  source: string
  checksum: string
  content: string
  diff_summary: string
}

export interface Collector {
  id: string
  location_id: string
  code: string
  name: string
  mode: string
  ha_role: 'primary' | 'standby'
  status: string
  version: string
  last_heartbeat: string
  config_hash: string
}

export interface ClusterNode {
  node_id: string
  advertise_url: string
  role: 'leader' | 'follower'
  status: 'healthy' | 'degraded' | 'unreachable'
  version: string
  started_at: string
  last_heartbeat: string
  pg_ok: boolean
  vm_ok: boolean
  nats_ok: boolean
  goroutines: number
  mem_alloc_mb: number
}

export interface PeerCheck {
  from_node: string
  to_node: string
  status: 'healthy' | 'degraded' | 'unreachable'
  rtt_ms: number
  clock_skew_ms: number
  fail_streak: number
  error_message: string
  checked_at: string
}

export interface ClusterLease {
  lease_key: string
  holder_node_id: string
  acquired_at: string
  expires_at: string
  term: number
}

export interface ClusterStatus {
  self_node_id: string
  leader_node: string
  quorum_ok: boolean
  nodes: ClusterNode[]
  peer_checks: PeerCheck[]
  leases: ClusterLease[]
}

export interface TimePoint {
  ts: number
  value: number
}

export interface TelemetrySeries {
  name: string
  unit: string
  points: TimePoint[]
}

export interface DashboardSummary {
  city_count: number
  room_count: number
  rack_count: number
  total_devices: number
  online_devices: number
  total_interfaces: number
  active_alerts: number
  critical_alerts: number
  water_leak_alerts: number
  total_throughput_gbps: number
  total_power_kw: number
  rated_power_kw: number
  avg_ups_load_pct: number
  avg_ups_battery_pct: number
  avg_temp_c: number
  avg_humi_pct: number
  used_u: number
  total_u: number
  collector_online: number
  collector_total: number
  cluster_healthy: number
  cluster_total: number
  served_by_node: string
  rooms: Location[]
  recent_events: EventItem[]
  traffic_series: TelemetrySeries[]
}

export interface AuthUser {
  id: string
  username: string
  display_name: string
  role: 'admin' | 'reviewer' | 'site_owner' | 'vendor' | 'viewer'
  vendor_id?: string
  site_scopes?: string[]
  notify_phone?: string
}

export interface UserAccount extends AuthUser {
  is_active: boolean
  created_at: string
}

export interface AuditLogItem {
  id: number
  occurred_at: string
  actor: string
  action: string
  entity_type: string
  entity_id: string
  diff: JSONMap
}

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
  score_pct?: number
  summary: string
  pass_count?: number
  fail_count?: number
  total_count?: number
  items?: InspectionItem[]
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

export interface GovernanceOverview {
  total_workplaces: number
  high_risk_workplaces: number
  rolling_coverage_pct: number
  open_rectifications: number
  overdue_rectifications: number
  pending_verify_count: number
  incidents_90d: number
  telemetry_enabled: boolean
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

export interface RoomPowerFeed {
  id: string
  device_id: string
  device_name: string
  feed_slot: 'A' | 'B'
  upstream_ups_id?: string
  upstream_ups?: string
  upstream_pdu_id?: string
  circuit_breaker: string
}

export interface RoomViewPayload {
  room_id: string
  racks: Rack[]
  sensors: Device[]
  unracked?: Device[]
  power_feeds?: RoomPowerFeed[]
  temp_by_dev: Record<string, number>
  humi_by_dev: Record<string, number>
  leak_by_dev: Record<string, number>
  power_by_dev: Record<string, number>
  served_by: string
}

export interface DeviceViewPayload {
  device: Device
  configs: ConfigSnapshot[]
  events: EventItem[]
  stack_members?: Device[]
  served_by: string
}

export interface AlertRulesConfig {
  id: string
  dingtalk_webhook: string
  dingtalk_enabled: boolean
  wecom_webhook: string
  wecom_enabled: boolean
  feishu_webhook: string
  feishu_enabled: boolean
  throttle_minutes: number
  notify_on_recover: boolean
  updated_by: string
  updated_at: string
}

export interface NotificationChannelResult {
  channel: 'dingtalk' | 'wecom' | 'feishu' | string
  sent: boolean
  error?: string
}

export interface NotificationDispatchReport {
  total_sent: number
  results: NotificationChannelResult[]
}

export interface ISPMinuteSummary {
  id: number
  location_id: string
  location_name?: string
  circuit_id?: string
  target: string
  bucket_minute: string
  avg_latency_ms: number
  max_latency_ms: number
  jitter_std_ms: number
  loss_pct: number
  is_anomaly: boolean
  raw_samples?: Record<string, unknown>[]
}

export interface CircuitPeak95Report {
  id: string
  circuit_id: string
  circuit_code?: string
  carrier?: string
  location_name?: string
  month: string
  raw_peak_mbps: number
  peak95_mbps: number
  committed_mbps: number
  utilization_pct: number
  sample_count: number
  calculated_at: string
}

export interface SyncJobRun {
  id: string
  job_key: string
  source: string
  status: 'success' | 'partial' | 'failed'
  records_ok: number
  records_failed: number
  watermark_ts?: string
  last_success_watermark?: string
  message: string
  started_at: string
  finished_at?: string
}

export interface MaintenanceWindow {
  id: string
  location_id?: string
  device_id?: string
  title: string
  start_at: string
  end_at: string
  created_by: string
  created_at: string
}

export interface Cable {
  id: string
  label: string
  cable_type: 'cat6a' | 'fiber_sm' | 'fiber_mm' | 'power_ac' | 'dac'
  color: string
  a_device_id: string
  a_device_name?: string
  a_port_name: string
  b_device_id: string
  b_device_name?: string
  b_port_name: string
  length_m?: number
  verified_in_field: boolean
  notes: string
}

export interface PatchPort {
  id: string
  device_id: string
  device_name?: string
  port_name: string
  face: 'front' | 'rear'
  peer_port_label: string
  cable_label: string
}

export interface PowerRedundancyFinding {
  device_id: string
  device_name: string
  location_name: string
  feed_a_ups: string
  feed_b_ups: string
  status: 'redundant' | 'single_feed' | 'pseudo_redundant'
  detail: string
}

export interface PeripheralPrinter {
  id: string
  location_id: string
  location_name?: string
  name: string
  model: string
  ip_address: string
  fault_count_30d: number
  jam_count_30d: number
  offline_minutes_30d: number
  availability_pct: number
  status: 'online' | 'warning' | 'offline'
  last_checked_at: string
}

export interface MonthlyDurationStat {
  category: string
  location_name: string
  event_count: number
  total_minutes: number
  max_single_minutes: number
}

export interface KnowledgeQA {
  id: string
  code: string
  category: string
  question: string
  answer_md: string
  tags: string[]
  device_model: string
  carrier: string
  source_incident_id?: string
  wiki_url: string
  created_by: string
  updated_by: string
  created_at: string
  updated_at: string
}

export interface WikiSyncConfig {
  provider: string
  base_url: string
  space_key: string
  api_token?: string
  auto_sync_on_close: boolean
  enabled: boolean
  updated_by?: string
  updated_at?: string
}

export interface WikiSyncPage {
  doc_key: string
  section: string
  title: string
  content_hash: string
  current_version?: number
  manual_override?: boolean
  markdown: string
  external_url: string
  last_synced_at: string
  synced_by: string
}

export interface WikiPageVersion {
  id: string
  doc_key: string
  version: number
  section: string
  title: string
  content_hash: string
  markdown: string
  synced_by: string
  change_summary: string
  created_at: string
}

export interface WikiSyncRun {
  id: string
  provider: string
  trigger_mode: string
  pages_total: number
  pages_updated: number
  pages_skipped: number
  status: string
  summary: string
  triggered_by: string
  created_at: string
}

export interface WikiOverviewPayload {
  pages: WikiSyncPage[]
  qas: KnowledgeQA[]
  runs: WikiSyncRun[]
}

export interface BackupRestoreResult {
  schema_version: string
  restored_at: string
  restored_by: string
  imported_rows: Record<string, number>
  total_applied: number
}

export interface TelemetryRuntimeStatus {
  telemetry_enabled: boolean
  tsdb_mode: 'embedded_tstorage' | 'external_vm' | 'disabled'
  tsdb_series_count: number
  tsdb_disk_bytes?: number
  tsdb_retention_days?: number
  pubsub_mode: 'local_bus' | 'external_nats' | 'disabled'
  poller?: {
    enabled: boolean
    interval_sec: number
    worker_count: number
    trap_addr: string
    cycles_total: number
    samples_written: number
    traps_received: number
    last_cycle_ms?: number
    cooldown_devices?: number
    last_cycle_at?: string
  } | null
  batch_ingestor?: {
    queued_events: number
    flushed_events: number
    deduped_in_batch: number
    dropped_overload: number
    flushed_isp: number
    max_pool_conns: number
  } | null
  served_by: string
}

// --- Grafana-Inspired Analytics, Escalations, Snapshots & Provisioning ---

export interface GovernanceTrendPoint {
  date: string
  compliance_pct: number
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
  compliance_spark: number[]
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
