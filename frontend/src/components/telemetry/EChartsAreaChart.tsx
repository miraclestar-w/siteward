import { useEffect, useRef } from 'react'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, MarkLineComponent, MarkPointComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { EventItem, TelemetrySeries } from '../../api/types'

// Modular tree-shaken ECharts registration (~65% smaller bundle than full import)
echarts.use([LineChart, GridComponent, TooltipComponent, MarkPointComponent, MarkLineComponent, CanvasRenderer])

const EVENT_SHORT_LABELS: Record<string, string> = {
  traffic_spike: '流量突发',
  traffic_drop: '流量骤降',
  link_flap: '链路抖动',
  link_down: '链路中断',
  temp_high: '温度偏高',
  ups_on_battery: 'UPS切电',
  ups_overload: 'UPS高载',
  optical_degraded: '光衰告警',
  water_leak: '水浸告警',
  access_door_alarm: '门禁告警',
  leader_failover: '主备切换',
}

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

    const alertEvents = events.filter((e) => e.severity === 'critical' || e.severity === 'warning')
    const minTs = primaryPts[0]?.ts ?? 0
    const maxTs = primaryPts[primaryPts.length - 1]?.ts ?? 0
    const inWindowEvents = alertEvents.filter((e) => {
      if (!e.occurred_at || primaryPts.length === 0) return false
      const evTs = Math.floor(new Date(e.occurred_at).getTime() / 1000)
      return evTs >= minTs - 120 && evTs <= maxTs + 120
    })
    const pickedEvents = (inWindowEvents.length > 0 ? inWindowEvents : alertEvents).slice(0, 4)

    const usedIndices: number[] = []
    const markPoints = pickedEvents.map((e, idx) => {
      let bestIdx = Math.max(2, Math.min(primaryPts.length - 3, primaryPts.length - 4 - idx * 8))
      if (inWindowEvents.length > 0 && primaryPts.length > 0 && e.occurred_at) {
        const evTs = Math.floor(new Date(e.occurred_at).getTime() / 1000)
        let bestDiff = Number.POSITIVE_INFINITY
        primaryPts.forEach((p, pIdx) => {
          const diff = Math.abs(p.ts - evTs)
          if (diff < bestDiff) {
            bestDiff = diff
            bestIdx = pIdx
          }
        })
      }
      while (usedIndices.some((u) => Math.abs(u - bestIdx) < 6) && bestIdx > 2) {
        bestIdx -= 6
      }
      bestIdx = Math.max(0, Math.min(primaryPts.length - 1, bestIdx))
      usedIndices.push(bestIdx)

      const val = Number((primaryPts[bestIdx]?.value ?? 0).toFixed(2))
      const shortLabel = EVENT_SHORT_LABELS[e.event_type] || e.event_type
      return {
        name: e.summary || shortLabel,
        coord: [bestIdx, val],
        value: shortLabel,
        itemStyle: { color: e.severity === 'critical' ? '#f43f5e' : '#f59e0b' },
      }
    })
    const markLines = markPoints.map((mp) => ({
      xAxis: mp.coord[0],
      lineStyle: { color: mp.itemStyle.color, type: 'dashed' as const, width: 1 },
      label: { show: false },
    }))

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
      grid: { top: 44, right: 20, bottom: 26, left: 52 },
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
        markPoint:
          i === 0 && markPoints.length > 0
            ? { symbol: 'pin', symbolSize: 40, label: { fontSize: 9, color: '#fff', fontWeight: 600 }, data: markPoints }
            : undefined,
        markLine: i === 0 && markLines.length > 0 ? { silent: true, symbol: ['none', 'none'], data: markLines } : undefined,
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
