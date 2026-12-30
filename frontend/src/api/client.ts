import type {
  RoomLayoutInput,
  AccessAuditResult,
  AlertRulesConfig,
  AuditLogItem,
  APIToken,
  APITokenCreateResult,
  AuthUser,
  BackupHealthSummary,
  BackupRestoreResult,
  BackupRun,
  BackupVerifyResult,
  BuiltinChecklistImportResult,
  Cable,
  ChecklistTemplate,
  Circuit,
  CircuitPeak95Report,
  ClusterStatus,
  Collector,
  ConfigSnapshot,
  DashboardSummary,
  Device,
  DeviceProfile,
  DeviceViewPayload,
  EventItem,
  GovernanceAnalyticsResponse,
  GovernanceEscalationPolicy,
  GovernanceEscalationSummary,
  GovernanceOverview,
  GovernanceSnapshot,
  ISPMinuteSummary,
  Incident,
  Inspection,
  InspectionPlan,
  JSONMap,
  KnowledgeQA,
  Location,
  MaintenanceWindow,
  MonthlyDurationStat,
  MonthlyReport,
  MonthlyReportSnapshot,
  NotificationDelivery,
  NotificationDispatchReport,
  PatchPort,
  PeripheralPrinter,
  PowerRedundancyFinding,
  ProfileDeviceUsage,
  ProfilePortSyncResult,
  ProfileUConflict,
  ProvisioningBundle,
  Rack,
  Rectification,
  RectificationEscalationItem,
  RoomViewPayload,
  SSOProviderConfig,
  SSOProviderInfo,
  SyncJobRun,
  TelemetryRuntimeStatus,
  TelemetrySeries,
  UserAccount,
  Vendor,
  WikiOverviewPayload,
  WikiPageVersion,
  WikiSyncConfig,
  WikiSyncPage,
  WikiSyncRun,
  WorkplaceZone,
} from './types'

export class AuthError extends Error {
  constructor(msg: string) {
    super(msg)
    this.name = 'AuthError'
  }
}

export class ApiHttpError extends Error {
  status: number
  payload?: { error?: string; conflicts?: ProfileUConflict[]; [key: string]: unknown }
  constructor(status: number, message: string, payload?: { error?: string; conflicts?: ProfileUConflict[]; [key: string]: unknown }) {
    super(message)
    this.name = 'ApiHttpError'
    this.status = status
    this.payload = payload
  }
}

export interface DeviceImportRowError {
  line: number
  name?: string
  error: string
}

export interface DeviceImportResult {
  dry_run: boolean
  total: number
  valid: number
  created: number
  failed: number
  errors: DeviceImportRowError[]
}

export interface SearchHit {
  kind: 'room' | 'device' | 'rectification' | 'circuit' | 'incident' | 'wiki'
  id: string
  title: string
  subtitle: string
  badge: string
  location_id?: string
  status?: string
}

export interface GlobalSearchResult {
  query: string
  rooms: SearchHit[]
  devices: SearchHit[]
  rectifications: SearchHit[]
  circuits: SearchHit[]
  incidents: SearchHit[]
  wiki_pages: SearchHit[]
  total: number
}

export interface BatchRectificationItemResult {
  id: string
  code?: string
  ok: boolean
  status?: string
  error?: string
}

export interface BatchRectificationResult {
  action: 'verify_approve' | 'remind'
  total: number
  succeeded: number
  skipped: number
  notification_sent: boolean
  notification_detail?: string
  results: BatchRectificationItemResult[]
}

export interface SecurityCheckItem {
  key: string
  label: string
  status: 'pass' | 'warn'
  detail: string
}

export interface SystemDiagnosticsReport {
  generated_at: string
  runtime: {
    go_version: string
    uptime_seconds: number
    goroutines: number
    heap_alloc_mb: number
    sys_mem_mb: number
    env: string
    telemetry: boolean
    simulator: boolean
    locked_accounts: number
  }
  database: {
    version: string
    database_bytes: number
    pool: {
      max_conns: number
      total_conns: number
      acquired_conns: number
      idle_conns: number
    }
    table_counts: Record<string, number>
    active_api_tokens: number
    active_users: number
    attachment_db_rows: number
  }
  storage: {
    upload_dir: string
    total_files: number
    total_bytes: number
    referenced_files: number
    orphan_files: number
    orphan_bytes: number
    reclaimable_files: number
    reclaimable_bytes: number
    min_age_hours_default: number
  }
  security_checks: SecurityCheckItem[]
}

export interface OrphanAttachmentCleanupResult {
  dry_run: boolean
  min_age_hours: number
  scanned_files: number
  orphan_files: number
  matched_files: number
  deleted_count: number
  failed_count: number
  freed_bytes: number
  sample_deleted: string[]
}

export interface FreeUBlock {
  start_u: number
  end_u: number
  size_u: number
}

export interface RackCapacityItem {
  rack_id: string
  rack_code: string
  rack_name: string
  room_id: string
  room_name: string
  u_height: number
  used_u: number
  free_u: number
  u_utilization_pct: number
  max_contiguous_free_u: number
  front_max_contiguous_u: number
  rear_max_contiguous_u: number
  free_blocks: FreeUBlock[]
  rated_power_w: number
  used_power_w: number
  free_power_w: number
  power_utilization_pct: number
  max_load_kg?: number
  used_weight_kg?: number
  free_weight_kg?: number
  weight_utilization_pct?: number
  device_count: number
  risk_level: 'healthy' | 'warning' | 'critical'
  risk_reasons?: string[]
}

