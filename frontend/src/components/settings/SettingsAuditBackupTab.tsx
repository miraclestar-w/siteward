import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import type { BackupRestoreResult } from '../../api/types'
import { ApiTokensPanel } from './ApiTokensPanel'
import { SystemDiagnosticsPanel } from './SystemDiagnosticsPanel'
import { StatusBadge } from '../ui/StatusBadge'

interface Props {
  isAdmin: boolean
  telemetryEnabled: boolean
  simulatorEnabled: boolean
  hideIntegrationsAndDiagnostics?: boolean
}

export function SettingsAuditBackupTab({
  isAdmin,
  telemetryEnabled,
  simulatorEnabled,
  hideIntegrationsAndDiagnostics = false,
}: Props) {
  const qc = useQueryClient()
  const [auditQuery, setAuditQuery] = useState('')
  const [auditAction, setAuditAction] = useState('')
  const { data: auditData, refetch: refetchAudit } = useQuery({
    queryKey: ['system-audit-logs', auditQuery, auditAction],
    queryFn: () => api.auditLogs({ q: auditQuery.trim() || undefined, action: auditAction || undefined, limit: 120 }),
  })
  const { data: runtimeData } = useQuery({
    queryKey: ['telemetry-runtime'],
    queryFn: api.telemetryRuntime,
    enabled: telemetryEnabled,
    refetchInterval: telemetryEnabled ? 10000 : false,
  })

  const auditExportHref = (() => {
    const qs = new URLSearchParams()
    if (auditQuery.trim()) qs.set('q', auditQuery.trim())
    if (auditAction) qs.set('action', auditAction)
    qs.set('limit', '1000')
    return `/api/v1/system/audit-logs/export.csv?${qs.toString()}`
  })()

  const [backupBusy, setBackupBusy] = useState(false)
  const [backupRes, setBackupRes] = useState<BackupRestoreResult | null>(null)
  const [backupErr, setBackupErr] = useState('')

  return (
    <div className="space-y-6 text-xs">
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div className="dcim-card p-4">
          <div style={{ color: 'var(--text-3)' }}>平台模式</div>
          <div className="font-mono text-sm font-semibold mt-1">职场治理核心 + 可选实时采集</div>
        </div>
        <div className="dcim-card p-4">
          <div style={{ color: 'var(--text-3)' }}>实时遥测通道</div>
          <div className="mt-1">
            <StatusBadge status={telemetryEnabled ? 'online' : 'offline'} label={telemetryEnabled ? '已开启实时采集' : '治理轻量降级模式'} />
          </div>
        </div>
        <div className="dcim-card p-4">
          <div style={{ color: 'var(--text-3)' }}>仿真故障演练</div>
          <div className="mt-1">
            <StatusBadge status={simulatorEnabled ? 'warning' : 'offline'} label={simulatorEnabled ? '已启用演练' : '未启用'} />
          </div>
        </div>
      </div>

      {telemetryEnabled && runtimeData && (
        <div className="dcim-card p-5 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">内置采集与时序引擎运行状态（单进程免外部组件）</h2>
            <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              Node: {runtimeData.served_by}
            </span>
          </div>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 font-mono tabular-nums text-[11px]">
            <div className="dcim-subcard p-3">
              <div style={{ color: 'var(--text-3)' }}>TSDB 时序引擎</div>
              <div className="font-semibold mt-1">
                {runtimeData.tsdb_mode === 'embedded_tstorage'
                  ? '内置 tstorage'
                  : runtimeData.tsdb_mode === 'external_vm'
                    ? '外部 VictoriaMetrics'
                    : '已关闭'}
              </div>
              <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                序列 {runtimeData.tsdb_series_count} · 占用 {((runtimeData.tsdb_disk_bytes ?? 0) / 1024 / 1024).toFixed(2)} MB · 留存{' '}
                {runtimeData.tsdb_retention_days ?? 7} 天
              </div>
            </div>
            <div className="dcim-subcard p-3">
              <div style={{ color: 'var(--text-3)' }}>SNMP 轮询池</div>
              <div className="font-semibold mt-1">
                {runtimeData.poller?.enabled ? `${runtimeData.poller.worker_count} 并发 (${runtimeData.poller.interval_sec}s)` : '未启用'}
              </div>
              <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                周期 {runtimeData.poller?.cycles_total ?? 0} ({runtimeData.poller?.last_cycle_ms ?? 0}ms) · 样本 {runtimeData.poller?.samples_written ?? 0}
                {(runtimeData.poller?.cooldown_devices ?? 0) > 0 ? ` · 熔断 ${runtimeData.poller?.cooldown_devices}` : ''}
              </div>
            </div>
            <div className="dcim-subcard p-3">
              <div style={{ color: 'var(--text-3)' }}>PG 批量攒批保护</div>
              <div className="font-semibold mt-1">连接池上限 {runtimeData.batch_ingestor?.max_pool_conns ?? 32}</div>
              <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                落盘 {runtimeData.batch_ingestor?.flushed_events ?? 0} · 窗内去重 {runtimeData.batch_ingestor?.deduped_in_batch ?? 0}
              </div>
            </div>
            <div className="dcim-subcard p-3">
              <div style={{ color: 'var(--text-3)' }}>事件广播总线</div>
              <div className="font-semibold mt-1">
                {runtimeData.pubsub_mode === 'local_bus'
                  ? '内置 LocalBus'
                  : runtimeData.pubsub_mode === 'external_nats'
                    ? '外部 NATS'
                    : '未启用'}
              </div>
              <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                丢弃保护: {runtimeData.batch_ingestor?.dropped_overload ?? 0}
              </div>
            </div>
          </div>
        </div>
      )}

      {isAdmin && (
        <div className="dcim-card p-6 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">全量数据备份、Excel 报表与安全还原</h2>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                全量导出涵盖职场、专线、机柜设备、飞检整改、故障 QA 与 Wiki 历史版本（已剥离账号密码与设备密钥）
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <a href="/api/v1/system/backup/export.xlsx" className="sw-btn py-1.5 px-3">
                导出多 Sheet Excel (.xlsx)
              </a>
              <a href="/api/v1/system/backup/export.zip" className="sw-btn-ghost py-1.5 px-3">
                下载全量灾备包 (.zip)
              </a>
              <a href="/api/v1/system/backup/export.json" className="sw-btn-ghost py-1.5 px-3">
                导出 JSON 迁移清单
              </a>
              <label className="sw-btn-ghost py-1.5 px-3 cursor-pointer">
                {backupBusy ? '正在校验并还原...' : '导入备份包还原 (.zip/.json)'}
                <input
                  type="file"
                  accept=".zip,.json,application/zip,application/json"
                  className="hidden"
                  disabled={backupBusy}
                  onChange={async (e) => {
                    const f = e.target.files?.[0]
                    if (!f) return
                    setBackupBusy(true)
                    setBackupErr('')
                    setBackupRes(null)
                    try {
                      const r = await api.importBackupFile(f)
                      setBackupRes(r)
                      void qc.invalidateQueries()
                    } catch (err) {
                      setBackupErr(err instanceof Error ? err.message : '还原失败')
                    } finally {
                      setBackupBusy(false)
                      e.target.value = ''
                    }
                  }}
                />
              </label>
            </div>
          </div>
          {backupErr && (
            <div className="px-3 py-2 border border-rose-500/45 bg-rose-500/12 text-rose-400 font-mono">
              还原校验失败：{backupErr}
            </div>
          )}
          {backupRes && (
            <div className="dcim-subcard p-3 space-y-2 font-mono text-[11px]">
              <div className="text-emerald-400 font-semibold">
                增量安全还原完成（{backupRes.schema_version}）：累计处理 {backupRes.total_applied} 条记录，历史冲突已自动跳过/合并
              </div>
              <div className="flex flex-wrap gap-2" style={{ color: 'var(--text-2)' }}>
                {Object.entries(backupRes.imported_rows || {})
                  .filter(([, cnt]) => cnt > 0)
                  .map(([tbl, cnt]) => (
                    <span key={tbl} className="px-2 py-0.5 dcim-card">
                      {tbl}: {cnt}
                    </span>
                  ))}
              </div>
            </div>
          )}
        </div>
      )}

      {!hideIntegrationsAndDiagnostics && (
        <>
          <div className="dcim-card p-5 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-semibold">开放 API 规范与外部系统集成（OpenAPI 3.1）</h2>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                支持 CMDB、ITSM、Ansible、Terraform 与外部监控系统通过标准 REST / Webhook 对接
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <a href="/api/v1/openapi.json" target="_blank" rel="noreferrer" className="sw-btn-ghost py-1.5 px-3">
                查看 OpenAPI 3.1 JSON
              </a>
              <a href="/api/v1/openapi.json" download="siteward-openapi-3.1.json" className="sw-btn-ghost py-1.5 px-3">
                下载 API 规范
              </a>
            </div>
          </div>

          <ApiTokensPanel isAdmin={isAdmin} />
          {isAdmin && <SystemDiagnosticsPanel />}
        </>
      )}

      <div className="dcim-card p-4 sm:p-6 space-y-3 min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold">最近配置与资产变更审计日志</h2>
          <div className="flex flex-wrap items-center gap-2">
            <input
              type="search"
              value={auditQuery}
              onChange={(e) => setAuditQuery(e.target.value)}
              placeholder="搜索操作人 / 对象 / 变更内容..."
              className="sw-input py-1 px-2.5 text-xs w-48 sm:w-56"
            />
            <select
              value={auditAction}
              onChange={(e) => setAuditAction(e.target.value)}
              className="sw-input py-1 px-2 text-xs"
              aria-label="按动作筛选"
            >
              <option value="">全部动作</option>
              <option value="create">create</option>
              <option value="update">update</option>
              <option value="delete">delete</option>
              <option value="login">login</option>
              <option value="verify">verify</option>
            </select>
            <a href={auditExportHref} className="sw-btn-ghost py-1 px-2.5">
              导出审计 CSV
            </a>
            <button onClick={() => void refetchAudit()} className="sw-btn-ghost py-1 px-2.5">
              刷新日志
            </button>
          </div>
        </div>
        <div className="md:hidden space-y-2 font-mono text-[11px]">
          {(auditData?.items ?? []).map((a) => (
            <div key={a.id} className="dcim-subcard p-3 space-y-1">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold" style={{ color: 'var(--text)' }}>
                  {a.actor} · {a.action}
                </span>
                <span style={{ color: 'var(--text-3)' }}>{a.entity_type}</span>
              </div>
              <div style={{ color: 'var(--text-3)' }}>{new Date(a.occurred_at).toLocaleString()}</div>
              <div className="break-all line-clamp-2" style={{ color: 'var(--text-2)' }}>
                {JSON.stringify(a.diff)}
              </div>
            </div>
          ))}
          {(auditData?.items ?? []).length === 0 && (
            <div className="py-6 text-center" style={{ color: 'var(--text-3)' }}>
              暂无变更记录
            </div>
          )}
        </div>

        <div className="hidden md:block overflow-x-auto max-w-full">
          <table className="w-full text-left">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">时间</th>
                <th className="py-2 pr-3">操作人</th>
                <th className="py-2 pr-3">动作</th>
                <th className="py-2 pr-3">对象类型</th>
                <th className="py-2">变更摘要</th>
              </tr>
            </thead>
            <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
              {(auditData?.items ?? []).map((a) => (
                <tr key={a.id}>
                  <td className="py-2 pr-3 whitespace-nowrap">{new Date(a.occurred_at).toLocaleString()}</td>
                  <td className="py-2 pr-3">{a.actor}</td>
                  <td className="py-2 pr-3">{a.action}</td>
                  <td className="py-2 pr-3">{a.entity_type}</td>
                  <td className="py-2 truncate max-w-md" style={{ color: 'var(--text-3)' }}>
                    {JSON.stringify(a.diff)}
                  </td>
                </tr>
              ))}
              {(auditData?.items ?? []).length === 0 && (
                <tr>
                  <td colSpan={5} className="py-6 text-center" style={{ color: 'var(--text-3)' }}>
                    暂无变更记录
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
