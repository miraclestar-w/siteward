import { useEffect, useRef, useState } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, GaugeChart, LineChart, PieChart } from 'echarts/charts'
import {
  GridComponent,
  LegendComponent,
  MarkAreaComponent,
  MarkLineComponent,
  MarkPointComponent,
  TooltipComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { GovernanceAnnotation, GovernanceTrendPoint } from '../../api/types'

echarts.use([
  BarChart,
  LineChart,
  PieChart,
  GaugeChart,
  GridComponent,
  LegendComponent,
  TooltipComponent,
  MarkLineComponent,
  MarkPointComponent,
  MarkAreaComponent,
  CanvasRenderer,
])

function useIsDarkMode() {
  const [isDark, setIsDark] = useState(() => !document.documentElement.classList.contains('mode-light'))
  useEffect(() => {
    const sync = () => setIsDark(!document.documentElement.classList.contains('mode-light'))
    const obs = new MutationObserver(sync)
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    return () => obs.disconnect()
  }, [])
  return isDark
}

function tooltipStyle(isDark: boolean) {
  return {
    backgroundColor: isDark ? 'rgba(19, 22, 31, 0.94)' : 'rgba(255, 255, 255, 0.96)',
    borderColor: isDark ? 'rgba(148, 163, 184, 0.22)' : 'rgba(15, 23, 42, 0.12)',
    borderWidth: 1,
    padding: [8, 12],
    textStyle: { color: isDark ? '#f1f5f9' : '#0f172a', fontSize: 12 },
    extraCssText: 'box-shadow: 0 12px 28px rgba(0,0,0,0.28); backdrop-filter: blur(8px); border-radius: 6px;',
  }
}

export interface HorizontalBarItem {
  id?: string
  label: string
  value: number
  color: string
  detail?: string
}

/**
 * Grafana-style Stat Card with live Threshold Color Band + Embedded Smooth Gradient Sparkline.
 */
export function StatSparklineCard({
  label,
  value,
  unit = '',
  subtitle,
  sparkline = [],
  tone = 'sky',
  deltaText,
  onClick,
}: {
  label: string
  value: string | number
  unit?: string
  subtitle?: string
  sparkline?: number[]
  tone?: 'emerald' | 'amber' | 'rose' | 'sky' | 'indigo'
  deltaText?: string
  onClick?: () => void
}) {
  const palette: Record<typeof tone, { stroke: string; fillTop: string; fillBottom: string; badge: string; bar: string }> = {
    emerald: {
      stroke: '#10b981',
      fillTop: 'rgba(16, 185, 129, 0.32)',
      fillBottom: 'rgba(16, 185, 129, 0.0)',
      badge: 'text-emerald-400',
      bar: '#10b981',
    },
    amber: {
      stroke: '#f59e0b',
      fillTop: 'rgba(245, 158, 11, 0.30)',
      fillBottom: 'rgba(245, 158, 11, 0.0)',
      badge: 'text-amber-400',
      bar: '#f59e0b',
    },
    rose: {
      stroke: '#f43f5e',
      fillTop: 'rgba(244, 63, 94, 0.32)',
      fillBottom: 'rgba(244, 63, 94, 0.0)',
      badge: 'text-rose-400',
      bar: '#f43f5e',
    },
    sky: {
      stroke: '#38bdf8',
      fillTop: 'rgba(56, 189, 248, 0.30)',
      fillBottom: 'rgba(56, 189, 248, 0.0)',
      badge: 'text-sky-400',
      bar: '#38bdf8',
    },
    indigo: {
      stroke: '#818cf8',
      fillTop: 'rgba(129, 140, 248, 0.30)',
      fillBottom: 'rgba(129, 140, 248, 0.0)',
      badge: 'text-indigo-400',
      bar: '#818cf8',
    },
  }
  const c = palette[tone]

  // Build smooth SVG sparkline path (zero ECharts instance overhead per KPI card)
  const pts = sparkline.length >= 2 ? sparkline : [0, 0]
  const minV = Math.min(...pts)
  const maxV = Math.max(...pts)
  const span = maxV - minV || 1
  const W = 220
  const H = 44
  const coords = pts.map((v, i) => {
    const x = (i / Math.max(1, pts.length - 1)) * W
    const y = H - 5 - ((v - minV) / span) * (H - 12)
    return { x, y }
  })
  const linePath = coords.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')
  const areaPath = `${linePath} L${W},${H} L0,${H} Z`
  const gradId = `spark-${tone}-${label.replace(/[^a-zA-Z0-9]/g, '')}`
  const lastPt = coords[coords.length - 1]

  return (
    <div
      onClick={onClick}
      className={`dcim-card relative overflow-hidden p-4 flex flex-col justify-between min-h-[124px] transition-colors ${
        onClick ? 'cursor-pointer hover:border-sky-500/40' : ''
      }`}
    >
      {/* Grafana-style top threshold accent bar */}
      <div className="absolute top-0 left-0 right-0 h-[2.5px]" style={{ background: c.bar }} />

      <div className="flex items-start justify-between gap-2 relative z-10">
        <span className="text-[11px] font-medium tracking-wide uppercase" style={{ color: 'var(--text-3)' }}>
          {label}
        </span>
        {deltaText && (
          <span className={`text-[10px] font-mono px-1.5 py-0.5 border border-current/20 ${c.badge}`}>
            {deltaText}
          </span>
        )}
      </div>

      <div className="flex items-baseline gap-1.5 mt-1 relative z-10">
        <span className={`text-2xl sm:text-[28px] font-semibold tabular-nums font-mono tracking-tight ${c.badge}`}>
          {value}
        </span>
        {unit && (
          <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
            {unit}
          </span>
        )}
      </div>

      {subtitle && (
        <div className="text-[11px] mt-0.5 truncate relative z-10" style={{ color: 'var(--text-3)' }}>
          {subtitle}
        </div>
      )}

      {/* Embedded Sparkline */}
      <div className="mt-2 -mx-1 h-[36px] relative">
        <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className="w-full h-full overflow-visible">
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={c.fillTop} />
              <stop offset="100%" stopColor={c.fillBottom} />
            </linearGradient>
          </defs>
          <path d={areaPath} fill={`url(#${gradId})`} />
          <path d={linePath} fill="none" stroke={c.stroke} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
          {lastPt && (
            <circle cx={lastPt.x} cy={lastPt.y} r="3" fill={c.stroke} stroke="var(--bg-card)" strokeWidth="1.5" />
          )}
        </svg>
      </div>
    </div>
  )
}

const ANN_META: Record<GovernanceAnnotation['category'], { color: string; short: string; label: string }> = {
  inspection: { color: '#38bdf8', short: '检', label: '专项飞检' },
  rectification: { color: '#10b981', short: '闭', label: '整改闭环' },
  incident: { color: '#f43f5e', short: '故', label: '故障事件' },
  maintenance: { color: '#a855f7', short: '静', label: '维护静默' },
}

/**
 * Grafana-style Dual-Axis Governance Trend Chart with Threshold Bands & Vertical Event Annotations.
 */
export function GovernanceTrendAnnotatedChart({
  trend,
  annotations,
  enabledCategories,
  height = 285,
  onAnnotationClick,
}: {
  trend: GovernanceTrendPoint[]
  annotations: GovernanceAnnotation[]
  enabledCategories: Record<string, boolean>
  height?: number
  onAnnotationClick?: (ann: GovernanceAnnotation) => void
}) {
  const isDark = useIsDarkMode()
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    if (!elRef.current) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(elRef.current)
    }
    const chart = chartRef.current
    const gridColor = isDark ? 'rgba(148,163,184,0.08)' : 'rgba(15,23,42,0.08)'
    const axisText = isDark ? '#94a3b8' : '#475569'

    const dates = trend.map((t) => t.date)
    const shortDates = dates.map((d) => d.slice(5))
    const filteredAnns = annotations.filter((a) => enabledCategories[a.category] !== false)

    // Group annotations per date so markers never overlap uncontrollably
    const annsByDate = new Map<string, GovernanceAnnotation[]>()
    for (const a of filteredAnns) {
      const idx = dates.indexOf(a.date)
      if (idx === -1) continue
      const list = annsByDate.get(a.date) ?? []
      list.push(a)
      annsByDate.set(a.date, list)
    }

    const markLineData: Array<Record<string, unknown>> = []
    const markPointData: Array<Record<string, unknown>> = []

    annsByDate.forEach((list, dateKey) => {
      const idx = dates.indexOf(dateKey)
      const primary = list[0]
      const meta = ANN_META[primary.category]
      const compVal = trend[idx]?.compliance_pct ?? 90
      markLineData.push({
        xAxis: idx,
        lineStyle: { color: meta.color, type: 'dashed', width: 1.3, opacity: 0.75 },
        label: { show: false },
      })
      markPointData.push({
        name: primary.title,
        coord: [idx, compVal],
        value: list.length > 1 ? `${meta.short}+${list.length - 1}` : meta.short,
        annotation: primary,
        itemStyle: {
          color: meta.color,
          borderColor: isDark ? '#0f172a' : '#ffffff',
          borderWidth: 1.5,
          shadowBlur: 10,
          shadowColor: `${meta.color}66`,
        },
      })
    })

    chart.setOption(
      {
        animationDuration: 420,
        backgroundColor: 'transparent',
        tooltip: {
          trigger: 'axis',
          axisPointer: {
            type: 'cross',
            lineStyle: { color: isDark ? 'rgba(148,163,184,0.35)' : 'rgba(15,23,42,0.25)', type: 'dashed' },
            crossStyle: { color: isDark ? 'rgba(148,163,184,0.25)' : 'rgba(15,23,42,0.2)' },
          },
          ...tooltipStyle(isDark),
          formatter: (params: unknown) => {
            const arr = Array.isArray(params) ? params : [params]
            const first = arr[0] as { dataIndex?: number }
            const idx = first?.dataIndex ?? 0
            const pt = trend[idx]
            if (!pt) return ''
            const dayAnns = annsByDate.get(pt.date) ?? []
            const rows = [
              `<div style="font-weight:600;margin-bottom:6px;font-family:ui-monospace,monospace">${pt.date}</div>`,
              `<div style="display:flex;justify-content:space-between;gap:16px"><span><span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:#10b981;margin-right:6px"></span>治理合规率</span><b style="font-family:ui-monospace,monospace">${pt.compliance_pct.toFixed(1)}%</b></div>`,
              `<div style="display:flex;justify-content:space-between;gap:16px"><span><span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:#38bdf8;margin-right:6px"></span>平均风险分</span><b style="font-family:ui-monospace,monospace">${pt.avg_risk_score.toFixed(1)}</b></div>`,
              `<div style="display:flex;justify-content:space-between;gap:16px"><span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:#f43f5e;margin-right:6px"></span>逾期隐患数</span><b style="font-family:ui-monospace,monospace">${pt.overdue_count}</b></div>`,
              `<div style="display:flex;justify-content:space-between;gap:16px"><span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:#f59e0b;margin-right:6px"></span>在途整改</span><b style="font-family:ui-monospace,monospace">${pt.open_rectifications}</b></div>`,
            ]
            if (dayAnns.length > 0) {
              rows.push(`<div style="margin-top:6px;padding-top:6px;border-top:1px solid rgba(148,163,184,0.2)">`)
              for (const a of dayAnns.slice(0, 3)) {
                const m = ANN_META[a.category]
                rows.push(
                  `<div style="font-size:11px;margin-top:2px"><span style="color:${m.color};font-weight:600">[${m.label}]</span> ${a.title}</div>`,
                )
              }
              if (dayAnns.length > 3) {
                rows.push(`<div style="font-size:10px;opacity:0.7">+ 其余 ${dayAnns.length - 3} 条事件标注</div>`)
              }
              rows.push(`</div>`)
            }
            return rows.join('')
          },
        },
        legend: {
          top: 2,
          right: 8,
          icon: 'roundRect',
          itemWidth: 12,
          itemHeight: 6,
          textStyle: { color: axisText, fontSize: 11 },
        },
        grid: { top: 44, right: 44, bottom: 28, left: 46 },
        xAxis: {
          type: 'category',
          data: shortDates,
          boundaryGap: true,
          axisLine: { lineStyle: { color: gridColor } },
          axisTick: { show: false },
          axisLabel: { color: axisText, fontSize: 11, fontFamily: 'ui-monospace, monospace' },
        },
        yAxis: [
          {
            type: 'value',
            name: '合规率 %',
            min: 40,
            max: 100,
            nameTextStyle: { color: axisText, fontSize: 10, padding: [0, 0, 0, -14] },
            splitLine: { lineStyle: { color: gridColor, type: 'dashed' } },
            axisLabel: { color: axisText, fontSize: 11, formatter: '{value}%' },
          },
          {
            type: 'value',
            name: '逾期/在途',
            minInterval: 1,
            nameTextStyle: { color: axisText, fontSize: 10, padding: [0, -10, 0, 0] },
            splitLine: { show: false },
            axisLabel: { color: axisText, fontSize: 11 },
          },
        ],
        series: [
          {
            name: '合规率 %',
            type: 'line',
            yAxisIndex: 0,
            smooth: 0.35,
            showSymbol: true,
            symbol: 'circle',
            symbolSize: 5,
            lineStyle: {
              width: 2.5,
              color: new echarts.graphic.LinearGradient(0, 0, 1, 0, [
                { offset: 0, color: '#38bdf8' },
                { offset: 1, color: '#10b981' },
              ]),
            },
            itemStyle: { color: '#10b981', borderColor: isDark ? '#0f172a' : '#fff', borderWidth: 1.5 },
            areaStyle: {
              color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                { offset: 0, color: 'rgba(16, 185, 129, 0.28)' },
                { offset: 0.7, color: 'rgba(56, 189, 248, 0.06)' },
                { offset: 1, color: 'rgba(16, 185, 129, 0.0)' },
              ]),
            },
            markArea: {
              silent: true,
              data: [
                [
                  { yAxis: 90, itemStyle: { color: 'rgba(16, 185, 129, 0.05)' } },
                  { yAxis: 100 },
                ],
                [
                  { yAxis: 40, itemStyle: { color: 'rgba(244, 63, 94, 0.045)' } },
                  { yAxis: 75 },
                ],
              ],
            },
            markLine: markLineData.length > 0 ? { silent: true, symbol: ['none', 'none'], data: markLineData } : undefined,
            markPoint:
              markPointData.length > 0
                ? {
                    symbol: 'pin',
                    symbolSize: 30,
                    label: { color: '#ffffff', fontSize: 10, fontWeight: 700 },
                    data: markPointData,
                  }
                : undefined,
            data: trend.map((t) => t.compliance_pct),
          },
          {
            name: '平均风险分',
            type: 'line',
            yAxisIndex: 0,
            smooth: 0.35,
            showSymbol: false,
            lineStyle: { width: 1.8, type: 'dashed', color: '#818cf8' },
            itemStyle: { color: '#818cf8' },
            data: trend.map((t) => t.avg_risk_score),
          },
          {
            name: '逾期隐患',
            type: 'bar',
            yAxisIndex: 1,
            barMaxWidth: 14,
            itemStyle: {
              borderRadius: [4, 4, 0, 0],
              color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                { offset: 0, color: 'rgba(244, 63, 94, 0.85)' },
                { offset: 1, color: 'rgba(244, 63, 94, 0.25)' },
              ]),
            },
            data: trend.map((t) => t.overdue_count),
          },
        ],
      },
      true,
    )

    chart.off('click')
    if (onAnnotationClick) {
      chart.on('click', (params: unknown) => {
        const p = params as { componentType?: string; data?: { annotation?: GovernanceAnnotation } | null }
        if (p?.componentType === 'markPoint' && p?.data?.annotation) {
          onAnnotationClick(p.data.annotation)
        }
      })
    }

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(elRef.current)
    return () => ro.disconnect()
  }, [trend, annotations, enabledCategories, isDark, onAnnotationClick])

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return <div ref={elRef} style={{ height: `${height}px` }} className="w-full" />
}

