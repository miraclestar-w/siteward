import { useEffect, useRef } from 'react'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, MarkPointComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { EventItem, TelemetrySeries } from '../../api/types'

// Modular tree-shaken ECharts registration (~65% smaller bundle than full import)
echarts.use([LineChart, GridComponent, TooltipComponent, MarkPointComponent, CanvasRenderer])

interface Props {
  series: TelemetrySeries[]
  events?: EventItem[]
  height?: number
  isDark: boolean
}

export function EChartsAreaChart({ series, events = [], height = 220, isDark }: Props) {
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)

  useEffect(() => {
    if (!elRef.current) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(elRef.current)
    }
    const chart = chartRef.current

    const primaryPts = series[0]?.points ?? []
    const labels = primaryPts.map((p) => {
      const d = new Date(p.ts * 1000)
      return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
    })

    const gridColor = isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.07)'
    const axisText = isDark ? '#6b7280' : '#64748b'
    const unit = series[0]?.unit || 'Mbps'

    const markPoints = events
      .filter((e) => e.severity === 'critical' || e.severity === 'warning')
      .slice(0, 3)
      .map((e, idx) => {
        const ptIdx = Math.max(0, Math.min(primaryPts.length - 1, primaryPts.length - 2 - idx * 4))
        const val = primaryPts[ptIdx]?.value ?? 0
        return {
          name: e.event_type,
          coord: [ptIdx, val],
          value: e.event_type,
          itemStyle: { color: e.severity === 'critical' ? '#f43f5e' : '#f59e0b' },
        }
      })

    const colors = ['#6366f1', '#38bdf8', '#10b981']
    chart.setOption({
      animationDuration: 250,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        backgroundColor: isDark ? '#191d27' : '#ffffff',
        borderColor: isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)',
        textStyle: { color: isDark ? '#f3f4f6' : '#0f172a', fontSize: 12 },
      },
      grid: { top: 20, right: 16, bottom: 26, left: 48 },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: labels,
        axisLine: { lineStyle: { color: gridColor } },
        axisLabel: { color: axisText, fontSize: 11 },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } },
        axisLabel: {
          color: axisText,
          fontSize: 11,
          formatter: (v: number) => `${v.toFixed(v >= 10 ? 0 : 1)}`,
        },
      },
      series: series.map((s, i) => ({
        name: `${s.name} (${unit})`,
        type: 'line',
        smooth: true,
        showSymbol: false,
        lineStyle: { width: i === 0 ? 2.2 : 1.7, type: i === 1 ? 'dashed' : 'solid', color: colors[i % colors.length] },
        itemStyle: { color: colors[i % colors.length] },
        areaStyle:
          i === 0
            ? {
                color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                  { offset: 0, color: 'rgba(99, 102, 241, 0.24)' },
                  { offset: 1, color: 'rgba(99, 102, 241, 0.01)' },
                ]),
              }
            : undefined,
        data: s.points.map((p) => Number(p.value.toFixed(2))),
        markPoint: i === 0 && markPoints.length > 0 ? { symbolSize: 32, label: { fontSize: 9, color: '#fff' }, data: markPoints } : undefined,
      })),
    })

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(elRef.current)
    return () => ro.disconnect()
  }, [series, events, isDark])

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return <div ref={elRef} style={{ height: `${height}px` }} className="w-full" />
}
