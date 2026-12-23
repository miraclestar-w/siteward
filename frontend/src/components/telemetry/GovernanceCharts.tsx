import { useEffect, useRef, useState } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, PieChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([BarChart, PieChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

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

export interface HorizontalBarItem {
  id?: string
  label: string
  value: number
  color: string
  detail?: string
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
    const gridColor = isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.07)'
    const axisText = isDark ? '#9ca3af' : '#475569'
    const sorted = [...items].reverse()

    chart.setOption({
      animationDuration: 300,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: isDark ? '#191d27' : '#ffffff',
        borderColor: isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)',
        textStyle: { color: isDark ? '#f3f4f6' : '#0f172a', fontSize: 12 },
        formatter: (params: unknown) => {
          const arr = Array.isArray(params) ? params : [params]
          const p = arr[0] as { dataIndex?: number }
          const item = sorted[p?.dataIndex ?? 0]
          if (!item) return ''
          return `<div style="font-weight:600;margin-bottom:2px">${item.label}</div><div>${item.value}${unit}${item.detail ? `<br/><span style="opacity:0.75">${item.detail}</span>` : ''}</div>`
        },
      },
      grid: { top: 8, right: 38, bottom: 20, left: 96 },
      xAxis: {
        type: 'value',
        minInterval: 1,
        splitLine: { lineStyle: { color: gridColor, type: 'dashed' } },
        axisLabel: { color: axisText, fontSize: 11 },
      },
      yAxis: {
        type: 'category',
        data: sorted.map((i) => i.label),
        axisLine: { lineStyle: { color: gridColor } },
        axisTick: { show: false },
        axisLabel: { color: axisText, fontSize: 11, width: 96, overflow: 'truncate' },
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 16,
          data: sorted.map((i) => ({
            value: i.value,
            itemStyle: { color: i.color, borderRadius: 0 },
          })),
          label: {
            show: true,
            position: 'right',
            color: axisText,
            fontSize: 11,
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
    const textMuted = isDark ? '#9ca3af' : '#475569'
    const nonZero = slices.filter((s) => s.value > 0)
    const displayData =
      nonZero.length > 0
        ? nonZero.map((s) => ({ name: s.name, value: s.value, itemStyle: { color: s.color } }))
        : [{ name: '暂无数据', value: 1, itemStyle: { color: isDark ? '#1f2431' : '#e2e8f0' } }]

    chart.setOption({
      animationDuration: 300,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'item',
        backgroundColor: isDark ? '#191d27' : '#ffffff',
        borderColor: isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)',
        textStyle: { color: isDark ? '#f3f4f6' : '#0f172a', fontSize: 12 },
        formatter: '{b}: <b>{c}</b> ({d}%)',
      },
      legend: {
        bottom: 0,
        icon: 'rect',
        itemWidth: 8,
        itemHeight: 8,
        textStyle: { color: textMuted, fontSize: 11 },
      },
      series: [
        {
          type: 'pie',
          radius: ['54%', '76%'],
          center: ['50%', '43%'],
          avoidLabelOverlap: true,
          itemStyle: {
            borderRadius: 0,
            borderColor: isDark ? '#121315' : '#ffffff',
            borderWidth: 2,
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
    const gridColor = isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.07)'
    const axisText = isDark ? '#9ca3af' : '#475569'
    const compact = elRef.current.clientWidth > 0 && elRef.current.clientWidth < 520

    chart.setOption({
      animationDuration: 300,
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: isDark ? '#191d27' : '#ffffff',
        borderColor: isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)',
        textStyle: { color: isDark ? '#f3f4f6' : '#0f172a', fontSize: 12 },
      },
      legend: {
        top: 0,
        right: 8,
        icon: 'rect',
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
        itemStyle: { color: s.color, borderRadius: 0 },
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
