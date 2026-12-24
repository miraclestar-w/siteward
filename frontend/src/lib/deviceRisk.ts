import type { Device } from '../api/types'

const CRITICAL_POWER_CATEGORIES = new Set(['switch', 'router', 'firewall', 'server', 'storage', 'ac'])

export function assessDeviceRisk(
  d: Pick<Device, 'eol_date' | 'category' | 'power_inputs' | 'form_factor' | 'rack_id' | 'u_size'>,
): {
  eolState: 'expired' | 'soon' | 'ok' | 'none'
  eolDays: number | null
  singlePowerRisk: boolean
  isNonRack: boolean
} {
  let eolState: 'expired' | 'soon' | 'ok' | 'none' = 'none'
  let eolDays: number | null = null
  if (d.eol_date) {
    const t = Date.parse(d.eol_date)
    if (!Number.isNaN(t)) {
      eolDays = Math.ceil((t - Date.now()) / (24 * 3600 * 1000))
      if (eolDays < 0) eolState = 'expired'
      else if (eolDays <= 180) eolState = 'soon'
      else eolState = 'ok'
    }
  }
  const cat = (d.category || '').toLowerCase()
  const singlePowerRisk = CRITICAL_POWER_CATEGORIES.has(cat) && (d.power_inputs ?? 1) === 1
  const isNonRack = Boolean((d.form_factor && d.form_factor !== 'rack') || (!d.rack_id && (d.u_size ?? 0) === 0))
  return { eolState, eolDays, singlePowerRisk, isNonRack }
}
