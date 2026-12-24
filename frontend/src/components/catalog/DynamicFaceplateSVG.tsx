import { useState } from 'react'
import type { PortGroupSpec } from '../../api/types'

export interface DynamicFaceplateProps {
  category?: string
  vendor?: string
  model?: string
  uSize?: number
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

  const uInt = Math.max(1, Math.min(6, Math.round(uSize || 1)))
  const W = 560
  const H = compact ? Math.max(46, uInt * 44) : Math.max(66, Math.min(180, uInt * 54))
  const accent = vendorAccent(vendor, category)
  const earW = 18
  const innerX = earW + 4
  const innerW = W - (earW + 4) * 2
  const cat = (category || 'switch').toLowerCase()
  const groups = (portLayout || []).filter((g) => g.count > 0)

  const renderEars = () => (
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
      className={`w-full h-auto block select-none ${className}`}
      role="img"
      aria-label={`${vendor} ${model} ${uInt}U 前面板`}
    >
      {renderEars()}
      {renderContent()}
    </svg>
  )
}
