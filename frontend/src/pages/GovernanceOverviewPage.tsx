import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Activity, RefreshCw, Settings2 } from 'lucide-react'
import { api } from '../api/client'
import { StatusBadge } from '../components/ui/StatusBadge'
import { DonutBreakdownChart, HorizontalBarChart } from '../components/telemetry/GovernanceCharts'
import { RadialGauge } from '../components/telemetry/RadialGauge'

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
  const { data: liveEventsData, refetch: refetchEv } = useQuery({
    queryKey: ['home-live-events'],
    queryFn: () => api.events(undefined, 12),
    refetchInterval: refetchMs,
  })
  const { data: ispData, refetch: refetchIsp } = useQuery({
    queryKey: ['home-isp-summaries'],
    queryFn: api.ispSummaries,
    refetchInterval: refetchMs,
  })
  const { data: durData } = useQuery({
    queryKey: ['home-monthly-durations'],
    queryFn: () => api.monthlyDurations(),
    refetchInterval: refetchMs,
  })

  const [cityFilter, setCityFilter] = useState('all')
  const [riskFilter, setRiskFilter] = useState<'all' | 'priority'>('all')
  const [tickerIdx, setTickerIdx] = useState(0)

  const tickerItems = useMemo(() => {
    const evs = (liveEventsData?.items ?? []).map((e) => ({
      id: `ev-${e.id}`,
      badge: e.severity === 'critical' ? 'CRITICAL' : e.severity === 'warning' ? 'WARN' : 'INFO',
      isCrit: e.severity === 'critical',
      title: `${e.device_name || '系统'}: ${e.summary}`,
      meta: new Date(e.occurred_at).toLocaleTimeString(),
      deviceId: e.device_id,
      locationId: e.location_id,
    }))
    const isps = (ispData?.items ?? [])
      .filter((s) => s.is_anomaly)
      .map((s) => ({
        id: `isp-${s.id}`,
        badge: 'ISP 波动',
        isCrit: s.loss_pct >= 3 || s.max_latency_ms >= 150,
        title: `${s.location_name || '专线'} -> ${s.target} 延迟 ${s.max_latency_ms.toFixed(0)}ms / 丢包 ${s.loss_pct.toFixed(1)}%`,
        meta: new Date(s.bucket_minute).toLocaleTimeString(),
        deviceId: undefined,
        locationId: s.location_id,
      }))
    return [...isps, ...evs]
  }, [liveEventsData, ispData])

  useEffect(() => {
    if (tickerItems.length <= 1) return
    const timer = setInterval(() => {
      setTickerIdx((i) => (i + 1) % tickerItems.length)
    }, 4500)
    return () => clearInterval(timer)
  }, [tickerItems.length])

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

  const riskBars = filteredWorkplaces.map((w) => ({
    id: w.location_id,
    label: `${w.city_name}·${w.name}`,
    value: w.risk_score,
    color: tierColor(w.risk_tier),
    detail: `逾期 ${w.overdue_count} · 90天故障 ${w.incidents_90d} · ${w.has_dual_circuits ? '双线' : '单线'}`,
  }))

  const tierCounts = ov.workplaces.reduce(
    (acc, w) => {
      acc[w.risk_tier] = (acc[w.risk_tier] || 0) + 1
      return acc
    },
    {} as Record<string, number>,
  )
  const dualCount = ov.workplaces.filter((w) => w.has_dual_circuits).length
  const dualPct = ov.workplaces.length > 0 ? (dualCount / ov.workplaces.length) * 100 : 0
  const currentTicker = tickerItems[tickerIdx % Math.max(1, tickerItems.length)]

  const durItems = (durData?.items ?? []).slice(0, 6).map((d, idx) => ({
    id: String(idx),
    label: `${d.location_name} (${d.category})`,
    value: d.total_minutes,
    color: d.total_minutes >= 60 ? '#f43f5e' : '#38bdf8',
    detail: `${d.event_count} 次 · 最长 ${d.max_single_minutes} 分钟`,
  }))

  return (
    <div className="space-y-6">
      {/* Live Dynamic Status Strip & Rolling Pulse Ticker */}
      <div className="dcim-card px-4 py-2.5 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="flex items-center gap-3 min-w-0 flex-1">
          <span className="inline-flex items-center gap-1.5 font-mono shrink-0 text-emerald-400">
            <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" />
            <span>{refreshSec > 0 ? `动态同步 ${refreshSec}s` : '手动刷新'}</span>
          </span>
          <span className="font-mono text-[11px] shrink-0" style={{ color: 'var(--text-3)' }}>
            {dataUpdatedAt ? new Date(dataUpdatedAt).toLocaleTimeString() : ''}
          </span>
          {currentTicker ? (
            <button
              onClick={() => {
                if (currentTicker.deviceId) onOpenDevice(currentTicker.deviceId)
                else if (currentTicker.locationId) onOpenRoom(currentTicker.locationId)
              }}
              className="flex items-center gap-2 min-w-0 truncate cursor-pointer hover:underline text-left"
            >
              <span
                className={`px-1.5 py-0.5 text-[10px] font-mono border shrink-0 ${
                  currentTicker.isCrit
                    ? 'border-rose-500/40 bg-rose-500/15 text-rose-400'
                    : 'border-[#3a3c42] bg-[#16161a] text-sky-400'
                }`}
              >
                {currentTicker.badge}
              </span>
              <span className="truncate" style={{ color: 'var(--text-2)' }}>
                {currentTicker.title}
              </span>
              <span className="font-mono text-[10px] shrink-0" style={{ color: 'var(--text-3)' }}>
                {currentTicker.meta}
              </span>
            </button>
          ) : (
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              全网运行平稳，暂无新增告警脉搏
            </span>
          )}
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <button
            onClick={() => {
              void refetchOv()
              void refetchEv()
              void refetchIsp()
            }}
            className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5"
          >
            <RefreshCw size={12} />
            <span>立即刷新</span>
          </button>
          <button onClick={onOpenSettings} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5">
            <Settings2 size={12} />
            <span>设置</span>
          </button>
        </div>
      </div>

      {/* Row 1: Governance Core KPI Strip */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        <div className="dcim-card p-5">
          <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
            高风险 / 必检职场
          </div>
          <div className="text-2xl font-semibold tabular-nums mt-1.5 text-rose-500">
            {ov.high_risk_workplaces}
            <span className="text-sm font-normal ml-1" style={{ color: 'var(--text-3)' }}>
              / {ov.total_workplaces}
            </span>
          </div>
        </div>

        <div className="dcim-card p-5">
          <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
            90 天飞检覆盖率
          </div>
          <div className="text-2xl font-semibold tabular-nums mt-1.5 text-emerald-500">
            {ov.rolling_coverage_pct.toFixed(1)}%
          </div>
          <div className="mt-2 h-1.5 overflow-hidden" style={{ background: 'var(--chart-grid)' }}>
            <div className="h-full bg-emerald-500 transition-all duration-500" style={{ width: `${Math.min(100, ov.rolling_coverage_pct)}%` }} />
          </div>
        </div>

        <button
          onClick={onOpenRectifications}
          className="dcim-card p-5 text-left cursor-pointer hover:border-[#4a4c52] transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              未解决整改单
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
        </button>

        <button
          onClick={onOpenMonitoring}
          className="dcim-card p-5 text-left cursor-pointer hover:border-[#4a4c52] transition flex flex-col justify-between"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              90 天故障事件
            </span>
            {ov.telemetry_enabled && <StatusBadge status="online" label="实时采集" />}
          </div>
          <div className="text-2xl font-semibold tabular-nums mt-1.5">{ov.incidents_90d} 起</div>
        </button>
      </div>

      {/* Row 2: Visual Governance Analytics Strip with Interactive Filters */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="dcim-card p-5 lg:col-span-5">
          <div className="flex flex-wrap items-center justify-between gap-2 mb-2">
            <h2 className="text-sm font-semibold">职场风险排行</h2>
            <div className="flex flex-wrap items-center gap-1 text-[11px]">
              <button
                onClick={() => setRiskFilter(riskFilter === 'all' ? 'priority' : 'all')}
                className={`sw-tab py-1 px-2 ${riskFilter === 'priority' ? 'sw-tab-active' : ''}`}
              >
                仅高危
              </button>
              <select
                value={cityFilter}
                onChange={(e) => setCityFilter(e.target.value)}
                className="dcim-subcard px-2 py-1 text-[11px]"
                style={{ color: 'var(--text-2)' }}
              >
                <option value="all">全部城市</option>
                {cities.map((c) => (
                  <option key={c} value={c}>{c}</option>
                ))}
              </select>
            </div>
          </div>
          <HorizontalBarChart items={riskBars} unit="分" height={220} onBarClick={onOpenRoom} />
        </div>

        <div className="dcim-card p-5 lg:col-span-3">
          <h2 className="text-sm font-semibold mb-2">风险等级分布</h2>
          <DonutBreakdownChart
            height={220}
            centerValue={ov.total_workplaces}
            centerLabel="职场"
            slices={[
              { name: '严重', value: tierCounts.critical || 0, color: '#f43f5e' },
              { name: '高风险', value: tierCounts.high || 0, color: '#f59e0b' },
              { name: '中风险', value: tierCounts.medium || 0, color: '#38bdf8' },
              { name: '低风险', value: tierCounts.low || 0, color: '#10b981' },
            ]}
          />
        </div>

        <div className="dcim-card p-5 lg:col-span-4 flex flex-col justify-between">
          <h2 className="text-sm font-semibold mb-3">核心达标率</h2>
          <div className="grid grid-cols-2 gap-3 my-auto">
            <RadialGauge
              value={ov.rolling_coverage_pct}
              label="90天飞检覆盖"
              sublabel={`${ov.total_workplaces} 个职场`}
              color={ov.rolling_coverage_pct >= 80 ? '#10b981' : '#f59e0b'}
            />
            <RadialGauge
              value={dualPct}
              label="双线冗余"
              sublabel={`${dualCount}/${ov.workplaces.length} 职场`}
              color={dualPct >= 80 ? '#38bdf8' : '#f43f5e'}
            />
          </div>
        </div>
      </div>

      {/* Row 3: Dynamic Live Operations Feed & Monthly Outage Durations */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="dcim-card p-5 lg:col-span-6 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold flex items-center gap-2">
              <Activity size={14} className="text-sky-400" />
              <span>动态故障时长统计（本月）</span>
            </h2>
          </div>
          {durItems.length > 0 ? (
            <HorizontalBarChart items={durItems} unit="分钟" height={190} />
          ) : (
            <div className="dcim-subcard p-8 text-center text-xs" style={{ color: 'var(--text-3)' }}>
              本月暂无中断时长记录
            </div>
          )}
        </div>

        <div className="dcim-card p-5 lg:col-span-6 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">实时链路探测与事件流</h2>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              {tickerItems.length} 条最新动态
            </span>
          </div>
          <div className="space-y-2 max-h-[195px] overflow-y-auto text-xs">
            {tickerItems.slice(0, 6).map((item) => (
              <button
                key={item.id}
                onClick={() => {
                  if (item.deviceId) onOpenDevice(item.deviceId)
                  else if (item.locationId) onOpenRoom(item.locationId)
                }}
                className="w-full dcim-subcard px-3 py-2 flex items-center justify-between gap-2 text-left cursor-pointer hover:border-[#4a4c52] transition"
              >
                <div className="flex items-center gap-2 min-w-0">
                  <span
                    className={`px-1.5 py-0.5 text-[10px] font-mono border shrink-0 ${
                      item.isCrit
                        ? 'border-rose-500/40 bg-rose-500/15 text-rose-400'
                        : 'border-[#3a3c42] bg-[#16161a] text-sky-400'
                    }`}
                  >
                    {item.badge}
                  </span>
                  <span className="truncate">{item.title}</span>
                </div>
                <span className="font-mono text-[11px] shrink-0" style={{ color: 'var(--text-3)' }}>
                  {item.meta}
                </span>
              </button>
            ))}
          </div>
        </div>
      </div>

      {/* Row 4: Risk-Ranked Multi-City Workplaces & Monthly Spot-Check Recommendations */}
      <div className="dcim-card p-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-sm font-semibold">职场列表与飞检排程</h2>
          <div className="flex items-center gap-2">
            <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
              当前显示 {showAllWorkplaces ? filteredWorkplaces.length : Math.min(6, filteredWorkplaces.length)} / {filteredWorkplaces.length} 个职场
            </span>
            {filteredWorkplaces.length > 6 && (
              <button
                type="button"
                onClick={() => setShowAllWorkplaces((v) => !v)}
                className="sw-btn-ghost py-1 px-2.5 text-xs"
              >
                {showAllWorkplaces ? '收起 ▴' : `展开全部 ${filteredWorkplaces.length} 个 ▾`}
              </button>
            )}
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-xs text-left">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2.5 pr-3">职场</th>
                <th className="py-2.5 pr-3">风险分</th>
                <th className="py-2.5 pr-3">未整改 / 逾期</th>
                <th className="py-2.5 pr-3">90天故障</th>
                <th className="py-2.5 pr-3">专线</th>
                <th className="py-2.5 pr-3">上次检查</th>
                <th className="py-2.5 pr-3">排程建议</th>
                <th className="py-2.5 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y tabular-nums" style={{ borderColor: 'var(--border)' }}>
              {filteredWorkplaces.slice(0, showAllWorkplaces ? filteredWorkplaces.length : 6).map((w) => {
                const st =
                  w.risk_tier === 'critical'
                    ? 'critical'
                    : w.risk_tier === 'high'
                      ? 'warning'
                      : w.risk_tier === 'medium'
                        ? 'degraded'
                        : 'online'
                return (
                  <tr key={w.location_id}>
                    <td className="py-3 pr-3">
                      <div className="font-semibold">
                        {w.city_name} · {w.name}
                      </div>
                      <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                        {w.code} · {w.rack_count}柜 / {w.device_count}台
                      </div>
                    </td>
                    <td className="py-3 pr-3">
                      <StatusBadge status={st} label={`${w.risk_score} 分`} pulse={w.risk_tier === 'critical'} />
                    </td>
                    <td className="py-3 pr-3 font-mono">
                      <span>{w.open_rectifications}</span>
                      {w.overdue_count > 0 && <span className="text-rose-500 font-semibold ml-1.5">({w.overdue_count} 逾期)</span>}
                    </td>
                    <td className="py-3 pr-3 font-mono">{w.incidents_90d} 起</td>
                    <td className="py-3 pr-3 font-mono">
                      {w.has_dual_circuits ? (
                        <span className="text-emerald-500">双线正常</span>
                      ) : (
                        <span className="text-amber-500">单线风险</span>
                      )}
                    </td>
                    <td className="py-3 pr-3 font-mono" style={{ color: 'var(--text-2)' }}>
                      {w.last_inspected_date ? `${w.last_inspected_date} (${w.days_since_inspect}天前)` : '从未检查'}
                    </td>
                    <td className="py-3 pr-3">{w.schedule_recommendation}</td>
                    <td className="py-3 text-right space-x-2 whitespace-nowrap">
                      <button onClick={() => onOpenRoom(w.location_id)} className="sw-btn-ghost py-1 px-2.5">
                        机房
                      </button>
                      {canWrite && defaultTemplateId && (
                        <button
                          disabled={quickInspectMut.isPending}
                          onClick={() => quickInspectMut.mutate(w.location_id)}
                          className="sw-btn py-1 px-2.5"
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
    </div>
  )
}