/**
 * Grafana-style Semi-Circular Compliance / Health Gauge with segmented red-amber-emerald thresholds.
 */
export function ComplianceThresholdGauge({
  value,
  label = '滚动覆盖率',
  sublabel,
  height = 200,
}: {
  value: number
  label?: string
  sublabel?: string
  height?: number
}) {
  const isDark = useIsDarkMode()
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    if (!elRef.current) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(elRef.current)
    }
    const chart = chartRef.current
    const clamped = Math.max(0, Math.min(100, Number.isFinite(value) ? value : 0))
    const activeColor = clamped >= 85 ? '#10b981' : clamped >= 60 ? '#f59e0b' : '#f43f5e'
    const trackColor = isDark ? 'rgba(148,163,184,0.14)' : 'rgba(15,23,42,0.09)'

    chart.setOption({
      animationDuration: 550,
      backgroundColor: 'transparent',
      series: [
        // Outer segmented threshold ring
        {
          type: 'gauge',
          startAngle: 205,
          endAngle: -25,
          min: 0,
          max: 100,
          radius: '94%',
          center: ['50%', '62%'],
          axisLine: {
            lineStyle: {
              width: 4,
              color: [
                [0.6, 'rgba(244, 63, 94, 0.55)'],
                [0.85, 'rgba(245, 158, 11, 0.65)'],
                [1, 'rgba(16, 185, 129, 0.7)'],
              ],
            },
          },
          pointer: { show: false },
          axisTick: { show: false },
          splitLine: { show: false },
          axisLabel: { show: false },
          detail: { show: false },
        },
        // Main progress arc
        {
          type: 'gauge',
          startAngle: 205,
          endAngle: -25,
          min: 0,
          max: 100,
          radius: '84%',
          center: ['50%', '62%'],
          progress: {
            show: true,
            roundCap: true,
            width: 14,
            itemStyle: {
              color: activeColor,
              shadowBlur: 12,
              shadowColor: `${activeColor}55`,
            },
          },
          axisLine: {
            roundCap: true,
            lineStyle: { width: 14, color: [[1, trackColor]] },
          },
          pointer: { show: false },
          axisTick: { show: false },
          splitLine: { show: false },
          axisLabel: { show: false },
          title: {
            show: true,
            offsetCenter: [0, '24%'],
            color: isDark ? '#94a3b8' : '#475569',
            fontSize: 11,
          },
          detail: {
            valueAnimation: true,
            offsetCenter: [0, '-4%'],
            fontSize: 28,
            fontWeight: 700,
            fontFamily: 'ui-monospace, monospace',
            color: activeColor,
            formatter: '{value}%',
          },
          data: [{ value: Number(clamped.toFixed(1)), name: label }],
        },
      ],
    })

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(elRef.current)
    return () => ro.disconnect()
  }, [value, label, isDark])

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return (
    <div className="relative w-full" style={{ height: `${height}px` }}>
      <div ref={elRef} className="w-full h-full" />
      {sublabel && (
        <div
          className="pointer-events-none absolute bottom-1 left-0 right-0 text-center text-[11px] font-mono"
          style={{ color: 'var(--text-3)' }}
        >
          {sublabel}
        </div>
      )}
    </div>
  )
}

