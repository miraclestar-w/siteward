import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { DeviceProfile } from '../../api/types'
import { DynamicFaceplateSVG } from './DynamicFaceplateSVG'
import { ProfileEditorModal } from './ProfileEditorModal'
import { ProfilePicker } from './ProfilePicker'
import { assessDeviceRisk } from '../ledger/LedgerDeviceRiskTab'

const SAMPLE_PROFILES: DeviceProfile[] = [
  {
    id: 'p-sw',
    slug: 'huawei-s5735',
    category: 'switch',
    vendor: 'Huawei',
    model: 'S5735-L48T4X',
    u_size: 1,
    is_full_depth: false,
    rated_power_w: 58,
    weight_kg: 4.5,
    airflow: 'front_to_rear',
    power_inputs: 2,
    specs: {},
    front_image_url: '',
    rear_image_url: '',
    port_layout: [
      { group: 'GE', prefix: 'GE0/0/', start: 1, count: 24, rows: 2, port_category: 'ethernet', speed_mbps: 1000 },
      { group: 'XGE', prefix: 'XGE0/0/', start: 1, count: 4, rows: 1, port_category: 'sfp_plus', speed_mbps: 10000 },
    ],
    collect_template: {},
    custom_schema: {},
    source: 'builtin',
  },
  {
    id: 'p-pp',
    slug: 'generic-patch-24',
    category: 'patch_panel',
    vendor: 'Generic',
    model: '24-Port Cat6A',
    u_size: 1,
    is_full_depth: false,
    rated_power_w: 0,
    weight_kg: 1.2,
    airflow: 'passive',
    power_inputs: 0,
    specs: {},
    front_image_url: '',
    rear_image_url: '',
    port_layout: [],
    collect_template: {},
    custom_schema: {},
    source: 'custom',
  },
  {
    id: 'p-arch',
    slug: 'old-archived-box',
    category: 'server',
    vendor: 'OldCorp',
    model: 'Legacy-X1',
    u_size: 2,
    is_full_depth: true,
    rated_power_w: 400,
    specs: {},
    front_image_url: '',
    rear_image_url: '',
    port_layout: [],
    collect_template: {},
    custom_schema: {},
    source: 'custom',
    is_archived: true,
  },
]

let host: HTMLDivElement | null = null
let root: ReturnType<typeof createRoot> | null = null

afterEach(() => {
  if (root) {
    act(() => root!.unmount())
    root = null
  }
  if (host) {
    host.remove()
    host = null
  }
})

function mount(node: React.ReactNode) {
  host = document.createElement('div')
  document.body.appendChild(host)
  root = createRoot(host)
  act(() => {
    root!.render(node)
  })
  return host
}

describe('Device Model Hub Wave 1 components', () => {
  it('renders parametric SVG faceplates for active switches and passive rack accessories', () => {
    const el = mount(
      <div>
        <DynamicFaceplateSVG
          category="switch"
          vendor="Huawei"
          model="S5735-L48T4X"
          uSize={1}
          portLayout={SAMPLE_PROFILES[0].port_layout}
          powerInputs={2}
        />
        <DynamicFaceplateSVG category="blank_panel" vendor="Generic" model="1U Blank" uSize={1} />
        <DynamicFaceplateSVG category="cable_manager" vendor="Generic" model="1U Brush" uSize={1} />
        <DynamicFaceplateSVG category="server" vendor="Dell" model="R750" uSize={2} powerInputs={2} />
      </div>,
    )
    const svgs = el.querySelectorAll('svg[role="img"]')
    expect(svgs.length).toBe(4)
    expect(el.textContent).toContain('HUAWEI')
    expect(el.textContent).toContain('BLANKING PANEL 1U')
    expect(el.textContent).toContain('2xPSU')
    expect(el.querySelectorAll('title').length).toBe(28)
  })

  it('filters archived profiles in ProfilePicker and triggers selection & quick-create', () => {
    const onChange = vi.fn()
    const onQuickCreate = vi.fn()
    const el = mount(
      <ProfilePicker
        profiles={SAMPLE_PROFILES}
        value="p-sw"
        onChange={onChange}
        onQuickCreate={onQuickCreate}
      />,
    )
    const trigger = el.querySelector('button[aria-haspopup="listbox"]') as HTMLButtonElement
    expect(trigger.textContent).toContain('Huawei · S5735-L48T4X')

    act(() => {
      trigger.click()
    })
    const options = Array.from(el.querySelectorAll('button[role="option"]'))
    // Archived profile is hidden unless already selected
    expect(options.length).toBe(2)
    expect(el.textContent).not.toContain('Legacy-X1')

    act(() => {
      ;(options[1] as HTMLButtonElement).click()
    })
    expect(onChange).toHaveBeenCalledWith('p-pp')

    act(() => {
      trigger.click()
    })
    const quickBtn = Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('立即新建'))
    expect(quickBtn).toBeTruthy()
    act(() => {
      quickBtn!.click()
    })
    expect(onQuickCreate).toHaveBeenCalledTimes(1)
  })

  it('auto-locks passive categories to 0W / 0 PSU and adds quick port groups in ProfileEditorModal', () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    mount(
      <QueryClientProvider client={qc}>
        <ProfileEditorModal profile={null} onClose={vi.fn()} />
      </QueryClientProvider>,
    )
    // ModalShell renders into document.body via portal or inline
    const selects = Array.from(document.body.querySelectorAll('select'))
    const catSelect = selects[0] as HTMLSelectElement
    expect(catSelect).toBeTruthy()

    // Click "+ 24×1G 电口" quick template
    const add24Btn = Array.from(document.body.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('+ 24×1G 电口'),
    )
    expect(add24Btn).toBeTruthy()
    act(() => {
      add24Btn!.click()
    })
    expect(document.body.textContent).toContain('共 24 个端口')

    // Switch category to passive blank_panel -> rated_power_w & power_inputs disabled and forced to 0
    act(() => {
      catSelect.value = 'blank_panel'
      catSelect.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(document.body.textContent).toContain('无源 0W')
  })

  it('renders dedicated tower, floor_cabinet, and wall_ceiling SVG visuals for non-rack hardware', () => {
    const el = mount(
      <div>
        <DynamicFaceplateSVG category="server" vendor="Dell" model="PowerEdge T550" uSize={0} formFactor="tower" powerInputs={2} />
        <DynamicFaceplateSVG category="ups_battery" vendor="Generic" model="16x100Ah 电池柜" uSize={0} formFactor="floor_cabinet" />
        <DynamicFaceplateSVG category="ap" vendor="H3C" model="WA6320" uSize={0} formFactor="wall_ceiling" />
      </div>,
    )
    expect(el.querySelectorAll('svg[role="img"]').length).toBe(3)
    expect(el.textContent).toContain('TOWER · 塔式立放')
    expect(el.textContent).toContain('BATTERY CABINET')
    expect(el.textContent).toContain('WALL / CEILING')
  })

  it('assesses EOL, single-power and non-rack hardware risks accurately', () => {
    const res = assessDeviceRisk({
      category: 'storage',
      u_size: 2,
      form_factor: 'rack',
      power_inputs: 1,
      eol_date: '2024-01-01',
    })
    expect(res.eolState).toBe('expired')
    expect(res.singlePowerRisk).toBe(true)
    expect(res.isNonRack).toBe(false)

    const batCab = assessDeviceRisk({
      category: 'ups_battery',
      u_size: 0,
      form_factor: 'floor_cabinet',
      power_inputs: 0,
    })
    expect(batCab.isNonRack).toBe(true)
    expect(batCab.singlePowerRisk).toBe(false)
  })
})