export interface RoomCapacitySummary {
  room_id: string
  room_code: string
  room_name: string
  rack_count: number
  total_u: number
  used_u: number
  free_u: number
  u_utilization_pct: number
  rated_power_w: number
  used_power_w: number
  free_power_w: number
  power_utilization_pct: number
  total_max_load_kg?: number
  used_weight_kg?: number
  free_weight_kg?: number
  weight_utilization_pct?: number
  floor_device_count?: number
  floor_weight_kg?: number
  critical_racks: number
  warning_racks: number
}

export interface CapacitySummaryResponse {
  totals: {
    room_count: number
    rack_count: number
    total_u: number
    used_u: number
    free_u: number
    u_utilization_pct: number
    rated_power_w: number
    used_power_w: number
    free_power_w: number
    power_utilization_pct: number
    max_load_kg?: number
    used_weight_kg?: number
    free_weight_kg?: number
    weight_utilization_pct?: number
    floor_device_count?: number
    floor_weight_kg?: number
    critical_racks: number
    warning_racks: number
  }
  rooms: RoomCapacitySummary[]
  racks: RackCapacityItem[]
}

export interface RackPlacementRecommendation {
  rack_id: string
  rack_code: string
  rack_name: string
  room_id: string
  room_name: string
  suggested_start_u: number
  suggested_end_u: number
  block_size_u: number
  projected_u_pct: number
  projected_power_pct: number
  remaining_power_after_w: number
  projected_weight_pct?: number
  remaining_weight_after_kg?: number
  score: number
  reason: string
}

export interface CapacityRecommendResponse {
  request: {
    u_height: number
    power_w: number
    weight_kg?: number
    mount_face: 'front' | 'rear'
    full_depth: boolean
    room_id?: string
  }
  matched_count: number
  recommendations: RackPlacementRecommendation[]
}

export type CheckInCondition = 'ok' | 'warning' | 'mismatch' | 'missing'

export interface DeviceTimelineEvent {
  id: string
  kind: 'audit' | 'checkin' | 'rectification' | 'incident' | 'config' | 'event'
  severity: 'info' | 'warning' | 'critical' | 'success'
  title: string
  detail?: string
  actor?: string
  ref_code?: string
  status?: string
  occurred_at: string
  meta?: Record<string, unknown>
}

export interface RackCheckInRecord {
  id: string
  rack_id: string
  actor: string
  condition: CheckInCondition
  note?: string
  source?: string
  occurred_at: string
}

export interface LinkTraceHop {
  hop: number
  device_id: string
  device_name: string
  device_category: string
  room_id: string
  rack_code?: string
  interface_id: string
  interface_name: string
  port_category: string
  speed_mbps: number
  oper_status: string
  peer_label?: string
  cable_type?: string
  cable_color?: string
  is_passive: boolean
  step_kind: 'origin' | 'cable' | 'passive_pass_through' | 'terminal'
}

export interface LinkTraceResult {
  origin_interface_id: string
  complete: boolean
  loop_detected: boolean
  passive_hops: number
  total_hops: number
  summary: string
  hops: LinkTraceHop[]
}

let unauthorizedHandler: ((path: string) => void) | null = null

export function setUnauthorizedHandler(fn: ((path: string) => void) | null) {
  unauthorizedHandler = fn
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(path, {
    ...init,
    credentials: 'include', // HttpOnly session cookie (no localStorage token XSS risk)
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers as Record<string, string> | undefined),
    },
  })
  if (resp.status === 401) {
    if (unauthorizedHandler && !path.startsWith('/api/v1/auth/login') && !path.startsWith('/api/v1/auth/me')) {
      unauthorizedHandler(path)
    }
    throw new AuthError('unauthorized')
  }
  if (!resp.ok) {
    const errText = await resp.text()
    try {
      const parsed = JSON.parse(errText) as { error?: string; conflicts?: ProfileUConflict[]; [key: string]: unknown }
      throw new ApiHttpError(resp.status, parsed.error || errText || `HTTP ${resp.status}`, parsed)
    } catch (e) {
      if (e instanceof ApiHttpError) throw e
      throw new ApiHttpError(resp.status, errText || `HTTP ${resp.status}`)
    }
  }
  return (await resp.json()) as T
}

