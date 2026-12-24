import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { RectificationsPage } from './RectificationsPage'
import { api } from '../api/client'

vi.mock('../components/telemetry/GovernanceCharts', () => ({
  DonutBreakdownChart: () => <div data-testid="mock-donut" />,
  HorizontalBarChart: () => <div data-testid="mock-hbar" />,
}))

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

describe('RectificationsPage', () => {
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
    vi.restoreAllMocks()
  })

  it('displays escalation summary and rectification tickets', async () => {
    vi.spyOn(api, 'rectifications').mockResolvedValue({
      items: [
        {
          id: 'rect-1',
          code: 'RECT-2026-001',
          location_id: 'loc-1',
          location_name: '上海总部机房',
          title: '机柜接地铜排松动',
          description: '巡检发现 A02 机柜接地螺栓松动',
          impact_scope: 'A02 机柜',
          risk_level: 'high',
          status: 'submitted',
          owner_name: '张工',
          due_date: '2026-05-10',
          is_overdue: true,
          verify_criteria: '接地阻值复测合格并附现场照片',
          submitted_by: 'ops_user',
          fix_notes: '已紧固并拍照复测',
          fix_evidence_urls: [],
          verify_notes: '',
          escalated_to_hq: false,
          created_at: '2026-05-01T00:00:00Z',
        },
      ],
    })
    vi.spyOn(api, 'rectificationEscalations').mockResolvedValue({
      summary: {
        policy_enabled: true,
        l1_overdue_days: 3,
        l2_overdue_days: 7,
        active_silence_count: 0,
        silenced_count: 0,
        l1_remind_count: 1,
        l2_escalate_count: 0,
      },
      items: [
        {
          rectification_id: 'rect-1',
          code: 'RECT-2026-001',
          location_id: 'loc-1',
          location_name: '上海总部机房',
          title: '机柜接地铜排松动',
          risk_level: 'high',
          status: 'submitted',
          owner_name: '张工',
          due_date: '2026-05-10',
          overdue_days: 4,
          tier: 'L1_remind',
          tier_label: 'L1 超期提醒',
        },
      ],
    })

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } })
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <QueryClientProvider client={qc}>
          <RectificationsPage role="reviewer" onOpenDevice={() => {}} />
        </QueryClientProvider>,
      )
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 50))
    })

    expect(container.textContent).toContain('RECT-2026-001')
    expect(container.textContent).toContain('机柜接地铜排松动')
    expect(container.textContent).toContain('上海总部机房')
    const exportLink = container.querySelector('a[href="/api/v1/governance/rectifications/export.csv"]')
    expect(exportLink).not.toBeNull()

    // Select the submitted ticket and trigger batch verify_approve
    const batchSpy = vi.spyOn(api, 'batchRectifications').mockResolvedValue({
      action: 'verify_approve',
      total: 1,
      succeeded: 1,
      skipped: 0,
      notification_sent: false,
      results: [{ id: 'rect-1', code: 'RECT-2026-001', ok: true, status: 'verified' }],
    })
    const cb = container.querySelector('input[aria-label="选择整改单 RECT-2026-001"]') as HTMLInputElement
    expect(cb).not.toBeNull()
    await act(async () => {
      cb.click()
    })
    const approveBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('批量复验通过'),
    ) as HTMLButtonElement
    expect(approveBtn).toBeDefined()
    await act(async () => {
      approveBtn.click()
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 30))
    })
    expect(batchSpy).toHaveBeenCalledWith({
      ids: ['rect-1'],
      action: 'verify_approve',
      notes: undefined,
    })
    expect(container.textContent).toContain('批量复验结果：成功 1 / 1')
  })
})