export function HorizontalBarChart({
  items,
  unit = '',
  height = 220,
  onBarClick,
}: {
  items: HorizontalBarItem[]
  unit?: string
  height?: number
  onBarClick?: (id: string) => void
}) {
  const isDark = useIsDarkMode()
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    if (!elRef.current) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(elRef.current)
    }
    const chart = chartRef.current
    const gridColor = isDark ? 'rgba(148,163,184,0.08)' : 'rgba(15,23,42,0.07)'
    const trackBg = isDark ? 'rgba(148,163,184,0.07)' : 'rgba(15,23,42,0.05)'
    const axisText = isDark ? '#94a3b8' : '#475569'
    const sorted = [...items].reverse()

    chart.setOption({
      animationDuration: 360,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow', shadowStyle: { color: isDark ? 'rgba(255,255,255,0.03)' : 'rgba(15,23,42,0.03)' } },
        ...tooltipStyle(isDark),
        formatter: (params: unknown) => {
          const arr = Array.isArray(params) ? params : [params]
          const p = arr[0] as { dataIndex?: number }
          const item = sorted[p?.dataIndex ?? 0]
          if (!item) return ''
          return `<div style="font-weight:600;margin-bottom:3px">${item.label}</div><div><span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${item.color};margin-right:6px"></span><b style="font-family:ui-monospace,monospace">${item.value}${unit}</b>${item.detail ? `<div style="opacity:0.78;margin-top:3px;font-size:11px">${item.detail}</div>` : ''}</div>`
        },
      },
      grid: { top: 8, right: 44, bottom: 20, left: 108 },
      xAxis: {
        type: 'value',
        minInterval: 1,
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } },
        axisLabel: { color: axisText, fontSize: 11, fontFamily: 'ui-monospace, monospace' },
      },
      yAxis: {
        type: 'category',
        data: sorted.map((i) => i.label),
        axisLine: { lineStyle: { color: gridColor } },
        axisTick: { show: false },
        axisLabel: { color: axisText, fontSize: 11, width: 102, overflow: 'truncate' },
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 14,
          showBackground: true,
          backgroundStyle: { color: trackBg, borderRadius: [0, 6, 6, 0] },
          data: sorted.map((i) => ({
            value: i.value,
            itemStyle: {
              borderRadius: [0, 6, 6, 0],
              color: new echarts.graphic.LinearGradient(0, 0, 1, 0, [
                { offset: 0, color: `${i.color}99` },
                { offset: 1, color: i.color },
              ]),
            },
          })),
          label: {
            show: true,
            position: 'right',
            color: axisText,
            fontSize: 11,
            fontWeight: 600,
            fontFamily: 'ui-monospace, monospace',
            formatter: `{c}${unit}`,
          },
        },
      ],
    })

    chart.off('click')
    if (onBarClick) {
      chart.on('click', (params: { dataIndex?: number }) => {
        const item = sorted[params.dataIndex ?? -1]
        if (item?.id) onBarClick(item.id)
      })
    }

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(elRef.current)
    return () => ro.disconnect()
  }, [items, unit, isDark, onBarClick])

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return <div ref={elRef} style={{ height: `${height}px` }} className="w-full" />
}