export const api = {
  login: (username: string, password: string) =>
    request<{ user: AuthUser; simulator_enabled: boolean; telemetry_enabled: boolean; demo_no_auth?: boolean }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),

  logout: () => request<{ status: string }>('/api/v1/auth/logout', { method: 'POST' }),

  me: () => request<{ user: AuthUser; simulator_enabled: boolean; telemetry_enabled: boolean; demo_no_auth?: boolean }>('/api/v1/auth/me'),

  wsTicket: () => request<{ ticket: string }>('/api/v1/auth/ws-ticket', { method: 'POST' }),

  // Single-request BFF view endpoints
  overviewView: () => request<DashboardSummary>('/api/v1/views/overview'),

  roomView: (roomId: string) => request<RoomViewPayload>(`/api/v1/views/room/${encodeURIComponent(roomId)}`),

  deviceView: (deviceId: string) => request<DeviceViewPayload>(`/api/v1/views/device/${encodeURIComponent(deviceId)}`),

  locationsTree: () => request<{ tree: Location[]; rooms: Location[] }>('/api/v1/locations/tree'),

  racks: (roomId?: string) =>
    request<{ items: Rack[] }>(`/api/v1/racks${roomId ? `?room_id=${encodeURIComponent(roomId)}` : ''}`),

  devices: (roomId?: string, rackId?: string) => {
    const params = new URLSearchParams()
    if (roomId) params.set('room_id', roomId)
    if (rackId) params.set('rack_id', rackId)
    const qs = params.toString()
    return request<{ items: Device[] }>(`/api/v1/devices${qs ? `?${qs}` : ''}`)
  },

  createLocation: (body: { parent_id?: string; type: 'city' | 'building' | 'floor' | 'room'; code: string; name: string; floorplan_cfg?: JSONMap; attrs?: JSONMap }) =>
    request<Location>('/api/v1/locations', { method: 'POST', body: JSON.stringify(body) }),

  saveRoomLayout: (id: string, body: RoomLayoutInput) =>
    request<{ status: string }>(`/api/v1/locations/${id}/layout`, { method: 'PUT', body: JSON.stringify(body) }),
  updateLocation: (id: string, body: { code?: string; name?: string; floorplan_cfg?: JSONMap; attrs?: JSONMap }) =>
    request<{ status: string }>(`/api/v1/locations/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),

  createRack: (body: { room_id: string; code: string; name: string; u_height: number; width_mm?: number; depth_mm?: number; rated_power_w: number; max_load_kg?: number; pos_x?: number; pos_y?: number; pos_z?: number; rotation_deg?: number; attrs?: JSONMap }) =>
    request<Rack>('/api/v1/racks', { method: 'POST', body: JSON.stringify(body) }),

  updateRack: (id: string, body: { code?: string; name?: string; u_height?: number; rated_power_w?: number; max_load_kg?: number; pos_x?: number; pos_y?: number; pos_z?: number; rotation_deg?: number; attrs?: JSONMap }) =>
    request<{ status: string }>(`/api/v1/racks/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),

  deleteRack: (id: string) =>
    request<{ status: string }>(`/api/v1/racks/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  createDevice: (body: {
    room_id: string
    rack_id?: string
    u_position?: number
    mount_face?: string
    profile_id: string
    name: string
    asset_tag?: string
    serial_number?: string
    mgmt_ip?: string
    status?: string
    attrs?: JSONMap
  }) => request<Device>('/api/v1/devices', { method: 'POST', body: JSON.stringify(body) }),

  updateDevice: (
    id: string,
    body: {
      rack_id?: string
      name?: string
      asset_tag?: string
      serial_number?: string
      mgmt_ip?: string
      u_position?: number
      mount_face?: string
      room_pos_x?: number
      room_pos_y?: number
      status?: string
      attrs?: JSONMap
      version?: number
    },
  ) =>
    request<Device>(`/api/v1/devices/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),

  deleteDevice: (id: string) =>
    request<{ status: string }>(`/api/v1/devices/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  deviceConfigs: (id: string) => request<{ items: ConfigSnapshot[] }>(`/api/v1/devices/${encodeURIComponent(id)}/configs`),

  deviceTelegrafConfig: (id: string) =>
    request<{ telegraf_toml: string }>(`/api/v1/devices/${encodeURIComponent(id)}/telegraf-config`),

  updateInterface: (
    id: string,
    body: { description?: string; peer_label?: string; admin_status?: string; attrs?: JSONMap },
  ) =>
    request<{ status: string }>(`/api/v1/interfaces/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),

  interfaceTelemetry: (id: string, minutes = 45, step = 60) =>
    request<{ granularity_sec?: number; minutes?: number; series: TelemetrySeries[]; events: EventItem[] }>(
      `/api/v1/interfaces/${encodeURIComponent(id)}/telemetry?minutes=${minutes}&step=${step}`,
    ),

  events: (severity?: string, limit = 60) => {
    const params = new URLSearchParams({ limit: String(limit) })
    if (severity) params.set('severity', severity)
    return request<{ items: EventItem[] }>(`/api/v1/events?${params.toString()}`)
  },

  ackEvent: (id: number) => request<{ status: string }>(`/api/v1/events/${id}/ack`, { method: 'POST' }),

  resolveEvent: (id: number) => request<{ status: string }>(`/api/v1/events/${id}/resolve`, { method: 'POST' }),

  profiles: () => request<{ items: DeviceProfile[] }>('/api/v1/profiles'),

  profile: (id: string) => request<DeviceProfile>(`/api/v1/profiles/${encodeURIComponent(id)}`),

  profileDevices: (id: string) =>
    request<{ profile_id: string; total: number; items: ProfileDeviceUsage[] }>(
      `/api/v1/profiles/${encodeURIComponent(id)}/devices`,
    ),

  createProfile: (body: Partial<DeviceProfile>) =>
    request<DeviceProfile>('/api/v1/profiles', {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  updateDeviceProfile: (id: string, body: Partial<DeviceProfile>) =>
    request<DeviceProfile>(`/api/v1/profiles/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),

  cloneProfile: (id: string, body?: { slug?: string; vendor?: string; model?: string }) =>
    request<DeviceProfile>(`/api/v1/profiles/${encodeURIComponent(id)}/clone`, {
      method: 'POST',
      body: JSON.stringify(body || {}),
    }),

  resetProfileDefault: (id: string) =>
    request<DeviceProfile>(`/api/v1/profiles/${encodeURIComponent(id)}/reset-default`, {
      method: 'POST',
    }),

  archiveProfile: (id: string, archived: boolean) =>
    request<DeviceProfile>(`/api/v1/profiles/${encodeURIComponent(id)}/archive`, {
      method: 'POST',
      body: JSON.stringify({ archived }),
    }),

  deleteProfile: (id: string) =>
    request<{ deleted: boolean; id: string }>(`/api/v1/profiles/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  syncProfilePorts: (id: string) =>
    request<ProfilePortSyncResult>(`/api/v1/profiles/${encodeURIComponent(id)}/sync-ports`, {
      method: 'POST',
    }),

  syncDevicePorts: (deviceId: string) =>
    request<ProfilePortSyncResult>(`/api/v1/devices/${encodeURIComponent(deviceId)}/sync-ports`, {
      method: 'POST',
    }),

  exportProfileYaml: (id: string) =>
    request<{ slug: string; yaml: string }>(`/api/v1/profiles/${encodeURIComponent(id)}/export-yaml?format=json`),

  importProfileYaml: (yaml_text: string, preview = false) =>
    request<{ slug: string; created?: boolean; profile: DeviceProfile; yaml: string }>('/api/v1/profiles/import-yaml', {
      method: 'POST',
      body: JSON.stringify({ yaml_text, preview }),
    }),

  collectors: () => request<{ items: Collector[] }>('/api/v1/collectors'),

  clusterStatus: () => request<ClusterStatus>('/api/v1/cluster/status'),

  triggerDrill: (kind: 'water_leak' | 'link_flap' | 'ups_battery' | 'traffic_spike' | 'reset') =>
    request<{ event?: EventItem; served_by: string }>('/api/v1/simulator/drill', {
      method: 'POST',
      body: JSON.stringify({ kind }),
    }),

  // --- Governance Workflow APIs ---
  govOverview: () => request<GovernanceOverview>('/api/v1/governance/overview'),
  vendors: () => request<{ items: Vendor[] }>('/api/v1/governance/vendors'),
  createVendor: (body: Partial<Vendor>) =>
    request<Vendor>('/api/v1/governance/vendors', { method: 'POST', body: JSON.stringify(body) }),
  circuits: (locationId?: string) =>
    request<{ items: Circuit[] }>(`/api/v1/governance/circuits${locationId ? `?location_id=${encodeURIComponent(locationId)}` : ''}`),
  createCircuit: (body: Partial<Circuit>) =>
    request<Circuit>('/api/v1/governance/circuits', { method: 'POST', body: JSON.stringify(body) }),
  zones: (locationId?: string) =>
    request<{ items: WorkplaceZone[] }>(`/api/v1/governance/zones${locationId ? `?location_id=${encodeURIComponent(locationId)}` : ''}`),
  createZone: (body: Partial<WorkplaceZone>) =>
    request<WorkplaceZone>('/api/v1/governance/zones', { method: 'POST', body: JSON.stringify(body) }),
  importCircuitsCSV: (csv_text: string) =>
    request<{ applied: number; warnings?: string[] }>('/api/v1/governance/adapters/circuits-import', {
      method: 'POST',
      body: JSON.stringify({ csv_text }),
    }),
  ingestExternalIncident: (body: {
    source?: string
    location_code?: string
    location_id?: string
    title: string
    severity: string
    category: string
    carrier?: string
    device_model?: string
    affected_workstations?: number
    downtime_minutes?: number
    root_cause?: string
    action_items?: string
  }) =>
    request<Incident>('/api/v1/governance/adapters/external-incident', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  checklists: () => request<{ items: ChecklistTemplate[] }>('/api/v1/governance/checklists'),
  createChecklist: (body: Partial<ChecklistTemplate>) =>
    request<ChecklistTemplate>('/api/v1/governance/checklists', { method: 'POST', body: JSON.stringify(body) }),
  updateChecklist: (id: string, body: Partial<ChecklistTemplate>) =>
    request<ChecklistTemplate>(`/api/v1/governance/checklists/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  cloneChecklist: (id: string, body?: { mode?: 'new_version' | 'copy'; code?: string; name?: string }) =>
    request<ChecklistTemplate>(`/api/v1/governance/checklists/${encodeURIComponent(id)}/clone`, {
      method: 'POST',
      body: JSON.stringify(body ?? { mode: 'new_version' }),
    }),
  archiveChecklist: (id: string, archived: boolean) =>
    request<ChecklistTemplate>(`/api/v1/governance/checklists/${encodeURIComponent(id)}/archive`, {
      method: 'POST',
      body: JSON.stringify({ archived }),
    }),
  deleteChecklist: (id: string) =>
    request<{ ok: boolean; deleted_id: string }>(`/api/v1/governance/checklists/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  approveChecklist: (id: string) =>
    request<{ status: string }>(`/api/v1/governance/checklists/${encodeURIComponent(id)}/approve`, { method: 'POST' }),
  importBuiltinChecklists: () =>
    request<BuiltinChecklistImportResult>('/api/v1/governance/checklists/import-builtin', { method: 'POST' }),
  inspections: (locationId?: string) =>
    request<{ items: Inspection[] }>(`/api/v1/governance/inspections${locationId ? `?location_id=${encodeURIComponent(locationId)}` : ''}`),
  inspectionDetail: (id: string) => request<Inspection>(`/api/v1/governance/inspections/${encodeURIComponent(id)}`),
  createInspection: (body: { location_id: string; template_id: string; inspection_type: string; schedule_reason?: string; summary?: string }) =>
    request<Inspection>('/api/v1/governance/inspections', { method: 'POST', body: JSON.stringify(body) }),
  updateInspectionItem: (
    inspectionId: string,
    itemId: string,
    body: { result?: string; measured_value?: string; scanned_code?: string; notes?: string; photo_urls?: string[]; remove_photo_urls?: string[] },
  ) =>
    request<{ status: string }>(
      `/api/v1/governance/inspections/${encodeURIComponent(inspectionId)}/items/${encodeURIComponent(itemId)}`,
      { method: 'PATCH', body: JSON.stringify(body) },
    ),
  completeInspection: (id: string, summary?: string) =>
    request<{ status: string; score_pct: number | null; applicable_count?: number; score_status?: 'scored' | 'no_sample'; auto_rectifications: number }>(`/api/v1/governance/inspections/${encodeURIComponent(id)}/complete`, {
      method: 'POST',
      body: JSON.stringify({ summary: summary || '' }),
    }),
  rectifications: (status?: string, locationId?: string) => {
    const p = new URLSearchParams()
    if (status) p.set('status', status)
    if (locationId) p.set('location_id', locationId)
    const qs = p.toString()
    return request<{ items: Rectification[] }>(`/api/v1/governance/rectifications${qs ? `?${qs}` : ''}`)
  },
  createRectification: (body: Partial<Rectification>) =>
    request<Rectification>('/api/v1/governance/rectifications', { method: 'POST', body: JSON.stringify(body) }),
  startRectification: (id: string, notes?: string) =>
    request<{ status: string }>(`/api/v1/governance/rectifications/${encodeURIComponent(id)}/start`, {
      method: 'POST',
      body: JSON.stringify({ notes: notes || '' }),
    }),
  submitRectification: (id: string, fix_notes: string, fix_evidence_urls: string[]) =>
    request<{ status: string }>(`/api/v1/governance/rectifications/${encodeURIComponent(id)}/submit`, {
      method: 'POST',
      body: JSON.stringify({ fix_notes, fix_evidence_urls }),
    }),
  verifyRectification: (id: string, decision: 'verified' | 'rejected', verify_notes: string) =>
    request<{ status: string }>(`/api/v1/governance/rectifications/${encodeURIComponent(id)}/verify`, {
      method: 'POST',
      body: JSON.stringify({ decision, verify_notes }),
    }),
  incidents: (filters?: { category?: string; carrier?: string; device_model?: string; vendor_id?: string }) => {
    const p = new URLSearchParams()
    if (filters?.category) p.set('category', filters.category)
    if (filters?.carrier) p.set('carrier', filters.carrier)
    if (filters?.device_model) p.set('device_model', filters.device_model)
    if (filters?.vendor_id) p.set('vendor_id', filters.vendor_id)
    const qs = p.toString()
    return request<{ items: Incident[] }>(`/api/v1/governance/incidents${qs ? `?${qs}` : ''}`)
  },
  createIncident: (body: Partial<Incident>) =>
    request<Incident>('/api/v1/governance/incidents', { method: 'POST', body: JSON.stringify(body) }),
  accessAudit: (badge_text: string, departed_text: string) =>
    request<AccessAuditResult>('/api/v1/governance/access-audit', {
      method: 'POST',
      body: JSON.stringify({ badge_text, departed_text }),
    }),
  monthlyReport: (month?: string) =>
    request<MonthlyReport>(`/api/v1/governance/reports/monthly${month ? `?month=${encodeURIComponent(month)}` : ''}`),
  monthlyReportSnapshots: () =>
    request<{ items: MonthlyReportSnapshot[] }>('/api/v1/governance/reports/monthly/snapshots'),
  archiveMonthlyReport: (month: string) =>
    request<MonthlyReportSnapshot>('/api/v1/governance/reports/monthly/archive', {
      method: 'POST',
      body: JSON.stringify({ month }),
    }),
  inspectionPlans: () => request<{ items: InspectionPlan[] }>('/api/v1/governance/plans'),
  generateInspectionPlan: (body: { month?: string; target_coverage_pct?: number; random_seed?: number }) =>
    request<InspectionPlan>('/api/v1/governance/plans/generate', { method: 'POST', body: JSON.stringify(body) }),
  importNetBoxProfile: (yaml_text: string, category?: string, preview = false) =>
    request<{ slug: string; created?: boolean; profile: DeviceProfile; yaml: string }>('/api/v1/catalog/import-netbox', {
      method: 'POST',
      body: JSON.stringify({ yaml_text, category: category || '', preview }),
    }),
  uploadAttachment: async (file: File, opts?: { location_id?: string; entity_type?: string; entity_id?: string }) => {
    const fd = new FormData()
    fd.append('file', file)
    if (opts?.location_id) fd.append('location_id', opts.location_id)
    if (opts?.entity_type) fd.append('entity_type', opts.entity_type)
    if (opts?.entity_id) fd.append('entity_id', opts.entity_id)
    const resp = await fetch('/api/v1/governance/attachments', {
      method: 'POST',
      credentials: 'include',
      body: fd,
    })
    if (!resp.ok) throw new Error(await resp.text())
    return (await resp.json()) as { id: string; file_name: string; url: string }
  },

  // --- Phase 2/3 & dcim-v3 Inspired Operational APIs ---
  updateProfile: (body: { display_name?: string; notify_phone: string }) =>
    request<{ status: string }>('/api/v1/auth/profile', { method: 'PATCH', body: JSON.stringify(body) }),
  alertConfig: () => request<AlertRulesConfig>('/api/v1/system/alert-config'),
  saveAlertConfig: (body: Partial<AlertRulesConfig>) =>
    request<{ status: string }>('/api/v1/system/alert-config', { method: 'PUT', body: JSON.stringify(body) }),
  testDingTalk: (channel: 'all' | 'dingtalk' | 'wecom' | 'feishu' = 'all') =>
    request<{ status: string; report?: NotificationDispatchReport }>('/api/v1/system/alert-config/test', {
      method: 'POST',
      body: JSON.stringify({ channel }),
    }),

  maintenanceWindows: () => request<{ items: MaintenanceWindow[] }>('/api/v1/maintenance-windows'),
  createMaintenanceWindow: (body: { title: string; location_id?: string; device_id?: string; hours: number }) =>
    request<MaintenanceWindow>('/api/v1/maintenance-windows', { method: 'POST', body: JSON.stringify(body) }),
  deleteMaintenanceWindow: (id: string) =>
    request<{ status: string }>(`/api/v1/maintenance-windows/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  archiveEvents: (days = 30) =>
    request<{ archived_count: number }>(`/api/v1/system/events/archive?days=${days}`, { method: 'POST' }),

  ispSummaries: () => request<{ items: ISPMinuteSummary[] }>('/api/v1/governance/isp-summaries'),
  peak95Reports: (month?: string) =>
    request<{ items: CircuitPeak95Report[] }>(`/api/v1/governance/peak95${month ? `?month=${encodeURIComponent(month)}` : ''}`),
  monthlyDurations: (month?: string) =>
    request<{ items: MonthlyDurationStat[] }>(`/api/v1/governance/monthly-durations${month ? `?month=${encodeURIComponent(month)}` : ''}`),
  syncJobs: () => request<{ items: SyncJobRun[] }>('/api/v1/governance/sync-jobs'),
  triggerExternalSync: (body: { source: string; status?: string; records_ok?: number; records_failed?: number; message?: string }) =>
    request<SyncJobRun>('/api/v1/governance/adapters/external-sync', { method: 'POST', body: JSON.stringify(body) }),

  cables: () => request<{ items: Cable[] }>('/api/v1/cables'),
  createCable: (body: Partial<Cable>) => request<Cable>('/api/v1/cables', { method: 'POST', body: JSON.stringify(body) }),
  verifyCable: (id: string, verified: boolean) =>
    request<{ status: string }>(`/api/v1/cables/${encodeURIComponent(id)}/verify`, { method: 'POST', body: JSON.stringify({ verified }) }),
  patchPorts: () => request<{ items: PatchPort[] }>('/api/v1/patch-ports'),
  importPatchPorts: (csv_text: string) =>
    request<{ applied: number; warnings?: string[] }>('/api/v1/patch-ports/import', {
      method: 'POST',
      body: JSON.stringify({ csv_text }),
    }),
  powerRedundancy: () => request<{ items: PowerRedundancyFinding[] }>('/api/v1/power-redundancy'),
  upsertPowerFeed: (body: { device_id: string; feed_slot: 'A' | 'B'; upstream_ups_id?: string | null; upstream_pdu_id?: string | null; circuit_breaker?: string }) =>
    request<{ id: string }>('/api/v1/power-feeds', { method: 'POST', body: JSON.stringify(body) }),
  printers: () => request<{ items: PeripheralPrinter[] }>('/api/v1/governance/printers'),
  createPrinter: (body: Partial<PeripheralPrinter>) =>
    request<PeripheralPrinter>('/api/v1/governance/printers', { method: 'POST', body: JSON.stringify(body) }),

  changePassword: (old_password: string, new_password: string) =>
    request<{ status: string }>('/api/v1/auth/change-password', {
      method: 'POST',
      body: JSON.stringify({ old_password, new_password }),
    }),
  users: () => request<{ items: UserAccount[] }>('/api/v1/system/users'),
  createUser: (body: { username: string; password: string; display_name: string; role: string; vendor_id?: string; site_scopes?: string[]; notify_phone?: string }) =>
    request<UserAccount>('/api/v1/system/users', { method: 'POST', body: JSON.stringify(body) }),
  updateUser: (id: string, body: { display_name?: string; role?: string; vendor_id?: string | null; site_scopes?: string[]; is_active?: boolean; new_password?: string }) =>
    request<{ status: string }>(`/api/v1/system/users/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  auditLogs: (params?: { actor?: string; action?: string; q?: string; limit?: number }) => {
    const qs = new URLSearchParams()
    if (params?.actor) qs.set('actor', params.actor)
    if (params?.action) qs.set('action', params.action)
    if (params?.q) qs.set('q', params.q)
    if (params?.limit) qs.set('limit', String(params.limit))
    const qstr = qs.toString()
    return request<{ items: AuditLogItem[] }>(`/api/v1/system/audit-logs${qstr ? `?${qstr}` : ''}`)
  },

  wikiOverview: () => request<WikiOverviewPayload>('/api/v1/governance/wiki/overview'),
  wikiPageVersions: (docKey: string) =>
    request<{ items: WikiPageVersion[] }>(`/api/v1/governance/wiki/pages/versions?doc_key=${encodeURIComponent(docKey)}`),
  saveWikiPage: (body: { doc_key: string; section: string; title: string; markdown: string }) =>
    request<WikiSyncPage>('/api/v1/governance/wiki/pages', { method: 'PUT', body: JSON.stringify(body) }),
  resetWikiPage: (docKey: string) =>
    request<{ status: string }>('/api/v1/governance/wiki/pages/reset', {
      method: 'POST',
      body: JSON.stringify({ doc_key: docKey }),
    }),
  wikiSync: () => request<WikiSyncRun>('/api/v1/governance/wiki/sync', { method: 'POST' }),
  wikiConfig: () => request<WikiSyncConfig>('/api/v1/governance/wiki/config'),
  saveWikiConfig: (body: Partial<WikiSyncConfig>) =>
    request<WikiSyncConfig>('/api/v1/governance/wiki/config', { method: 'PUT', body: JSON.stringify(body) }),
  qas: (category?: string, q?: string) => {
    const p = new URLSearchParams()
    if (category) p.set('category', category)
    if (q) p.set('q', q)
    const qs = p.toString()
    return request<{ items: KnowledgeQA[] }>(`/api/v1/governance/qa${qs ? `?${qs}` : ''}`)
  },
  createQA: (body: Partial<KnowledgeQA>) =>
    request<KnowledgeQA>('/api/v1/governance/qa', { method: 'POST', body: JSON.stringify(body) }),
  updateQA: (id: string, body: Partial<KnowledgeQA>) =>
    request<{ status: string }>(`/api/v1/governance/qa/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  promoteIncidentToQA: (incidentId: string) =>
    request<KnowledgeQA>(`/api/v1/governance/incidents/${encodeURIComponent(incidentId)}/promote-qa`, { method: 'POST' }),
  importBackupFile: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    const resp = await fetch('/api/v1/system/backup/import', {
      method: 'POST',
      credentials: 'include',
      body: fd,
    })
    if (!resp.ok) throw new Error(await resp.text())
    return (await resp.json()) as BackupRestoreResult
  },
  telemetryRuntime: () => request<TelemetryRuntimeStatus>('/api/v1/system/telemetry-runtime'),
  collectDeviceConfig: (deviceId: string, ssh?: { ssh_user?: string; ssh_password?: string }) =>
    request<{ snapshot: ConfigSnapshot; changed: boolean }>(
      `/api/v1/devices/${encodeURIComponent(deviceId)}/collect-config`,
      { method: 'POST', body: JSON.stringify(ssh ?? {}) },
    ),
  importExcelFile: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    const resp = await fetch('/api/v1/governance/adapters/excel-import', {
      method: 'POST',
      credentials: 'include',
      body: fd,
    })
    if (!resp.ok) throw new Error(await resp.text())
    return (await resp.json()) as { applied: number; warnings?: string[] }
  },

  // --- Grafana-Inspired Analytics, Escalations, Snapshots & Provisioning ---
  governanceAnalytics: (params?: { city?: string; days?: number }) => {
    const sp = new URLSearchParams()
    if (params?.city && params.city !== 'all') sp.set('city', params.city)
    if (params?.days) sp.set('days', String(params.days))
    const qs = sp.toString()
    return request<GovernanceAnalyticsResponse>(`/api/v1/governance/analytics${qs ? `?${qs}` : ''}`)
  },
  escalationPolicy: () => request<GovernanceEscalationPolicy>('/api/v1/governance/escalation-policy'),
  saveEscalationPolicy: (body: Partial<GovernanceEscalationPolicy>) =>
    request<GovernanceEscalationPolicy>('/api/v1/governance/escalation-policy', {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  rectificationEscalations: () =>
    request<{ summary: GovernanceEscalationSummary; items: RectificationEscalationItem[] }>(
      '/api/v1/governance/escalations',
    ),
  governanceSnapshots: () => request<{ items: GovernanceSnapshot[] }>('/api/v1/governance/snapshots'),
  createGovernanceSnapshot: (body: { title?: string; city?: string; window_days?: number; expire_days?: number }) =>
    request<GovernanceSnapshot>('/api/v1/governance/snapshots', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  deleteGovernanceSnapshot: (id: string) =>
    request<{ deleted: boolean }>(`/api/v1/governance/snapshots/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  publicSnapshot: async (token: string) => {
    const resp = await fetch(`/api/v1/public/snapshots/${encodeURIComponent(token)}`)
    if (!resp.ok) throw new Error(await resp.text())
    return (await resp.json()) as GovernanceSnapshot
  },
  provisioningPresets: () => request<{ items: ProvisioningBundle[] }>('/api/v1/governance/provisioning/presets'),
  exportProvisioning: () => request<ProvisioningBundle>('/api/v1/governance/provisioning/export'),
  importProvisioning: (body: { preset_id?: string; bundle?: ProvisioningBundle }) =>
    request<{ ok: boolean; pack_name: string; imported_checklists: number; policy_updated: boolean }>(
      '/api/v1/governance/provisioning/import',
      { method: 'POST', body: JSON.stringify(body) },
    ),

  // Enterprise Governance: Notification Delivery Audit & Retry, SSO Providers, Backup Freshness
  notificationDeliveries: (limit = 50) =>
    request<{ items: NotificationDelivery[] }>(`/api/v1/system/notification-deliveries?limit=${limit}`),
  retryNotificationDelivery: (id: string) =>
    request<{ status: string; delivery: NotificationDelivery }>(
      `/api/v1/system/notification-deliveries/${encodeURIComponent(id)}/retry`,
      { method: 'POST' },
    ),
  publicSSOProviders: async () => {
    const resp = await fetch('/api/v1/auth/sso/providers')
    if (!resp.ok) return { items: [] as SSOProviderInfo[] }
    return (await resp.json()) as { items: SSOProviderInfo[] }
  },
  adminSSOProviders: () => request<{ items: SSOProviderConfig[] }>('/api/v1/system/sso-providers'),
  saveSSOProvider: (provider: string, body: Partial<SSOProviderConfig>) =>
    request<{ status: string }>(`/api/v1/system/sso-providers/${encodeURIComponent(provider)}`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  backupHealth: () => request<BackupHealthSummary>('/api/v1/system/backup/health'),
  backupRuns: () => request<{ items: BackupRun[] }>('/api/v1/system/backup/runs'),
  runScheduledBackupNow: () =>
    request<{ status: string; run: BackupRun }>('/api/v1/system/backup/run-now', { method: 'POST' }),
  verifyBackupDrill: async (file?: File): Promise<BackupVerifyResult> => {
    if (file) {
      const fd = new FormData()
      fd.append('file', file)
      const resp = await fetch('/api/v1/system/backup/verify', {
        method: 'POST',
        credentials: 'include',
        body: fd,
      })
      const data = await resp.json().catch(() => ({}))
      if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`)
      return data as BackupVerifyResult
    }
    return request<BackupVerifyResult>('/api/v1/system/backup/verify', { method: 'POST' })
  },
  apiTokens: () => request<{ items: APIToken[] }>('/api/v1/system/api-tokens'),
  createApiToken: (body: { name: string; role: string; site_scopes?: string[]; expires_in_days?: number }) =>
    request<APITokenCreateResult>('/api/v1/system/api-tokens', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  revokeApiToken: (id: string) =>
    request<{ status: string; id: string }>(`/api/v1/system/api-tokens/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  revokeUserSessions: (id: string) =>
    request<{ status: string; user_id: string; username: string }>(
      `/api/v1/system/users/${encodeURIComponent(id)}/revoke-sessions`,
      { method: 'POST' },
    ),
  rectificationsExportUrl: (params?: { status?: string; location_id?: string }) => {
    const sp = new URLSearchParams()
    if (params?.status) sp.set('status', params.status)
    if (params?.location_id) sp.set('location_id', params.location_id)
    const qs = sp.toString()
    return `/api/v1/governance/rectifications/export.csv${qs ? `?${qs}` : ''}`
  },
  circuitsExportUrl: (locationId?: string) =>
    `/api/v1/governance/circuits/export.csv${locationId ? `?location_id=${encodeURIComponent(locationId)}` : ''}`,
  devicesExportUrl: (roomId?: string) =>
    `/api/v1/devices/export.csv${roomId ? `?room_id=${encodeURIComponent(roomId)}` : ''}`,
  deviceImportTemplateUrl: () => '/api/v1/devices/import-template.csv',
  importDevicesCSV: (body: { csv_text: string; default_room_id?: string; dry_run?: boolean }) =>
    request<DeviceImportResult>('/api/v1/devices/import-csv', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  globalSearch: (q: string, limit = 6) =>
    request<GlobalSearchResult>(`/api/v1/search?q=${encodeURIComponent(q)}&limit=${limit}`),
  batchRectifications: (body: { ids: string[]; action: 'verify_approve' | 'remind'; notes?: string }) =>
    request<BatchRectificationResult>('/api/v1/governance/rectifications/batch', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  systemDiagnostics: () => request<SystemDiagnosticsReport>('/api/v1/system/diagnostics'),
  cleanupOrphanAttachments: (body: { dry_run: boolean; min_age_hours?: number }) =>
    request<OrphanAttachmentCleanupResult>('/api/v1/system/diagnostics/cleanup-attachments', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  capacitySummary: (roomId?: string) =>
    request<CapacitySummaryResponse>(
      `/api/v1/capacity/summary${roomId ? `?room_id=${encodeURIComponent(roomId)}` : ''}`,
    ),
  capacityRecommend: (params: {
    u_height: number
    power_w: number
    weight_kg?: number
    mount_face: 'front' | 'rear'
    full_depth: boolean
    room_id?: string
  }) => {
    const sp = new URLSearchParams({
      u_height: String(params.u_height),
      power_w: String(params.power_w),
      mount_face: params.mount_face,
      full_depth: params.full_depth ? 'true' : 'false',
    })
    if (params.weight_kg && params.weight_kg > 0) sp.set('weight_kg', String(params.weight_kg))
    if (params.room_id) sp.set('room_id', params.room_id)
    return request<CapacityRecommendResponse>(`/api/v1/capacity/recommend?${sp.toString()}`)
  },
  monthlyEvidenceBundleUrl: (month?: string) =>
    `/api/v1/governance/reports/monthly/evidence-bundle.zip${month ? `?month=${encodeURIComponent(month)}` : ''}`,
  deviceTimeline: (deviceId: string, limit = 50) =>
    request<{ device_id: string; total: number; items: DeviceTimelineEvent[] }>(
      `/api/v1/devices/${encodeURIComponent(deviceId)}/timeline?limit=${limit}`,
    ),
  deviceCheckIn: (
    deviceId: string,
    payload: { condition: CheckInCondition; note?: string; source?: string; verified_u?: number },
  ) =>
    request<DeviceTimelineEvent>(`/api/v1/devices/${encodeURIComponent(deviceId)}/check-in`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  rackCheckIns: (rackId: string, limit = 10) =>
    request<{ rack_id: string; total: number; items: RackCheckInRecord[] }>(
      `/api/v1/racks/${encodeURIComponent(rackId)}/check-ins?limit=${limit}`,
    ),
  rackCheckIn: (rackId: string, payload: { condition: CheckInCondition; note?: string; source?: string }) =>
    request<RackCheckInRecord>(`/api/v1/racks/${encodeURIComponent(rackId)}/check-in`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  interfaceTrace: (interfaceId: string, maxHops = 12) =>
    request<LinkTraceResult>(`/api/v1/interfaces/${encodeURIComponent(interfaceId)}/trace?max_hops=${maxHops}`),
}

export function formatBps(bps?: number): string {
  if (!bps || bps <= 0) return '0 bps'
  if (bps >= 1e9) return `${(bps / 1e9).toFixed(2)} Gbps`
  if (bps >= 1e6) return `${(bps / 1e6).toFixed(1)} Mbps`
  if (bps >= 1e3) return `${(bps / 1e3).toFixed(1)} Kbps`
  return `${bps.toFixed(0)} bps`
}
