import { shanghaiMonth } from '../lib/shanghaiMonth'
import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  ArrowRight,
  CalendarCheck,
  Camera,
  Maximize2,
  Minimize2,
  Play,
  RefreshCw,
  Settings2,
  ShieldAlert,
  Sparkles,
  Square,
} from 'lucide-react'
import { api } from '../api/client'
import type { GovernanceAnnotation, GovernanceSnapshot } from '../api/types'
import type { RiskFilterMode } from '../app/router'
import {
  GovernancePlanModal,
  GovernancePulseModal,
  GovernanceSnapshotModal,
  type PulseModalPayload,
} from '../components/governance/GovernanceOverviewModals'
import { QuickStartOnboardingCard } from '../components/governance/QuickStartOnboardingCard'
import { StatusBadge } from '../components/ui/StatusBadge'
import {
  ComplianceThresholdGauge,
  DonutBreakdownChart,
  GovernanceTrendAnnotatedChart,
  HorizontalBarChart,
  StatSparklineCard,
} from '../components/telemetry/GovernanceCharts'

interface Props {
  canWrite: boolean
  canApprove: boolean
  refreshSec: number
  telemetryEnabled: boolean
  cityFilter: string
  riskFilter: RiskFilterMode
  windowDays: number
  kiosk: boolean
  playlistSec: number
  onChangeFilters: (patch: {
    city?: string
    riskFilter?: RiskFilterMode
    windowDays?: number
    kiosk?: boolean
    playlistSec?: number
  }) => void
  onOpenRoom: (roomId: string) => void
  onOpenRooms: () => void
  onOpenInspections: () => void
  onOpenDevice: (deviceId: string) => void
  onStartMobileInspect: (inspectionId: string) => void
  onOpenRectifications: () => void
  onOpenMonitoring: () => void
  onOpenSettings: () => void
  onOpenSnapshot: (token: string) => void
}

const WINDOW_OPTIONS = [
  { days: 7, label: '近 7 天' },
  { days: 30, label: '近 30 天' },
  { days: 90, label: '近 90 天' },
  { days: 180, label: '近 180 天' },
]

const ANN_TOGGLES: Array<{ key: GovernanceAnnotation['category']; label: string; dot: string }> = [
  { key: 'inspection', label: '专项飞检', dot: '#38bdf8' },
  { key: 'rectification', label: '整改闭环', dot: '#10b981' },
  { key: 'incident', label: '故障事件', dot: '#f43f5e' },
  { key: 'maintenance', label: '维护静默', dot: '#a855f7' },
]

