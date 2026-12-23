import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsAuditBackupTab } from './SettingsAuditBackupTab'

const { mockAuditLogs, mockTelemetryRuntime } = vi.hoisted(() => ({
  mockAuditLogs: vi.fn(),
  mockTelemetryRuntime: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    auditLogs: mockAuditLogs,
    telemetryRuntime: mockTelemetryRuntime,
    importBackupFile: vi.fn(),
  },
}))

describe('SettingsAuditBackupTab', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    mockAuditLogs.mockResolvedValue({
      items: [
        {
          id: 1,
          occurred_at: '2026-12-23T10:00:00Z',
          actor: 'admin',
          action: 'update',
          entity_type: 'rack',
          entity_id: 'rk-01',
          diff: { name: 'R-A01' },
        },
      ],
    })
    mockTelemetryRuntime.mockResolvedValue({})
  })

  afterEach(async () => {
    await act(async () => {
      root.unmount()
    })
    container.remove()
    vi.clearAllMocks()
  })

  it('renders OpenAPI 3.1 links, CSV audit export link, and filters audit logs', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <SettingsAuditBackupTab isAdmin={true} telemetryEnabled={false} simulatorEnabled={false} />
        </QueryClientProvider>,
      )
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 10))
    })

    // Pure-governance mode should not poll telemetryRuntime when telemetryEnabled=false
    expect(mockTelemetryRuntime).not.toHaveBeenCalled()
    expect(mockAuditLogs).toHaveBeenCalledWith({ q: undefined, action: undefined, limit: 120 })

    // OpenAPI 3.1 link & CSV export link exist
    const openapiLink = container.querySelector('a[href="/api/v1/openapi.json"]')
    expect(openapiLink).not.toBeNull()
    const csvLink = container.querySelector('a[href*="/api/v1/system/audit-logs/export.csv"]')
    expect(csvLink).not.toBeNull()
    expect(container.textContent).toContain('R-A01')

    // Change action filter and verify query params + export href update
    const select = container.querySelector('select[aria-label="按动作筛选"]') as HTMLSelectElement
    expect(select).not.toBeNull()
    await act(async () => {
      select.value = 'delete'
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
    const updatedCsvLink = container.querySelector('a[href*="/api/v1/system/audit-logs/export.csv"]') as HTMLAnchorElement
    expect(updatedCsvLink.getAttribute('href')).toContain('action=delete')
  })
})
