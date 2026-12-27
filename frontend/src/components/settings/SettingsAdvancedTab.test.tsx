import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsAdvancedTab } from './SettingsAdvancedTab'

const { mockApiTokens, mockLocationsTree, mockSystemDiagnostics } = vi.hoisted(() => ({
  mockApiTokens: vi.fn(),
  mockLocationsTree: vi.fn(),
  mockSystemDiagnostics: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    apiTokens: mockApiTokens,
    createApiToken: vi.fn(),
    revokeApiToken: vi.fn(),
    locationsTree: mockLocationsTree,
    systemDiagnostics: mockSystemDiagnostics,
    cleanupOrphanAttachments: vi.fn(),
    auditLogs: vi.fn().mockResolvedValue({ items: [] }),
    telemetryRuntime: vi.fn().mockResolvedValue({}),
    backupHealth: vi.fn().mockResolvedValue({ status: 'never' }),
    backupRuns: vi.fn().mockResolvedValue({ items: [] }),
    notificationDeliveries: vi.fn().mockResolvedValue({ items: [] }),
    adminSSOProviders: vi.fn().mockResolvedValue({ items: [] }),
  },
}))

describe('SettingsAdvancedTab', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    mockApiTokens.mockResolvedValue({ items: [] })
    mockLocationsTree.mockResolvedValue({ tree: [], rooms: [] })
    mockSystemDiagnostics.mockResolvedValue({
      generated_at: '2026-12-23T10:00:00Z',
      runtime: {
        go_version: 'go1.25.0',
        uptime_seconds: 600,
        goroutines: 18,
        heap_alloc_mb: 12.1,
        sys_mem_mb: 24.0,
        env: 'production',
        telemetry: false,
        simulator: false,
        locked_accounts: 0,
      },
      database: {
        version: '16.4',
        database_bytes: 2048000,
        pool: { max_conns: 16, total_conns: 2, acquired_conns: 1, idle_conns: 1 },
        table_counts: { rooms: 1, racks: 2, devices: 5, inspections: 1, rectifications: 0, incidents: 0, audit_logs: 10, attachments: 0 },
        active_api_tokens: 0,
        active_users: 1,
        attachment_db_rows: 0,
      },
      storage: {
        upload_dir: '/tmp/uploads',
        total_files: 0,
        total_bytes: 0,
        referenced_files: 0,
        orphan_files: 0,
        orphan_bytes: 0,
        reclaimable_files: 0,
        reclaimable_bytes: 0,
        min_age_hours_default: 24,
      },
      security_checks: [{ key: 'jwt', label: 'JWT 密钥', status: 'pass', detail: 'OK' }],
    })
  })

  afterEach(async () => {
    await act(async () => {
      root.unmount()
    })
    container.remove()
    vi.clearAllMocks()
  })

  it('keeps all advanced sections collapsed by default and mounts panels on demand', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <SettingsAdvancedTab isAdmin={true} telemetryEnabled={false} simulatorEnabled={false} onNotify={vi.fn()} />
        </QueryClientProvider>,
      )
    })

    // Collapsed by default -> no eager admin API calls and no OpenAPI link mounted yet
    expect(mockApiTokens).not.toHaveBeenCalled()
    expect(mockSystemDiagnostics).not.toHaveBeenCalled()
    expect(container.querySelector('a[href="/api/v1/openapi.json"]')).toBeNull()

    const buttons = Array.from(container.querySelectorAll('button[aria-expanded]'))
    expect(buttons.length).toBe(4)
    expect(buttons.every((b) => b.getAttribute('aria-expanded') === 'false')).toBe(true)

    // Expand API & Tokens accordion
    await act(async () => {
      ;(buttons[0] as HTMLButtonElement).click()
      await new Promise((r) => setTimeout(r, 20))
    })
    expect(buttons[0].getAttribute('aria-expanded')).toBe('true')
    expect(mockApiTokens).toHaveBeenCalledTimes(1)
    expect(container.querySelector('a[href="/api/v1/openapi.json"]')).not.toBeNull()

    // Expand Diagnostics accordion
    await act(async () => {
      ;(buttons[2] as HTMLButtonElement).click()
      await new Promise((r) => setTimeout(r, 80))
    })
    expect(mockSystemDiagnostics).toHaveBeenCalledTimes(1)
    await vi.waitFor(() => expect(container.textContent).toContain('系统运行诊断、安全基线与附件存储体检'))
  })
})
