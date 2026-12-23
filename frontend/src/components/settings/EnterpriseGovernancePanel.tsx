import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import type { BackupVerifyResult, SSOProviderConfig } from '../../api/types'

function formatRoleMappingLines(mapping?: Record<string, string>): string {
  if (!mapping) return ''
  return Object.entries(mapping)
    .map(([k, v]) => `${k}=${v}`)
    .join('\n')
}

function parseRoleMappingLines(raw: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const line of raw.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const idx = trimmed.indexOf('=')
    if (idx <= 0) continue
    const k = trimmed.slice(0, idx).trim()
    const v = trimmed.slice(idx + 1).trim().toLowerCase()
    if (k && v) out[k] = v
  }
  return out
}

interface EnterpriseGovernancePanelProps {
  isAdmin: boolean
  onNotify: (msg: string, isErr?: boolean) => void
}

const CHANNEL_LABEL: Record<string, string> = {
  dingtalk: '钉钉',
  wecom: '企业微信',
  feishu: '飞书',
}

const HEALTH_META: Record<string, { label: string; cls: string }> = {
  healthy: { label: '备份新鲜 (≤7天)', cls: 'text-emerald-500 border-emerald-500/30 bg-emerald-500/10' },
  warning: { label: '建议尽快备份 (8-14天)', cls: 'text-amber-500 border-amber-500/30 bg-amber-500/10' },
  overdue: { label: '备份超期 (>14天)', cls: 'text-rose-500 border-rose-500/30 bg-rose-500/10' },
  never: { label: '尚未执行过备份', cls: 'text-rose-500 border-rose-500/30 bg-rose-500/10' },
}

