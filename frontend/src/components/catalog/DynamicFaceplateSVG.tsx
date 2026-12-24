import { useState } from 'react'
import type { DeviceFormFactor, PortGroupSpec } from '../../api/types'

export interface DynamicFaceplateProps {
  category?: string
  vendor?: string
  model?: string
  uSize?: number
  formFactor?: DeviceFormFactor
  portLayout?: PortGroupSpec[]
  frontImageUrl?: string
  powerInputs?: number
  compact?: boolean
  className?: string
  preferPhoto?: boolean
}

function vendorAccent(vendor?: string, category?: string): string {
  const v = (vendor || '').toLowerCase()
  if (v.includes('huawei') || v.includes('华为')) return '#ef4444'
  if (v.includes('cisco') || v.includes('思科')) return '#0ea5e9'
  if (v.includes('h3c') || v.includes('新华三')) return '#f97316'
  if (v.includes('ruijie') || v.includes('锐捷')) return '#38bdf8'
  if (v.includes('fortinet') || v.includes('sangfor') || v.includes('深信服')) return '#fb7185'
  if (v.includes('dell') || v.includes('hp') || v.includes('lenovo')) return '#3b82f6'
  if (v.includes('apc') || v.includes('schneider') || v.includes('eaton') || v.includes('vertiv')) return '#10b981'
  switch (category) {
    case 'firewall':
      return '#fb7185'
    case 'router':
      return '#a78bfa'
    case 'ups':
    case 'ups_battery':
    case 'pdu':
      return '#10b981'
    case 'patch_panel':
    case 'odf':
      return '#f59e0b'
    case 'server':
    case 'storage':
      return '#60a5fa'
    default:
      return '#38bdf8'
  }
}

function isCustomUploadedImage(url?: string): boolean {
  if (!url) return false
  const u = url.trim()
  return u.startsWith('/api/v1/governance/attachments/') || u.startsWith('http://') || u.startsWith('https://')
}

function portColor(cat: string): { stroke: string; fill: string; led: string } {
  const c = (cat || 'ethernet').toLowerCase()
  if (c === 'qsfp28' || c === 'qsfp') return { stroke: '#a78bfa', fill: '#1e1b4b', led: '#c084fc' }
  if (c === 'sfp28' || c === 'sfp_plus' || c === 'sfp' || c === 'fiber') return { stroke: '#38bdf8', fill: '#0c2438', led: '#38bdf8' }
  if (c === 'mgmt' || c === 'console') return { stroke: '#2dd4bf', fill: '#0b2b29', led: '#2dd4bf' }
  return { stroke: '#64748b', fill: '#0b1120', led: '#22c55e' }
}

/**
 * Pure zero-dependency parametric SVG faceplate renderer.
 * Renders crisp rack-ready hardware elevation visuals from category/vendor/u_size/port_layout,
 * with automatic fallback when a custom uploaded real photo is unavailable.
 */
