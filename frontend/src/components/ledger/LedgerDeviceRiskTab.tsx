import { useMemo, useState } from 'react'
import type { Device, Location } from '../../api/types'
import { categoryMeta, formFactorMeta } from '../rack/DeviceCategoryIcon'
import { StatusBadge } from '../ui/StatusBadge'

const CRITICAL_POWER_CATEGORIES = new Set(['switch', 'router', 'firewall', 'server', 'storage', 'ups', 'ac'])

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

interface Props {
  devices: Device[]
  rooms: Location[]
  onOpenRoom: (roomId: string) => void
  onOpenDevice: (deviceId: string) => void
}

export function LedgerDeviceRiskTab({ devices, rooms, onOpenRoom, onOpenDevice }: Props) {
  const [filter, setFilter] = useState<'risk_any' | 'eol' | 'single_psu' | 'non_rack' | 'all'>('risk_any')
  const [keyword, setKeyword] = useState('')

  const roomMap = useMemo(() => {
    const m = new Map<string, Location>()
    for (const r of rooms) m.set(r.id, r)
    return m
  }, [rooms])

  const enriched = useMemo(
    () =>
      devices.map((d) => ({
        device: d,
        risk: assessDeviceRisk(d),
        room: roomMap.get(d.room_id),
      })),
    [devices, roomMap],
  )

  const summary = useMemo(() => {
    let eolExpired = 0
    let eolSoon = 0
    let singlePsu = 0
    let nonRack = 0
    let nonRackWeight = 0
    for (const row of enriched) {
      if (row.risk.eolState === 'expired') eolExpired++
      else if (row.risk.eolState === 'soon') eolSoon++
      if (row.risk.singlePowerRisk) singlePsu++
      if (row.risk.isNonRack) {
        nonRack++
        nonRackWeight += row.device.weight_kg || 0
      }
    }
    return { total: enriched.length, eolExpired, eolSoon, singlePsu, nonRack, nonRackWeight }
  }, [enriched])

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return enriched
      .filter((row) => {
        if (filter === 'risk_any') {
          if (row.risk.eolState !== 'expired' && row.risk.eolState !== 'soon' && !row.risk.singlePowerRisk) return false
        } else if (filter === 'eol') {
          if (row.risk.eolState !== 'expired' && row.risk.eolState !== 'soon') return false
        } else if (filter === 'single_psu') {
          if (!row.risk.singlePowerRisk) return false
        } else if (filter === 'non_rack') {
          if (!row.risk.isNonRack) return false
        }
        if (!q) return true
        const d = row.device
        return (
          d.name.toLowerCase().includes(q) ||
          (d.vendor || '').toLowerCase().includes(q) ||
          (d.model || '').toLowerCase().includes(q) ||
          (d.mgmt_ip || '').toLowerCase().includes(q) ||
          (row.room?.name || '').toLowerCase().includes(q)
        )
      })
      .sort((a, b) => {
        const rank = (s: typeof a.risk) =>
          (s.eolState === 'expired' ? 0 : s.eolState === 'soon' ? 1 : 2) * 10 + (s.singlePowerRisk ? 0 : 1)
        return rank(a.risk) - rank(b.risk)
      })
  }, [enriched, filter, keyword])

  return (
    <div className="space-y-4">
      {/* KPI Strip */}
      <div className="grid grid-cols-2 lg:grid-cols-5 gap-3">
        <div className="dcim-card p-3.5">
          <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
            全网在役设备
          </div>
          <div className="text-xl font-bold font-mono mt-1">{summary.total}</div>
        </div>
        <div className="dcim-card p-3.5">
          <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
            已过保 (EOL)
          </div>
          <div className="text-xl font-bold font-mono mt-1 text-rose-400">{summary.eolExpired}</div>
        </div>
        <div className="dcim-card p-3.5">
          <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
            180天内临保
          </div>
          <div className="text-xl font-bold font-mono mt-1 text-amber-400">{summary.eolSoon}</div>
        </div>
        <div className="dcim-card p-3.5">
          <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
            关键设备单电源风险
          </div>
          <div className="text-xl font-bold font-mono mt-1 text-amber-300">{summary.singlePsu}</div>
        </div>
        <div className="dcim-card p-3.5">
          <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
            塔式/落地设备及总重
          </div>
          <div className="text-lg font-bold font-mono mt-1 text-emerald-400">
            {summary.nonRack} 台 · {Math.round(summary.nonRackWeight)} kg
          </div>
        </div>
      </div>

      {/* Filter Toolbar & Table */}
      <div className="dcim-card p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex flex-wrap items-center gap-1.5">
            {(
              [
                ['risk_any', `全部风险 (${summary.eolExpired + summary.eolSoon + summary.singlePsu})`],
                ['eol', `过保/临保 (${summary.eolExpired + summary.eolSoon})`],
                ['single_psu', `单电源隐患 (${summary.singlePsu})`],
                ['non_rack', `塔式/落地设备 (${summary.nonRack})`],
                ['all', `全部设备 (${summary.total})`],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                onClick={() => setFilter(key)}
                className={`sw-tab py-1 px-2.5 ${filter === key ? 'sw-tab-active' : ''}`}
              >
                {label}
              </button>
            ))}
          </div>

          <input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="搜索设备 / 型号 / IP / 机房..."
            className="dcim-subcard px-2.5 py-1.5 text-xs min-w-[200px]"
            style={{ color: 'var(--text)' }}
          />
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-xs text-left border-collapse">
            <thead>
              <tr className="border-b font-mono text-[11px]" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">设备名称 / IP</th>
                <th className="py-2 pr-3">型号与形态</th>
                <th className="py-2 pr-3">所属机房 / 部署位置</th>
                <th className="py-2 pr-3">供电冗余 / 重量</th>
                <th className="py-2 pr-3">生命周期 (EOL / EOS)</th>
                <th className="py-2 text-right">状态</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: 'var(--border)' }}>
              {filtered.map(({ device: d, risk, room }) => {
                const ff = formFactorMeta(d.form_factor, d.u_size)
                const cat = categoryMeta(d.category)
                return (
                  <tr key={d.id} className="hover:bg-white/[0.02]">
                    <td className="py-2.5 pr-3">
                      <button
                        type="button"
                        onClick={() => onOpenDevice(d.id)}
                        className="font-semibold text-sky-400 hover:underline text-left cursor-pointer"
                      >
                        {d.name}
                      </button>
                      <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                        {d.mgmt_ip || '无管理IP'} {d.asset_tag ? `· ${d.asset_tag}` : ''}
                      </div>
                    </td>
                    <td className="py-2.5 pr-3">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-medium">
                          {d.vendor} {d.model}
                        </span>
                        <span
                          className="px-1.5 py-0.5 border font-mono text-[10px]"
                          style={{ borderColor: `${ff.color}55`, color: ff.color }}
                        >
                          {ff.short}
                        </span>
                      </div>
                      <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                        {cat.label} · {d.u_size ? `${d.u_size}U` : '0U'} · {d.rated_power_w || 0}W
                      </div>
                    </td>
                    <td className="py-2.5 pr-3">
                      {room ? (
                        <button
                          type="button"
                          onClick={() => onOpenRoom(room.id)}
                          className="hover:underline text-left cursor-pointer"
                          style={{ color: 'var(--text-2)' }}
                        >
                          {room.name}
                        </button>
                      ) : (
                        <span style={{ color: 'var(--text-3)' }}>-</span>
                      )}
                      <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                        {d.rack_id ? `机柜 U${d.u_position || '-'} (${d.mount_face})` : '机房落地/独立区域'}
                      </div>
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[11px]">
                      {risk.singlePowerRisk ? (
                        <span className="px-1.5 py-0.5 border border-amber-500/50 bg-amber-500/10 text-amber-300">
                          单电源风险 (1×PSU)
                        </span>
                      ) : (d.power_inputs || 0) >= 2 ? (
                        <span className="text-emerald-400">{d.power_inputs}×PSU 冗余</span>
                      ) : (
                        <span style={{ color: 'var(--text-3)' }}>{d.power_inputs ?? 0}×PSU</span>
                      )}
                      {d.weight_kg ? (
                        <div className="text-[10px] mt-0.5" style={{ color: 'var(--text-3)' }}>
                          {d.weight_kg} kg
                        </div>
                      ) : null}
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[11px]">
                      {risk.eolState === 'expired' ? (
                        <span className="px-1.5 py-0.5 border border-rose-500/50 bg-rose-500/10 text-rose-300">
                          已过保 ({d.eol_date})
                        </span>
                      ) : risk.eolState === 'soon' ? (
                        <span className="px-1.5 py-0.5 border border-amber-500/50 bg-amber-500/10 text-amber-300">
                          {risk.eolDays}天后过保 ({d.eol_date})
                        </span>
                      ) : d.eol_date ? (
                        <span style={{ color: 'var(--text-2)' }}>EOL {d.eol_date}</span>
                      ) : (
                        <span style={{ color: 'var(--text-3)' }}>未设置 EOL</span>
                      )}
                      {d.eos_date && (
                        <div className="text-[10px] mt-0.5" style={{ color: 'var(--text-3)' }}>
                          EOS {d.eos_date}
                        </div>
                      )}
                    </td>
                    <td className="py-2.5 text-right">
                      <StatusBadge status={d.status} />
                    </td>
                  </tr>
                )
              })}
              {filtered.length === 0 && (
                <tr>
                  <td colSpan={6} className="py-8 text-center font-mono" style={{ color: 'var(--text-3)' }}>
                    当前筛选条件下无匹配设备（全网暂无此类风险记录）
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
