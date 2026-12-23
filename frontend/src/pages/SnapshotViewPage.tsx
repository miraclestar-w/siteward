import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, Camera, Clock, Lock, Printer, ShieldCheck } from 'lucide-react'
import { api } from '../api/client'
import { SiteWardLogo } from '../components/ui/SiteWardLogo'
import {
  ComplianceThresholdGauge,
  DonutBreakdownChart,
  GovernanceTrendAnnotatedChart,
  HorizontalBarChart,
  StatSparklineCard,
} from '../components/telemetry/GovernanceCharts'

export function SnapshotViewPage({
  token,
  onBackHome,
}: {
  token: string
  onBackHome: () => void
}) {
  const { data: snap, isLoading, error } = useQuery({
    queryKey: ['public-snapshot', token],
    queryFn: () => api.publicSnapshot(token),
    retry: false,
  })

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center p-6" style={{ background: 'var(--bg-canvas)' }}>
        <div className="dcim-card p-6 text-xs font-mono">正在加载只读治理快照...</div>
      </div>
    )
  }

  if (error || !snap) {
    return (
      <div className="min-h-screen flex items-center justify-center p-6" style={{ background: 'var(--bg-canvas)' }}>
        <div className="dcim-card p-6 max-w-md w-full space-y-3 text-center">
          <div className="text-sm font-semibold text-rose-400">快照不存在或已过期</div>
          <div className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
            {error instanceof Error ? error.message : '链接无效'}
          </div>
          <button onClick={onBackHome} className="sw-btn py-1.5 px-4 text-xs">
            返回系统首页
          </button>
        </div>
      </div>
    )
  }

  const ov = snap.payload?.overview
  const analytics = snap.payload?.analytics
  const workplaces = (ov?.workplaces ?? []).filter(
    (w) => !snap.scope_city || snap.scope_city === 'all' || w.city_name === snap.scope_city,
  )
  const dualCount = workplaces.filter((w) => w.has_dual_circuits).length
  const dualPct = workplaces.length > 0 ? (dualCount / workplaces.length) * 100 : 0
  const riskBars = workplaces.slice(0, 8).map((w) => ({
    id: w.location_id,
    label: `${w.city_name}·${w.name}`,
    value: w.risk_score,
    color:
      w.risk_tier === 'critical'
        ? '#f43f5e'
        : w.risk_tier === 'high'
          ? '#f59e0b'
          : w.risk_tier === 'medium'
            ? '#38bdf8'
            : '#10b981',
    detail: `逾期 ${w.overdue_count} · 90天故障 ${w.incidents_90d}`,
  }))

  const riskDist = analytics?.risk_distribution ?? {}
  const riskSlices = [
    { name: '极高危', value: riskDist.critical ?? 0, color: '#f43f5e' },
    { name: '高风险', value: riskDist.high ?? 0, color: '#f59e0b' },
    { name: '中风险', value: riskDist.medium ?? 0, color: '#38bdf8' },
    { name: '健康', value: riskDist.low ?? 0, color: '#10b981' },
  ]

  return (
    <div className="min-h-screen p-4 sm:p-6 lg:p-8" style={{ background: 'var(--bg-canvas)', color: 'var(--text-1)' }}>
      <div className="max-w-[1360px] mx-auto space-y-5">
        {/* Header Banner */}
        <div className="dcim-card p-4 sm:p-5 flex flex-col md:flex-row md:items-center md:justify-between gap-3">
          <div className="flex items-start gap-3">
            <SiteWardLogo size={32} />
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-base font-semibold">{snap.title}</h1>
                <span className="inline-flex items-center gap-1 px-2 py-0.5 text-[10px] font-mono border border-amber-500/40 bg-amber-500/12 text-amber-400">
                  <Lock size={10} />
                  <span>固化只读快照</span>
                </span>
              </div>
              <div className="text-[11px] font-mono mt-1 flex flex-wrap gap-3" style={{ color: 'var(--text-3)' }}>
                <span className="inline-flex items-center gap-1">
                  <Camera size={11} />
                  范围: {snap.scope_city || '全部城市'} · {snap.window_days} 天窗口
                </span>
                <span className="inline-flex items-center gap-1">
                  <Clock size={11} />
                  固化时间: {new Date(snap.created_at).toLocaleString()}
                </span>
                <span className="inline-flex items-center gap-1">
                  <ShieldCheck size={11} />
                  生成人: {snap.created_by}
                </span>
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0 print:hidden">
            <button onClick={() => window.print()} className="sw-btn-ghost py-1.5 px-3 text-xs inline-flex items-center gap-1.5">
              <Printer size={13} />
              <span>打印 / 导出 PDF</span>
            </button>
            <button onClick={onBackHome} className="sw-btn py-1.5 px-3 text-xs inline-flex items-center gap-1.5">
              <ArrowLeft size={13} />
              <span>进入实时系统</span>
            </button>
          </div>
        </div>

        {/* Stat Cards */}
        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
          <StatSparklineCard
            label="高危 / 必检职场"
            value={ov?.high_risk_workplaces ?? 0}
            unit={`/ ${ov?.total_workplaces ?? workplaces.length}`}
            subtitle={`近 90 天累计故障 ${ov?.incidents_90d ?? 0} 起`}
            sparkline={analytics?.risk_score_spark}
            tone={(ov?.high_risk_workplaces ?? 0) > 0 ? 'rose' : 'emerald'}
          />
          <StatSparklineCard
            label="在途整改 / 逾期"
            value={ov?.open_rectifications ?? 0}
            unit={`(${ov?.overdue_rectifications ?? 0} 逾期)`}
            subtitle={`待复验 ${ov?.pending_verify_count ?? 0} 项`}
            sparkline={analytics?.overdue_spark}
            tone={(ov?.overdue_rectifications ?? 0) > 0 ? 'amber' : 'sky'}
          />
          <StatSparklineCard
            label="90 天滚动飞检覆盖"
            value={(ov?.rolling_coverage_pct ?? 0).toFixed(1)}
            unit="%"
            subtitle={`时间窗口 ${snap.window_days} 天`}
            sparkline={analytics?.compliance_spark}
            tone="emerald"
          />
          <StatSparklineCard
            label="主备双线合规率"
            value={dualPct.toFixed(1)}
            unit="%"
            subtitle={`${dualCount} / ${workplaces.length} 职场已接入双线`}
            sparkline={analytics?.incidents_spark}
            tone={dualPct >= 80 ? 'sky' : 'amber'}
          />
        </div>

        {/* Trend + Gauge & Donut */}
        <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
          <div className="dcim-card p-5 xl:col-span-8 space-y-2">
            <h2 className="text-sm font-semibold">治理合规趋势与事件标注（冻结时刻）</h2>
            <GovernanceTrendAnnotatedChart
              trend={analytics?.trend ?? []}
              annotations={analytics?.annotations ?? []}
              enabledCategories={{ inspection: true, rectification: true, incident: true, maintenance: true }}
              height={260}
            />
          </div>
          <div className="xl:col-span-4 grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-1 gap-4">
            <div className="dcim-card p-4">
              <div className="text-xs font-semibold mb-1">90 天飞检覆盖率</div>
              <ComplianceThresholdGauge value={ov?.rolling_coverage_pct ?? 0} height={150} />
            </div>
            <div className="dcim-card p-4">
              <div className="text-xs font-semibold mb-1">职场风险等级分布</div>
              <DonutBreakdownChart slices={riskSlices} centerValue={workplaces.length} centerLabel="职场数" height={155} />
            </div>
          </div>
        </div>

        {/* Risk Ranking */}
        <div className="dcim-card p-5 space-y-2">
          <h2 className="text-sm font-semibold">重点职场风险评分排行</h2>
          <HorizontalBarChart items={riskBars} unit="分" height={240} />
        </div>
      </div>
    </div>
  )
}
