import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { GovernanceTrendAnnotatedChart, StatSparklineCard } from './GovernanceCharts'

const chart = vi.hoisted(() => ({
  setOption: vi.fn(), off: vi.fn(), on: vi.fn(),
}))
vi.mock('../../lib/useECharts', () => ({
  useIsDarkMode: () => false,
  useECharts: (configure: (instance: typeof chart) => void) => configure(chart),
}))

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

it('keeps an incident clickable when its day has no compliance sample', () => {
  const root = createRoot(document.createElement('div'))
  const onClick = vi.fn()
  const date = '2026-08-01'
  const incident = {
    id: 'i1', date, occurred_at: date + 'T10:00:00+08:00', title: '断线', detail: '线路中断',
    category: 'incident' as const, severity: 'warning' as const,
  }
  act(() => root.render(
    <GovernanceTrendAnnotatedChart
      trend={[{ date, sample_count: 0, compliance_pct: null, avg_risk_score: 10, open_rectifications: 0,
        overdue_count: 0, inspections_completed: 0, incidents_count: 1 }]}
      annotations={[incident]}
      enabledCategories={{ incident: true }}
      onAnnotationClick={onClick}
    />,
  ))
  act(() => root.unmount())
  const series = chart.setOption.mock.calls[0][0].series[0]
  expect(series.data).toEqual([null])
  expect(series.markPoint).toBeUndefined()
  expect(series.markLine.silent).toBe(false)
  const click = chart.on.mock.calls.find(([event]) => event === 'click')![1]
  click({ componentType: 'markLine', data: series.markLine.data[0] })
  expect(onClick).toHaveBeenCalledWith(incident)
})

describe('StatSparklineCard', () => {
  let container: HTMLDivElement | null = null
  let root: Root | null = null

  afterEach(() => {
    if (root) {
      act(() => root!.unmount())
      root = null
    }
    if (container) {
      container.remove()
      container = null
    }
  })

  it('renders KPI label, value, unit, subtitle, delta, and SVG sparkline', () => {
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <StatSparklineCard
          label="30天滚动合规率"
          value="92.4"
          unit="%"
          subtitle="较上月提升"
          deltaText="+3.2%"
          tone="emerald"
          sparkline={[84, 86, 89, 91, 92.4]}
        />,
      )
    })

    expect(container.textContent).toContain('30天滚动合规率')
    expect(container.textContent).toContain('92.4')
    expect(container.textContent).toContain('%')
    expect(container.textContent).toContain('较上月提升')
    expect(container.textContent).toContain('+3.2%')
    const svg = container.querySelector('svg')
    expect(svg).not.toBeNull()
    expect(svg?.querySelectorAll('path').length).toBeGreaterThanOrEqual(2)
  })

  it('invokes onClick when card is interactive', () => {
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    const onClick = vi.fn()

    act(() => {
      root!.render(
        <StatSparklineCard
          label="超期整改项"
          value={2}
          tone="rose"
          sparkline={[4, 3, 2]}
          onClick={onClick}
        />,
      )
    })

    const clickable = container.firstElementChild as HTMLElement
    act(() => {
      clickable.click()
    })
    expect(onClick).toHaveBeenCalledTimes(1)
  })
})

function renderTrend(values: (number | null)[]) {
  const el = document.createElement('div')
  const root = createRoot(el)
  act(() => root.render(<StatSparklineCard label="合规率" value="—" sparkline={values} />))
  const svg = el.querySelector('svg')?.cloneNode(true) as SVGElement | undefined
  act(() => root.unmount())
  return svg
}

describe('governance sparklines', () => {
  it('shows no invented line when the range has no observations', () => {
    expect(renderTrend([])).toBeUndefined()
    expect(renderTrend([null, null])).toBeUndefined()
  })
  it('keeps zero and splits the line at every missing observation', () => {
    const svg = renderTrend([0, null, 50, 20, null, 80, 100])!
    expect(svg.querySelectorAll('g')).toHaveLength(3)
    expect(svg.querySelectorAll('path[fill="none"]')).toHaveLength(2)
    expect(svg.querySelector('g')?.querySelector('path')).toBeNull()
    expect(svg.querySelector('circle')?.getAttribute('cx')).toBe('0')
    expect(svg.querySelector('circle')?.getAttribute('cy')).toBe('39')
  })
})
