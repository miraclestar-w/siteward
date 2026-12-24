import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Rack } from '../../api/types'
import { RackElevationView } from './RackElevationView'

const rackFixture: Rack = {
  id: 'rk-01',
  room_id: 'rm-01',
  code: 'R-A01',
  name: '核心网络柜 A01',
  u_height: 10,
  rated_power_w: 8000,
  max_load_kg: 1000,
  width_mm: 600,
  depth_mm: 1000,
  pos_x: 0,
  pos_y: 0,
  pos_z: 0,
  rotation_deg: 0,
  attrs: {},
  used_u: 3,
  est_power_w: 1200,
  device_count: 3,
  devices: [
    {
      id: 'dev-front-full',
      room_id: 'rm-01',
      rack_id: 'rk-01',
      u_position: 5,
      u_size: 2,
      mount_face: 'front',
      is_full_depth: true,
      room_pos_x: 0,
      room_pos_y: 0,
      profile_id: 'p1',
      name: 'SRV-FULL-01',
      vendor: 'Dell',
      model: 'R750',
      category: 'server',
      asset_tag: 'AST-001',
      serial_number: 'SN-001',
      mgmt_ip: '10.0.0.10',
      status: 'online',
      version: 1,
      attrs: {},
      protocol_cfg: {},
      updated_at: '2026-12-24T00:00:00Z',
    },
    {
      id: 'dev-front-half',
      room_id: 'rm-01',
      rack_id: 'rk-01',
      u_position: 8,
      u_size: 1,
      mount_face: 'front',
      is_full_depth: false,
      room_pos_x: 0,
      room_pos_y: 0,
      profile_id: 'p2',
      name: 'SW-HALF-FRONT',
      vendor: 'Cisco',
      model: 'C9200L',
      category: 'switch',
      asset_tag: 'AST-002',
      serial_number: 'SN-002',
      mgmt_ip: '10.0.0.11',
      status: 'online',
      version: 1,
      attrs: {},
      protocol_cfg: {},
      updated_at: '2026-12-24T00:00:00Z',
    },
    {
      id: 'dev-rear-half',
      room_id: 'rm-01',
      rack_id: 'rk-01',
      u_position: 8,
      u_size: 1,
      mount_face: 'rear',
      is_full_depth: false,
      room_pos_x: 0,
      room_pos_y: 0,
      profile_id: 'p3',
      name: 'ODF-REAR-01',
      vendor: 'Generic',
      model: 'ODF-24',
      category: 'odf',
      asset_tag: 'AST-003',
      serial_number: 'SN-003',
      mgmt_ip: '',
      status: 'online',
      version: 1,
      attrs: {},
      protocol_cfg: {},
      updated_at: '2026-12-24T00:00:00Z',
    },
  ],
}

describe('RackElevationView dual-face depth rendering', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('switches between front, rear, and dual views respecting full-depth pass-through and half-depth back-to-back slots', async () => {
    const container = document.createElement('div')
    document.body.appendChild(container)
    const root = createRoot(container)

    await act(async () => {
      root.render(
        <RackElevationView
          rack={rackFixture}
          unrackedDevices={[]}
          livePowerW={1200}
          canEdit
          editMode={false}
          busy={false}
          undoCount={0}
          redoCount={0}
          onToggleEditMode={vi.fn()}
          onUndo={vi.fn()}
          onRedo={vi.fn()}
          onMoveDevice={vi.fn()}
          onUnrackDevice={vi.fn()}
          onSaveRackMeta={vi.fn()}
          onDeleteRack={vi.fn()}
          onOpenDevice={vi.fn()}
        />,
      )
    })

    // Front view shows front devices and rear count badge
    expect(container.textContent).toContain('SRV-FULL-01')
    expect(container.textContent).toContain('SW-HALF-FRONT')
    expect(container.textContent).toContain('后装 ×1')
    expect(container.textContent).toContain('半深 ×2')

    // Switch to rear view: rear half-depth ODF appears primary, full-depth server appears pass-through
    const rearBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.trim() === '背面')
    expect(rearBtn).toBeTruthy()
    await act(async () => {
      rearBtn!.click()
    })
    expect(container.textContent).toContain('ODF-REAR-01')
    expect(container.textContent).toContain('前装全深背面 · SRV-FULL-01')

    // Switch to dual view: both front and rear headers rendered simultaneously
    const dualBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.trim() === '双面')
    expect(dualBtn).toBeTruthy()
    await act(async () => {
      dualBtn!.click()
    })
    expect(container.textContent).toContain('▲ 前面 (FRONT')
    expect(container.textContent).toContain('▼ 背面 (REAR')
    expect(container.textContent).toContain('SW-HALF-FRONT')
    expect(container.textContent).toContain('ODF-REAR-01')

    root.unmount()
  })
})