export function EnterpriseGovernancePanel({ isAdmin, onNotify }: EnterpriseGovernancePanelProps) {
  const qc = useQueryClient()
  const [editingSSO, setEditingSSO] = useState<SSOProviderConfig | null>(null)
  const [roleMapText, setRoleMapText] = useState('')
  const [drillRes, setDrillRes] = useState<BackupVerifyResult | null>(null)

  const { data: deliveriesData } = useQuery({
    queryKey: ['notification-deliveries'],
    queryFn: () => api.notificationDeliveries(40),
    enabled: isAdmin,
  })

  const { data: ssoData } = useQuery({
    queryKey: ['admin-sso-providers'],
    queryFn: api.adminSSOProviders,
    enabled: isAdmin,
  })

  const { data: backupHealth } = useQuery({
    queryKey: ['backup-health'],
    queryFn: api.backupHealth,
  })

  const { data: backupRunsData } = useQuery({
    queryKey: ['backup-runs'],
    queryFn: api.backupRuns,
    enabled: isAdmin,
  })

  const retryMut = useMutation({
    mutationFn: (id: string) => api.retryNotificationDelivery(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['notification-deliveries'] })
      onNotify('告警通知已重新投递成功')
    },
    onError: (e) => {
      void qc.invalidateQueries({ queryKey: ['notification-deliveries'] })
      onNotify(e instanceof Error ? e.message : '重试投递失败', true)
    },
  })

  const saveSSOMut = useMutation({
    mutationFn: (cfg: SSOProviderConfig) => api.saveSSOProvider(cfg.provider, cfg),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['admin-sso-providers'] })
      setEditingSSO(null)
      onNotify('企业 SSO 通道配置已保存')
    },
    onError: (e) => onNotify(e instanceof Error ? e.message : '保存失败', true),
  })

  const runBackupMut = useMutation({
    mutationFn: api.runScheduledBackupNow,
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['backup-health'] })
      void qc.invalidateQueries({ queryKey: ['backup-runs'] })
      onNotify(`自动归档成功：${res.run.file_path} (${(res.run.size_bytes / 1024).toFixed(1)} KB)`)
    },
    onError: (e) => onNotify(e instanceof Error ? e.message : '归档失败', true),
  })

  const drillMut = useMutation({
    mutationFn: (file?: File) => api.verifyBackupDrill(file),
    onSuccess: (res) => {
      setDrillRes(res)
      void qc.invalidateQueries({ queryKey: ['backup-health'] })
      void qc.invalidateQueries({ queryKey: ['backup-runs'] })
      onNotify(`恢复演练校验通过：共 ${res.total_records} 条记录，SHA-256 完整一致`)
    },
    onError: (e) => onNotify(e instanceof Error ? e.message : '恢复演练校验失败', true),
  })

  const healthBadge = HEALTH_META[backupHealth?.status ?? 'never'] ?? HEALTH_META.never

  return (
    <div className="space-y-6 text-xs">
      {/* 1. Backup Freshness & Encrypted Archive */}
      <div className="dcim-card p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold">灾备新鲜度巡检与加密归档</h2>
            <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-3)' }}>
              自动追踪最近一次全量备份时间与归档策略；配置 BACKUP_ENCRYPTION_KEY 后支持 AES-256-GCM 加密导出与还原。
            </p>
          </div>
          <span className={`px-2.5 py-1 border font-mono text-[11px] ${healthBadge.cls}`}>
            {healthBadge.label}
          </span>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <div className="dcim-subcard p-3 space-y-1">
            <div style={{ color: 'var(--text-3)' }}>最近成功备份</div>
            <div className="font-mono font-semibold">
              {backupHealth?.last_backup_at ? new Date(backupHealth.last_backup_at).toLocaleString() : '从未备份'}
            </div>
            {backupHealth?.last_backup_by && (
              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                执行人 {backupHealth.last_backup_by} · {backupHealth.last_backup_encrypted ? 'AES-GCM 加密' : '标准明文'}
              </div>
            )}
          </div>
          <div className="dcim-subcard p-3 space-y-1">
            <div style={{ color: 'var(--text-3)' }}>距今天数 / 归档大小</div>
            <div className="font-mono font-semibold">
              {backupHealth && backupHealth.days_since_backup >= 0 ? `${backupHealth.days_since_backup} 天前` : '—'}
              {backupHealth?.last_backup_size_bytes
                ? ` · ${(backupHealth.last_backup_size_bytes / 1024).toFixed(1)} KB`
                : ''}
            </div>
          </div>
          <div className="dcim-subcard p-3 space-y-1">
            <div style={{ color: 'var(--text-3)' }}>定时归档与异地 S3</div>
            <div className="font-mono font-semibold">
              {backupHealth?.auto_backup_enabled
                ? `已启用（每 ${backupHealth.auto_backup_interval_hours ?? 24}h）`
                : '未配置目录（仅手动备份）'}
            </div>
            <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
              异地 S3/MinIO：{backupHealth?.offsite_s3_enabled ? '已开启自动推送' : '未配置'}
              {backupHealth?.last_drill_at
                ? ` · 最近演练 ${backupHealth.last_drill_status === 'success' ? '通过' : '失败'}`
                : ''}
            </div>
          </div>
        </div>

        {isAdmin && (
          <div className="flex flex-wrap gap-2">
            <a href="/api/v1/system/backup/export.zip" className="sw-btn inline-flex items-center">
              下载全量 ZIP 备份
            </a>
            <a href="/api/v1/system/backup/export.zip?encrypt=1" className="sw-btn-ghost inline-flex items-center">
              下载 AES-256 加密 ZIP
            </a>
            <button
              disabled={drillMut.isPending}
              onClick={() => drillMut.mutate(undefined)}
              className="sw-btn-ghost"
            >
              {drillMut.isPending ? '校验中...' : '执行恢复演练校验（Dry-Run）'}
            </button>
            <label className="sw-btn-ghost cursor-pointer inline-flex items-center">
              校验历史备份包
              <input
                type="file"
                accept=".zip,.json,.enc"
                className="hidden"
                disabled={drillMut.isPending}
                onChange={(e) => {
                  const f = e.target.files?.[0]
                  if (f) drillMut.mutate(f)
                  e.target.value = ''
                }}
              />
            </label>
            {backupHealth?.auto_backup_enabled && (
              <button
                disabled={runBackupMut.isPending}
                onClick={() => runBackupMut.mutate()}
                className="sw-btn-ghost"
              >
                {runBackupMut.isPending ? '归档中...' : '立即归档到本地/S3'}
              </button>
            )}
          </div>
        )}

        {drillRes && (
          <div className="dcim-subcard p-3 space-y-1.5 font-mono text-[11px] border-emerald-500/40">
            <div className="text-emerald-500 font-semibold">
              恢复演练通过（未修改生产库）：{drillRes.source} · {drillRes.schema_version} ·{' '}
              {drillRes.encrypted ? 'AES-256-GCM 已验签解密' : '明文包'} · 共 {drillRes.total_records} 条记录
            </div>
            <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
              SHA-256: {drillRes.sha256} · 校验时间: {new Date(drillRes.verified_at).toLocaleString()}
            </div>
          </div>
        )}

        {isAdmin && (backupRunsData?.items?.length ?? 0) > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse">
              <thead>
                <tr className="border-b text-[11px]" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                  <th className="py-1.5 pr-3">时间</th>
                  <th className="py-1.5 pr-3">模式</th>
                  <th className="py-1.5 pr-3">文件 / 加密</th>
                  <th className="py-1.5 pr-3">大小</th>
                  <th className="py-1.5 pr-3">执行人</th>
                  <th className="py-1.5">状态</th>
                </tr>
              </thead>
              <tbody>
                {(backupRunsData?.items ?? []).slice(0, 8).map((r) => (
                  <tr key={r.id} className="border-b font-mono text-[11px]" style={{ borderColor: 'var(--border)' }}>
                    <td className="py-1.5 pr-3">{new Date(r.created_at).toLocaleString()}</td>
                    <td className="py-1.5 pr-3">{r.mode}</td>
                    <td className="py-1.5 pr-3">
                      {r.file_path || '—'} {r.encrypted ? '[AES-GCM]' : ''}
                    </td>
                    <td className="py-1.5 pr-3">{(r.size_bytes / 1024).toFixed(1)} KB</td>
                    <td className="py-1.5 pr-3">{r.actor}</td>
                    <td className={`py-1.5 ${r.status === 'success' ? 'text-emerald-500' : 'text-rose-500'}`}>
                      {r.status}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* 2. Webhook Notification Delivery Audit & One-Click Retry */}
      {isAdmin && (
        <div className="dcim-card p-5 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">告警投递审计与失败重试队列</h2>
              <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-3)' }}>
                记录每次钉钉 / 企业微信 / 飞书 Webhook 推送结果（敏感令牌自动脱敏），支持失败一键重试。
              </p>
            </div>
            <button
              onClick={() => void qc.invalidateQueries({ queryKey: ['notification-deliveries'] })}
              className="sw-btn-ghost"
            >
              刷新记录
            </button>
          </div>
          {(deliveriesData?.items?.length ?? 0) === 0 ? (
            <div className="dcim-subcard p-4 text-center" style={{ color: 'var(--text-3)' }}>
              暂无外发通知投递记录（在「告警与维护」中点击测试通道即可生成审计记录）
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse">
                <thead>
                  <tr className="border-b text-[11px]" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                    <th className="py-1.5 pr-3">最近尝试</th>
                    <th className="py-1.5 pr-3">通道</th>
                    <th className="py-1.5 pr-3">标题 / 目标</th>
                    <th className="py-1.5 pr-3">状态</th>
                    <th className="py-1.5 pr-3">次数</th>
                    <th className="py-1.5">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {(deliveriesData?.items ?? []).map((d) => (
                    <tr key={d.id} className="border-b text-[11px]" style={{ borderColor: 'var(--border)' }}>
                      <td className="py-2 pr-3 font-mono whitespace-nowrap">
                        {new Date(d.last_attempt_at).toLocaleString()}
                      </td>
                      <td className="py-2 pr-3 font-medium whitespace-nowrap">
                        {CHANNEL_LABEL[d.channel] ?? d.channel}
                      </td>
                      <td className="py-2 pr-3 max-w-xs">
                        <div className="font-medium truncate">{d.title}</div>
                        <div className="font-mono text-[10px] truncate" style={{ color: 'var(--text-3)' }}>
                          {d.webhook_target}
                        </div>
                        {d.error_message && <div className="text-rose-500 text-[10px] mt-0.5">{d.error_message}</div>}
                      </td>
                      <td className="py-2 pr-3 font-mono whitespace-nowrap">
                        <span className={d.status === 'sent' ? 'text-emerald-500' : 'text-rose-500'}>
                          {d.status === 'sent' ? `成功 (${d.http_status || 200})` : `失败 (${d.http_status || 'ERR'})`}
                        </span>
                      </td>
                      <td className="py-2 pr-3 font-mono">{d.attempt_count}</td>
                      <td className="py-2">
                        <button
                          disabled={retryMut.isPending}
                          onClick={() => retryMut.mutate(d.id)}
                          className="sw-btn-ghost py-1 px-2 text-[11px]"
                        >
                          重试
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {/* 3. Enterprise SSO (OIDC / WeCom / Feishu) */}
      {isAdmin && (
        <div className="dcim-card p-5 space-y-4">
          <div>
            <h2 className="text-sm font-semibold">企业单点登录（SSO / OIDC / 企微 / 飞书）</h2>
            <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-3)' }}>
              启用后登录页自动展示对应企业登录入口；回调地址统一为{' '}
              <code className="font-mono">/api/v1/auth/sso/callback?provider=&lt;id&gt;</code>。
            </p>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {(ssoData?.items ?? []).map((p) => (
              <div key={p.provider} className="dcim-subcard p-3.5 space-y-2 flex flex-col justify-between">
                <div className="space-y-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold">{p.label || p.provider.toUpperCase()}</span>
                    <span
                      className={`font-mono text-[10px] px-1.5 py-0.5 border ${
                        p.enabled
                          ? 'text-emerald-500 border-emerald-500/30 bg-emerald-500/10'
                          : 'opacity-60 border-current'
                      }`}
                    >
                      {p.enabled ? '已启用' : '未启用'}
                    </span>
                  </div>
                  <div className="font-mono text-[10px] truncate" style={{ color: 'var(--text-3)' }}>
                    Client ID: {p.client_id || '未配置'}
                  </div>
                  <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                    默认角色：{p.default_role} · 自动建号：{p.auto_provision ? '开启' : '关闭'}
                  </div>
                </div>
                <button
                  onClick={() => {
                    setEditingSSO({ ...p })
                    setRoleMapText(formatRoleMappingLines(p.role_mapping))
                  }}
                  className="sw-btn-ghost w-full"
                >
                  编辑配置
                </button>
              </div>
            ))}
          </div>

          {editingSSO && (
            <div className="dcim-subcard p-4 space-y-3 border" style={{ borderColor: 'var(--border)' }}>
              <div className="flex items-center justify-between">
                <h3 className="font-semibold">编辑 SSO 通道：{editingSSO.provider.toUpperCase()}</h3>
                <label className="inline-flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={editingSSO.enabled}
                    onChange={(e) => setEditingSSO({ ...editingSSO, enabled: e.target.checked })}
                  />
                  <span>启用该通道</span>
                </label>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>按钮名称</span>
                  <input
                    value={editingSSO.label}
                    onChange={(e) => setEditingSSO({ ...editingSSO, label: e.target.value })}
                    className="w-full dcim-card px-3 py-1.5"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>Client ID</span>
                  <input
                    value={editingSSO.client_id}
                    onChange={(e) => setEditingSSO({ ...editingSSO, client_id: e.target.value })}
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>Client Secret（留空或 *** 保持不变）</span>
                  <input
                    type="password"
                    value={editingSSO.client_secret ?? ''}
                    onChange={(e) => setEditingSSO({ ...editingSSO, client_secret: e.target.value })}
                    placeholder="***"
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>Redirect URI</span>
                  <input
                    value={editingSSO.redirect_uri}
                    onChange={(e) => setEditingSSO({ ...editingSSO, redirect_uri: e.target.value })}
                    placeholder={`${window.location.origin}/api/v1/auth/sso/callback?provider=${editingSSO.provider}`}
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>Authorize URL</span>
                  <input
                    value={editingSSO.authorize_url}
                    onChange={(e) => setEditingSSO({ ...editingSSO, authorize_url: e.target.value })}
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>Token URL</span>
                  <input
                    value={editingSSO.token_url}
                    onChange={(e) => setEditingSSO({ ...editingSSO, token_url: e.target.value })}
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>UserInfo URL</span>
                  <input
                    value={editingSSO.userinfo_url}
                    onChange={(e) => setEditingSSO({ ...editingSSO, userinfo_url: e.target.value })}
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <div className="grid grid-cols-2 gap-2">
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>默认角色</span>
                    <select
                      value={editingSSO.default_role}
                      onChange={(e) => setEditingSSO({ ...editingSSO, default_role: e.target.value })}
                      className="w-full dcim-card px-2 py-1.5"
                      style={{ color: 'var(--text)' }}
                    >
                      <option value="viewer">viewer</option>
                      <option value="site_owner">site_owner</option>
                      <option value="reviewer">reviewer</option>
                      <option value="admin">admin</option>
                    </select>
                  </label>
                  <label className="flex items-end gap-1.5 pb-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={editingSSO.auto_provision}
                      onChange={(e) => setEditingSSO({ ...editingSSO, auto_provision: e.target.checked })}
                    />
                    <span>首次登录自动建号</span>
                  </label>
                </div>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>IdP 组/角色 Claim 字段名（默认 groups）</span>
                  <input
                    value={editingSSO.role_claim ?? 'groups'}
                    onChange={(e) => setEditingSSO({ ...editingSSO, role_claim: e.target.value })}
                    placeholder="groups"
                    className="w-full dcim-card px-3 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="flex items-end gap-1.5 pb-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={Boolean(editingSSO.sync_role_on_login)}
                    onChange={(e) => setEditingSSO({ ...editingSSO, sync_role_on_login: e.target.checked })}
                  />
                  <span>每次 SSO 登录按映射自动同步已有账号角色</span>
                </label>
                <label className="space-y-1 md:col-span-2">
                  <span style={{ color: 'var(--text-3)' }}>
                    Claim 值到平台角色映射（每行一条 <code className="font-mono">组名=角色</code>，多组命中取最高权限）
                  </span>
                  <textarea
                    rows={3}
                    value={roleMapText}
                    onChange={(e) => setRoleMapText(e.target.value)}
                    placeholder={'ops-admins=admin\nnoc-reviewers=reviewer\nsite-leads=site_owner'}
                    className="w-full dcim-card px-3 py-2 font-mono text-[11px]"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
              </div>
              <div className="flex justify-end gap-2">
                <button onClick={() => setEditingSSO(null)} className="sw-btn-ghost">
                  取消
                </button>
                <button
                  disabled={saveSSOMut.isPending}
                  onClick={() =>
                    saveSSOMut.mutate({
                      ...editingSSO,
                      role_mapping: parseRoleMappingLines(roleMapText),
                    })
                  }
                  className="sw-btn"
                >
                  {saveSSOMut.isPending ? '保存中...' : '保存 SSO 配置'}
                </button>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
