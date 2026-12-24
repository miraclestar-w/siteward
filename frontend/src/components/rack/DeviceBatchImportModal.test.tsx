import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { DeviceBatchImportModal } from './DeviceBatchImportModal'
import { api } from '../../api/client'

describe('DeviceBatchImportModal', () => {
  let root: Root | null = null
  let container: HTMLDivElement | null = null

  afterEach(() => {
    act(() => {
      root?.unmount()
    })
    container?.remove()
    root = null
    container = null
    vi.restoreAllMocks()
  })

  it('runs dry-run validation and displays U-slot conflict errors then executes real import', async () => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    const importSpy = vi
      .spyOn(api, 'importDevicesCSV')
      .mockResolvedValueOnce({
        dry_run: true,
        total: 2,
        valid: 1,
        created: 0,
        failed: 1,
        errors: [{ line: 3, name: 'SW-CONFLICT', error: 'U 位冲突（U42~U42 与现有设备 CORE-SW-01[U42~U42] 重叠）' }],
      })
      .mockResolvedValueOnce({
        dry_run: false,
        total: 1,
        valid: 1,
        created: 1,
        failed: 0,
        errors: [],
      })

    const onImported = vi.fn()
    const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    await act(async () => {
      root!.render(
        <QueryClientProvider client={qc}>
          <DeviceBatchImportModal
            defaultRoomId="rm-sh"
            defaultRoomName="上海核心机房"
            onClose={vi.fn()}
            onImported={onImported}
          />
        </QueryClientProvider>,
      )
    })

    const templateLink = container.querySelector('a[href="/api/v1/devices/import-template.csv"]')
    expect(templateLink).toBeTruthy()

    const textarea = container.querySelector('textarea') as HTMLTextAreaElement
    expect(textarea).toBeTruthy()
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')?.set
      setter?.call(textarea, 'name,rack_code,u_position\nSW-01,R01,42')
      textarea.dispatchEvent(new Event('input', { bubbles: true }))
    })

    const dryRunBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('预检校验'),
    )
    expect(dryRunBtn).toBeTruthy()
    await act(async () => {
      dryRunBtn!.click()
    })
    for (let i = 0; i < 15 && !container.textContent?.includes('U 位冲突'); i++) {
      await act(async () => {
        await new Promise((r) => setTimeout(r, 15))
      })
    }

    expect(importSpy).toHaveBeenCalledWith({
      csv_text: 'name,rack_code,u_position\nSW-01,R01,42',
      default_room_id: 'rm-sh',
      dry_run: true,
    })
    expect(container.textContent).toContain('SW-CONFLICT')
    expect(container.textContent).toContain('U 位冲突')

    const applyBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('确认批量导入'),
    )
    await act(async () => {
      applyBtn!.click()
    })
    for (let i = 0; i < 15 && onImported.mock.calls.length === 0; i++) {
      await act(async () => {
        await new Promise((r) => setTimeout(r, 15))
      })
    }

    expect(onImported).toHaveBeenCalledWith(1)
  })
})
