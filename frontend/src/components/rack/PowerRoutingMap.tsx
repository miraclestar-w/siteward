import { useRef } from 'react'
import type { Device, Rack, RoomPowerFeed } from '../../api/types'
import { downloadBlob } from '../../lib/download'
import { ZoomableCanvasFrame } from './ZoomableCanvasFrame'
import { classifyFeeds } from './classifyFeeds'

interface Props {
  roomName: string
  racks: Rack[]
  sensors: Device[]
  powerFeeds: RoomPowerFeed[]
  powerByDev: Record<string, number>
  onSelectRack: (rackId: string) => void
  onOpenDevice: (deviceId: string) => void
}

/**
 * PowerRoutingMap renders an interactive end-to-end electrical distribution route SVG:
 * Mains A/B + ATS -> UPS Hosts & Paired Battery Banks -> Busway A/B Breakers -> Rack PDUs -> IT Loads.
 */
export function PowerRoutingMap({
  roomName,
  racks,
  sensors,
  powerFeeds,
  powerByDev,
  onSelectRack,
  onOpenDevice,
}: Props) {
  const allRoomDevices: Device[] = [
    ...racks.flatMap((rk) => rk.devices ?? []),
    ...sensors,
  ]
  const seen = new Set<string>()
  const uniqueDevs = allRoomDevices.filter((d) => {
    if (seen.has(d.id)) return false
    seen.add(d.id)
    return true
  })

  const svgRef = useRef<SVGSVGElement>(null)
  const upsBatteries = uniqueDevs.filter((d) => d.category === 'ups_battery')
  const allUpsHosts = uniqueDevs.filter((d) => d.category === 'ups')
  const pairedHostNames = new Set(
    upsBatteries.map((b) => String((b.attrs as Record<string, unknown>)?.paired_ups_name || '')).filter(Boolean),
  )
  const feedUpsIds = new Set(powerFeeds.map((f) => f.upstream_ups_id).filter(Boolean) as string[])
  // Prefer UPS hosts with paired battery banks and active power_feeds, then primary rack hosts
  const upsHosts = [...allUpsHosts]
    .sort((a, b) => {
      const pairDiff = Number(pairedHostNames.has(b.name)) - Number(pairedHostNames.has(a.name))
      if (pairDiff !== 0) return pairDiff
      const feedDiff = Number(feedUpsIds.has(b.id)) - Number(feedUpsIds.has(a.id))
      if (feedDiff !== 0) return feedDiff
      return a.name.length - b.name.length || a.name.localeCompare(b.name)
    })
    .slice(0, 2)
  const allPdus = uniqueDevs.filter((d) => d.category === 'pdu')
  const pdus = allPdus.slice(0, 4)

  // Group power_feeds by device_id to detect dual A/B vs single-UPS pseudo-redundancy
  const feedsByDev = new Map<string, { feedA?: RoomPowerFeed; feedB?: RoomPowerFeed }>()
  for (const pf of powerFeeds) {
    const entry = feedsByDev.get(pf.device_id) ?? {}
    if (pf.feed_slot === 'A') entry.feedA = pf
    else if (pf.feed_slot === 'B') entry.feedB = pf
    feedsByDev.set(pf.device_id, entry)
  }

  const loads = uniqueDevs.filter((device) => feedsByDev.has(device.id) || ['switch', 'firewall', 'ac', 'nvr', 'server'].includes(device.category ?? ''))
  const shownLoads = loads.slice(0, 5)
  const measured = uniqueDevs.map((device) => powerByDev[device.id]).filter(Number.isFinite)
  const totalLiveKW = measured.reduce((sum, watts) => sum + watts, 0) / 1000

  function handleExportSVG() {
    const svg = svgRef.current
    if (!svg) return
    const serialized = new XMLSerializer().serializeToString(svg)
    const content = serialized.startsWith('<?xml') ? serialized : `<?xml version="1.0" encoding="UTF-8"?>\n${serialized}`
    downloadBlob(content, `${roomName.replace(/\s+/g, '-')}-供电路线图.svg`, 'image/svg+xml;charset=utf-8')
  }

  return (
    <ZoomableCanvasFrame
      title={`供电路线图 · ${roomName}`}
      subtitle="市电 A/B → ATS → UPS主机与电池 → 列头柜 → 机柜 PDU → IT负载"
      actions={
        <button
          type="button"
          onClick={handleExportSVG}
          className="sw-btn-ghost py-1 px-2 text-xs"
        >
          导出路线 SVG
        </button>
      }
    >
      <svg
        ref={svgRef}
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 680 410"
        className="w-full select-none block"
        style={{ background: '#090b0f' }}
        role="img"
        aria-label={`${roomName} 机房供电路线图`}
      >
        <defs>
          <pattern id="powerGrid" width="24" height="24" patternUnits="userSpaceOnUse">
            <path d="M 24 0 L 0 0 0 24" fill="none" stroke="#151922" strokeWidth="1" />
          </pattern>
        </defs>
        <rect x="0" y="0" width="680" height="410" fill="url(#powerGrid)" />

        {/* Header */}
        <text x="20" y="28" fill="#8b95a7" fontSize="10" fontFamily="ui-monospace,monospace">
          机房供电链路路线图 · {roomName}
        </text>
        <text x="660" y="28" textAnchor="end" fill="#38bdf8" fontSize="10" fontFamily="ui-monospace,monospace">
          {measured.length ? `已知功率 ${totalLiveKW.toFixed(1)} kW · ${measured.length}/${uniqueDevs.length} 台` : '功率暂无数据'}
        </text>

        {/* Stage Column Labels */}
        <g fontSize="8.5" fontFamily="ui-monospace,monospace" fill="#64748b">
          <text x="68" y="50" textAnchor="middle">1. 市电 &amp; ATS</text>
          <text x="220" y="50" textAnchor="middle">2. UPS主机与电池</text>
          <text x="366" y="50" textAnchor="middle">3. 配电列头母线</text>
          <text x="478" y="50" textAnchor="middle">4. 机柜 PDU</text>
          <text x="598" y="50" textAnchor="middle">5. 核心负载与双路</text>
        </g>

        {/* Stage 1: Mains A / Mains B -> ATS */}
        <g fontFamily="ui-monospace,monospace">
          <rect x="18" y="74" width="98" height="48" rx="2" fill="#0f172a" stroke="#38bdf8" strokeWidth="1.3" />
          <text x="67" y="94" textAnchor="middle" fill="#38bdf8" fontSize="9.5" fontWeight="700">市电 A 路</text>
          <text x="67" y="110" textAnchor="middle" fill="#94a3b8" fontSize="8">380V 主线变电站</text>

          <rect x="18" y="264" width="98" height="48" rx="2" fill="#0f172a" stroke="#f59e0b" strokeWidth="1.3" />
          <text x="67" y="284" textAnchor="middle" fill="#f59e0b" fontSize="9.5" fontWeight="700">市电 B 路 / 油机</text>
          <text x="67" y="300" textAnchor="middle" fill="#94a3b8" fontSize="8">380V 备供回路</text>

          {/* ATS Box */}
          <rect x="26" y="168" width="82" height="48" rx="2" fill="#0b151e" stroke="#10b981" strokeWidth="1.4" />
          <text x="67" y="189" textAnchor="middle" fill="#10b981" fontSize="9.5" fontWeight="700">ATS 自动切换</text>
          <text x="67" y="205" textAnchor="middle" fill="#cbd5e1" fontSize="8">A主B备 · 0ms</text>

          <line x1="67" y1="122" x2="67" y2="168" stroke="#38bdf8" strokeWidth="1.6" />
          <line x1="67" y1="264" x2="67" y2="216" stroke="#f59e0b" strokeWidth="1.6" strokeDasharray="4 2" />
        </g>

        {/* Connection lines: Mains/ATS -> UPS Hosts */}
        <path d="M 116 98 L 148 98" stroke="#38bdf8" strokeWidth="1.8" fill="none" />
        <path d="M 108 192 L 130 192 L 130 278 L 148 278" stroke="#f59e0b" strokeWidth="1.6" strokeDasharray="4 2" fill="none" />

        {/* Stage 2: UPS Hosts + Paired Battery Banks */}
        {upsHosts.length > 0 ? (
          upsHosts.map((ups, idx) => {
            const y = idx === 0 ? 70 : 230
            const bat = upsBatteries.find(
              (b) => String((b.attrs as Record<string, unknown>)?.paired_ups_name || '') === ups.name,
            )
            const uAttrs = (ups.attrs || {}) as Record<string, unknown>
            const bAttrs = (bat?.attrs || {}) as Record<string, unknown>
            const isCrit = ups.status === 'critical'
            const borderClr = idx === 0 ? '#38bdf8' : '#f59e0b'
            return (
              <g key={ups.id} fontFamily="ui-monospace,monospace">
                {/* UPS Host Box */}
                <g onClick={() => onOpenDevice(ups.id)} style={{ cursor: 'pointer' }}>
                  <rect
                    x="148"
                    y={y}
                    width="144"
                    height="56"
                    rx="2"
                    fill="#111827"
                    stroke={isCrit ? '#f43f5e' : borderClr}
                    strokeWidth="1.5"
                  />
                  <text x="158" y={y + 18} fill="#f8fafc" fontSize="9.5" fontWeight="700">
                    {ups.name.slice(0, 18)}
                  </text>
                  <text x="158" y={y + 33} fill="#10b981" fontSize="8">
                    UPS主机 · {String(uAttrs.capacity_kva ?? '未知')}kVA · {ups.u_position ? `${ups.u_position}U` : '独立'}
                  </text>
                  <text x="158" y={y + 47} fill="#94a3b8" fontSize="7.5">
                    {ups.mgmt_ip || 'SNMP/Modbus'}
                  </text>
                </g>

                {/* DC Link + UPS Battery Bank Box */}
                {bat ? (
                  <g onClick={() => onOpenDevice(bat.id)} style={{ cursor: 'pointer' }}>
                    <line x1="220" y1={y + 56} x2="220" y2={y + 74} stroke="#10b981" strokeWidth="2.2" />
                    <text x="228" y={y + 68} fill="#10b981" fontSize="7.5">
                      {String(bAttrs.battery_voltage_v ?? 192)}V DC
                    </text>
                    <rect
                      x="148"
                      y={y + 74}
                      width="144"
                      height="46"
                      rx="2"
                      fill="#0b1714"
                      stroke="#10b981"
                      strokeWidth="1.2"
                    />
                    <text x="158" y={y + 92} fill="#a7f3d0" fontSize="9" fontWeight="700">
                      {bat.name.slice(0, 18)}
                    </text>
                    <text x="158" y={y + 107} fill="#6ee7b7" fontSize="7.5">
                      电池柜 · SOH {String(bAttrs.battery_soh_pct ?? '未知')}% · 续航 {String(bAttrs.autonomy_min ?? '未知')}m
                    </text>
                  </g>
                ) : (
                  <g>
                    <rect x="148" y={y + 72} width="144" height="30" rx="2" fill="#0d1118" stroke="#334155" strokeDasharray="3 2" />
                    <text x="220" y={y + 90} textAnchor="middle" fill="#64748b" fontSize="8">内置/未配对电池柜</text>
                  </g>
                )}

                {/* Busway feed out from UPS */}
                <line
                  x1="292"
                  y1={y + 28}
                  x2="324"
                  y2={idx === 0 ? 114 : 254}
                  stroke={borderClr}
                  strokeWidth="1.8"
                />
              </g>
            )
          })
        ) : (
          <g>
            <rect x="148" y="130" width="144" height="58" rx="2" fill="#111827" stroke="#334155" strokeDasharray="4 2" />
            <text x="220" y="162" textAnchor="middle" fill="#64748b" fontSize="9" fontFamily="ui-monospace,monospace">
              暂未绑定 UPS 主机
            </text>
          </g>
        )}

        {/* Single-UPS fallback bridge to Busway B when room has only 1 UPS */}
        {upsHosts.length === 1 && (
          <path d="M 292 98 L 308 98 L 308 254 L 324 254" stroke="#f59e0b" strokeWidth="1.4" strokeDasharray="4 2" fill="none" />
        )}

        {/* Stage 3: Busway A (Top) & Busway B (Bottom) */}
        <g fontFamily="ui-monospace,monospace">
          <rect x="324" y="84" width="88" height="64" rx="2" fill="#0a1624" stroke="#38bdf8" strokeWidth="1.4" />
          <text x="368" y="106" textAnchor="middle" fill="#38bdf8" fontSize="9.5" fontWeight="700">A 路列头母线</text>
          <text x="368" y="122" textAnchor="middle" fill="#bae6fd" fontSize="8">BUSWAY-A · 63A</text>
          <text x="368" y="136" textAnchor="middle" fill="#64748b" fontSize="7.5">分支空开 QF-A*</text>

          <rect x="324" y="222" width="88" height="64" rx="2" fill="#1a1408" stroke="#f59e0b" strokeWidth="1.4" />
          <text x="368" y="244" textAnchor="middle" fill="#f59e0b" fontSize="9.5" fontWeight="700">B 路冗余母线</text>
          <text x="368" y="260" textAnchor="middle" fill="#fde68a" fontSize="8">BUSWAY-B · 63A</text>
          <text x="368" y="274" textAnchor="middle" fill="#64748b" fontSize="7.5">分支空开 QF-B*</text>
        </g>

        {/* Stage 4: Rack 0U PDUs */}
        <line x1="412" y1="116" x2="434" y2="116" stroke="#38bdf8" strokeWidth="1.5" />
        <line x1="412" y1="254" x2="434" y2="254" stroke="#f59e0b" strokeWidth="1.5" />
        {pdus.length > 0 ? (
          pdus.map((pdu, idx) => {
            const py = 74 + idx * 72
            return (
              <g key={pdu.id} fontFamily="ui-monospace,monospace" onClick={() => pdu.rack_id ? onSelectRack(pdu.rack_id) : onOpenDevice(pdu.id)} style={{ cursor: 'pointer' }}>
                <line x1="434" y1="116" x2="444" y2={py + 18} stroke="#38bdf8" strokeOpacity="0.55" strokeWidth="1.1" />
                <line x1="434" y1="254" x2="444" y2={py + 34} stroke="#f59e0b" strokeOpacity="0.55" strokeWidth="1.1" />
                <rect x="444" y={py} width="72" height="52" rx="2" fill="#101722" stroke="#34d399" strokeWidth="1.1" />
                <text x="480" y={py + 20} textAnchor="middle" fill="#a7f3d0" fontSize="8.5" fontWeight="700">
                  {pdu.name.slice(-10)}
                </text>
                <text x="480" y={py + 35} textAnchor="middle" fill="#6ee7b7" fontSize="7.5">
                  0U 智能 PDU
                </text>
              </g>
            )
          })
        ) : (
          <rect x="444" y="146" width="72" height="72" rx="2" fill="#101722" stroke="#34d399" />
        )}

        {/* Stage 5: Powered IT Loads & Redundancy Status */}
        {shownLoads.map((dev, idx) => {
          const ly = 68 + idx * 58
          const feeds = feedsByDev.get(dev.id)
          const hasA = Boolean(feeds?.feedA)
          const hasB = Boolean(feeds?.feedB)
          const { label: redLabel, color: redColor, kind } = classifyFeeds(feeds?.feedA, feeds?.feedB)

          return (
            <g key={dev.id} fontFamily="ui-monospace,monospace" onClick={() => onOpenDevice(dev.id)} style={{ cursor: 'pointer' }}>
              <line x1="516" y1={Math.min(300, 100 + idx * 52)} x2="540" y2={ly + 14} stroke={hasA ? '#38bdf8' : '#334155'} strokeDasharray={hasA ? undefined : '3 2'} strokeWidth="1.2" />
              <line
                x1="516"
                y1={Math.min(315, 114 + idx * 52)}
                x2="540"
                y2={ly + 32}
                stroke={hasB ? (kind === 'shared' ? '#f43f5e' : '#f59e0b') : '#334155'}
                strokeWidth="1.2"
                strokeDasharray={hasB ? undefined : '3 2'}
              />
              <rect x="540" y={ly} width="122" height="46" rx="2" fill="#12151e" stroke={redColor} strokeWidth="1.2" />
              <text x="548" y={ly + 17} fill="#f8fafc" fontSize="8.5" fontWeight="700">
                {dev.name.slice(0, 17)}
              </text>
              <text x="548" y={ly + 31} fill={redColor} fontSize="7.5">
                {redLabel}
              </text>
              <text x="654" y={ly + 31} textAnchor="end" fill="#64748b" fontSize="7">
                {feeds?.feedA?.circuit_breaker || feeds?.feedB?.circuit_breaker || '—'}
              </text>
            </g>
          )
        })}

        {/* Legend Footer */}
        <text x="24" y="366" fill="#94a3b8" fontSize="9">
          示意图 · 展示/总数：UPS {upsHosts.length}/{allUpsHosts.length}，PDU {pdus.length}/{allPdus.length}，负载 {shownLoads.length}/{loads.length} · 依据已登记馈线，非现场核验
        </text>
        <g transform="translate(24, 382)" fontFamily="ui-monospace,monospace" fontSize="8.5" fill="#94a3b8">
          <line x1="0" y1="0" x2="18" y2="0" stroke="#38bdf8" strokeWidth="2" />
          <text x="24" y="3">A 路主供</text>
          <line x1="90" y1="0" x2="108" y2="0" stroke="#f59e0b" strokeWidth="2" />
          <text x="114" y="3">B 路冗余</text>
          <line x1="180" y1="0" x2="198" y2="0" stroke="#10b981" strokeWidth="2.2" />
          <text x="204" y="3">DC 电池总线</text>
          <line x1="290" y1="0" x2="308" y2="0" stroke="#f43f5e" strokeWidth="2" />
          <text x="314" y="3">伪双路/同源风险 (点击任意节点查看详情)</text>
        </g>
      </svg>
    </ZoomableCanvasFrame>
  )
}