export interface DonutSlice {
  name: string
  value: number
  color: string
}

export function DonutBreakdownChart({
  slices,
  centerLabel,
  centerValue,
  height = 220,
}: {
  slices: DonutSlice[]
  centerLabel?: string
  centerValue?: string | number
  height?: number
}) {
  const isDark = useIsDarkMode()
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    if (!elRef.current) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(elRef.current)
    }
    const chart = chartRef.current
    const textMuted = isDark ? '#94a3b8' : '#475569'
    const nonZero = slices.filter((s) => s.value > 0)
    const displayData =
      nonZero.length > 0
        ? nonZero.map((s) => ({ name: s.name, value: s.value, itemStyle: { color: s.color } }))
        : [{ name: '暂无数据', value: 1, itemStyle: { color: isDark ? '#1f2431' : '#e2e8f0' } }]

    chart.setOption({
      animationDuration: 360,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'item',
        ...tooltipStyle(isDark),
        formatter: '{b}: <b>{c}</b> ({d}%)',
      },
      legend: {
        bottom: 0,
        icon: 'circle',
        itemWidth: 8,
        itemHeight: 8,
        textStyle: { color: textMuted, fontSize: 11 },
      },
      series: [
        {
          type: 'pie',
          radius: ['56%', '78%'],
          center: ['50%', '43%'],
          avoidLabelOverlap: true,
          padAngle: 2,
          itemStyle: {
            borderRadius: 4,
            borderColor: isDark ? '#121315' : '#ffffff',
            borderWidth: 2,
          },
          emphasis: {
            scale: true,
            scaleSize: 5,
          },
          label: { show: false },
          data: displayData,
        },
      ],
    })

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(elRef.current)
    return () => ro.disconnect()
  }, [slices, isDark])

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return (
    <div className="relative w-full" style={{ height: `${height}px` }}>
      <div ref={elRef} className="w-full h-full" />
      {(centerValue !== undefined || centerLabel) && (
        <div
          className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center"
          style={{ paddingBottom: '28px' }}
        >
          {centerValue !== undefined && <div className="text-xl font-semibold tabular-nums font-mono">{centerValue}</div>}
          {centerLabel && (
            <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
              {centerLabel}
            </div>
          )}
        </div>
      )}
    </div>
  )
}

