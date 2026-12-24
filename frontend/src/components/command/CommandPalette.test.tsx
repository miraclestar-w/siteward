import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CommandPalette } from './CommandPalette'

const { mockLocationsTree, mockGlobalSearch } = vi.hoisted(() => ({
  mockLocationsTree: vi.fn(),
  mockGlobalSearch: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    locationsTree: mockLocationsTree,
    globalSearch: mockGlobalSearch,
  },
}))

describe('CommandPalette', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    mockLocationsTree.mockResolvedValue({
      rooms: [{ id: 'rm-1', name: '北京总部核心机房', code: 'BJ-HQ-01', rack_count: 8 }],
    })
    mockGlobalSearch.mockResolvedValue({
      query: 'CE6881',
      rooms: [],
      devices: [
        {
          kind: 'device',
          id: 'dev-1',
          title: 'BJ-CORE-SW01',
          subtitle: 'Huawei CE6881',
          badge: '10.10.1.1',
          location_id: 'rm-1',
          status: 'online',
        },
      ],
      rectifications: [
        {
          kind: 'rectification',
          id: 'rect-1',
          title: 'RECT-2026-009 更换核心交换机双电源模块',
          subtitle: '北京总部核心机房 · 风险 HIGH',
          badge: 'open',
          location_id: 'rm-1',
          status: 'open',
        },
      ],
      circuits: [],
      incidents: [],
      wiki_pages: [],
      total: 2,
    })
  })

  afterEach(async () => {
    await act(async () => {
      root.unmount()
    })
    container.remove()
    vi.clearAllMocks()
  })

  it('supports keyboard navigation (Enter) and debounced global server search', async () => {
    const onClose = vi.fn()
    const onPickPage = vi.fn()
    const onPickRoom = vi.fn()
    const onPickDevice = vi.fn()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })

    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <CommandPalette
            open={true}
            onClose={onClose}
            onPickPage={onPickPage}
            onPickRoom={onPickRoom}
            onPickDevice={onPickDevice}
          />
        </QueryClientProvider>,
      )
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 15))
    })

    const input = container.querySelector('input') as HTMLInputElement
    expect(input).not.toBeNull()
    expect(container.textContent).toContain('北京总部核心机房')

    // Type query to trigger debounced /api/v1/search across devices and rectifications
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
      setter?.call(input, 'CE6881')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 200))
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 40))
    })

    expect(mockGlobalSearch).toHaveBeenCalledWith('CE6881', 6)
    expect(container.textContent).toContain('BJ-CORE-SW01')
    expect(container.textContent).toContain('RECT-2026-009')

    // Press Enter on first matched device -> opens device drawer
    await act(async () => {
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    })
    expect(onPickDevice).toHaveBeenCalledWith('dev-1')
    expect(onClose).toHaveBeenCalled()
  })
})
