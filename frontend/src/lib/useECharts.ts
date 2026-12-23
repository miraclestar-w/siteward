import { useEffect, useRef, useState } from 'react'
import * as echarts from 'echarts/core'

export function useIsDarkMode() {
  const [isDark, setIsDark] = useState(() => !document.documentElement.classList.contains('mode-light'))
  useEffect(() => {
    const sync = () => setIsDark(!document.documentElement.classList.contains('mode-light'))
    const obs = new MutationObserver(sync)
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    return () => obs.disconnect()
  }, [])
  return isDark
}

/**
 * Shared ECharts lifecycle hook: lazy init, ResizeObserver auto-resize,
 * optional click handler binding, and guaranteed unmount dispose.
 */
export function useECharts(
  configure: (chart: echarts.ECharts, el: HTMLDivElement) => void,
  deps: readonly unknown[],
) {
  const elRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)
  const configureRef = useRef(configure)
  configureRef.current = configure

  useEffect(() => {
    const el = elRef.current
    if (!el) return
    if (!chartRef.current) {
      chartRef.current = echarts.init(el)
    }
    const chart = chartRef.current
    configureRef.current(chart, el)

    const ro = new ResizeObserver(() => chart.resize())
    ro.observe(el)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)

  useEffect(() => {
    return () => {
      chartRef.current?.dispose()
      chartRef.current = null
    }
  }, [])

  return elRef
}
