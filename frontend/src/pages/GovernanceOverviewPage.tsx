import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Activity, ArrowRight, RefreshCw, Settings2 } from 'lucide-react'
import { api } from '../api/client'
import { StatusBadge } from '../components/ui/StatusBadge'
import { HorizontalBarChart } from '../components/telemetry/GovernanceCharts'

interface Props {
  canWrite: boolean
  refreshSec: number
  onOpenRoom: (roomId: string) => void
  onOpenDevice: (deviceId: string) => void
  onStartMobileInspect: (inspectionId: string) => void
  onOpenRectifications: () => void
  onOpenMonitoring: () => void
  onOpenSettings: () => void
}

export function GovernanceOverviewPage({
  canWrite,
  refreshSec,
  onOpenRoom,
  onStartMobileInspect,
  onOpenRectifications,
  onOpenMonitoring,
  onOpenSettings,
}: Props) {
  const qc = useQueryClient()
  const [showAllWorkplaces, setShowAllWorkplaces] = useState(false)
  const [cityFilter, setCityFilter] = useState('all')
  const [riskFilter, setRiskFilter] = useState<'all' | 'priority'>('all')
  const refetchMs = refreshSec > 0 ? refreshSec * 1000 : false

  const { data: ov, isLoading, dataUpdatedAt, refetch: refetchOv } = useQuery({
    queryKey: ['gov-overview'],
    queryFn: api.govOverview,
    refetchInterval: refetchMs,
  })
  const { data: checklistsData } = useQuery({
    queryKey: ['gov-checklists'],
    queryFn: api.checklists,
  })
  const { data: durData } = useQuery({
    queryKey: ['home-monthly-durations'],
    queryFn: () => api.monthlyDurations(),
    refetchInterval: refetchMs,
  })

  const defaultTemplateId =
    (checklistsData?.items ?? []).find((t) => t.status === 'approved' && t.category === 'comprehensive')?.id ||
    (checklistsData?.items ?? []).find((t) => t.status === 'approved')?.id ||
    ''

  const quickInspectMut = useMutation({
    mutationFn: (locId: string) =>
      api.createInspection({
        location_id: locId,
        template_id: defaultTemplateId,
        inspection_type: 'spot_check',
        schedule_reason: 'risk_priority',
        summary: '按风险分优先级发起现场飞检',
      }),
    onSuccess: (created) => {
      void qc.invalidateQueries({ queryKey: ['gov-inspections'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
      onStartMobileInspect(created.id)
    },
  })

  if (isLoading || !ov) {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        {[1, 2, 3, 4].map((n) => (
          <div key={n} className="dcim-card p-5 h-28 animate-pulse" />
        ))}
      </div>
    )
  }

  const cities = Array.from(new Set(ov.workplaces.map((w) => w.city_name)))
  const filteredWorkplaces = ov.workplaces.filter((w) => {
    if (cityFilter !== 'all' && w.city_name !== cityFilter) return false
    if (riskFilter === 'priority' && w.risk_tier !== 'critical' && w.risk_tier !== 'high') return false
    return true
  })

  const tierColor = (tier: string) =>
    tier === 'critical' ? '#f43f5e' : tier === 'high' ? '#f59e0b' : tier === 'medium' ? '#38bdf8' : '#10b981'

  const riskBars = filteredWorkplaces.slice(0, 8).map((w) => ({
    id: w.location_id,
    label: `${w.city_name}·${w.name}`,
    value: w.risk_score,
    color: tierColor(w.risk_tier),
    detail: `逾期 ${w.overdue_count} · 90天故障 ${w.incidents_90d} · ${w.has_dual_circuits ? '双线' : '单线'}`,
  }))

  const dualCount = ov.workplaces.filter((w) => w.has_dual_circuits).length
  const dualPct = ov.workplaces.length > 0 ? (dualCount / ov.workplaces.length) * 100 : 0

  const durItems = (durData?.items ?? []).slice(0, 5).map((d, idx) => ({
    id: String(idx),
    label: `${d.location_name} (${d.category})`,
    value: d.total_minutes,
    color: d.total_minutes >= 60 ? '#f43f5e' : '#38bdf8',
    detail: `${d.event_count} 次 · 最长 ${d.max_single_minutes} 分钟`,
  }))

  return (
    <div className="space-y-5">
      {/* Focused Governance Header Bar */}
      <div className="dcim-card px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="space-y-0.5">
          <div className="text-sm font-semibold">风险总览 · 职场治理与飞检排程中心</div>
          <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
            聚焦逾期整改、单线风险与飞检优先排序
            {dataUpdatedAt ? ` · 更新于 ${new Date(dataUpdatedAt).toLocaleTimeString()}` : ''}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button onClick={onOpenMonitoring} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5">
            <span>查看监控总览</span>
            <ArrowRight size={12} />
          </button>
          <button onClick={() => void refetchOv()} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5">
            <RefreshCw size={12} />
            <span>刷新</span>
          </button>
          <button onClick={onOpenSettings} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5">
            <Settings2 size={12} />
            <span>设置</span>
          </button>
        </div>
      </div>

      {/* Row 1: 4 Non-Overlapping Governance KPIs */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        <div className="dcim-card p-5">
          <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
            本月必检 / 高危职场
          </div>
          <div className="text-2xl font-semibold tabular-nums mt-1.5 text-rose-500">
            {ov.high_risk_workplaces}
            <span className="text-sm font-normal ml-1" style={{ color: 'var(--text-3)' }}>
              / {ov.total_workplaces}
            </span>
          </div>
          <div className="text-[11px] mt-1 font-mono" style={{ color: 'var(--text-3)' }}>
            近 90 天累计故障 {ov.incidents_90d} 起
          </div>
        </div>

        <button
          onClick={onOpenRectifications}
          className="dcim-card p-5 text-left cursor-pointer hover:border-[#4a4c52] transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              未闭环整改（含逾期）
            </span>
            {ov.pending_verify_count > 0 && (
              <span className="px-2 py-0.5 border border-sky-500/35 text-[11px] font-mono bg-sky-500/12 text-sky-400">
                {ov.pending_verify_count} 待复验
              </span>
            )}
          </div>
          <div className="text-2xl font-semibold tabular-nums mt-1.5">
            {ov.open_rectifications}
            {ov.overdue_rectifications > 0 && (
              <span className="text-sm font-mono text-rose-500 ml-2">{ov.overdue_rectifications} 逾期</span>
            )}
          </div>
          <div className="text-[11px] mt-1 font-mono" style={{ color: 'var(--text-3)' }}>
            点击进入整改跟踪台 →
          </div>
        </button>

        <div className="dcim-card p-5">
          <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
            90 天飞检滚动覆盖
          </div>
          <div className="text-2xl font-semibold tabular-nums mt-1.5 text-emerald-500">
            {ov.rolling_coverage_pct.toFixed(1)}%
          </div>
          <div className="mt-2 h-1.5 overflow-hidden" style={{ background: 'var(--chart-grid)' }}>
            <div className="h-full bg-emerald-500 transition-all duration-500" style={{ width: `${Math.min(100, ov.rolling_coverage_pct)}%` }} />
          </div>
        </div>

        <div className="dcim-card p-5">
          <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
            主备双线合规率
          </div>
          <div className={`text-2xl font-semibold tabular-nums mt-1.5 ${dualPct >= 80 ? 'text-sky-400' : 'text-amber-400'}`}>
            {dualPct.toFixed(1)}%
          </div>
          <div className="text-[11px] mt-1 font-mono" style={{ color: 'var(--text-3)' }}>
            {dualCount} / {ov.workplaces.length} 职场已接入双运营商专线
          </div>
        </div>
      </div>

      {/* Row 2: Core Actionable Workbench (7 cols) + Risk Ranking & Monthly Outage Focus (5 cols) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="dcim-card p-5 xl:col-span-7 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">本月必检与整改闭环工作台</h2>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                显示 {showAllWorkplaces ? filteredWorkplaces.length : Math.min(6, filteredWorkplaces.length)} / {filteredWorkplaces.length} 个职场
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
              <button
                type="button"
                onClick={() => setRiskFilter(riskFilter === 'all' ? 'priority' : 'all')}
                className={`sw-tab py-1 px-2 ${riskFilter === 'priority' ? 'sw-tab-active' : ''}`}
              >
                仅高危/必检
              </button>
              <select
                value={cityFilter}
                onChange={(e) => setCityFilter(e.target.value)}
                className="dcim-subcard px-2 py-1 text-[11px]"
                style={{ color: 'var(--text-2)' }}
              >
                <option value="all">全部城市</option>
                {cities.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
              {filteredWorkplaces.length > 6 && (
                <button
                  type="button"
                  onClick={() => setShowAllWorkplaces((v) => !v)}
                  className="sw-btn-ghost py-1 px-2"
                >
                  {showAllWorkplaces ? '收起' : `全部 ${filteredWorkplaces.length}`}
                </button>
              )}
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-xs text-left border-collapse">
              <thead>
                <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                  <th className="py-2 pr-3">职场</th>
                  <th className="py-2 pr-3">风险分</th>
                  <th className="py-2 pr-3">整改 / 专线</th>
                  <th className="py-2 pr-3">上次检查</th>
                  <th className="py-2 pr-3">排程建议</th>
                  <th className="py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody className="tabular-nums">
                {filteredWorkplaces.slice(0, showAllWorkplaces ? filteredWorkplaces.length : 6).map((w, idx) => {
                  const st =
                    w.risk_tier === 'critical'
                      ? 'critical'
                      : w.risk_tier === 'high'
                        ? 'warning'
                        : w.risk_tier === 'medium'
                          ? 'degraded'
                          : 'online'
                  return (
                    <tr
                      key={w.location_id}
                      style={{ background: idx % 2 === 0 ? 'rgba(255,255,255,0.015)' : 'rgba(255,255,255,0.035)' }}
                    >
                      <td className="py-2.5 px-2">
                        <div className="font-semibold">
                          {w.city_name} · {w.name}
                        </div>
                        <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                          {w.code} · {w.rack_count}柜 / {w.device_count}台
                        </div>
                      </td>
                      <td className="py-2.5 pr-3">
                        <StatusBadge status={st} label={`${w.risk_score} 分`} pulse={w.risk_tier === 'critical'} />
                      </td>
                      <td className="py-2.5 pr-3 font-mono">
                        <div>
                          {w.open_rectifications} 待改
                          {w.overdue_count > 0 && <span className="text-rose-500 ml-1">({w.overdue_count} 逾期)</span>}
                        </div>
                        <div className={`text-[11px] ${w.has_dual_circuits ? 'text-emerald-500' : 'text-amber-500'}`}>
                          {w.has_dual_circuits ? '双线正常' : '单线风险'} · {w.incidents_90d}起故障
                        </div>
                      </td>
                      <td className="py-2.5 pr-3 font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
                        {w.last_inspected_date ? `${w.last_inspected_date} (${w.days_since_inspect}d)` : '从未检查'}
                      </td>
                      <td className="py-2.5 pr-3 text-[11px]">{w.schedule_recommendation}</td>
                      <td className="py-2.5 pr-2 text-right space-x-1.5 whitespace-nowrap">
                        <button onClick={() => onOpenRoom(w.location_id)} className="sw-btn-ghost py-1 px-2">
                          机房
                        </button>
                        {canWrite && defaultTemplateId && (
                          <button
                            disabled={quickInspectMut.isPending}
                            onClick={() => quickInspectMut.mutate(w.location_id)}
                            className="sw-btn py-1 px-2"
                          >
                            发起飞检
                          </button>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>

        <div className="xl:col-span-5 space-y-5">
          <div className="dcim-card p-5 space-y-2">
            <h2 className="text-sm font-semibold">职场风险分排行（点击直达机房）</h2>
            <HorizontalBarChart items={riskBars} unit="分" height={235} onBarClick={onOpenRoom} />
          </div>

          <div className="dcim-card p-5 space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold flex items-center gap-2">
                <Activity size={14} className="text-sky-400" />
                <span>本月故障累计中断时长</span>
              </h2>
              <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                Top {durItems.length} 归档复盘
              </span>
            </div>
            {durItems.length > 0 ? (
              <HorizontalBarChart items={durItems} unit="分钟" height={175} />
            ) : (
              <div className="dcim-subcard p-6 text-center text-xs" style={{ color: 'var(--text-3)' }}>
                本月暂无中断时长记录
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