export function DynamicFaceplateSVG({
  category = 'switch',
  vendor = '',
  model = '',
  uSize = 1,
  formFactor,
  portLayout = [],
  frontImageUrl,
  powerInputs = 1,
  compact = false,
  className = '',
  preferPhoto = true,
}: DynamicFaceplateProps) {
  const [imgFailed, setImgFailed] = useState(false)

  // Show user-uploaded real faceplate photo when provided; otherwise render crisp parametric SVG
  if (preferPhoto && frontImageUrl && isCustomUploadedImage(frontImageUrl) && !imgFailed) {
    return (
      <img
        src={frontImageUrl}
        alt={`${vendor} ${model}`}
        onError={() => setImgFailed(true)}
        className={`w-full h-full object-contain select-none ${className}`}
      />
    )
  }

  const accent = vendorAccent(vendor, category)
  const cat = (category || 'switch').toLowerCase()
  const groups = (portLayout || []).filter((g) => g.count > 0)
  const effFF: DeviceFormFactor = formFactor || (uSize > 0 ? 'rack' : cat === 'ap' || cat === 'camera' ? 'wall_ceiling' : 'tower')
  const hasExplicitHeight = /\bh-/.test(className)
  const svgClass = `${hasExplicitHeight ? '' : 'w-full h-auto '}max-w-full max-h-full block select-none ${className}`.trim()

  // Non-rack dedicated form-factor visualizers (tower / floor_cabinet / wall_ceiling / desktop)
  if (effFF === 'tower') {
    const W = 560
    const H = 112
    const cx = W / 2
    const towerW = 112
    const towerX = cx - towerW / 2
    const isUps = cat === 'ups' || cat === 'ups_battery'
    return (
      <svg
        viewBox={`0 0 ${W} ${H}`}
        preserveAspectRatio="xMidYMid meet"
        className={svgClass}
        role="img"
        aria-label={`${vendor} ${model} 塔式外观`}
      >
        <rect x={8} y={4} width={W - 16} height={H - 8} rx={4} fill="#090e1a" stroke="#1e293b" strokeWidth={1} />
        {/* Floor line */}
        <line x1={28} y1={H - 12} x2={W - 28} y2={H - 12} stroke="#334155" strokeWidth={1} strokeDasharray="4 4" />
        {/* Tower chassis body */}
        <rect x={towerX} y={10} width={towerW} height={H - 25} rx={4} fill="#111827" stroke="#475569" strokeWidth={1.3} />
        <rect x={towerX + 2} y={11} width={towerW - 4} height={3} rx={1} fill={accent} opacity={0.9} />
        {/* Feet */}
        <rect x={towerX + 10} y={H - 16} width={18} height={5} rx={1} fill="#334155" />
        <rect x={towerX + towerW - 28} y={H - 16} width={18} height={5} rx={1} fill="#334155" />
        {/* Internal tower detail: UPS LCD or Server vertical bays */}
        {isUps ? (
          <>
            <rect x={towerX + 20} y={22} width={towerW - 40} height={22} rx={2} fill="#042f2e" stroke="#10b981" strokeWidth={1} />
            <text x={cx} y={36} textAnchor="middle" fontSize={8} fill="#34d399" fontFamily="monospace" fontWeight={700}>
              TOWER UPS
            </text>
            {Array.from({ length: 6 }).map((_, i) => (
              <line key={i} x1={towerX + 16} y1={54 + i * 6} x2={towerX + towerW - 16} y2={54 + i * 6} stroke="#1e293b" strokeWidth={2} />
            ))}
          </>
        ) : (
          <>
            <circle cx={towerX + 18} cy={23} r={3} fill="#22c55e" />
            <circle cx={towerX + 29} cy={23} r={2} fill="#38bdf8" />
            <text x={towerX + towerW - 12} y={26} textAnchor="end" fontSize={7} fill="#94a3b8" fontFamily="monospace">
              {powerInputs >= 2 ? '2xPSU' : '1xPSU'}
            </text>
            {Array.from({ length: 4 }).map((_, i) => (
              <g key={i}>
                <rect x={towerX + 14} y={34 + i * 13} width={towerW - 28} height={9} rx={1.5} fill="#070c16" stroke="#334155" strokeWidth={0.9} />
                <circle cx={towerX + towerW - 20} cy={38.5 + i * 13} r={1.6} fill="#22c55e" />
              </g>
            ))}
          </>
        )}
        {/* Side annotations */}
        <text x={28} y={34} fontSize={9.5} fill="#f59e0b" fontFamily="monospace" fontWeight={700}>
          TOWER · 塔式立放
        </text>
        <text x={28} y={50} fontSize={8.5} fill="#cbd5e1" fontFamily="monospace">
          {(vendor || '').slice(0, 18)}
        </text>
        <text x={28} y={64} fontSize={8} fill="#94a3b8" fontFamily="monospace">
          {(model || '').slice(0, 22)}
        </text>
        <text x={W - 28} y={34} textAnchor="end" fontSize={8} fill="#64748b" fontFamily="monospace">
          NON-RACK (0U)
        </text>
      </svg>
    )
  }

  if (effFF === 'floor_cabinet') {
    const W = 560
    const H = 114
    const cx = W / 2
    const cabW = 148
    const cabX = cx - cabW / 2
    const isBat = cat === 'ups_battery'
    return (
      <svg
        viewBox={`0 0 ${W} ${H}`}
        preserveAspectRatio="xMidYMid meet"
        className={svgClass}
        role="img"
        aria-label={`${vendor} ${model} 落地柜外观`}
      >
        <rect x={8} y={4} width={W - 16} height={H - 8} rx={4} fill="#081014" stroke="#1e3a34" strokeWidth={1} />
        <line x1={28} y1={H - 12} x2={W - 28} y2={H - 12} stroke="#334155" strokeWidth={1.2} />
        {/* Cabinet body */}
        <rect x={cabX} y={10} width={cabW} height={H - 25} rx={3} fill="#0f172a" stroke="#10b981" strokeWidth={1.2} />
        <rect x={cabX + 2} y={11} width={cabW - 4} height={3} fill={accent} opacity={0.9} />
        {/* Heavy casters / plinth */}
        <rect x={cabX + 10} y={H - 16} width={24} height={5} rx={1} fill="#475569" />
        <rect x={cabX + cabW - 34} y={H - 16} width={24} height={5} rx={1} fill="#475569" />
        {isBat ? (
          <>
            {/* Multi-tier battery pack banks */}
            {Array.from({ length: 4 }).map((_, r) => (
              <g key={r}>
                <rect x={cabX + 12} y={20 + r * 17} width={cabW - 24} height={13} rx={1.5} fill="#052e2b" stroke="#10b981" strokeWidth={0.85} />
                {Array.from({ length: 4 }).map((__, c) => (
                  <rect key={c} x={cabX + 16 + c * 29} y={23 + r * 17} width={22} height={7} rx={1} fill="#10b981" opacity={0.35} />
                ))}
              </g>
            ))}
          </>
        ) : (
          <>
            <rect x={cabX + 22} y={20} width={cabW - 44} height={24} rx={2} fill="#042f2e" stroke="#10b981" strokeWidth={1} />
            <text x={cx} y={35} textAnchor="middle" fontSize={8.5} fill="#34d399" fontFamily="monospace" fontWeight={700}>
              FLOOR UPS · 3-PHASE
            </text>
            {Array.from({ length: 5 }).map((_, i) => (
              <rect key={i} x={cabX + 16} y={50 + i * 7} width={cabW - 32} height={4} rx={1} fill="#1e293b" />
            ))}
          </>
        )}
        <text x={28} y={34} fontSize={9.5} fill="#10b981" fontFamily="monospace" fontWeight={700}>
          {isBat ? 'BATTERY CABINET' : 'FLOOR CABINET'}
        </text>
        <text x={28} y={50} fontSize={8.5} fill="#cbd5e1" fontFamily="monospace">
          独立落地柜 · 承重监控
        </text>
        <text x={28} y={64} fontSize={8} fill="#94a3b8" fontFamily="monospace">
          {(vendor || '').slice(0, 12)} {(model || '').slice(0, 14)}
        </text>
        <text x={W - 28} y={34} textAnchor="end" fontSize={8} fill="#64748b" fontFamily="monospace">
          FLOOR STANDING (0U)
        </text>
      </svg>
    )
  }

  if (effFF === 'wall_ceiling') {
    const W = 560
    const H = 92
    const cx = W / 2
    const cy = H / 2
    return (
      <svg
        viewBox={`0 0 ${W} ${H}`}
        preserveAspectRatio="xMidYMid meet"
        className={svgClass}
        role="img"
        aria-label={`${vendor} ${model} 吸顶壁挂外观`}
      >
        <rect x={8} y={4} width={W - 16} height={H - 8} rx={4} fill="#09101d" stroke="#1e293b" strokeWidth={1} />
        <circle cx={cx} cy={cy} r={H * 0.36} fill="#111827" stroke="#38bdf8" strokeWidth={1.2} />
        <circle cx={cx} cy={cy} r={H * 0.22} fill="none" stroke="#2dd4bf" strokeWidth={1} strokeDasharray="3 3" />
        <circle cx={cx} cy={cy} r={4} fill="#22c55e" />
        <text x={28} y={cy - 4} fontSize={9.5} fill="#2dd4bf" fontFamily="monospace" fontWeight={700}>
          WALL / CEILING
        </text>
        <text x={28} y={cy + 12} fontSize={8} fill="#94a3b8" fontFamily="monospace">
          {(vendor || '').slice(0, 12)} {(model || '').slice(0, 16)}
        </text>
        <text x={W - 28} y={cy + 3} textAnchor="end" fontSize={8} fill="#64748b" fontFamily="monospace">
          吸顶 / 壁挂 (0U)
        </text>
      </svg>
    )
  }

  const uInt = Math.max(1, Math.min(6, Math.round(uSize || 1)))
  const W = 560
  const H = compact ? Math.max(46, Math.min(112, uInt * 36)) : Math.max(66, Math.min(180, uInt * 54))
  const isDesktop = effFF === 'desktop'
  const earW = isDesktop ? 0 : 18
  const innerX = isDesktop ? 42 : earW + 4
  const innerW = isDesktop ? W - 84 : W - (earW + 4) * 2

  const renderEars = () => {
    if (isDesktop) {
      return (
        <>
          <rect x={innerX + 18} y={H - 5} width={22} height={4} rx={1} fill="#475569" />
          <rect x={innerX + innerW - 40} y={H - 5} width={22} height={4} rx={1} fill="#475569" />
        </>
      )
    }
    return (
      <>
        <rect x={1} y={2} width={earW} height={H - 4} rx={2} fill="#1e293b" stroke="#475569" strokeWidth={1} />
        <rect x={W - earW - 1} y={2} width={earW} height={H - 4} rx={2} fill="#1e293b" stroke="#475569" strokeWidth={1} />
        {Array.from({ length: Math.min(uInt * 2, 6) }).map((_, i) => {
          const count = Math.min(uInt * 2, 6)
          const cy = ((i + 0.5) / count) * (H - 12) + 6
          return (
            <g key={i}>
              <circle cx={earW / 2 + 1} cy={cy} r={2.6} fill="#090d16" stroke="#64748b" strokeWidth={0.8} />
              <circle cx={W - earW / 2 - 1} cy={cy} r={2.6} fill="#090d16" stroke="#64748b" strokeWidth={0.8} />
            </g>
          )
        })}
      </>
    )
  }

  const renderBodyFrame = (bg = '#111827', border = '#334155') => (
    <>
      <rect x={innerX} y={2} width={innerW} height={H - 4} rx={2.5} fill={bg} stroke={border} strokeWidth={1.1} />
      <rect x={innerX + 1} y={3} width={innerW - 2} height={2.5} fill={accent} opacity={0.85} />
    </>
  )

  const renderPortGroups = (startX: number, availW: number, topY: number, areaH: number) => {
    if (groups.length === 0) return null
    const totalCols = groups.reduce((acc, g) => {
      const rows = Math.max(1, Math.min(2, g.rows || (g.count >= 12 ? 2 : 1)))
      return acc + Math.ceil(g.count / rows)
    }, 0)
    const gapBetweenGroups = Math.max(6, Math.min(12, availW * 0.02))
    const usableW = Math.max(40, availW - gapBetweenGroups * Math.max(0, groups.length - 1))
    const colW = Math.min(16, Math.max(5.5, usableW / Math.max(1, totalCols)))

    let cursorX = startX
    return groups.map((g, gi) => {
      const rows = Math.max(1, Math.min(2, g.rows || (g.count >= 12 ? 2 : 1)))
      const cols = Math.ceil(g.count / rows)
      const gW = cols * colW
      const isFiber = ['sfp', 'sfp_plus', 'sfp28', 'qsfp28', 'fiber'].includes((g.port_category || '').toLowerCase())
      const colors = portColor(g.port_category)
      const boxY = topY + (compact ? 3 : 8)
      const boxH = Math.max(16, areaH - (compact ? 6 : 14))
      const slotH = rows === 2 ? Math.min(13, (boxH - 5) / 2) : Math.min(16, boxH - 6)
      const slotW = Math.max(4.2, colW - 1.6)
      const originX = cursorX
      cursorX += gW + gapBetweenGroups

      return (
        <g key={`${g.group}-${gi}`}>
          <rect
            x={originX - 2}
            y={boxY - 2}
            width={gW + 4}
            height={boxH + 4}
            rx={2}
            fill="#070c15"
            stroke="#1e293b"
            strokeWidth={0.8}
          />
          {!compact && gW >= 28 && (
            <text x={originX + 1} y={topY + 4} fontSize={7.5} fill="#94a3b8" fontFamily="monospace">
              {g.group.slice(0, Math.max(4, Math.floor(gW / 5.5)))}
            </text>
          )}
          {Array.from({ length: Math.min(g.count, 64) }).map((_, pi) => {
            const col = rows === 2 ? Math.floor(pi / 2) : pi
            const row = rows === 2 ? pi % 2 : 0
            const px = originX + col * colW + 0.8
            const py = rows === 2 ? boxY + 2 + row * (slotH + 2) : boxY + (boxH - slotH) / 2
            const portName = `${g.prefix}${g.start + pi}`
            return (
              <g key={pi}>
                <title>{`${portName} (${g.port_category} ${g.speed_mbps >= 1000 ? `${g.speed_mbps / 1000}G` : `${g.speed_mbps}M`})`}</title>
                <rect
                  x={px}
                  y={py}
                  width={slotW}
                  height={slotH}
                  rx={isFiber ? 0.6 : 1.1}
                  fill={colors.fill}
                  stroke={colors.stroke}
                  strokeWidth={0.75}
                />
                {slotW >= 6 && (
                  <rect
                    x={px + slotW * 0.22}
                    y={isFiber ? py + slotH * 0.35 : py + 1.2}
                    width={slotW * 0.56}
                    height={isFiber ? slotH * 0.3 : Math.max(1.5, slotH * 0.22)}
                    fill={colors.led}
                    opacity={0.7}
                  />
                )}
              </g>
            )
          })}
        </g>
      )
    })
  }

  const renderContent = () => {
    // 1. Blank panel
    if (cat === 'blank_panel') {
      return (
        <>
          {renderBodyFrame('#0f172a', '#334155')}
          {Array.from({ length: 18 }).map((_, i) => (
            <line
              key={i}
              x1={innerX + 26 + i * 26}
              y1={10}
              x2={innerX + 26 + i * 26}
              y2={H - 10}
              stroke="#1e293b"
              strokeWidth={1.5}
            />
          ))}
          {!compact && (
            <text x={W / 2} y={H / 2 + 3} textAnchor="middle" fontSize={10} fill="#64748b" fontFamily="monospace">
              BLANKING PANEL {uInt}U
            </text>
          )}
        </>
      )
    }

    // 2. Cable manager (comb teeth)
    if (cat === 'cable_manager') {
      return (
        <>
          {renderBodyFrame('#0b1220', '#334155')}
          <rect x={innerX + 10} y={10} width={innerW - 20} height={H - 20} rx={2} fill="#050810" stroke="#1e293b" />
          {Array.from({ length: 24 }).map((_, i) => (
            <rect
              key={i}
              x={innerX + 18 + i * ((innerW - 36) / 24)}
              y={10}
              width={6}
              height={H - 20}
              rx={1}
              fill="#334155"
            />
          ))}
        </>
      )
    }

    // 3. Shelf
    if (cat === 'shelf') {
      return (
        <>
          {renderBodyFrame('#141c2c', '#475569')}
          <rect x={innerX + 8} y={H - 14} width={innerW - 16} height={7} rx={1} fill="#334155" />
          {Array.from({ length: 14 }).map((_, i) => (
            <rect
              key={i}
              x={innerX + 22 + i * 34}
              y={12}
              width={20}
              height={Math.max(4, H - 32)}
              rx={1.5}
              fill="#0a0f1d"
              stroke="#1e293b"
            />
          ))}
        </>
      )
    }

    // 4. Patch panel / ODF
    if (cat === 'patch_panel' || cat === 'odf') {
      const effectiveGroups: PortGroupSpec[] =
        groups.length > 0
          ? groups
          : [
              {
                group: cat === 'odf' ? 'LC 光纤口' : 'RJ45 配线口',
                prefix: cat === 'odf' ? 'LC-' : 'P',
                start: 1,
                count: 24,
                rows: 1,
                port_category: cat === 'odf' ? 'fiber' : 'ethernet',
                speed_mbps: cat === 'odf' ? 10000 : 1000,
              },
            ]
      return (
        <>
          {renderBodyFrame('#0f1624', '#3b4a62')}
          <rect x={innerX + 10} y={8} width={innerW - 20} height={4} rx={1} fill="#fbbf24" opacity={0.45} />
          {renderPortGroups(innerX + 14, innerW - 28, 14, H - 20)}
          {groups.length === 0 && (
            <g>
              {Array.from({ length: Math.min(24, effectiveGroups[0].count) }).map((_, i) => (
                <rect
                  key={i}
                  x={innerX + 18 + i * ((innerW - 36) / 24)}
                  y={H / 2 - 4}
                  width={12}
                  height={12}
                  rx={1}
                  fill="#09101d"
                  stroke={cat === 'odf' ? '#38bdf8' : '#f59e0b'}
                  strokeWidth={0.9}
                />
              ))}
            </g>
          )}
        </>
      )
    }

    // 5. Server / Storage / NVR (Drive bays + control ear)
    if (cat === 'server' || cat === 'storage' || cat === 'nvr') {
      const cols = uInt >= 4 ? 6 : 4
      const rows = uInt >= 2 ? Math.min(uInt, 4) : 1
      const bayAreaW = innerW - 96
      const bayW = (bayAreaW - (cols - 1) * 5) / cols
      const bayH = (H - 18 - (rows - 1) * 4) / rows
      return (
        <>
          {renderBodyFrame('#101726', '#334155')}
          {/* Drive bay matrix */}
          {Array.from({ length: rows }).map((_, r) =>
            Array.from({ length: cols }).map((__, c) => {
              const bx = innerX + 10 + c * (bayW + 5)
              const by = 10 + r * (bayH + 4)
              return (
                <g key={`${r}-${c}`}>
                  <rect x={bx} y={by} width={bayW} height={bayH} rx={1.5} fill="#070c16" stroke="#334155" strokeWidth={0.9} />
                  <rect x={bx + 4} y={by + bayH * 0.35} width={bayW - 22} height={Math.max(2, bayH * 0.28)} rx={1} fill="#1e293b" />
                  <circle cx={bx + bayW - 9} cy={by + bayH / 2} r={2} fill="#22c55e" opacity={0.85} />
                  <rect x={bx + bayW - 4} y={by + 2} width={2.2} height={bayH - 4} rx={0.6} fill={accent} opacity={0.75} />
                </g>
              )
            })
          )}
          {/* Right control bezel */}
          <rect x={innerX + innerW - 76} y={10} width={66} height={H - 20} rx={2} fill="#09101d" stroke="#1e293b" />
          <circle cx={innerX + innerW - 60} cy={H / 2} r={5} fill="#0f172a" stroke="#22c55e" strokeWidth={1.2} />
          <circle cx={innerX + innerW - 42} cy={H / 2 - 4} r={2.2} fill="#38bdf8" />
          <circle cx={innerX + innerW - 42} cy={H / 2 + 5} r={2.2} fill="#f59e0b" opacity={0.45} />
          {!compact && (
            <text x={innerX + innerW - 28} y={H / 2 + 3} fontSize={8} fill="#94a3b8" fontFamily="monospace">
              {powerInputs >= 2 ? '2xPSU' : '1xPSU'}
            </text>
          )}
        </>
      )
    }

    // 6. UPS / UPS Battery
    if (cat === 'ups' || cat === 'ups_battery') {
      const isBat = cat === 'ups_battery'
      return (
        <>
          {renderBodyFrame('#0c1518', '#1f3a36')}
          {/* Left intake grille */}
          {Array.from({ length: 12 }).map((_, i) => (
            <rect key={i} x={innerX + 12 + i * 16} y={11} width={9} height={H - 22} rx={1.2} fill="#060c0f" stroke="#1e293b" />
          ))}
          {/* Center LCD or Battery indicator */}
          <rect x={innerX + 218} y={10} width={118} height={H - 20} rx={3} fill="#042f2e" stroke="#10b981" strokeWidth={1.1} />
          <text x={innerX + 277} y={H / 2 - 1} textAnchor="middle" fontSize={compact ? 8 : 9.5} fill="#34d399" fontFamily="monospace" fontWeight={700}>
            {isBat ? 'BATTERY PACK' : 'UPS ONLINE'}
          </text>
          {!compact && (
            <text x={innerX + 277} y={H / 2 + 12} textAnchor="middle" fontSize={7.5} fill="#6ee7b7" fontFamily="monospace">
              {isBat ? 'DC LINK OK' : '220V · 50Hz'}
            </text>
          )}
          {/* Right grille */}
          {Array.from({ length: 10 }).map((_, i) => (
            <rect key={i} x={innerX + 350 + i * 16} y={11} width={9} height={H - 22} rx={1.2} fill="#060c0f" stroke="#1e293b" />
          ))}
        </>
      )
    }

    // 7. PDU
    if (cat === 'pdu') {
      return (
        <>
          {renderBodyFrame('#0e1726', '#334155')}
          <rect x={innerX + 12} y={12} width={52} height={H - 24} rx={2} fill="#180a0a" stroke="#ef4444" strokeWidth={0.9} />
          <text x={innerX + 38} y={H / 2 + 3} textAnchor="middle" fontSize={9} fill="#f87171" fontFamily="monospace" fontWeight={700}>
            00.0A
          </text>
          {Array.from({ length: 12 }).map((_, i) => {
            const ox = innerX + 78 + i * 35
            return (
              <g key={i}>
                <rect x={ox} y={H / 2 - 10} width={26} height={20} rx={2} fill="#050811" stroke="#475569" strokeWidth={0.9} />
                <rect x={ox + 5} y={H / 2 - 5} width={4} height={6} fill="#94a3b8" />
                <rect x={ox + 17} y={H / 2 - 5} width={4} height={6} fill="#94a3b8" />
                <rect x={ox + 11} y={H / 2 + 1} width={4} height={5} fill="#94a3b8" />
              </g>
            )
          })}
        </>
      )
    }

    // 8. KVM console
    if (cat === 'kvm') {
      return (
        <>
          {renderBodyFrame('#121a29', '#3b4a62')}
          <rect x={innerX + 160} y={H / 2 - 8} width={200} height={16} rx={4} fill="#09101d" stroke="#64748b" strokeWidth={1.2} />
          <rect x={innerX + 205} y={H / 2 - 3} width={110} height={6} rx={2} fill="#38bdf8" opacity={0.45} />
          <circle cx={innerX + 36} cy={H / 2} r={3} fill="#22c55e" />
          {!compact && (
            <text x={innerX + 50} y={H / 2 + 3} fontSize={9} fill="#cbd5e1" fontFamily="monospace">
              LCD KVM CONSOLE
            </text>
          )}
        </>
      )
    }

    // 9. Default: Switch / Router / Firewall / AC / Gateway (Port-layout driven!)
    const leftBadgeW = compact ? 54 : 88
    return (
      <>
        {renderBodyFrame('#111827', '#334155')}
        {/* Left status LEDs + brand badge */}
        <circle cx={innerX + 11} cy={H / 2 - 6} r={2.3} fill="#22c55e" />
        <circle cx={innerX + 11} cy={H / 2 + 2} r={2.3} fill="#38bdf8" />
        <circle cx={innerX + 11} cy={H / 2 + 10} r={2.3} fill={powerInputs >= 2 ? '#10b981' : '#f59e0b'} />
        <text x={innerX + 20} y={H / 2 - 1} fontSize={compact ? 8 : 9} fill="#e2e8f0" fontFamily="monospace" fontWeight={700}>
          {(vendor || cat).slice(0, compact ? 6 : 10).toUpperCase()}
        </text>
        {!compact && (
          <text x={innerX + 20} y={H / 2 + 11} fontSize={7.5} fill="#94a3b8" fontFamily="monospace">
            {(model || '').slice(0, 12)}
          </text>
        )}
        {/* Parametric port groups */}
        {groups.length > 0 ? (
          renderPortGroups(innerX + leftBadgeW, innerW - leftBadgeW - 10, 8, H - 14)
        ) : (
          <g>
            {/* Fallback ventilation + console slots when no port_layout defined */}
            {Array.from({ length: 8 }).map((_, i) => (
              <rect
                key={i}
                x={innerX + leftBadgeW + 10 + i * 20}
                y={H / 2 - 7}
                width={13}
                height={14}
                rx={1.5}
                fill="#09101d"
                stroke="#475569"
                strokeWidth={0.8}
              />
            ))}
          </g>
        )}
      </>
    )
  }

  return (
    <svg
      viewBox={`0 0 ${W} ${H}`}
      preserveAspectRatio="xMidYMid meet"
      className={svgClass}
      role="img"
      aria-label={`${vendor} ${model} ${uInt}U 前面板`}
    >
      {renderEars()}
      {renderContent()}
    </svg>
  )
}
