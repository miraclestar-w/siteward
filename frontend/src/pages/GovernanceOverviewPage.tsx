import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Activity, ArrowRight, CalendarCheck, RefreshCw, Settings2, X } from 'lucide-react'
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
  onOpenDevice,
  onStartMobileInspect,
  onOpenRectifications,
  onOpenMonitoring,
  onOpenSettings,
}: Props) {
  const qc = useQueryClient()
  const [showAllWorkplaces, setShowAllWorkplaces] = useState(false)
  const [cityFilter, setCityFilter] = useState('all')
  const [riskFilter, setRiskFilter] = useState<'all' | 'priority'>('all')
  const [tickerIdx, setTickerIdx] = useState(0)
  const [showPlanModal, setShowPlanModal] = useState(false)
  const [pulseModal, setPulseModal] = useState<{ title: string; badge: string; detail: string; locationId?: string; deviceId?: string } | null>(null)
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
  const { data: liveEventsData, refetch: refetchEv } = useQuery({
    queryKey: ['home-live-events'],
    queryFn: () => api.events(undefined, 10),
    refetchInterval: refetchMs,
  })
  const { data: ispData, refetch: refetchIsp } = useQuery({
    queryKey: ['home-isp-summaries'],
    queryFn: api.ispSummaries,
    refetchInterval: refetchMs,
  })
  const { data: plansData } = useQuery({
    queryKey: ['gov-plans'],
    queryFn: api.inspectionPlans,
  })

  // Dynamic Rotating Live Card Strip (restored per user request)
  const pulseItems = useMemo(() => {
    const out: { id: string; badge: string; isCrit: boolean; title: string; meta: string; locationId?: string; deviceId?: string }[] = []
    if (ov) {
      for (const w of ov.workplaces.filter((x) => x.overdue_count > 0 || x.is_recently_renovated).slice(0, 3)) {
        out.push({
          id: `wp-${w.location_id}`,
          badge: w.overdue_count > 0 ? '整改逾期' : '新改待验',
          isCrit: w.overdue_count > 0,
          title: `${w.city_name} · ${w.name}：${w.overdue_count > 0 ? `${w.overdue_count} 项逾期待闭环` : '刚完成改造待验收'}（风险分 ${w.risk_score}）`,
          meta: w.schedule_recommendation,
          locationId: w.primary_room_id || w.location_id,
        })
      }
    }
    for (const s of (ispData?.items ?? []).filter((x) => x.is_anomaly).slice(0, 4)) {
      out.push({
        id: `isp-${s.id}`,
        badge: '专线波动',
        isCrit: s.loss_pct >= 3 || s.max_latency_ms >= 150,
        title: `${s.location_name || '专线'} → ${s.target} 延迟 ${s.max_latency_ms.toFixed(0)}ms / 丢包 ${s.loss_pct.toFixed(1)}%`,
        meta: new Date(s.bucket_minute).toLocaleTimeString(),
        locationId: s.location_id,
      })
    }
    for (const e of (liveEventsData?.items ?? []).slice(0, 4)) {
      out.push({
        id: `ev-${e.id}`,
        badge: e.severity === 'critical' ? '严重告警' : '动态事件',
        isCrit: e.severity === 'critical',
        title: `${e.device_name || '系统'}: ${e.summary}`,
        meta: new Date(e.occurred_at).toLocaleTimeString(),
        deviceId: e.device_id,
        locationId: e.location_id,
      })
    }
    return out
  }, [ov, ispData, liveEventsData])

  useEffect(() => {
    if (pulseItems.length <= 1) return
    const timer = setInterval(() => setTickerIdx((i) => (i + 1) % pulseItems.length), 4500)
    return () => clearInterval(timer)
  }, [pulseItems.length])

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

  const genPlanMut = useMutation({
    mutationFn: () =>
      api.generateInspectionPlan({
        month: new Date().toISOString().slice(0, 7),
        target_coverage_pct: 50,
      }),
    onSuccess: () => {
      setShowPlanModal(true)
      void qc.invalidateQueries({ queryKey: ['gov-plans'] })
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
    id: w.primary_room_id || w.location_id,
    label: `${w.city_name}·${w.name}`,
    value: w.risk_score,
    color: tierColor(w.risk_tier),
    detail: `逾期 ${w.overdue_count} · 90天故障 ${w.incidents_90d} · ${w.has_dual_circuits ? '双线' : '单线'}`,
  }))

  const dualCount = ov.workplaces.filter((w) => w.has_dual_circuits).length
  const dualPct = ov.workplaces.length > 0 ? (dualCount / ov.workplaces.length) * 100 : 0
  const currentPulse = pulseItems[tickerIdx % Math.max(1, pulseItems.length)]
  const latestPlan = plansData?.items?.[0]

  const durItems = (durData?.items ?? []).slice(0, 5).map((d, idx) => ({
    id: String(idx),
    label: `${d.location_name} (${d.category})`,
    value: d.total_minutes,
    color: d.total_minutes >= 60 ? '#f43f5e' : '#38bdf8',
    detail: `${d.event_count} 次 · 最长 ${d.max_single_minutes} 分钟`,
  }))

  return (
    <div className="space-y-5">
      {/* Live Dynamic Status Card Strip & Rolling Pulse Ticker */}
      <div className="dcim-card px-3.5 py-3 sm:px-4 sm:py-2.5 flex flex-col lg:flex-row lg:items-center lg:justify-between gap-2.5 text-xs">
        <div className="flex items-center gap-2 sm:gap-3 min-w-0 flex-1">
          <span className="inline-flex items-center gap-1.5 font-mono shrink-0 text-emerald-400">
            <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" />
            <span>{refreshSec > 0 ? `动态卡 ${refreshSec}s` : '动态卡'}</span>
          </span>
          <span className="font-mono text-[11px] shrink-0" style={{ color: 'var(--text-3)' }}>
            {dataUpdatedAt ? new Date(dataUpdatedAt).toLocaleTimeString() : ''}
          </span>
          {currentPulse ? (
            <button
              type="button"
              onClick={() =>
                setPulseModal({
                  title: currentPulse.title,
                  badge: currentPulse.badge,
                  detail: `时间/建议: ${currentPulse.meta}`,
                  locationId: currentPulse.locationId,
                  deviceId: currentPulse.deviceId,
                })
              }
              className="flex items-center gap-2 min-w-0 truncate cursor-pointer hover:underline text-left"
            >
              <span
                className={`px-1.5 py-0.5 text-[10px] font-mono border shrink-0 ${
                  currentPulse.isCrit
                    ? 'border-rose-500/40 bg-rose-500/15 text-rose-400'
                    : 'border-[#3a3c42] bg-[#16161a] text-sky-400'
                }`}
              >
                {currentPulse.badge}
              </span>
              <span className="truncate" style={{ color: 'var(--text-2)' }}>
                {currentPulse.title}
              </span>
              <span className="font-mono text-[10px] shrink-0 hidden md:inline" style={{ color: 'var(--text-3)' }}>
                ({tickerIdx % pulseItems.length + 1}/{pulseItems.length})
              </span>
            </button>
          ) : (
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              全网运行平稳，暂无高危治理动态
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 shrink-0">
          {canWrite && (
            <button
              type="button"
              disabled={genPlanMut.isPending}
              onClick={() => (latestPlan && !genPlanMut.isPending ? setShowPlanModal(true) : genPlanMut.mutate())}
              className="sw-btn py-1 px-2.5 inline-flex items-center gap-1"
            >
              <CalendarCheck size={12} />
              <span>{latestPlan ? `本月计划 (${latestPlan.code})` : '生成飞检计划'}</span>
            </button>
          )}
          <button onClick={onOpenMonitoring} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1">
            <span>监控总览</span>
            <ArrowRight size={12} />
          </button>
          <button
            onClick={() => {
              void refetchOv()
              void refetchEv()
              void refetchIsp()
            }}
            className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1"
          >
            <RefreshCw size={12} />
            <span>刷新</span>
          </button>
          <button onClick={onOpenSettings} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1">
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
        <div className="dcim-card p-4 sm:p-5 xl:col-span-7 space-y-4 min-w-0">
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
            <div className="min-w-0">
              <h2 className="text-sm font-semibold">本月必检与整改闭环工作台</h2>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                按职场（聚合多楼层弱电间）显示 {showAllWorkplaces ? filteredWorkplaces.length : Math.min(6, filteredWorkplaces.length)} / {filteredWorkplaces.length} 个
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-1.5 text-[11px] shrink-0">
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
                <button type="button" onClick={() => setShowAllWorkplaces((v) => !v)} className="sw-btn-ghost py-1 px-2">
                  {showAllWorkplaces ? '收起' : `全部 ${filteredWorkplaces.length}`}
                </button>
              )}
            </div>
          </div>

          {/* Mobile Stacked Workplace Cards */}
          <div className="md:hidden space-y-2.5">
            {filteredWorkplaces.slice(0, showAllWorkplaces ? filteredWorkplaces.length : 6).map((w) => {
              const st =
                w.risk_tier === 'critical'
                  ? 'critical'
                  : w.risk_tier === 'high'
                    ? 'warning'
                    : w.risk_tier === 'medium'
                      ? 'degraded'
                      : 'online'
              const targetRoomId = w.primary_room_id || w.location_id
              return (
                <div key={w.location_id} className="dcim-subcard p-3.5 space-y-2.5 text-xs">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="font-semibold flex items-center gap-1.5 flex-wrap">
                        <span>{w.city_name} · {w.name}</span>
                        {w.is_recently_renovated && (
                          <span className="px-1.5 py-0.2 text-[10px] border border-amber-500/40 text-amber-400">新改</span>
                        )}
                      </div>
                      <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                        {w.code} · {w.room_count && w.room_count > 1 ? `${w.room_count}机房 · ` : ''}
                        {w.rack_count}柜 / {w.device_count}台
                      </div>
                    </div>
                    <StatusBadge status={st} label={`${w.risk_score} 分`} pulse={w.risk_tier === 'critical'} />
                  </div>
                  <div className="grid grid-cols-2 gap-2 text-[11px] font-mono pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
                    <div>
                      <span style={{ color: 'var(--text-3)' }}>整改：</span>
                      <span>{w.open_rectifications} 待改</span>
                      {w.overdue_count > 0 && <span className="text-rose-500 ml-1">({w.overdue_count} 逾期)</span>}
                    </div>
                    <div className={w.has_dual_circuits ? 'text-emerald-500' : 'text-amber-500'}>
                      {w.has_dual_circuits ? '双线正常' : '单线风险'} · {w.incidents_90d}起
                    </div>
                    <div className="col-span-2" style={{ color: 'var(--text-2)' }}>
                      上次检查：{w.last_inspected_date ? `${w.last_inspected_date} (${w.days_since_inspect}d)` : '从未检查'} · {w.schedule_recommendation}
                    </div>
                  </div>
                  <div className="grid grid-cols-2 gap-2 pt-1">
                    <button onClick={() => onOpenRoom(targetRoomId)} className="sw-btn-ghost py-1.5 w-full">
                      进入机房
                    </button>
                    {canWrite && defaultTemplateId && (
                      <button
                        disabled={quickInspectMut.isPending}
                        onClick={() => quickInspectMut.mutate(targetRoomId)}
                        className="sw-btn py-1.5 w-full"
                      >
                        发起飞检
                      </button>
                    )}
                  </div>
                </div>
              )
            })}
          </div>

          <div className="hidden md:block overflow-x-auto">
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
                  const targetRoomId = w.primary_room_id || w.location_id
                  return (
                    <tr
                      key={w.location_id}
                      style={{ background: idx % 2 === 0 ? 'rgba(255,255,255,0.015)' : 'rgba(255,255,255,0.035)' }}
                    >
                      <td className="py-2.5 px-2">
                        <div className="font-semibold flex items-center gap-1.5">
                          <span>
                            {w.city_name} · {w.name}
                          </span>
                          {w.is_recently_renovated && (
                            <span className="px-1.5 py-0.2 text-[10px] border border-amber-500/40 text-amber-400">新改</span>
                          )}
                        </div>
                        <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                          {w.code} · {w.room_count && w.room_count > 1 ? `${w.room_count}机房 · ` : ''}
                          {w.rack_count}柜 / {w.device_count}台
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
                        <button onClick={() => onOpenRoom(targetRoomId)} className="sw-btn-ghost py-1 px-2">
                          机房
                        </button>
                        {canWrite && defaultTemplateId && (
                          <button
                            disabled={quickInspectMut.isPending}
                            onClick={() => quickInspectMut.mutate(targetRoomId)}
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

        <div className="xl:col-span-5 space-y-5 min-w-0">
          <div className="dcim-card p-5 space-y-2">
            <h2 className="text-sm font-semibold">职场风险分排行（点击直达主控机房）</h2>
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

      {/* In-Page Pulse Item Popover Card */}
      {pulseModal && (
        <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={() => setPulseModal(null)}>
          <div className="dcim-card p-5 w-full max-w-md space-y-3 text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <span className="px-2 py-0.5 border border-sky-500/40 bg-sky-500/12 text-sky-400 font-mono">{pulseModal.badge}</span>
              <button onClick={() => setPulseModal(null)} className="sw-btn-ghost p-1"><X size={14} /></button>
            </div>
            <div className="text-sm font-semibold">{pulseModal.title}</div>
            <div className="font-mono" style={{ color: 'var(--text-3)' }}>{pulseModal.detail}</div>
            <div className="flex justify-end gap-2 pt-2">
              {pulseModal.deviceId && (
                <button onClick={() => { setPulseModal(null); onOpenDevice(pulseModal.deviceId!) }} className="sw-btn">
                  查看关联设备
                </button>
              )}
              {pulseModal.locationId && (
                <button onClick={() => { setPulseModal(null); onOpenRoom(pulseModal.locationId!) }} className="sw-btn-ghost">
                  进入机房平面图 →
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Auditable Monthly Spot-Check Plan Modal */}
      {showPlanModal && (
        <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={() => setShowPlanModal(false)}>
          <div className="dcim-card p-5 w-full max-w-2xl space-y-4 text-xs max-h-[85vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <div className="text-sm font-semibold">月度飞检抽查计划（可审计随机种子）</div>
                <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  先纳入必检（逾期/新改造/近期故障/单线），再从候选池按确定性随机种子抽样补足覆盖率
                </div>
              </div>
              <div className="flex items-center gap-2">
                {canWrite && (
                  <button disabled={genPlanMut.isPending} onClick={() => genPlanMut.mutate()} className="sw-btn py-1 px-2.5">
                    {genPlanMut.isPending ? '生成中...' : '重新抽签生成'}
                  </button>
                )}
                <button onClick={() => setShowPlanModal(false)} className="sw-btn-ghost p-1"><X size={14} /></button>
              </div>
            </div>

            {latestPlan ? (
              <div className="space-y-3">
                <div className="dcim-subcard p-3 font-mono flex flex-wrap gap-4 text-[11px]">
                  <span>计划单号: {latestPlan.code}</span>
                  <span>月份: {latestPlan.month}</span>
                  <span>目标覆盖: {latestPlan.target_coverage_pct}%</span>
                  <span className="text-sky-400">随机种子: #{latestPlan.random_seed}</span>
                </div>
                <div className="space-y-1.5">
                  {(latestPlan.items ?? []).map((it) => (
                    <div key={it.id} className="dcim-subcard px-3 py-2 flex items-center justify-between gap-2">
                      <div>
                        <span className="font-semibold">{it.site_name}</span>
                        <span className="ml-2 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                          风险 {it.risk_score} 分 · 原因: {it.selection_reason}
                        </span>
                      </div>
                      {canWrite && defaultTemplateId && (
                        <button
                          onClick={() => { setShowPlanModal(false); quickInspectMut.mutate(it.location_id) }}
                          className="sw-btn-ghost py-1 px-2"
                        >
                          执行飞检
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            ) : (
              <div className="dcim-subcard p-6 text-center" style={{ color: 'var(--text-3)' }}>
                暂未生成月度抽样计划
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
