import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { StatusBadge } from '../components/ui/StatusBadge'

interface Props {
  canEdit: boolean
  onOpenDevice: (deviceId: string) => void
}

export function EventsPage({ canEdit, onOpenDevice }: Props) {
  const qc = useQueryClient()
  const [sev, setSev] = useState('')
  const [showMaint, setShowMaint] = useState(false)
  const [mwTitle, setMwTitle] = useState('')
  const [mwHours, setMwHours] = useState(2)
  const { data, isError, refetch } = useQuery({
    queryKey: ['events', sev],
    queryFn: () => api.events(sev || undefined, 80),
    refetchInterval: 10000,
  })
  const { data: mwData } = useQuery({
    queryKey: ['maintenance-windows'],
    queryFn: api.maintenanceWindows,
    enabled: showMaint,
  })
  const createMwMut = useMutation({
    mutationFn: () => api.createMaintenanceWindow({ title: mwTitle, hours: mwHours }),
    onSuccess: () => {
      setMwTitle('')
      void qc.invalidateQueries({ queryKey: ['maintenance-windows'] })
    },
  })
  const deleteMwMut = useMutation({
    mutationFn: (id: string) => api.deleteMaintenanceWindow(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['maintenance-windows'] }),
  })

  const ackMut = useMutation({
    mutationFn: (id: number) => api.ackEvent(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['events'] })
      void qc.invalidateQueries({ queryKey: ['overview'] })
    },
  })

  const resolveMut = useMutation({
    mutationFn: (id: number) => api.resolveEvent(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['events'] })
      void qc.invalidateQueries({ queryKey: ['overview'] })
    },
  })

  if (isError && !data) return <div role="alert">告警加载失败。<button onClick={() => void refetch()}>重试</button></div>

  const items = data?.items ?? []

  return (
    <div className="dcim-card p-4 sm:p-6 space-y-4">
      <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-2.5">
        <div>
          <h2 className="text-sm font-semibold">告警中心</h2>
        </div>
        <div className="flex items-center gap-1.5 flex-wrap">
          {canEdit && (
            <button onClick={() => setShowMaint(!showMaint)} className="sw-btn-ghost">
              {showMaint ? '收起维护窗口' : '维护窗口'}
            </button>
          )}
          {(
            [
              ['', '全部'],
              ['critical', '严重'],
              ['warning', '警告'],
              ['info', '信息'],
            ] as const
          ).map(([k, label]) => (
            <button key={k} onClick={() => setSev(k)} className={`sw-tab ${sev === k ? 'sw-tab-active' : ''}`}>
              {label}
            </button>
          ))}
        </div>
      </div>

      {showMaint && (
        <div className="dcim-subcard p-4 space-y-3 text-xs">
          <div className="flex flex-wrap gap-2">
            <input
              value={mwTitle}
              onChange={(e) => setMwTitle(e.target.value)}
              placeholder="维护窗口说明（如 北京机房夜间割接，期间抑制告警通知）"
              className="w-full sm:flex-1 min-w-0 dcim-card px-3 py-1.5"
              style={{ color: 'var(--text)' }}
            />
            <input
              type="number"
              value={mwHours}
              onChange={(e) => setMwHours(Number(e.target.value))}
              className="w-20 dcim-card px-2.5 py-1.5 font-mono"
              style={{ color: 'var(--text)' }}
            />
            <button
              disabled={!mwTitle.trim() || createMwMut.isPending}
              onClick={() => createMwMut.mutate()}
              className="sw-btn"
            >
              添加静默窗口
            </button>
          </div>
          <div className="space-y-1.5">
            {(mwData?.items ?? []).map((w) => (
              <div key={w.id} className="dcim-card px-3 py-2 flex items-center justify-between">
                <span>
                  {w.title} · 截止 {new Date(w.end_at).toLocaleString()}
                </span>
                <button onClick={() => deleteMwMut.mutate(w.id)} className="text-rose-400 cursor-pointer hover:underline">
                  删除
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="divide-y text-xs" style={{ borderColor: 'var(--border)' }}>
        {items.map((ev) => {
          const isOpen = !ev.resolved_at
          const isAcked = Boolean(ev.acked_at)
          const st = ev.severity === 'critical' ? 'critical' : ev.severity === 'warning' ? 'warning' : 'online'
          return (
            <div key={ev.id} className="py-3.5 flex flex-wrap items-center justify-between gap-3" style={{ borderColor: 'var(--border)' }}>
              <div className="flex items-center gap-3 min-w-0 flex-1">
                <StatusBadge status={st} label={ev.event_type} pulse={isOpen && !isAcked && ev.severity === 'critical'} />
                <div className="min-w-0">
                  <div className="truncate font-medium">{ev.summary}</div>
                  <div className="text-[11px] font-mono mt-0.5 flex items-center gap-2 flex-wrap" style={{ color: 'var(--text-3)' }}>
                    <span>来源: {ev.source}</span>
                    {ev.device_id && (
                      <button
                        onClick={() => onOpenDevice(ev.device_id!)}
                        className="text-sky-400 hover:underline cursor-pointer"
                      >
                        设备: {ev.device_name || ev.device_id.slice(0, 8)} →
                      </button>
                    )}
                    {ev.if_name && <span>接口: {ev.if_name}</span>}
                    {(ev.hit_count ?? 1) > 1 && <span className="px-1.5 py-0.5 border border-[#3a3c42] bg-[#16161a] text-[#e5e5e4]">聚合 ×{ev.hit_count}</span>}
                    {ev.suppressed && <span className="px-1.5 py-0.5 bg-slate-500/20 text-slate-400">维护静默</span>}
                    {ev.acked_by && <span className="text-amber-400">已由 {ev.acked_by} 确认</span>}
                  </div>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between sm:justify-end gap-2 w-full sm:w-auto shrink-0">
                <span className="font-mono mr-1" style={{ color: 'var(--text-3)' }}>
                  {new Date(ev.occurred_at).toLocaleString()}
                </span>
                {!isOpen ? (
                  <span className="px-2 py-0.5 bg-emerald-500/12 text-emerald-500 font-mono text-[11px]">
                    已恢复
                  </span>
                ) : (
                  <>
                    {!isAcked && (
                      <button
                        disabled={!canEdit || ackMut.isPending}
                        onClick={() => ackMut.mutate(ev.id)}
                        className="sw-btn-ghost py-1 px-2.5 text-[11px]"
                      >
                        确认
                      </button>
                    )}
                    <button
                      disabled={!canEdit || resolveMut.isPending}
                      onClick={() => resolveMut.mutate(ev.id)}
                      className="sw-btn py-1 px-2.5 text-[11px] border-emerald-500/45 text-emerald-400"
                    >
                      标为已恢复
                    </button>
                  </>
                )}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
