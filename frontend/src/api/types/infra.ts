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

export type DeviceFormFactor = 'rack' | 'tower' | 'floor_cabinet' | 'wall_ceiling' | 'desktop'

export interface DeviceProfile {
  id: string
  slug: string
  category: string
  vendor: string
  model: string
  u_size: number
  form_factor?: DeviceFormFactor
  is_full_depth: boolean
  rated_power_w: number
  weight_kg?: number
  airflow?: 'front_to_rear' | 'rear_to_front' | 'side' | 'passive' | ''
  power_inputs?: number
  eos_date?: string | null
  eol_date?: string | null
  specs: JSONMap
  front_image_url: string
  rear_image_url: string
  port_layout: PortGroupSpec[]
  collect_template: JSONMap
  custom_schema: JSONMap
  source?: 'builtin' | 'custom' | 'netbox'
  is_customized?: boolean
  is_archived?: boolean
  updated_at?: string
  device_count?: number
  incident_count?: number
}

export interface ProfileDeviceUsage {
  id: string
  name: string
  asset_tag: string
  serial_number?: string
  mgmt_ip: string
  status: string
  room_id: string
  room_code: string
  room_name: string
  rack_id?: string
  rack_code?: string
  u_position?: number
  mount_face: string
}

export interface ProfileUConflict {
  rack_id: string
  rack_code: string
  device_id: string
  device_name: string
  u_position: number
  conflict_with: string
  reason: string
  requested_u_size: number
  rack_u_height: number
}

export interface ProfilePortSyncResult {
  profile_id: string
  device_id?: string
  devices_checked: number
  devices_updated: number
  ports_added: number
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
  form_factor?: DeviceFormFactor
  is_full_depth?: boolean
  rated_power_w?: number
  weight_kg?: number
  power_inputs?: number
  eos_date?: string | null
  eol_date?: string | null
  front_image_url?: string
  port_layout?: PortGroupSpec[]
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
  max_load_kg?: number
  pos_x: number
  pos_y: number
  pos_z: number
  rotation_deg: number
  attrs: JSONMap
  used_u?: number
  est_power_w?: number
  est_weight_kg?: number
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

export interface RoomLayoutInput {
  floorplan_cfg: JSONMap
  attrs?: JSONMap
  racks: { id: string; pos_x: number; pos_y: number; rotation_deg: number }[]
  devices: { id: string; room_pos_x: number; room_pos_y: number; version: number }[]
}
