import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { Circuit } from '../api/types'
import { LedgerPage } from './LedgerPage'

vi.mock('../components/telemetry/GovernanceCharts', () => ({
  DonutBreakdownChart: ({ slices }: { slices: { name: string; value: number }[] }) =>
    <div data-testid="summary">{slices.map(s => `${s.name} ${s.value}`).join(', ')}</div>,
  HorizontalBarChart: () => null,
}))

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

describe('LedgerPage failover records', () => {
  let root: Root
  let container: HTMLDivElement
  let client: QueryClient

  function render(items: Partial<Circuit>[]) {
    client = new QueryClient({ defaultOptions: { queries: { enabled: false, staleTime: Infinity } } })
    client.setQueryData(['gov-peak95'], { items: [] })
    client.setQueryData(['gov-circuits'], {
      items: items.map((item, id): Circuit => ({
        id: String(id), location_id: 'room', carrier: 'Carrier', circuit_code: `LINE-${id}`,
        role: 'primary', bandwidth_mbps: 1000, status: 'active', gateway_interface: '', ...item,
      })),
    })
    container = document.createElement('div')
    root = createRoot(container)
    act(() => {
      root.render(
        <QueryClientProvider client={client}>
          <LedgerPage canWrite onOpenRoom={() => {}} onOpenDevice={() => {}} />
        </QueryClientProvider>,
      )
    })
  }

  afterEach(() => {
    act(() => root.unmount())
    client.clear()
  })

  it('keeps zero, subsecond, undated and missing values distinct on desktop and mobile', () => {
    render([
      { last_failover_sec: 0, last_failover_tested: '2025-01-01T23:15:16Z', last_failover_imported_at: '2025-01-02T01:00:00Z' },
      { last_failover_sec: 0.025, last_failover_imported_at: '2025-01-02T01:01:00Z' },
      {},
    ])
    expect(container.querySelector('[data-testid=summary]')?.textContent).toBe('有测试时间 1, 测试时间未知 1, 未实测 1')
    for (const selector of ['tbody tr', '.md\\:hidden > .dcim-subcard']) {
      const rows = container.querySelectorAll(selector)
      expect(rows).toHaveLength(3)
      expect(rows[0].textContent).toContain('0 秒（精度内未检出中断）')
      expect(rows[0].textContent).toContain('测试 2025/01/02 07:15:16')
      expect(rows[0].textContent).toContain('导入 2025/01/02 09:00:00')
      expect(rows[1].textContent).toContain('0.025 秒')
      expect(rows[1].textContent).toContain('测试时间未知')
      expect(rows[1].textContent).toContain('导入 2025/01/02 09:01:00')
      expect(rows[2].textContent).toContain('未实测')
    }
  })

  it('flags legacy timestamps and does not prefill a submit-ready sample', () => {
    render([{ last_failover_sec: 2, last_failover_tested: '2025-01-01T00:00:00Z' }])
    expect(container.textContent).toContain('来源待核')
    const button = (name: string) => Array.from(container.querySelectorAll('button')).find(b => b.textContent === name)!
    act(() => button('导入 CSV').click())
    expect(container.querySelector('textarea')?.value).toBe('')
    expect(button('确认导入').disabled).toBe(true)
    expect(container.textContent).toContain('测试时间记为未知')
  })
})
