import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { DeviceTimelineEvent } from '../../api/client'
import { DeviceTimelineTab } from './DeviceInspectorAuxTabs'

const itemsFixture: DeviceTimelineEvent[] = [
  {
    id: 'checkin-1',
    kind: 'checkin',
    severity: 'success',
    title: '现场盘点打卡 · 正常在位',
    detail: '扫码核验 U 位与铭牌一致',
    actor: 'field-ops',
    status: 'ok',
    occurred_at: '2026-04-12T12:00:00Z',
  },
  {
    id: 'audit-1',
    kind: 'audit',
    severity: 'info',
    title: '资产变更：update_device',
    actor: 'admin',
    occurred_at: '2026-04-12T10:00:00Z',
  },
  {
    id: 'rect-1',
    kind: 'rectification',
    severity: 'critical',
    title: '电源双路未冗余整改',
    detail: '已补齐 B 路 PDU 跳线',
    actor: 'ops-a',
    ref_code: 'REC-202604-001',
    status: 'verified',
    occurred_at: '2026-04-11T08:30:00Z',
  },
]

describe('DeviceTimelineTab', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('renders unified lifecycle items and filters by kind', async () => {
    const onRefresh = vi.fn()
    const container = document.createElement('div')
    document.body.appendChild(container)
    const root = createRoot(container)

    await act(async () => {
      root.render(<DeviceTimelineTab items={itemsFixture} isLoading={false} onRefresh={onRefresh} />)
    })

    expect(container.textContent).toContain('资产变更：update_device')
    expect(container.textContent).toContain('现场盘点打卡 · 正常在位')
    expect(container.textContent).toContain('REC-202604-001')

    const rectFilterBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.trim() === '整改工单',
    )
    expect(rectFilterBtn).toBeTruthy()
    await act(async () => {
      rectFilterBtn!.click()
    })

    expect(container.textContent).toContain('REC-202604-001')
    expect(container.textContent).not.toContain('资产变更：update_device')

    const refreshBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('刷新轨迹'),
    )
    await act(async () => {
      refreshBtn!.click()
    })
    expect(onRefresh).toHaveBeenCalledTimes(1)
    root.unmount()
  })
})