export function GovernanceOverviewPage({
  canWrite,
  canApprove,
  refreshSec,
  telemetryEnabled,
  cityFilter,
  riskFilter,
  windowDays,
  kiosk,
  playlistSec,
  onChangeFilters,
  onOpenRoom,
  onOpenRooms,
  onOpenInspections,
  onOpenDevice,
  onStartMobileInspect,
  onOpenRectifications,
  onOpenMonitoring,
  onOpenSettings,
  onOpenSnapshot,
}: Props) {
  const qc = useQueryClient()
  const [showAllWorkplaces, setShowAllWorkplaces] = useState(false)
  const [tickerIdx, setTickerIdx] = useState(0)
  const [showPlanModal, setShowPlanModal] = useState(false)
  const [showSnapshotModal, setShowSnapshotModal] = useState(false)
  const [snapshotTitle, setSnapshotTitle] = useState('')
  const [snapshotExpireDays, setSnapshotExpireDays] = useState(30)
  const [copiedId, setCopiedId] = useState('')
  const [enabledAnns, setEnabledAnns] = useState<Record<string, boolean>>({
    inspection: true,
    rectification: true,
    incident: true,
    maintenance: true,
  })
  const [pulseModal, setPulseModal] = useState<PulseModalPayload | null>(null)
  const refetchMs = refreshSec > 0 ? refreshSec * 1000 : false

  const { data: ov,
    isError, isLoading, dataUpdatedAt, refetch: refetchOv } = useQuery({
    queryKey: ['gov-overview'],
    queryFn: api.govOverview,
    refetchInterval: refetchMs,
  })
  const { data: analytics, refetch: refetchAnalytics } = useQuery({
    queryKey: ['gov-analytics', cityFilter, windowDays],
    queryFn: () => api.governanceAnalytics({ city: cityFilter, days: windowDays }),
    refetchInterval: refetchMs,
  })
  const { data: checklistsData } = useQuery({
    queryKey: ['gov-checklists'],
    queryFn: api.checklists,
  })
  const { data: locationsData } = useQuery({
    queryKey: ['locations'],
    queryFn: api.locationsTree,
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
  const { data: snapshotsData } = useQuery({
    queryKey: ['gov-snapshots'],
    queryFn: api.governanceSnapshots,
    enabled: showSnapshotModal,
  })

  // Dynamic Rotating Live Card Strip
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
        month: shanghaiMonth(),
        target_coverage_pct: 50,
      }),
    onSuccess: () => {
      setShowPlanModal(true)
      void qc.invalidateQueries({ queryKey: ['gov-plans'] })
    },
  })

  const createSnapMut = useMutation({
    mutationFn: () =>
      api.createGovernanceSnapshot({
        title: snapshotTitle.trim() || `${cityFilter === 'all' ? '全国' : cityFilter}弱电间治理快照 (${new Date().toISOString().slice(0, 10)})`,
        city: cityFilter === 'all' ? '' : cityFilter,
        window_days: windowDays,
        expire_days: snapshotExpireDays,
      }),
    onSuccess: () => {
      setSnapshotTitle('')
      void qc.invalidateQueries({ queryKey: ['gov-snapshots'] })
    },
  })

  const deleteSnapMut = useMutation({
    mutationFn: (id: string) => api.deleteGovernanceSnapshot(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['gov-snapshots'] })
    },
  })

  if (isError && !ov) return <div role="alert" className="dcim-card p-5">加载失败，请重试。<button className="sw-btn" onClick={() => void refetchOv()}>重试</button></div>

  if (isLoading || !ov) {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        {[1, 2, 3, 4].map((n) => (
          <div key={n} className="dcim-card p-5 h-32 animate-pulse" />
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

  const dualCount = filteredWorkplaces.filter((w) => w.has_dual_circuits).length
  const dualPct = filteredWorkplaces.length > 0 ? (dualCount / filteredWorkplaces.length) * 100 : 0
  const highRiskCount = filteredWorkplaces.filter((w) => w.risk_tier === 'critical' || w.risk_tier === 'high').length
  const openRectSum = filteredWorkplaces.reduce((acc, w) => acc + w.open_rectifications, 0)
  const overdueSum = filteredWorkplaces.reduce((acc, w) => acc + w.overdue_count, 0)
  const currentPulse = pulseItems[tickerIdx % Math.max(1, pulseItems.length)]
  const latestPlan = plansData?.items?.find((plan) => plan.month === shanghaiMonth())

  const durItems = (durData?.items ?? []).slice(0, 5).map((d, idx) => ({
    id: String(idx),
    label: `${d.location_name} (${d.category})`,
    value: d.total_minutes,
    color: d.total_minutes >= 60 ? '#f43f5e' : '#38bdf8',
    detail: `${d.event_count} 次 · 最长 ${d.max_single_minutes} 分钟`,
  }))

  const riskDist = analytics?.risk_distribution ?? {
    critical: filteredWorkplaces.filter((w) => w.risk_tier === 'critical').length,
    high: filteredWorkplaces.filter((w) => w.risk_tier === 'high').length,
    medium: filteredWorkplaces.filter((w) => w.risk_tier === 'medium').length,
    low: filteredWorkplaces.filter((w) => w.risk_tier === 'low').length,
  }
  const riskDonutSlices = [
    { name: '极高危', value: riskDist.critical ?? 0, color: '#f43f5e' },
    { name: '高风险', value: riskDist.high ?? 0, color: '#f59e0b' },
    { name: '中风险', value: riskDist.medium ?? 0, color: '#38bdf8' },
    { name: '健康', value: riskDist.low ?? 0, color: '#10b981' },
  ]

  const esc = analytics?.escalation_summary
  const avgRiskLatest =
    analytics?.risk_score_spark && analytics.risk_score_spark.length > 0
      ? analytics.risk_score_spark[analytics.risk_score_spark.length - 1]
      : filteredWorkplaces.length > 0
        ? filteredWorkplaces.reduce((s, w) => s + w.risk_score, 0) / filteredWorkplaces.length
        : 0

  const copyShareUrl = (snap: GovernanceSnapshot) => {
    const url = `${window.location.origin}/snapshot/${encodeURIComponent(snap.share_token)}`
    void navigator.clipboard?.writeText(url)
    setCopiedId(snap.id)
    setTimeout(() => setCopiedId(''), 1800)
  }

  const onboardingReady = checklistsData !== undefined && locationsData !== undefined
  const approvedChecklistCount = (checklistsData?.items ?? []).filter((t) => t.status === 'approved').length
  const totalRoomCount = (locationsData?.rooms ?? []).length || ov.workplaces.length
  const inspectedRoomCount = ov.workplaces.filter((w) => Boolean(w.last_inspected_date)).length

  return (
    <div className="space-y-5">
      {!kiosk && onboardingReady && (
        <QuickStartOnboardingCard
          roomCount={totalRoomCount}
          approvedChecklistCount={approvedChecklistCount}
          inspectionCount={inspectedRoomCount}
          canWrite={canWrite}
          canApprove={canApprove}
          onOpenRooms={onOpenRooms}
          onOpenInspections={onOpenInspections}
        />
      )}

      {/* Grafana-style Global Variable & Kiosk Control Bar */}
      <div className="dcim-card px-3.5 py-2.5 sm:px-4 flex flex-col xl:flex-row xl:items-center xl:justify-between gap-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2 min-w-0">
          <span className="inline-flex items-center gap-1.5 font-mono text-[11px] px-2 py-0.5 border border-sky-500/30 bg-sky-500/10 text-sky-400">
            <Sparkles size={11} />
            <span>治理变量</span>
          </span>
          {/* City Variable */}
          <label className="inline-flex items-center gap-1.5 dcim-subcard px-2 py-1 text-[11px]">
            <span className="font-mono" style={{ color: 'var(--text-3)' }}>city=</span>
            <select
              value={cityFilter}
              onChange={(e) => onChangeFilters({ city: e.target.value })}
              className="bg-transparent outline-none font-medium"
              style={{ color: 'var(--text-1)' }}
            >
              <option value="all">全部城市</option>
              {cities.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          </label>
          {/* Risk Variable */}
          <button
            type="button"
            onClick={() => onChangeFilters({ riskFilter: riskFilter === 'all' ? 'priority' : 'all' })}
            className={`sw-tab py-1 px-2 text-[11px] font-mono ${riskFilter === 'priority' ? 'sw-tab-active' : ''}`}
          >
            risk={riskFilter === 'priority' ? '高危/必检' : '全部'}
          </button>
          {/* Time Window Selector */}
          <div className="inline-flex items-center border" style={{ borderColor: 'var(--border)' }}>
            {WINDOW_OPTIONS.map((opt) => (
              <button
                key={opt.days}
                type="button"
                onClick={() => onChangeFilters({ windowDays: opt.days })}
                className={`px-2 py-1 text-[11px] font-mono transition ${
                  windowDays === opt.days ? 'bg-sky-500/20 text-sky-400 font-semibold' : 'hover:bg-white/5'
                }`}
                style={{ color: windowDays === opt.days ? undefined : 'var(--text-3)' }}
              >
                {opt.label}
              </button>
            ))}
          </div>
          {esc && (esc.l2_escalate_count > 0 || esc.l1_remind_count > 0 || esc.silenced_count > 0) && (
            <button
              type="button"
              onClick={onOpenRectifications}
              className="inline-flex items-center gap-1.5 px-2 py-1 text-[11px] font-mono border border-rose-500/35 bg-rose-500/10 text-rose-400 hover:bg-rose-500/20"
            >
              <ShieldAlert size={12} />
              <span>
                L2升级 {esc.l2_escalate_count} · L1催办 {esc.l1_remind_count}
                {esc.silenced_count > 0 ? ` · 静默 ${esc.silenced_count}` : ''}
              </span>
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-1.5 shrink-0">
          {canWrite && (
            <button
              type="button"
              onClick={() => setShowSnapshotModal(true)}
              className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1"
              title="固化当前视角为只读分享快照（给管理层/外部审计）"
            >
              <Camera size={12} />
              <span>固化快照</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => onChangeFilters({ playlistSec: playlistSec > 0 ? 0 : 25 })}
            className={`py-1 px-2.5 inline-flex items-center gap-1 ${playlistSec > 0 ? 'sw-btn' : 'sw-btn-ghost'}`}
            title="开启或关闭大屏视图自动轮播"
          >
            {playlistSec > 0 ? <Square size={11} /> : <Play size={11} />}
            <span>{playlistSec > 0 ? `轮播 ${playlistSec}s` : '大屏轮播'}</span>
          </button>
          <button
            type="button"
            onClick={() => onChangeFilters({ kiosk: !kiosk })}
            className={`py-1 px-2.5 inline-flex items-center gap-1 ${kiosk ? 'sw-btn' : 'sw-btn-ghost'}`}
            title="TV / NOC 全屏大屏模式（按 Esc 退出）"
          >
            {kiosk ? <Minimize2 size={12} /> : <Maximize2 size={12} />}
            <span>{kiosk ? '退出大屏' : '大屏模式'}</span>
          </button>
          <button
            onClick={() => {
              void refetchOv()
              void refetchAnalytics()
              void refetchEv()
              void refetchIsp()
            }}
            className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1"
            title="立即刷新"
          >
            <RefreshCw size={12} />
          </button>
        </div>
      </div>

      {/* Live Dynamic Status Card Strip & Rolling Pulse Ticker */}
      <div className="dcim-card px-3.5 py-2.5 sm:px-4 flex flex-col lg:flex-row lg:items-center lg:justify-between gap-2.5 text-xs">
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
                ({(tickerIdx % pulseItems.length) + 1}/{pulseItems.length})
              </span>
            </button>
          ) : (
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              全网运行平稳，暂无高危治理动态
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 shrink-0">
          {(canApprove || (canWrite && latestPlan)) && (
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
          {telemetryEnabled && (
            <button onClick={onOpenMonitoring} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1">
              <span>监控总览</span>
              <ArrowRight size={12} />
            </button>
          )}
          <button onClick={onOpenSettings} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1">
            <Settings2 size={12} />
            <span>策略与规则包</span>
          </button>
        </div>
      </div>

      {/* Row 1: 4 Grafana-Style Stat + Sparkline Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <StatSparklineCard
          label="高危 / 必检职场"
          value={highRiskCount}
          unit={`/ ${filteredWorkplaces.length}`}
          subtitle={`平均风险分 ${avgRiskLatest.toFixed(1)} · 近 90 天故障 ${ov.incidents_90d} 起`}
          sparkline={analytics?.risk_score_spark}
          tone={highRiskCount > 0 ? 'rose' : 'emerald'}
          deltaText={highRiskCount > 0 ? '需优先飞检' : '全线健康'}
          onClick={() => onChangeFilters({ riskFilter: riskFilter === 'priority' ? 'all' : 'priority' })}
        />

        <StatSparklineCard
          label="在途整改 / 逾期闭环"
          value={openRectSum}
          unit={overdueSum > 0 ? `(${overdueSum} 逾期)` : '项在途'}
          subtitle={
            ov.pending_verify_count > 0
              ? `${ov.pending_verify_count} 项已提请复验 · 点击进入整改台 →`
              : '点击进入分级升级与整改闭环台 →'
          }
          sparkline={analytics?.overdue_spark}
          tone={overdueSum > 0 ? 'amber' : 'sky'}
          deltaText={esc && esc.l2_escalate_count > 0 ? `L2 升级 ${esc.l2_escalate_count}` : undefined}
          onClick={onOpenRectifications}
        />

        <StatSparklineCard
          label="治理综合合规趋势"
          value={
            analytics?.trend && analytics.trend.length > 0
              ? analytics.trend[analytics.trend.length - 1].compliance_pct.toFixed(1)
              : ov.rolling_coverage_pct.toFixed(1)
          }
          unit="%"
          subtitle={`90 天滚动飞检覆盖 ${ov.rolling_coverage_pct.toFixed(1)}% · 窗口 ${windowDays}d`}
          sparkline={analytics?.compliance_spark}
          tone="emerald"
          deltaText={`近 ${windowDays} 天`}
        />

        <StatSparklineCard
          label="主备双线合规率"
          value={dualPct.toFixed(1)}
          unit="%"
          subtitle={`${dualCount} / ${filteredWorkplaces.length} 职场已接入双运营商专线`}
          sparkline={analytics?.incidents_spark}
          tone={dualPct >= 80 ? 'sky' : 'amber'}
          deltaText={dualPct >= 80 ? '冗余达标' : '存在单线'}
        />
      </div>

      {/* Row 2: Grafana-Style Annotated Trend Hero (8 cols) + Gauge & Risk Donut (4 cols) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="dcim-card p-4 sm:p-5 xl:col-span-8 space-y-3 min-w-0">
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">治理合规与隐患趋势（事件标注轴 · {windowDays} 天）</h2>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                纵轴绿色带为 ≥90% 健康区、红色带为 ≤75% 告警区；点击图钉标注查看对应飞检 / 故障 / 整改闭环详情
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
              {ANN_TOGGLES.map((t) => {
                const active = enabledAnns[t.key] !== false
                return (
                  <button
                    key={t.key}
                    type="button"
                    onClick={() => setEnabledAnns((prev) => ({ ...prev, [t.key]: !active }))}
                    className={`px-2 py-0.5 border font-mono inline-flex items-center gap-1.5 transition ${
                      active ? 'bg-white/5 border-white/20' : 'opacity-45 border-transparent'
                    }`}
                  >
                    <span className="w-2 h-2 rounded-full" style={{ background: t.dot }} />
                    <span>{t.label}</span>
                  </button>
                )
              })}
            </div>
          </div>

          <GovernanceTrendAnnotatedChart
            trend={analytics?.trend ?? []}
            annotations={analytics?.annotations ?? []}
            enabledCategories={enabledAnns}
            height={270}
            onAnnotationClick={(ann) =>
              setPulseModal({
                title: ann.title,
                badge: ANN_TOGGLES.find((x) => x.key === ann.category)?.label || ann.category,
                detail: `${ann.date} · ${ann.detail}`,
                locationId: ann.location_id,
              })
            }
          />
        </div>

        <div className="xl:col-span-4 grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-1 gap-4 min-w-0">
          <div className="dcim-card p-4">
            <div className="flex items-center justify-between mb-1">
              <span className="text-xs font-semibold">90 天飞检覆盖仪表盘</span>
              <span className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                目标 ≥ 85%
              </span>
            </div>
            <ComplianceThresholdGauge
              value={ov.rolling_coverage_pct}
              label="滚动覆盖率"
              sublabel={`覆盖 ${filteredWorkplaces.filter((w) => w.days_since_inspect <= 90 && w.last_inspected_date).length} / ${filteredWorkplaces.length} 职场`}
              height={155}
            />
          </div>

          <div className="dcim-card p-4">
            <div className="flex items-center justify-between mb-1">
              <span className="text-xs font-semibold">职场风险等级分布</span>
              <span className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                {cityFilter === 'all' ? '全国' : cityFilter}
              </span>
            </div>
            <DonutBreakdownChart
              slices={riskDonutSlices}
              centerValue={filteredWorkplaces.length}
              centerLabel="职场总数"
              height={165}
            />
          </div>
        </div>
      </div>

      {/* Row 3: Core Actionable Workbench (7 cols) + Risk Ranking & Monthly Outage Focus (5 cols) */}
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

      {pulseModal && (
        <GovernancePulseModal
          pulse={pulseModal}
          onClose={() => setPulseModal(null)}
          onOpenDevice={onOpenDevice}
          onOpenRoom={onOpenRoom}
        />
      )}

      {showSnapshotModal && (
        <GovernanceSnapshotModal
          cityFilter={cityFilter}
          windowDays={windowDays}
          snapshotTitle={snapshotTitle}
          snapshotExpireDays={snapshotExpireDays}
          copiedId={copiedId}
          snapshots={snapshotsData?.items ?? []}
          creating={createSnapMut.isPending}
          onTitleChange={setSnapshotTitle}
          onExpireDaysChange={setSnapshotExpireDays}
          onCreate={() => createSnapMut.mutate()}
          onCopyUrl={copyShareUrl}
          onPreview={onOpenSnapshot}
          onDelete={canApprove ? (id) => deleteSnapMut.mutate(id) : undefined}
          onClose={() => setShowSnapshotModal(false)}
        />
      )}

      {showPlanModal && (
        <GovernancePlanModal
          latestPlan={latestPlan}
          canWrite={canWrite}
          canGenerate={canApprove}
          defaultTemplateId={defaultTemplateId}
          generating={genPlanMut.isPending}
          onGenerate={() => genPlanMut.mutate()}
          onQuickInspect={(locationId) => quickInspectMut.mutate(locationId)}
          onClose={() => setShowPlanModal(false)}
        />
      )}
    </div>
  )
}
