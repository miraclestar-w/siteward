import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsAuditBackupTab } from './SettingsAuditBackupTab'

const { mockAuditLogs, mockTelemetryRuntime, mockApiTokens, mockLocationsTree, mockSystemDiagnostics } = vi.hoisted(() => ({
  mockAuditLogs: vi.fn(),
  mockTelemetryRuntime: vi.fn(),
  mockApiTokens: vi.fn(),
  mockLocationsTree: vi.fn(),
  mockSystemDiagnostics: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    auditLogs: mockAuditLogs,
    telemetryRuntime: mockTelemetryRuntime,
    importBackupFile: vi.fn(),
    apiTokens: mockApiTokens,
    createApiToken: vi.fn(),
    revokeApiToken: vi.fn(),
    locationsTree: mockLocationsTree,
    systemDiagnostics: mockSystemDiagnostics,
    cleanupOrphanAttachments: vi.fn(),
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
    mockLocationsTree.mockResolvedValue({
      tree: [],
      rooms: [{ id: 'room-sh-1', name: '上海核心机房', code: 'SH-DC1', type: 'room' }],
    })
    mockSystemDiagnostics.mockResolvedValue({
      generated_at: '2026-12-23T10:00:00Z',
      runtime: {
        go_version: 'go1.25.0',
        uptime_seconds: 3600,
        goroutines: 20,
        heap_alloc_mb: 14.2,
        sys_mem_mb: 32.0,
        env: 'production',
        telemetry: false,
        simulator: false,
        locked_accounts: 0,
      },
      database: {
        version: '16.4',
        database_bytes: 10485760,
        pool: { max_conns: 16, total_conns: 4, acquired_conns: 1, idle_conns: 3 },
        table_counts: { rooms: 2, racks: 8, devices: 24, inspections: 6, rectifications: 3, incidents: 1, audit_logs: 40, attachments: 2 },
        active_api_tokens: 1,
        active_users: 4,
        attachment_db_rows: 2,
      },
      storage: {
        upload_dir: '/var/lib/siteward/uploads',
        total_files: 3,
        total_bytes: 204800,
        referenced_files: 2,
        orphan_files: 1,
        orphan_bytes: 40960,
        reclaimable_files: 1,
        reclaimable_bytes: 40960,
        min_age_hours_default: 24,
      },
      security_checks: [
        { key: 'jwt_secret', label: 'JWT 签名密钥强度', status: 'pass', detail: '已配置强签名密钥' },
      ],
    })
    mockApiTokens.mockResolvedValue({
      items: [
        {
          id: 'tok-1',
          name: 'CMDB Sync Bot',
          token_prefix: 'sw_pat_a1b2c3d4',
          role: 'viewer',
          site_scopes: [],
          created_by: 'admin',
          created_at: '2026-12-23T10:00:00Z',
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

    // OpenAPI 3.1 link, Scoped API Token panel (with room scope picker) & CSV export link exist
    const openapiLink = container.querySelector('a[href="/api/v1/openapi.json"]')
    expect(openapiLink).not.toBeNull()
    expect(container.textContent).toContain('CMDB Sync Bot')
    expect(container.textContent).toContain('上海核心机房')
    expect(container.textContent).toContain('sw_pat_a1b2c3d4')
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
