import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SystemDiagnosticsPanel } from './SystemDiagnosticsPanel'

const { mockSystemDiagnostics, mockCleanupOrphanAttachments } = vi.hoisted(() => ({
  mockSystemDiagnostics: vi.fn(),
  mockCleanupOrphanAttachments: vi.fn(),
}))

vi.mock('../../api/client', () => ({
  api: {
    systemDiagnostics: mockSystemDiagnostics,
    cleanupOrphanAttachments: mockCleanupOrphanAttachments,
  },
}))

describe('SystemDiagnosticsPanel', () => {
  let container: HTMLDivElement
  let root: Root

  beforeEach(() => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    mockSystemDiagnostics.mockResolvedValue({
      generated_at: '2026-12-23T10:00:00Z',
      runtime: {
        go_version: 'go1.25.0',
        uptime_seconds: 7260,
        goroutines: 22,
        heap_alloc_mb: 18.5,
        sys_mem_mb: 42.0,
        env: 'production',
        telemetry: false,
        simulator: false,
        locked_accounts: 1,
      },
      database: {
        version: '16.4',
        database_bytes: 20971520,
        pool: { max_conns: 16, total_conns: 5, acquired_conns: 1, idle_conns: 4 },
        table_counts: { rooms: 4, racks: 16, devices: 88, inspections: 12, rectifications: 5, incidents: 2, audit_logs: 130, attachments: 9 },
        active_api_tokens: 2,
        active_users: 6,
        attachment_db_rows: 9,
      },
      storage: {
        upload_dir: '/data/uploads',
        total_files: 11,
        total_bytes: 5242880,
        referenced_files: 9,
        orphan_files: 2,
        orphan_bytes: 102400,
        reclaimable_files: 2,
        reclaimable_bytes: 102400,
        min_age_hours_default: 24,
      },
      security_checks: [
        { key: 'jwt_secret', label: 'JWT 签名密钥强度', status: 'pass', detail: '已配置强签名密钥' },
        { key: 'cors_origins', label: 'CORS / CSRF 信任来源', status: 'warn', detail: '未显式配置 ALLOWED_ORIGINS' },
      ],
    })
    mockCleanupOrphanAttachments.mockResolvedValue({
      dry_run: true,
      min_age_hours: 24,
      scanned_files: 11,
      orphan_files: 2,
      matched_files: 2,
      deleted_count: 2,
      failed_count: 0,
      freed_bytes: 102400,
      sample_deleted: ['old1.jpg', 'old2.jpg'],
    })
  })

  afterEach(async () => {
    await act(async () => {
      root.unmount()
    })
    container.remove()
    vi.clearAllMocks()
  })

  it('renders runtime, PG metrics, security baseline checks, and runs dry-run orphan cleanup', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <SystemDiagnosticsPanel />
        </QueryClientProvider>,
      )
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 20))
    })

    expect(container.textContent).toContain('go1.25.0')
    expect(container.textContent).toContain('PG 16.4')
    expect(container.textContent).toContain('孤儿文件 2 个')
    expect(container.textContent).toContain('JWT 签名密钥强度')
    expect(container.textContent).toContain('CORS / CSRF 信任来源')

    const dryRunBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('预检孤儿附件'),
    ) as HTMLButtonElement
    expect(dryRunBtn).toBeDefined()
    await act(async () => {
      dryRunBtn.click()
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 20))
    })

    expect(mockCleanupOrphanAttachments).toHaveBeenCalledWith({ dry_run: true, min_age_hours: 24 })
    expect(container.textContent).toContain('【预检结果】')
    expect(container.textContent).toContain('100.0 KB')
  })
})
