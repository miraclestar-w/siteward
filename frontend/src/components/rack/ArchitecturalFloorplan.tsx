import type { FloorLayer } from '../../lib/navigation'
import type { Device, JSONMap, Rack } from '../../api/types'
import { ZoomableCanvasFrame } from './ZoomableCanvasFrame'
import {
  CANVAS_H,
  CANVAS_W,
  computeDefaultRackPositions,
  computeDefaultSensorPositions,
  computeRoomGeometry,
  parseFloorplanCfg,
} from './floorplanLayout'

interface Props {
  roomName: string
  floorplanCfg?: JSONMap
  bgImageUrl?: string
  racks: Rack[]
  sensors: Device[]
  activeRackId?: string
  layer: FloorLayer
  avgRoomTemp: number | null
  hasLeak: boolean
  tempByDev: Record<string, number>
  leakByDev: Record<string, number>
  powerByDev: Record<string, number>
  onSelectRack: (rackId: string) => void
  onOpenDevice: (deviceId: string) => void
}

export function ArchitecturalFloorplan({
  roomName,
  floorplanCfg,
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
  const cfg = parseFloorplanCfg(floorplanCfg as Record<string, unknown> | undefined)
  const resolvedBg = bgImageUrl || cfg.bg_image_url
  const geom = computeRoomGeometry(cfg)
  const defRacks = computeDefaultRackPositions(racks)
  const defSensors = computeDefaultSensorPositions(sensors)

  const rackLivePowerW = (rk: Rack) => {
    const liveSum = (rk.devices ?? []).reduce((acc, d) => acc + (powerByDev[d.id] ?? 0), 0)
    return (rk.devices ?? []).some((d) => powerByDev[d.id] !== undefined) ? liveSum : (rk.est_power_w ?? 0)
  }

  const rackWorstStatus = (rk: Rack): Device['status'] => {
    if ((rk.devices ?? []).some((d) => d.status === 'critical')) return 'critical'
    if ((rk.devices ?? []).some((d) => d.status === 'warning')) return 'warning'
    if ((rk.devices ?? []).some((d) => d.status === 'offline')) return 'offline'
    if ((rk.devices ?? []).some((d) => d.status === 'maintenance')) return 'maintenance'
    if ((rk.devices ?? []).some((d) => d.status === 'unknown')) return 'unknown'
    return (rk.devices ?? []).length ? 'online' : 'unknown'
  }

  const rackFill = (rk: Rack, isSel: boolean) => {
    if (layer === 'temp') {
      if (avgRoomTemp === null) return 'rgba(100,116,139,0.22)'
      if (avgRoomTemp !== null && avgRoomTemp >= 28) return 'rgba(244,63,94,0.30)'
      if (avgRoomTemp !== null && avgRoomTemp >= 26) return 'rgba(245,158,11,0.26)'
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
    if (worst === 'offline' || worst === 'unknown' || worst === 'maintenance') return 'rgba(100,116,139,0.22)'
    if (worst === 'critical') return 'rgba(244,63,94,0.26)'
    if (worst === 'warning') return 'rgba(245,158,11,0.22)'
    return isSel ? '#1c2432' : '#13161b'
  }

  const thSensors = sensors.filter((s) => s.category === 'temp_humi')
  const wlSensors = sensors.filter((s) => s.category === 'water_leak')
  const accSensors = sensors.filter((s) => s.category === 'access_control')
  const camSensors = sensors.filter((s) => s.category === 'camera')
  const apSensors = sensors.filter((s) => s.category === 'ap')
  const standaloneItems = sensors.filter(
    (s) =>
      s.category !== 'temp_humi' &&
      s.category !== 'water_leak' &&
      s.category !== 'access_control' &&
      s.category !== 'camera' &&
      s.category !== 'ap',
  )

  const resolveSensorXY = (s: Device) => {
    const custom = (cfg.use_custom_coords && (s.room_pos_x > 0 || s.room_pos_y > 0)) || s.room_pos_x > 10 || s.room_pos_y > 10
    if (custom) return { x: s.room_pos_x, y: s.room_pos_y }
    return defSensors[s.id] ?? { x: 340, y: 200 }
  }

  return (
    <ZoomableCanvasFrame
      title={`建筑平面图 · ${roomName}`}
      subtitle={`${cfg.width_m.toFixed(1)}m × ${cfg.depth_m.toFixed(1)}m (${geom.netAreaSqm} ㎡) · 600mm 模数 · 点击机柜/设备看详情`}
    >
      <svg viewBox={`0 0 ${CANVAS_W} ${CANVAS_H}`} className="w-full select-none block" style={{ background: '#090b0f' }}>
        <defs>
          <pattern id="dcimTile600" width="24" height="24" patternUnits="userSpaceOnUse">
            <path d="M 24 0 L 0 0 0 24" fill="none" stroke="#181c24" strokeWidth="1" />
          </pattern>
          <pattern id="aisleHatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="8" stroke="rgba(56,189,248,0.12)" strokeWidth="2" />
          </pattern>
          <clipPath id="dcimRoomClip">
            <polygon points={geom.polygonStr} />
          </clipPath>
        </defs>

        <rect x="0" y="0" width={CANVAS_W} height={CANVAS_H} fill="url(#dcimTile600)" />

        {resolvedBg && (
          <image
            href={resolvedBg}
            x={geom.x}
            y={geom.y}
            width={geom.w}
            height={geom.h}
            preserveAspectRatio="xMidYMid slice"
            opacity="0.22"
            clipPath="url(#dcimRoomClip)"
          />
        )}

        {/* Dynamic Room Architectural Polygon Double Wall */}
        <polygon points={geom.polygonStr} fill="none" stroke="#2d3340" strokeWidth="4" />
        <polygon points={geom.polygonStr} fill="none" stroke="#1c212c" strokeWidth="1" />

        {/* Room Title & Area Callout */}
        <text x={geom.x + 12} y={geom.y + 18} fill="#8b95a7" fontSize="9.5" fontFamily="ui-monospace,monospace">
          机房建筑平面 · {roomName} · {cfg.width_m.toFixed(1)}m × {cfg.depth_m.toFixed(1)}m ({geom.netAreaSqm} ㎡)
        </text>
        <text x={geom.x + geom.w - 12} y={geom.y + 18} textAnchor="end" fill="#38bdf8" fontSize="9.5" fontFamily="ui-monospace,monospace">
          冷通道 {(avgRoomTemp?.toFixed(1) ?? '未知')}°C
        </text>

        {/* Doors */}
        {cfg.doors.map((d) => (
          <g key={d.id}>
            <rect x={d.x} y={d.y} width={d.w} height="24" fill="#090b0f" />
            <line x1={d.x} y1={d.y} x2={d.x} y2={d.y + 24} stroke="#64748b" strokeWidth="2" />
            <line x1={d.x + d.w} y1={d.y} x2={d.x + d.w} y2={d.y + 24} stroke="#64748b" strokeWidth="2" />
            <path d={`M ${d.x} ${d.y} A ${d.w / 2} ${d.w / 2} 0 0 1 ${d.x + d.w / 2} ${d.y + 22}`} fill="none" stroke="#475569" strokeDasharray="3 2" strokeWidth="1" />
            <text x={d.x + d.w / 2} y={d.y - 5} textAnchor="middle" fill="#64748b" fontSize="8.5" fontFamily="ui-monospace,monospace">
              {d.label}
            </text>
          </g>
        ))}

        {/* Room Fixed Utilities (CRAC, PDU, Cold Aisle, UPS Area, Pillar) */}
        {cfg.utilities.map((u) => {
          if (u.kind === 'aisle') {
            return (
              <g key={u.id}>
                <rect x={u.x} y={u.y} width={u.w} height={u.h} fill="url(#aisleHatch)" stroke="#0284c7" strokeOpacity="0.55" strokeDasharray="4 3" />
                <text x={u.x + u.w / 2} y={u.y + u.h / 2 - 2} textAnchor="middle" fill="#38bdf8" fontSize="10.5" fontWeight="600" fontFamily="ui-monospace,monospace">
                  {u.label} · {(avgRoomTemp?.toFixed(1) ?? '未知')}°C
                </text>
                <text x={u.x + u.w / 2} y={u.y + u.h / 2 + 12} textAnchor="middle" fill="#7dd3fc" fontSize="8.5" fontFamily="ui-monospace,monospace">
                  ◀ CRAC 正压送风 ▶
                </text>
              </g>
            )
          }
          if (u.kind === 'crac') {
            return (
              <g key={u.id}>
                <rect x={u.x} y={u.y} width={u.w} height={u.h} fill="#10151f" stroke="#2f3a4d" strokeWidth="1.5" />
                <text x={u.x + u.w / 2} y={u.y + 18} textAnchor="middle" fill="#e2e8f0" fontSize="9.5" fontWeight="700" fontFamily="ui-monospace,monospace">
                  {u.label}
                </text>
                <circle cx={u.x + u.w * 0.32} cy={u.y + u.h * 0.56} r="13" fill="#090d14" stroke="#38bdf8" strokeWidth="1.2" />
                <circle cx={u.x + u.w * 0.68} cy={u.y + u.h * 0.56} r="13" fill="#090d14" stroke="#38bdf8" strokeWidth="1.2" />
                <text x={u.x + u.w / 2} y={u.y + u.h - 8} textAnchor="middle" fill="#38bdf8" fontSize="8.5" fontFamily="ui-monospace,monospace">
                  送风 18.4°C
                </text>
              </g>
            )
          }
          if (u.kind === 'pdu_cab') {
            return (
              <g key={u.id}>
                <rect x={u.x} y={u.y} width={u.w} height={u.h} fill="#10151f" stroke="#2f3a4d" strokeWidth="1.5" />
                <text x={u.x + u.w / 2} y={u.y + 18} textAnchor="middle" fill="#cbd5e1" fontSize="9.5" fontWeight="700" fontFamily="ui-monospace,monospace">
                  {u.label}
                </text>
                <text x={u.x + u.w / 2} y={u.y + 36} textAnchor="middle" fill="#38bdf8" fontSize="8" fontFamily="ui-monospace,monospace">
                  A路: 380V 主供
                </text>
                <text x={u.x + u.w / 2} y={u.y + 50} textAnchor="middle" fill="#f59e0b" fontSize="8" fontFamily="ui-monospace,monospace">
                  B路: 380V 备供
                </text>
                <rect x={u.x + 12} y={u.y + u.h - 22} width={Math.max(24, u.w - 24)} height="15" fill="#0a0e14" stroke="#10b981" strokeWidth="1" />
                <text x={u.x + u.w / 2} y={u.y + u.h - 11} textAnchor="middle" fill="#10b981" fontSize="8" fontFamily="ui-monospace,monospace">
                  ATS 自动切换
                </text>
              </g>
            )
          }
          return (
            <g key={u.id}>
              <rect
                x={u.x}
                y={u.y}
                width={u.w}
                height={u.h}
                fill={u.kind === 'pillar' ? '#252c3b' : '#1b1426'}
                stroke={u.kind === 'pillar' ? '#475569' : '#a855f7'}
                strokeWidth="1.4"
              />
              <text x={u.x + u.w / 2} y={u.y + u.h / 2 + 3} textAnchor="middle" fill="#cbd5e1" fontSize="8.5" fontFamily="ui-monospace,monospace">
                {u.label}
              </text>
            </g>
          )
        })}

        {/* Water Leak Detection Perimeter Rope (clipped to room perimeter polygon for L-shapes) */}
        <g clipPath="url(#dcimRoomClip)">
          <rect
            x={geom.x + 8}
            y={geom.y + 26}
            width={Math.max(40, geom.w - 16)}
            height={Math.max(40, geom.h - 36)}
            fill="none"
            stroke={hasLeak ? '#f43f5e' : '#0ea5e9'}
            strokeOpacity={hasLeak ? 0.9 : 0.4}
            strokeWidth={hasLeak ? 2.5 : 1.2}
            strokeDasharray={hasLeak ? '0' : '6 4'}
          />
        </g>

        {/* Racks */}
        {racks.map((rk) => {
          const fb = defRacks.coordsByRackId[rk.id] ?? { x: 180, y: 100, rot: 0, w: defRacks.rackW, h: defRacks.rackH }
          const useCust = cfg.use_custom_coords || rk.pos_x > 10 || rk.pos_y > 10
          const x = useCust ? rk.pos_x : fb.x
          const y = useCust ? rk.pos_y : fb.y
          const rot = useCust ? rk.rotation_deg || 0 : fb.rot
          const rackW = fb.w
          const rackH = fb.h
          const isSel = rk.id === activeRackId
          const pwrKW = rackLivePowerW(rk) / 1000
          const uPct = rk.u_height > 0 ? Math.min(100, Math.round(((rk.used_u ?? 0) / rk.u_height) * 100)) : 0
          const worst = rackWorstStatus(rk)

          return (
            <g
              key={rk.id} role="button" tabIndex={0} aria-label={rk.name} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onSelectRack(rk.id) } }}
              transform={rot ? `rotate(${rot} ${x + rackW / 2} ${y + rackH / 2})` : undefined}
              onClick={() => onSelectRack(rk.id)}
              style={{ cursor: 'pointer' }}
            >
              <rect
                x={x}
                y={y}
                width={rackW}
                height={rackH}
                fill={rackFill(rk, isSel)}
                stroke={isSel ? '#faf8f9' : worst === 'critical' ? '#f43f5e' : '#334155'}
                strokeWidth={isSel ? 2 : 1.2}
              />
              <rect x={x + 2} y={y + 1} width={rackW - 4} height={4} fill="#38bdf8" fillOpacity="0.55" />
              <text x={x + rackW / 2} y={y + 24} textAnchor="middle" fill="#faf8f9" fontSize="11" fontWeight="700" fontFamily="ui-monospace,monospace">
                {rk.code}
              </text>
              <text x={x + rackW / 2} y={y + 40} textAnchor="middle" fill="#cbd5e1" fontSize="9.5" fontFamily="ui-monospace,monospace">
                {layer === 'u' ? `${uPct}% U` : layer === 'temp' ? `${(avgRoomTemp?.toFixed(1) ?? '未知')}°C` : `${pwrKW.toFixed(1)}kW`}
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

        {/* Temp/Humi Sensors */}
        {thSensors.slice(0, 6).map((s, idx) => {
          const { x: sx, y: sy } = resolveSensorXY(s)
          const val = tempByDev[s.id]
          return (
            <g key={s.id} role="button" tabIndex={0} aria-label={s.name} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onOpenDevice(s.id) } }} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <rect x={sx - 28} y={sy - 9} width="56" height="17" fill="#0f172a" stroke="#fbbf24" strokeWidth="1" />
              <text x={sx} y={sy + 2.5} textAnchor="middle" fill="#fde68a" fontSize="8" fontFamily="ui-monospace,monospace">
                T{idx + 1}: {val !== undefined ? `${val.toFixed(1)}°C` : '缺测'}
              </text>
            </g>
          )
        })}

        {/* Water Leak Sensors */}
        {wlSensors.slice(0, 6).map((s, idx) => {
          const isCrit = s.status === 'critical' || (leakByDev[s.id] ?? 0) >= 1
          const { x: wx, y: wy } = resolveSensorXY(s)
          return (
            <g key={s.id} role="button" tabIndex={0} aria-label={s.name} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onOpenDevice(s.id) } }} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              {isCrit && <circle cx={wx} cy={wy} r="13" fill="#f43f5e" fillOpacity="0.32" />}
              <rect x={wx - 22} y={wy - 9} width="44" height="18" fill={isCrit ? '#4c0519' : '#0b1622'} stroke={isCrit ? '#f43f5e' : '#22d3ee'} strokeWidth="1.2" />
              <text x={wx} y={wy + 3} textAnchor="middle" fill={isCrit ? '#fda4af' : '#67e8f9'} fontSize="8.5" fontFamily="ui-monospace,monospace">
                {isCrit ? `漏水W${idx + 1}` : `WL-${idx + 1}`}
              </text>
            </g>
          )
        })}

        {/* Access Control */}
        {accSensors.slice(0, 4).map((s, idx) => {
          const isWarn = s.status === 'critical' || s.status === 'warning'
          const { x: ax, y: ay } = resolveSensorXY(s)
          return (
            <g key={s.id} role="button" tabIndex={0} aria-label={s.name} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onOpenDevice(s.id) } }} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <title>{`${s.name} · 门禁控制器`}</title>
              <rect x={ax - 25} y={ay - 9} width="50" height="18" rx="2" fill={isWarn ? '#3b0764' : '#1e1033'} stroke={isWarn ? '#f59e0b' : '#c084fc'} strokeWidth="1.2" />
              <circle cx={ax - 17} cy={ay} r="2.5" fill={isWarn ? '#f59e0b' : s.status === 'online' ? '#10b981' : '#64748b'} />
              <text x={ax + 4} y={ay + 3} textAnchor="middle" fill="#e9d5ff" fontSize="8" fontFamily="ui-monospace,monospace">
                门禁{idx + 1}
              </text>
            </g>
          )
        })}

        {/* Cameras */}
        {camSensors.slice(0, 6).map((s, idx) => {
          const { x: cx, y: cy } = resolveSensorXY(s)
          const isWarn = s.status === 'critical' || s.status === 'warning'
          return (
            <g key={s.id} role="button" tabIndex={0} aria-label={s.name} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onOpenDevice(s.id) } }} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <title>{`${s.name} · 视频监控摄像机`}</title>
              <rect x={cx - 19} y={cy - 9} width="38" height="18" rx="2" fill="#0b1524" stroke={isWarn ? '#f43f5e' : '#38bdf8'} strokeWidth="1.2" />
              <circle cx={cx - 11} cy={cy} r="2.3" fill={isWarn ? '#f43f5e' : '#10b981'} />
              <text x={cx + 5} y={cy + 3} textAnchor="middle" fill="#bae6fd" fontSize="8" fontFamily="ui-monospace,monospace">
                CAM{idx + 1}
              </text>
            </g>
          )
        })}

        {/* APs */}
        {apSensors.slice(0, 6).map((s, idx) => {
          const { x: ax, y: ay } = resolveSensorXY(s)
          const apAttrs = (s.attrs || {}) as Record<string, unknown>
          return (
            <g key={s.id} role="button" tabIndex={0} aria-label={s.name} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); onOpenDevice(s.id) } }} onClick={() => onOpenDevice(s.id)} style={{ cursor: 'pointer' }}>
              <title>{`${s.name} · ${String(apAttrs.ssid || 'Wi-Fi 6 AP')} (${String(apAttrs.connected_clients ?? 0)} 终端)`}</title>
              <circle cx={ax} cy={ay} r="22" fill="none" stroke="rgba(45, 212, 191, 0.22)" strokeDasharray="3 3" strokeWidth="1" />
              <rect x={ax - 17} y={ay - 8} width="34" height="16" rx="8" fill="#081b1a" stroke="#2dd4bf" strokeWidth="1.2" />
              <text x={ax} y={ay + 2.8} textAnchor="middle" fill="#99f6e4" fontSize="7.5" fontWeight="700" fontFamily="ui-monospace,monospace">
                AP{idx + 1}
              </text>
            </g>
          )
        })}

        {/* Standalone / Non-Rack Floor-Standing / Tower / Wall Equipment */}
        {standaloneItems.slice(0, 16).map((d) => {
          const { x: dx, y: dy } = resolveSensorXY(d)
          const isCrit = d.status === 'critical'
          const isWarn = d.status === 'warning'
          const isCooling = d.category === 'ac'
          const isPower = d.category === 'ups' || d.category === 'battery' || d.category === 'pdu'
          const stroke = isCrit ? '#f43f5e' : isWarn ? '#f59e0b' : isCooling ? '#38bdf8' : isPower ? '#10b981' : '#a855f7'
          const fill = isCrit ? '#3b0a14' : isCooling ? '#0b1826' : isPower ? '#0a1f18' : '#181126'
          const badge = isCooling
            ? '精密空调'
            : d.category === 'ups'
              ? '落地UPS'
              : d.category === 'battery'
                ? '电池柜'
                : d.form_factor === 'tower'
                  ? '塔式机'
                  : d.form_factor === 'floor_cabinet'
                    ? '落地柜'
                    : d.form_factor === 'wall_ceiling'
                      ? '壁挂'
                      : '独立设备'
          const shortName = d.name.length > 10 ? `${d.name.slice(0, 9)}…` : d.name
          return (
            <g key={d.id} onClick={() => onOpenDevice(d.id)} style={{ cursor: 'pointer' }}>
              <title>{`${d.name} · ${badge}${d.rated_power_w ? ` (${d.rated_power_w}W)` : ''}`}</title>
              <rect x={dx - 34} y={dy - 18} width="68" height="36" rx="3" fill={fill} stroke={stroke} strokeWidth={isCrit ? 2 : 1.3} />
              <text x={dx} y={dy - 5} textAnchor="middle" fill={stroke} fontSize="7.5" fontWeight="700" fontFamily="ui-monospace,monospace">
                {badge}
              </text>
              <text x={dx} y={dy + 7} textAnchor="middle" fill="#e2e8f0" fontSize="8" fontFamily="ui-monospace,monospace">
                {shortName}
              </text>
              {d.rated_power_w ? (
                <text x={dx} y={dy + 15} textAnchor="middle" fill="#94a3b8" fontSize="6.8" fontFamily="ui-monospace,monospace">
                  {(d.rated_power_w / 1000).toFixed(1)}kW
                </text>
              ) : null}
            </g>
          )
        })}
      </svg>
    </ZoomableCanvasFrame>
  )
}
