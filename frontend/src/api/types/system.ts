import type { JSONMap } from './infra'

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

export interface NotificationDelivery {
  id: string
  channel: 'dingtalk' | 'wecom' | 'feishu' | string
  webhook_target: string
  title: string
  markdown: string
  severity: string
  status: 'sent' | 'failed'
  http_status: number
  error_message: string
  attempt_count: number
  triggered_by: string
  created_at: string
  last_attempt_at: string
}

export interface SSOProviderInfo {
  provider: string
  label: string
  enabled: boolean
  issuer_url?: string
  authorize_url?: string
  client_id?: string
  redirect_uri?: string
  scopes?: string
  default_role?: string
  auto_provision?: boolean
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
  shared_access?: boolean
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

export interface BackupRun {
  id: string
  mode: string
  encrypted: boolean
  size_bytes: number
  file_path?: string
  actor: string
  status: 'success' | 'failed'
  error_message?: string
  created_at: string
}

export interface BackupVerifyResult {
  verified: boolean
  source: string
  encrypted: boolean
  schema_version: string
  exported_at: string
  exported_by: string
  sha256: string
  table_counts: Record<string, number>
  total_records: number
  size_bytes: number
  verified_at: string
}

export interface SSOProviderConfig {
  provider: string
  label: string
  enabled: boolean
  issuer_url: string
  authorize_url: string
  token_url: string
  userinfo_url: string
  client_id: string
  client_secret?: string
  redirect_uri: string
  scopes: string
  default_role: string
  auto_provision: boolean
  role_claim?: string
  role_mapping?: Record<string, string>
  sync_role_on_login?: boolean
  updated_by?: string
  updated_at?: string
}

export interface APIToken {
  id: string
  name: string
  token_prefix: string
  role: 'admin' | 'reviewer' | 'site_owner' | 'viewer' | string
  site_scopes: string[]
  expires_at?: string | null
  last_used_at?: string | null
  revoked_at?: string | null
  created_by: string
  created_at: string
}

export interface APITokenCreateResult {
  token: APIToken
  plain_token: string
}
