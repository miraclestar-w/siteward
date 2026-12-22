import type { FloorLayer } from '../../app/router'
import type { Device, Rack } from '../../api/types'
import { ZoomableCanvasFrame } from './ZoomableCanvasFrame'

interface Props {
  roomName: string
  bgImageUrl?: string
  racks: Rack[]
  sensors: Device[]
  activeRackId?: string
  layer: FloorLayer
  avgRoomTemp: number
  hasLeak: boolean
  tempByDev: Record<string, number>
  leakByDev: Record<string, number>
  powerByDev: Record<string, number>
  onSelectRack: (rackId: string) => void
  onOpenDevice: (deviceId: string) => void
}

export function ArchitecturalFloorplan({
  roomName,
  bgImageUrl,
  racks,
  sensors,
  activeRackId,
  layer,
  avgRoomTemp,
  hasLeak,
  tempByDev,
  leakByDev,
  powerByDev,
  onSelectRack,
  onOpenDevice,
}: Props) {
  const rackLivePowerW = (rk: Rack) => {
    const liveSum = (rk.devices ?? []).reduce((acc, d) => acc + (powerByDev[d.id] ?? 0), 0)
    return liveSum > 0 ? liveSum : (rk.est_power_w ?? 0)
  }

  const rackWorstStatus = (rk: Rack): Device['status'] => {
    if ((rk.devices ?? []).some((d) => d.status === 'critical')) return 'critical'
    if ((rk.devices ?? []).some((d) => d.status === 'warning')) return 'warning'
    return 'online'
  }

  const rackFill = (rk: Rack, isSel: boolean) => {
    if (layer === 'temp') {
      if (avgRoomTemp >= 28) return 'rgba(244,63,94,0.30)'
      if (avgRoomTemp >= 26) return 'rgba(245,158,11,0.26)'
      return 'rgba(56,189,248,0.20)'
    }
    if (layer === 'power') {
      const pct = rk.rated_power_w > 0 ? rackLivePowerW(rk) / rk.rated_power_w : 0
      if (pct > 0.75) return 'rgba(244,63,94,0.32)'
      if (pct > 0.5) return 'rgba(245,158,11,0.26)'
      return 'rgba(56,189,248,0.22)'
    }
    if (layer === 'u') {
      const pct = rk.u_height > 0 ? (rk.used_u ?? 0) / rk.u_height : 0
      if (pct > 0.8) return 'rgba(245,158,11,0.28)'
      return 'rgba(16,185,129,0.22)'
    }
    const worst = rackWorstStatus(rk)
    if (worst === 'critical') return 'rgba(244,63,94,0.26)'
    if (worst === 'warning') return 'rgba(245,158,11,0.22)'
    return isSel ? '#1c2432' : '#13161b'
  }

  // Split cabinets into Row A (top, facing South toward cold aisle) and Row B (bottom, facing North toward cold aisle)
  const rowACount = Math.max(1, Math.ceil(racks.length / 2))
  const rowA = racks.slice(0, rowACount)
  const rowB = racks.slice(rowACount)
  const maxCols = Math.max(4, rowA.length, rowB.length)

  const bayStartX = 148
  const bayWidthTotal = 492
  const rackGap = 10
  const rackW = Math.min(76, Math.floor((bayWidthTotal - (maxCols - 1) * rackGap) / maxCols))
  const rackH = 82

  const thSensors = sensors.filter((s) => s.category === 'temp_humi')
  const wlSensors = sensors.filter((s) => s.category === 'water_leak')
  const accSensors = sensors.filter((s) => s.category === 'access_control')
  const camSensors = sensors.filter((s) => s.category === 'camera')
  const apSensors = sensors.filter((s) => s.category === 'ap')

  return (
    <ZoomableCanvasFrame
      title={`建筑平面图 · ${roomName}`}
      subtitle="防静电地板 600×600mm 模数 · 点击机柜/传感器/AP/门禁可查看详情"
    >
      <svg
        viewBox="0 0 680 410"
        className="w-full select-none block"
        style={{ background: '#090b0f' }}
      >
        <defs>
          <pattern id="dcimTile600" width="24" height="24" patternUnits="userSpaceOnUse">
            <path d="M 24 0 L 0 0 0 24" fill="none" stroke="#181c24" strokeWidth="1" />
          </pattern>
          <pattern id="aisleHatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="8" stroke="rgba(56,189,248,0.12)" strokeWidth="2" />
          </pattern>
        </defs>

        {/* Anti-static raised-floor 600mm tile matrix */}
        <rect x="0" y="0" width="680" height="410" fill="url(#dcimTile600)" />

        {bgImageUrl && (
          <image
            href={bgImageUrl}
            x="22"
            y="22"
            width="636"
            height="366"
            preserveAspectRatio="xMidYMid slice"
            opacity="0.22"
          />
        )}

        {/* Architectural Room Double Perimeter Walls */}
        <rect x="16" y="16" width="648" height="378" fill="none" stroke="#2d3340" strokeWidth="4" />
        <rect x="22" y="22" width="636" height="366" fill="none" stroke="#1c212c" strokeWidth="1" />

        {/* Top Header Blueprint Title */}
        <text x="32" y="38" fill="#8b95a7" fontSize="10" fontFamily="ui-monospace,monospace">
          机房建筑平面 · {roomName} · 防静电地板 600×600mm 模数
        </text>
        <text x="644" y="38" textAnchor="end" fill="#38bdf8" fontSize="10" fontFamily="ui-monospace,monospace">
          冷通道 {avgRoomTemp.toFixed(1)}°C
        </text>

        {/* Entrance Double Door (Bottom Left Wall) with CAD Swing Arc */}
        <rect x="28" y="362" width="54" height="34" fill="#090b0f" />
        <line x1="28" y1="364" x2="28" y2="394" stroke="#64748b" strokeWidth="2" />
        <line x1="82" y1="364" x2="82" y2="394" stroke="#64748b" strokeWidth="2" />
        <path d="M 28 364 A 27 27 0 0 1 55 391" fill="none" stroke="#475569" strokeDasharray="3 2" strokeWidth="1" />
        <path d="M 82 364 A 27 27 0 0 0 55 391" fill="none" stroke="#475569" strokeDasharray="3 2" strokeWidth="1" />
        <text x="55" y="356" textAnchor="middle" fill="#64748b" fontSize="9" fontFamily="ui-monospace,monospace">
          安全门禁入口
        </text>

        {/* Left Mechanical Bay: CRAC Precision Cooling Units + Cold Airflow Ducts */}
        <rect x="30" y="54" width="96" height="106" fill="#10151f" stroke="#2f3a4d" strokeWidth="1.5" />
        <text x="78" y="72" textAnchor="middle" fill="#e2e8f0" fontSize="10" fontWeight="700" fontFamily="ui-monospace,monospace">
          CRAC-01
        </text>
        <text x="78" y="86" textAnchor="middle" fill="#38bdf8" fontSize="9" fontFamily="ui-monospace,monospace">
          精密空调主机
        </text>
        <circle cx="56" cy="118" r="14" fill="#090d14" stroke="#38bdf8" strokeWidth="1.2" />
        <circle cx="98" cy="118" r="14" fill="#090d14" stroke="#38bdf8" strokeWidth="1.2" />
        <path d="M 48 118 L 64 118 M 56 110 L 56 126" stroke="#38bdf8" strokeWidth="1.2" />
        <path d="M 90 118 L 106 118 M 98 110 L 98 126" stroke="#38bdf8" strokeWidth="1.2" />
        <text x="78" y="148" textAnchor="middle" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">
          送风 18.4°C
        </text>

        <rect x="30" y="182" width="96" height="90" fill="#10151f" stroke="#2f3a4d" strokeWidth="1.5" />
        <text x="78" y="202" textAnchor="middle" fill="#cbd5e1" fontSize="10" fontWeight="700" fontFamily="ui-monospace,monospace">
          配电列头柜
        </text>
        <text x="78" y="218" textAnchor="middle" fill="#38bdf8" fontSize="8.5" fontFamily="ui-monospace,monospace">
          A路: 380V 主供
        </text>
        <text x="78" y="232" textAnchor="middle" fill="#f59e0b" fontSize="8.5" fontFamily="ui-monospace,monospace">
          B路: 380V 备供
        </text>
        <rect x="44" y="244" width="68" height="16" fill="#0a0e14" stroke="#10b981" strokeWidth="1" />
        <text x="78" y="255" textAnchor="middle" fill="#10b981" fontSize="8.5" fontFamily="ui-monospace,monospace">
          ATS 自动切换
        </text>

        {/* Water Leak Detection Perimeter Rope */}
        <rect
          x="24"
          y="48"
          width="630"
          height="332"
          fill="none"
          stroke={hasLeak ? '#f43f5e' : '#0ea5e9'}
          strokeOpacity={hasLeak ? 0.9 : 0.45}
          strokeWidth={hasLeak ? 2.5 : 1.3}
          strokeDasharray={hasLeak ? '0' : '6 4'}
        />

        {/* Overhead Dual Power Busways (A-feed cyan top, B-feed amber bottom) */}
        <line x1="126" y1="68" x2="644" y2="68" stroke="#38bdf8" strokeWidth="2.5" strokeOpacity="0.65" />
        <text x="640" y="62" textAnchor="end" fill="#38bdf8" fontSize="8.5" fontFamily="ui-monospace,monospace">
          A 路母线排
        </text>
        <line x1="126" y1="340" x2="644" y2="340" stroke="#f59e0b" strokeWidth="2.5" strokeOpacity="0.65" />
        <text x="640" y="352" textAnchor="end" fill="#f59e0b" fontSize="8.5" fontFamily="ui-monospace,monospace">
          B 路冗余母线排
        </text>

        {/* Row A Cabinets (Top Row, front intake facing South into Cold Aisle) */}
        <text x="148" y="80" fill="#64748b" fontSize="9" fontFamily="ui-monospace,monospace">
          ROW A · 机柜前门朝南（冷通道）
        </text>
        {rowA.map((rk, idx) => {
          const x = bayStartX + idx * (rackW + rackGap)
          const y = 86
          const isSel = rk.id === activeRackId
          const pwrKW = rackLivePowerW(rk) / 1000
          const uPct = rk.u_height > 0 ? Math.min(100, Math.round(((rk.used_u ?? 0) / rk.u_height) * 100)) : 0
          const worst = rackWorstStatus(rk)
          return (
            <g key={rk.id} onClick={() => onSelectRack(rk.id)} style={{ cursor: 'pointer' }}>
              <rect
                x={x}
                y={y}
                width={rackW}
                height={rackH}
                fill={rackFill(rk, isSel)}
                stroke={isSel ? '#faf8f9' : worst === 'critical' ? '#f43f5e' : '#334155'}
                strokeWidth={isSel ? 2 : 1.2}
              />
              {/* Front Cold Intake Bezel Strip (South face) */}
              <rect x={x + 2} y={y + rackH - 5} width={rackW - 4} height={4} fill="#38bdf8" fillOpacity="0.55" />
              <text x={x + rackW / 2} y={y + 20} textAnchor="middle" fill="#faf8f9" fontSize="11" fontWeight="700" fontFamily="ui-monospace,monospace">
                {rk.code}
              </text>
              <text x={x + rackW / 2} y={y + 36} textAnchor="middle" fill="#cbd5e1" fontSize="9.5" fontFamily="ui-monospace,monospace">
                {layer === 'u' ? `${uPct}% U` : layer === 'temp' ? `${avgRoomTemp.toFixed(1)}°C` : `${pwrKW.toFixed(1)}kW`}
              </text>
              <text x={x + rackW / 2} y={y + 51} textAnchor="middle" fill="#64748b" fontSize="8.5" fontFamily="ui-monospace,monospace">
                {rk.device_count ?? 0} 台设备
              </text>
              {/* Capacity Micro-Bar inside footprint */}
              <rect x={x + 8} y={y + 62} width={rackW - 16} height={4} fill="#1e293b" />
              <rect
                x={x + 8}
                y={y + 62}
                width={Math.max(4, ((rackW - 16) * uPct) / 100)}
                height={4}
                fill={worst === 'critical' ? '#f43f5e' : uPct > 80 ? '#f59e0b' : '#10b981'}
              />
            </g>
          )
        })}

        {/* Cold Aisle Containment Zone */}
        <rect x="148" y="178" width={bayWidthTotal} height="52" fill="url(#aisleHatch)" stroke="#0284c7" strokeOpacity="0.55" strokeDasharray="4 3" />
        <text x="394" y="200" textAnchor="middle" fill="#38bdf8" fontSize="11" fontWeight="600" fontFamily="ui-monospace,monospace">
          封闭冷通道 · {avgRoomTemp.toFixed(1)}°C
        </text>
        <text x="394" y="218" textAnchor="middle" fill="#7dd3fc" fontSize="9" fontFamily="ui-monospace,monospace">
          ◀ CRAC 正压送风 ▶
        </text>

        {/* Row B Cabinets (Bottom Row, front intake facing North into Cold Aisle) */}
        <text x="148" y="332" fill="#64748b" fontSize="9" fontFamily="ui-monospace,monospace">
          ROW B · 机柜前门朝北（冷通道）
        </text>
        {rowB.map((rk, idx) => {
          const x = bayStartX + idx * (rackW + rackGap)
          const y = 238
          const isSel = rk.id === activeRackId
          const pwrKW = rackLivePowerW(rk) / 1000
          const uPct = rk.u_height > 0 ? Math.min(100, Math.round(((rk.used_u ?? 0) / rk.u_height) * 100)) : 0
          const worst = rackWorstStatus(rk)
          return (
            <g key={rk.id} onClick={() => onSelectRack(rk.id)} style={{ cursor: 'pointer' }}>
              <rect
                x={x}
                y={y}
                width={rackW}
                height={rackH}
                fill={rackFill(rk, isSel)}
                stroke={isSel ? '#faf8f9' : worst === 'critical' ? '#f43f5e' : '#334155'}
                strokeWidth={isSel ? 2 : 1.2}
              />
              {/* Front Cold Intake Bezel Strip (North face) */}
              <rect x={x + 2} y={y + 1} width={rackW - 4} height={4} fill="#38bdf8" fillOpacity="0.55" />
              <text x={x + rackW / 2} y={y + 24} textAnchor="middle" fill="#faf8f9" fontSize="11" fontWeight="700" fontFamily="ui-monospace,monospace">
                {rk.code}
              </text>
              <text x={x + rackW / 2} y={y + 40} textAnchor="middle" fill="#cbd5e1" fontSize="9.5" fontFamily="ui-monospace,monospace">
                {layer === 'u' ? `${uPct}% U` : layer === 'temp' ? `${avgRoomTemp.toFixed(1)}°C` : `${pwrKW.toFixed(1)}kW`}
              </text>
              <text x={x + rackW / 2} y={y + 55} textAnchor="middle" fill="#64748b" fontSize="8.5" fontFamily="ui-monospace,monospace">
                {rk.device_count ?? 0} 台设备
              </text>
              <rect x={x + 8} y={y + 66} width={rackW - 16} height={4} fill="#1e293b" />
              <rect
                x={x + 8}
                y={y + 66}
                width={Math.max(4, ((rackW - 16) * uPct) / 100)}
                height={4}
                fill={worst === 'critical' ? '#f43f5e' : uPct > 80 ? '#f59e0b' : '#10b981'}
              />
            </g>
          )
        })}

        {/* Clickable Temp/Humi Sensor Pins positioned along left/right wings of cold aisle (zero center text collision) */}
        {thSensors.slice(0, 4).map((s, idx) => {
          const pinCoords = [
            [184, 192],
            [266, 215],
            [522, 192],
            [604, 215],
          ]
          const [sx, sy] = pinCoords[idx % pinCoords.length]
          const val = tempByDev[s.id]
          return (
            <g key={s.id} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <rect x={sx - 28} y={sy - 9} width="56" height="17" fill="#0f172a" stroke="#fbbf24" strokeWidth="1" />
              <text x={sx} y={sy + 2.5} textAnchor="middle" fill="#fde68a" fontSize="8" fontFamily="ui-monospace,monospace">
                T{idx + 1}: {val !== undefined ? `${val.toFixed(1)}°C` : '正常'}
              </text>
            </g>
          )
        })}

        {/* Clickable Water Leak Sensor Nodes along Perimeter Rope */}
        {wlSensors.slice(0, 4).map((s, idx) => {
          const isCrit = s.status === 'critical' || (leakByDev[s.id] ?? 0) >= 1
          const coords = [
            [186, 48],
            [536, 48],
            [186, 356],
            [536, 356],
          ]
          const [wx, wy] = coords[idx % coords.length]
          return (
            <g key={s.id} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              {isCrit && <circle cx={wx} cy={wy} r="13" fill="#f43f5e" fillOpacity="0.32" />}
              <rect
                x={wx - 22}
                y={wy - 9}
                width="44"
                height="18"
                fill={isCrit ? '#4c0519' : '#0b1622'}
                stroke={isCrit ? '#f43f5e' : '#22d3ee'}
                strokeWidth="1.2"
              />
              <text x={wx} y={wy + 3} textAnchor="middle" fill={isCrit ? '#fda4af' : '#67e8f9'} fontSize="8.5" fontFamily="ui-monospace,monospace">
                {isCrit ? `漏水W${idx + 1}` : `WL-${idx + 1}`}
              </text>
            </g>
          )
        })}

        {/* Clickable Door Access Controller Badge next to Security Entrance */}
        {accSensors.slice(0, 2).map((s, idx) => {
          const isWarn = s.status === 'critical' || s.status === 'warning'
          const ax = 90 + idx * 54
          const ay = 362
          return (
            <g key={s.id} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <title>{`${s.name} · 门禁控制器`}</title>
              <rect
                x={ax}
                y={ay}
                width="50"
                height="18"
                rx="2"
                fill={isWarn ? '#3b0764' : '#1e1033'}
                stroke={isWarn ? '#f59e0b' : '#c084fc'}
                strokeWidth="1.2"
              />
              <circle cx={ax + 8} cy={ay + 9} r="2.5" fill={isWarn ? '#f59e0b' : '#10b981'} />
              <text x={ax + 29} y={ay + 12} textAnchor="middle" fill="#e9d5ff" fontSize="8" fontFamily="ui-monospace,monospace">
                门禁{idx + 1}
              </text>
            </g>
          )
        })}

        {/* Clickable CCTV Cameras with Subtle FOV Sight Cones */}
        {camSensors.slice(0, 4).map((s, idx) => {
          const camPlacements = [
            { x: 40, y: 318, cone: '40,318 118,348 86,386' },
            { x: 636, y: 204, cone: '636,204 510,168 510,240' },
            { x: 636, y: 80, cone: '636,80 540,62 540,118' },
            { x: 38, y: 170, cone: '38,170 120,148 120,192' },
          ]
          const p = camPlacements[idx % camPlacements.length]
          const isWarn = s.status === 'critical' || s.status === 'warning'
          return (
            <g key={s.id} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <title>{`${s.name} · 视频监控摄像机`}</title>
              <polygon points={p.cone} fill="rgba(56, 189, 248, 0.08)" stroke="rgba(56, 189, 248, 0.25)" strokeWidth="0.8" />
              <rect
                x={p.x - 19}
                y={p.y - 9}
                width="38"
                height="18"
                rx="2"
                fill="#0b1524"
                stroke={isWarn ? '#f43f5e' : '#38bdf8'}
                strokeWidth="1.2"
              />
              <circle cx={p.x - 11} cy={p.y} r="2.3" fill={isWarn ? '#f43f5e' : '#10b981'} />
              <text x={p.x + 5} y={p.y + 3} textAnchor="middle" fill="#bae6fd" fontSize="8" fontFamily="ui-monospace,monospace">
                CAM{idx + 1}
              </text>
            </g>
          )
        })}

        {/* Clickable Ceiling Wireless AP Nodes with Wi-Fi Coverage Rings */}
        {apSensors.slice(0, 4).map((s, idx) => {
          const apSpots = [
            [328, 60],
            [456, 344],
            [180, 198],
            [600, 198],
          ]
          const [ax, ay] = apSpots[idx % apSpots.length]
          const apAttrs = (s.attrs || {}) as Record<string, unknown>
          return (
            <g key={s.id} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <title>{`${s.name} · ${String(apAttrs.ssid || 'Wi-Fi 6 AP')} (${String(apAttrs.connected_clients ?? 0)} 终端)`}</title>
              <circle cx={ax} cy={ay} r="24" fill="none" stroke="rgba(45, 212, 191, 0.22)" strokeDasharray="3 3" strokeWidth="1" />
              <rect x={ax - 17} y={ay - 8} width="34" height="16" rx="8" fill="#081b1a" stroke="#2dd4bf" strokeWidth="1.2" />
              <text x={ax} y={ay + 2.8} textAnchor="middle" fill="#99f6e4" fontSize="7.5" fontWeight="700" fontFamily="ui-monospace,monospace">
                AP{idx + 1}
              </text>
            </g>
          )
        })}

        {/* Footer Blueprint Legend */}
        <g transform="translate(150, 368)">
          <rect x="0" y="2" width="12" height="4" fill="#38bdf8" />
          <text x="16" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">冷风/A路</text>
          <rect x="74" y="2" width="12" height="4" fill="#f59e0b" />
          <text x="90" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">B路母线</text>
          <line x1="142" y1="4" x2="158" y2="4" stroke="#0ea5e9" strokeDasharray="4 2" strokeWidth="1.5" />
          <text x="164" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">水浸</text>
          <rect x="196" y="-1" width="9" height="9" fill="#1e1033" stroke="#c084fc" strokeWidth="1" />
          <text x="209" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">门禁</text>
          <rect x="242" y="-1" width="9" height="9" fill="#0b1524" stroke="#38bdf8" strokeWidth="1" />
          <text x="255" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">监控</text>
          <rect x="288" y="-1" width="9" height="9" rx="4" fill="#081b1a" stroke="#2dd4bf" strokeWidth="1" />
          <text x="301" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">AP</text>
          <rect x="328" y="-1" width="9" height="9" fill="#13161b" stroke="#faf8f9" strokeWidth="1.2" />
          <text x="341" y="7" fill="#94a3b8" fontSize="8.5" fontFamily="ui-monospace,monospace">选中机柜</text>
        </g>
      </svg>
    </ZoomableCanvasFrame>
  )
}
