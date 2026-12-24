import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../../api/client'
import { RackCapacityPlannerModal } from './RackCapacityPlannerModal'

const summaryFixture = {
  totals: {
    room_count: 1,
    rack_count: 1,
    total_u: 42,
    used_u: 14,
    free_u: 28,
    u_utilization_pct: 33.3,
    rated_power_w: 5000,
    used_power_w: 1800,
    free_power_w: 3200,
    power_utilization_pct: 36.0,
    max_load_kg: 1000,
    used_weight_kg: 320,
    free_weight_kg: 680,
    weight_utilization_pct: 32.0,
    floor_device_count: 2,
    floor_weight_kg: 680,
    critical_racks: 0,
    warning_racks: 0,
  },
  rooms: [
    {
      room_id: 'rm-1',
      room_code: 'BJ-01',
      room_name: '北京总部机房',
      rack_count: 1,
      total_u: 42,
      used_u: 14,
      free_u: 28,
      u_utilization_pct: 33.3,
      rated_power_w: 5000,
      used_power_w: 1800,
      free_power_w: 3200,
      power_utilization_pct: 36.0,
      critical_racks: 0,
      warning_racks: 0,
    },
  ],
  racks: [
    {
      rack_id: 'rk-1',
      rack_code: 'A01',
      rack_name: '核心网络柜 A01',
      room_id: 'rm-1',
      room_name: '北京总部机房',
      u_height: 42,
      used_u: 14,
      free_u: 28,
      u_utilization_pct: 33.3,
      max_contiguous_free_u: 18,
      front_max_contiguous_u: 20,
      rear_max_contiguous_u: 18,
      free_blocks: [{ start_u: 15, end_u: 32, size_u: 18 }],
      rated_power_w: 5000,
      used_power_w: 1800,
      free_power_w: 3200,
      power_utilization_pct: 36.0,
      max_load_kg: 1000,
      used_weight_kg: 320,
      free_weight_kg: 680,
      weight_utilization_pct: 32.0,
      device_count: 6,
      risk_level: 'healthy' as const,
    },
  ],
}

const recFixture = {
  request: { u_height: 2, power_w: 800, weight_kg: 25, mount_face: 'front' as const, full_depth: true },
  matched_count: 1,
  recommendations: [
    {
      rack_id: 'rk-1',
      rack_code: 'A01',
      rack_name: '核心网络柜 A01',
      room_id: 'rm-1',
      room_name: '北京总部机房',
      suggested_start_u: 15,
      suggested_end_u: 16,
      block_size_u: 18,
      projected_u_pct: 38.1,
      projected_power_pct: 52.0,
      projected_weight_pct: 34.5,
      remaining_power_after_w: 2400,
      remaining_weight_after_kg: 655,
      score: 79,
      reason: 'U15~U16 连续空槽（所属空段 18U），上架后电力负载 52.0%、U 位占用 38.1%',
    },
  ],
}

describe('RackCapacityPlannerModal', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('renders KPI summary, smart recommendation and locates rack on click', async () => {
    vi.spyOn(api, 'capacitySummary').mockResolvedValue(summaryFixture)
    vi.spyOn(api, 'capacityRecommend').mockResolvedValue(recFixture)

    const onLocateRack = vi.fn()
    const onClose = vi.fn()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const container = document.createElement('div')
    document.body.appendChild(container)
    const root = createRoot(container)

    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <RackCapacityPlannerModal
            activeRoomId="rm-1"
            activeRoomName="北京总部机房"
            onLocateRack={onLocateRack}
            onClose={onClose}
          />
        </QueryClientProvider>,
      )
    })

    await act(async () => {
      await new Promise((r) => setTimeout(r, 30))
    })

    expect(container.textContent).toContain('机柜空间、电力与承重容量规划')
    expect(container.textContent).toContain('33.3%')
    expect(container.textContent).toContain('320/1000kg')
    expect(container.textContent).toContain('落地/塔式 2 台')
    expect(container.textContent).toContain('建议 U15~U16')
    expect(container.textContent).toContain('核心网络柜 A01')

    const locateBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('定位机柜'),
    )
    expect(locateBtn).toBeTruthy()
    await act(async () => {
      locateBtn!.click()
    })

    expect(onLocateRack).toHaveBeenCalledWith('rm-1', 'rk-1')
    expect(onClose).toHaveBeenCalledTimes(1)
    root.unmount()
  })
})
