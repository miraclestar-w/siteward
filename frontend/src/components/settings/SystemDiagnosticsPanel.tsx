import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, CheckCircle2, RefreshCw, ShieldAlert, Trash2 } from 'lucide-react'
import { api, type OrphanAttachmentCleanupResult } from '../../api/client'

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  if (bytes >= 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
  if (bytes >= 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(2)} MB`
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${bytes} B`
}

function formatUptime(sec: number): string {
  const s = Math.max(0, Math.floor(sec))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d}d ${h}h ${m}m`
  if (h > 0) return `${h}h ${m}m`
  return `${m}m ${s % 60}s`
}

const TABLE_LABELS: [string, string][] = [
  ['rooms', '机房'],
  ['racks', '机柜'],
  ['devices', '设备'],
  ['inspections', '飞检'],
  ['rectifications', '整改单'],
  ['incidents', '故障'],
  ['audit_logs', '审计'],
  ['attachments', '附件'],
]

export function SystemDiagnosticsPanel() {
  const [cleanupResult, setCleanupResult] = useState<OrphanAttachmentCleanupResult | null>(null)
  const [cleanupErr, setCleanupErr] = useState('')

  const { data, isFetching, refetch } = useQuery({
    queryKey: ['system-diagnostics'],
    queryFn: api.systemDiagnostics,
    staleTime: 30_000,
  })

  const cleanupMut = useMutation({
    mutationFn: (dryRun: boolean) => api.cleanupOrphanAttachments({ dry_run: dryRun, min_age_hours: 24 }),
    onSuccess: (res) => {
      setCleanupErr('')
      setCleanupResult(res)
      if (!res.dry_run) {
        void refetch()
      }
    },
    onError: (e: Error) => setCleanupErr(e.message),
  })

  if (!data) {
    return (
      <div className="dcim-card p-5 text-xs" style={{ color: 'var(--text-3)' }}>
        正在加载系统运行诊断与安全基线体检...
      </div>
    )
  }

  return (
    <div className="dcim-card p-5 sm:p-6 space-y-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Activity size={15} className="text-sky-400" />
          <h2 className="text-sm font-semibold">系统运行诊断、安全基线与附件存储体检</h2>
        </div>
        <button
          type="button"
          disabled={isFetching}
          onClick={() => void refetch()}
          className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1"
        >
          <RefreshCw size={12} className={isFetching ? 'animate-spin' : ''} />
          刷新体检
        </button>
      </div>

      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 font-mono tabular-nums text-[11px]">
        <div className="dcim-subcard p-3 space-y-1">
          <div style={{ color: 'var(--text-3)' }}>服务进程</div>
          <div className="font-semibold text-xs">{data.runtime.go_version}</div>
          <div style={{ color: 'var(--text-3)' }}>
            运行 {formatUptime(data.runtime.uptime_seconds)} · 协程 {data.runtime.goroutines} · 堆 {data.runtime.heap_alloc_mb} MB
          </div>
        </div>

        <div className="dcim-subcard p-3 space-y-1">
          <div style={{ color: 'var(--text-3)' }}>PostgreSQL 数据库</div>
          <div className="font-semibold text-xs">
            PG {data.database.version || '16'} · {formatBytes(data.database.database_bytes)}
          </div>
          <div style={{ color: 'var(--text-3)' }}>
            连接池 {data.database.pool.acquired_conns}/{data.database.pool.total_conns} (上限 {data.database.pool.max_conns})
          </div>
        </div>

        <div className="dcim-subcard p-3 space-y-1">
          <div style={{ color: 'var(--text-3)' }}>账号与令牌</div>
          <div className="font-semibold text-xs">
            启用账号 {data.database.active_users} · 活跃令牌 {data.database.active_api_tokens}
          </div>
          <div style={{ color: 'var(--text-3)' }}>
            防爆破锁定中：{data.runtime.locked_accounts} 个
          </div>
        </div>

        <div className="dcim-subcard p-3 space-y-1">
          <div style={{ color: 'var(--text-3)' }}>附件目录磁盘占用</div>
          <div className="font-semibold text-xs">
            {data.storage.total_files} 个文件 · {formatBytes(data.storage.total_bytes)}
          </div>
          <div style={{ color: data.storage.orphan_files > 0 ? '#f59e0b' : 'var(--text-3)' }}>
            孤儿文件 {data.storage.orphan_files} 个（可回收 {data.storage.reclaimable_files} 个 / {formatBytes(data.storage.reclaimable_bytes)}）
          </div>
        </div>
      </div>

      <div className="flex flex-wrap gap-2 font-mono text-[11px]">
        {TABLE_LABELS.map(([k, label]) => (
          <span key={k} className="px-2 py-1 dcim-subcard" style={{ color: 'var(--text-2)' }}>
            {label}: <strong style={{ color: 'var(--text)' }}>{data.database.table_counts[k] ?? 0}</strong>
          </span>
        ))}
      </div>

      <div className="space-y-2">
        <div className="text-[11px] font-medium" style={{ color: 'var(--text-3)' }}>
          生产安全基线自检
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
          {data.security_checks.map((chk) => (
            <div key={chk.key} className="dcim-subcard px-3 py-2 flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="font-medium flex items-center gap-1.5">
                  {chk.status === 'pass' ? (
                    <CheckCircle2 size={13} className="text-emerald-400 shrink-0" />
                  ) : (
                    <ShieldAlert size={13} className="text-amber-400 shrink-0" />
                  )}
                  <span className="truncate">{chk.label}</span>
                </div>
                <div className="text-[11px] mt-0.5" style={{ color: 'var(--text-3)' }}>
                  {chk.detail}
                </div>
              </div>
              <span
                className={`px-1.5 py-0.5 font-mono text-[10px] shrink-0 border ${
                  chk.status === 'pass'
                    ? 'border-emerald-500/35 bg-emerald-500/12 text-emerald-400'
                    : 'border-amber-500/40 bg-amber-500/14 text-amber-400'
                }`}
              >
                {chk.status === 'pass' ? 'PASS' : 'WARN'}
              </span>
            </div>
          ))}
        </div>
      </div>

      <div className="pt-2 border-t flex flex-wrap items-center justify-between gap-2" style={{ borderColor: 'var(--border)' }}>
        <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
          孤儿附件清理仅回收上传目录中未被数据库引用且留存 ≥ 24 小时的孤立文件，不影响正常巡检与整改证据。
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={cleanupMut.isPending}
            onClick={() => cleanupMut.mutate(true)}
            className="sw-btn-ghost py-1 px-2.5"
          >
            预检孤儿附件
          </button>
          <button
            type="button"
            disabled={cleanupMut.isPending || data.storage.reclaimable_files === 0}
            onClick={() => {
              if (window.confirm(`确认清理 ${data.storage.reclaimable_files} 个超过 24 小时的未引用孤儿附件？此操作不可撤销。`)) {
                cleanupMut.mutate(false)
              }
            }}
            className="sw-btn py-1 px-2.5 text-amber-400 border-amber-500/45 inline-flex items-center gap-1 disabled:opacity-45"
          >
            <Trash2 size={12} />
            清理孤儿附件
          </button>
        </div>
      </div>

      {cleanupErr && (
        <div className="px-3 py-2 border border-rose-500/45 bg-rose-500/12 text-rose-400">
          清理失败：{cleanupErr}
        </div>
      )}

      {cleanupResult && (
        <div className="px-3 py-2 border border-sky-500/35 bg-sky-500/10 text-sky-300 font-mono text-[11px]">
          {cleanupResult.dry_run ? '【预检结果】' : '【清理完成】'}
          扫描 {cleanupResult.scanned_files} 个文件 · 发现孤儿 {cleanupResult.orphan_files} 个 ·{' '}
          {cleanupResult.dry_run ? '预计可释放' : '已清理'} {cleanupResult.deleted_count} 个（{formatBytes(cleanupResult.freed_bytes)}）
        </div>
      )}
    </div>
  )
}
