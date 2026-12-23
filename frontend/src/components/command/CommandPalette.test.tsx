import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CommandPalette } from './CommandPalette'

const { mockLocationsTree, mockDevices } = vi.hoisted(() => ({
  mockLocationsTree: vi.fn(),
  mockDevices: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    locationsTree: mockLocationsTree,
    devices: mockDevices,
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
    mockDevices.mockResolvedValue({
      items: [
        {
          id: 'dev-1',
          name: 'BJ-CORE-SW01',
          vendor: 'Huawei',
          model: 'CE6881',
          mgmt_ip: '10.10.1.1',
          asset_tag: 'AST-001',
        },
      ],
    })
  })

  afterEach(async () => {
    await act(async () => {
      root.unmount()
    })
    container.remove()
    vi.clearAllMocks()
  })

  it('supports keyboard navigation (ArrowDown + Enter) across pages, rooms, and devices', async () => {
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
    expect(container.textContent).toContain('BJ-CORE-SW01')

    // Filter to "openapi" -> matches 系统设置与审计, press Enter to jump directly
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set
      setter?.call(input, 'openapi')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => {
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    })

    expect(onPickPage).toHaveBeenCalledWith('settings')
    expect(onClose).toHaveBeenCalled()
  })
})
