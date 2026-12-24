import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { QuickStartOnboardingCard } from './QuickStartOnboardingCard'

const { mockImportBuiltin, mockCreateLocation } = vi.hoisted(() => ({
  mockImportBuiltin: vi.fn(),
  mockCreateLocation: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    importBuiltinChecklists: mockImportBuiltin,
    createLocation: mockCreateLocation,
  },
}))

describe('QuickStartOnboardingCard', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    mockImportBuiltin.mockResolvedValue({
      inserted_count: 4,
      skipped_count: 0,
      total_builtin: 4,
      items: [],
    })
    mockCreateLocation.mockResolvedValue({ id: 'room-1', code: 'ROOM-HQ-01', name: '总部核心机房', type: 'room' })
  })

  afterEach(async () => {
    await act(async () => {
      root.unmount()
    })
    container.remove()
    vi.clearAllMocks()
  })

  it('renders on empty DB and imports 4 built-in checklist templates on click', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <QuickStartOnboardingCard
            roomCount={0}
            approvedChecklistCount={0}
            inspectionCount={0}
            canWrite={true}
            canApprove={true}
            onOpenRooms={vi.fn()}
            onOpenInspections={vi.fn()}
          />
        </QueryClientProvider>,
      )
    })

    expect(container.textContent).toContain('3 步快速起步')
    expect(container.textContent).toContain('已完成 0 / 3 步')

    const importBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('一键导入 4 套标准模板'),
    )
    expect(importBtn).toBeTruthy()

    await act(async () => {
      ;(importBtn as HTMLButtonElement).click()
    })
    await vi.waitFor(() => {
      expect(mockImportBuiltin).toHaveBeenCalledTimes(1)
      expect(container.textContent).toContain('已一键导入 4 套内置标准验收模板')
    })
  })

  it('auto-hides once rooms and approved checklists are both present', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <QuickStartOnboardingCard
            roomCount={2}
            approvedChecklistCount={4}
            inspectionCount={1}
            canWrite={true}
            canApprove={true}
            onOpenRooms={vi.fn()}
            onOpenInspections={vi.fn()}
          />
        </QueryClientProvider>,
      )
    })

    expect(container.textContent).toBe('')
  })
})