export interface GroupedSeries {
  name: string
  color: string
  values: number[]
}

export function GroupedBarChart({
  categories,
  series,
  unit = '',
  height = 220,
}: {
  categories: string[]
  series: GroupedSeries[]
  unit?: string
  height?: number
}) {
  const isDark = useIsDarkMode()
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    if (!elRef.current) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(elRef.current)
    }
    const chart = chartRef.current
    const gridColor = isDark ? 'rgba(148,163,184,0.08)' : 'rgba(15,23,42,0.07)'
    const axisText = isDark ? '#94a3b8' : '#475569'
    const compact = elRef.current.clientWidth > 0 && elRef.current.clientWidth < 520

    chart.setOption({
      animationDuration: 360,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        ...tooltipStyle(isDark),
      },
      legend: {
        top: 0,
        right: 8,
        icon: 'roundRect',
        itemWidth: 10,
        itemHeight: 8,
        textStyle: { color: axisText, fontSize: 11 },
      },
      grid: { top: 32, right: 12, bottom: compact ? 52 : 28, left: 42 },
      xAxis: {
        type: 'category',
        data: categories,
        axisLine: { lineStyle: { color: gridColor } },
        axisTick: { show: false },
        axisLabel: {
          color: axisText,
          fontSize: compact ? 10 : 11,
          interval: 0,
          rotate: compact ? 24 : 0,
          overflow: 'truncate',
          width: compact ? 64 : 88,
        },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } },
        axisLabel: { color: axisText, fontSize: 11, formatter: `{value}${unit}` },
      },
      series: series.map((s) => ({
        name: s.name,
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: {
          borderRadius: [4, 4, 0, 0],
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: s.color },
            { offset: 1, color: `${s.color}77` },
          ]),
        },
        data: s.values,
      })),
    })

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(elRef.current)
    return () => ro.disconnect()
  }, [categories, series, unit, isDark])

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return <div ref={elRef} style={{ height: `${height}px` }} className="w-full" />
}
