import type { InterfaceItem } from '../../api/types'

interface FaceplateDevice {
  id: string
  name: string
  vendor?: string
  model?: string
  mgmt_ip?: string
  attrs?: Record<string, unknown>
}

interface Props {
  device: FaceplateDevice
  interfaces: InterfaceItem[]
  selectedPortId?: string
  matchedPortId?: string
  matchedPortName?: string
  colorMode?: 'status' | 'util'
  compact?: boolean
  onSelectPort: (ifc: InterfaceItem) => void
}

// eslint-disable-next-line react-refresh/only-export-components
export function isStackInterface(ifc: InterfaceItem): boolean {
  const a = (ifc.attrs || {}) as Record<string, unknown>
  return Boolean(a.is_stack_port) || ifc.port_category === 'stack'
}

function vendorAccentColor(vendor?: string): string {
  const v = (vendor || '').toLowerCase()
  if (v.includes('huawei') || v.includes('华为')) return '#e11d48'
  if (v.includes('cisco') || v.includes('思科')) return '#06b6d4'
  if (v.includes('h3c') || v.includes('新华三')) return '#3b82f6'
  return '#64748b'
}

function portColors(
  ifc: InterfaceItem,
  selected: boolean,
  colorMode: 'status' | 'util',
): { fill: string; stroke: string; text: string; led: string } {
  if (selected) {
    return {
      fill: 'rgba(14, 165, 233, 0.36)',
      stroke: '#38bdf8',
      text: '#ffffff',
      led: '#38bdf8',
    }
  }
  if (ifc.oper_status === 'down') {
    const idle = ifc.peer_label === '未接线' || ifc.peer_label === '预留光口'
    return idle
      ? { fill: '#0b101b', stroke: '#334155', text: '#64748b', led: '#475569' }
      : { fill: 'rgba(244, 63, 94, 0.22)', stroke: '#f43f5e', text: '#fda4af', led: '#f43f5e' }
  }
  if (isStackInterface(ifc) && colorMode === 'status') {
    return {
      fill: 'rgba(139, 92, 246, 0.26)',
      stroke: '#a78bfa',
      text: '#ede9fe',
      led: '#a78bfa',
    }
  }
  const util = ifc.speed_mbps > 0 ? ((ifc.in_bps ?? 0) / (ifc.speed_mbps * 1e6)) * 100 : 0
  if (colorMode === 'util') {
    if (util > 70) return { fill: 'rgba(244, 63, 94, 0.28)', stroke: '#fb7185', text: '#fecdd3', led: '#fb7185' }
    if (util > 35) return { fill: 'rgba(245, 158, 11, 0.24)', stroke: '#fbbf24', text: '#fde68a', led: '#fbbf24' }
    return { fill: 'rgba(14, 165, 233, 0.22)', stroke: '#38bdf8', text: '#bae6fd', led: '#38bdf8' }
  }
  if (util > 55) return { fill: 'rgba(245, 158, 11, 0.22)', stroke: '#f59e0b', text: '#fde68a', led: '#f59e0b' }
  return { fill: 'rgba(16, 185, 129, 0.18)', stroke: '#10b981', text: '#a7f3d0', led: '#10b981' }
}

/**
 * InteractiveSwitchFaceplate renders a hardware-faithful SVG chassis front panel where every
 * RJ45/SFP+/QSFP28/Stack interface socket inside the SVG itself is directly clickable.
 */
export function InteractiveSwitchFaceplate({
  device,
  interfaces,
  selectedPortId,
  matchedPortId,
  matchedPortName,
  colorMode = 'status',
  compact = false,
  onSelectPort,
}: Props) {
  const accessPorts = interfaces.filter((i) => i.port_category === 'ethernet' || i.port_category === 'mgmt')
  const highSpeedPorts = interfaces.filter((i) => i.port_category !== 'ethernet' && i.port_category !== 'mgmt')

  const accent = vendorAccentColor(device.vendor)
  const attrs = (device.attrs || {}) as Record<string, unknown>
  const stackSlot = attrs.stack_member_id
  const stackRole = attrs.stack_role === 'master' ? '主' : attrs.stack_role === 'standby' ? '备' : attrs.stack_group ? '成员' : ''

  // Dynamic horizontal geometry inside 880x74 SVG coordinate space
  const leftBayStart = 148
  const rightMargin = 24
  const highCount = highSpeedPorts.length
  const highSlotW = highCount > 8 ? 30 : 38
  const highBayW = highCount > 0 ? highCount * (highSlotW + 4) + 14 : 0
  const highBayX = 880 - rightMargin - highBayW
  const accessBayW = highCount > 0 ? Math.max(180, highBayX - leftBayStart - 14) : 880 - leftBayStart - rightMargin

  // Arrange access ports in classic 2-row switch banks (cols = ceil(len / 2))
  const accessCols = Math.max(1, Math.ceil(accessPorts.length / 2))
  const cellGap = 3
  const maxSlotW = 32
  const slotW = Math.min(maxSlotW, Math.max(14, Math.floor((accessBayW - 14 - (accessCols - 1) * cellGap) / accessCols)))
  const bankH = 23
  const filterId = `port-glow-${device.id}-${compact ? 'c' : 'f'}`

  return (
    <div className="w-full select-none">
      <svg
        viewBox="0 0 880 76"
        className="w-full h-auto block"
        role="img"
        aria-label={`${device.name} 物理端口面板图`}
      >
        <defs>
          <filter id={filterId} x="-30%" y="-30%" width="160%" height="160%">
            <feDropShadow dx="0" dy="0" stdDeviation="2.5" floodColor="#38bdf8" floodOpacity="0.9" />
          </filter>
        </defs>

        {/* Chassis Outer Body */}
        <rect x="0" y="2" width="880" height="72" rx="3" fill="#131926" stroke="#2c3547" strokeWidth="1.5" />

        {/* Mounting Rack Ears */}
        <rect x="0" y="2" width="16" height="72" rx="2" fill="#0b0f18" />
        <circle cx="8" cy="20" r="3.2" fill="#334155" />
        <circle cx="8" cy="56" r="3.2" fill="#334155" />
        <rect x="864" y="2" width="16" height="72" rx="2" fill="#0b0f18" />
        <circle cx="872" cy="20" r="3.2" fill="#334155" />
        <circle cx="872" cy="56" r="3.2" fill="#334155" />

        {/* Vendor Accent Bar & Hardware Identity */}
        <rect x="24" y="12" width="4" height="52" rx="1" fill={accent} />
        <text x="34" y="25" fill="#f8fafc" fontFamily="ui-monospace,monospace" fontSize={compact ? '11' : '10.5'} fontWeight="700">
          {(device.vendor || 'SWITCH').toUpperCase().slice(0, 10)}
        </text>
        <text x="34" y="39" fill="#94a3b8" fontFamily="ui-monospace,monospace" fontSize="8.5">
          {(device.model || device.name).slice(0, 18)}
        </text>
        <text x="34" y="54" fill="#64748b" fontFamily="ui-monospace,monospace" fontSize="8">
          {device.mgmt_ip || 'MGMT'}
        </text>
        {stackRole && (
          <g>
            <rect x="34" y="58" width="46" height="12" rx="1.5" fill="rgba(139,92,246,0.22)" stroke="#8b5cf6" strokeWidth="0.8" />
            <text x="57" y="67" textAnchor="middle" fill="#ddd6fe" fontFamily="ui-monospace,monospace" fontSize="7.5" fontWeight="600">
              #{String(stackSlot ?? '-')} {stackRole}
            </text>
          </g>
        )}

        {/* Chassis Status LEDs */}
        <circle cx="134" cy="22" r="2.6" fill="#10b981" />
        <circle cx="134" cy="37" r="2.6" fill="#10b981" />
        <circle cx="134" cy="52" r="2.6" fill={stackRole ? '#a78bfa' : '#38bdf8'} />

        {/* Access / Copper / SFP+ Bank Housing */}
        {accessPorts.length > 0 && (
          <g>
            <rect
              x={leftBayStart}
              y="9"
              width={accessBayW}
              height="58"
              rx="2"
              fill="#0a0e17"
              stroke="#242c3d"
              strokeWidth="1"
            />
            {accessPorts.map((ifc, idx) => {
              const col = Math.floor(idx / 2)
              const isBottom = idx % 2 === 1
              const px = leftBayStart + 7 + col * (slotW + cellGap)
              const py = isBottom ? 40 : 13
              const isSel =
                ifc.id === selectedPortId ||
                ifc.id === matchedPortId ||
                (Boolean(matchedPortName) && ifc.name === matchedPortName)
              const linked = Boolean(ifc.peer_device_id)
              const clr = portColors(ifc, isSel, colorMode)
              return (
                <g
                  key={ifc.id}
                  role="button"
                  tabIndex={0}
                  data-port-id={ifc.id}
                  data-port-name={ifc.name}
                  className="cursor-pointer focus:outline-none"
                  filter={isSel ? `url(#${filterId})` : undefined}
                  onClick={() => onSelectPort(ifc)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault()
                      onSelectPort(ifc)
                    }
                  }}
                >
                  <title>
                    {`${ifc.name} (${ifc.oper_status.toUpperCase()}) · ${ifc.speed_mbps}M · 对端: ${ifc.peer_device_name || ifc.peer_label || '未接线'}`}
                  </title>
                  <rect
                    x={px}
                    y={py}
                    width={slotW}
                    height={bankH}
                    rx="1.5"
                    fill={clr.fill}
                    stroke={clr.stroke}
                    strokeWidth={isSel ? '1.8' : linked ? '1.1' : '0.85'}
                  />
                  {/* RJ45 / cage notch accent at top edge */}
                  <rect x={px + slotW * 0.3} y={py + 1.5} width={slotW * 0.4} height="2.2" fill={clr.led} opacity={0.85} />
                  <text
                    x={px + slotW / 2}
                    y={py + 15.5}
                    textAnchor="middle"
                    fill={clr.text}
                    fontFamily="ui-monospace,monospace"
                    fontSize={slotW >= 22 ? '8.5' : '7.5'}
                    fontWeight={isSel ? '700' : '600'}
                  >
                    {ifc.if_index}
                  </text>
                  {linked && !isSel && (
                    <circle cx={px + slotW - 3.2} cy={py + 3.5} r="1.7" fill="#38bdf8" />
                  )}
                </g>
              )
            })}
          </g>
        )}

        {/* High-Speed SFP+ / QSFP28 / Stack Optical Cages */}
        {highSpeedPorts.length > 0 && (
          <g>
            <rect
              x={highBayX}
              y="9"
              width={highBayW}
              height="58"
              rx="2"
              fill="#0a0e17"
              stroke={highSpeedPorts.some(isStackInterface) ? 'rgba(139,92,246,0.5)' : '#28334a'}
              strokeWidth="1.1"
            />
            <text
              x={highBayX + 8}
              y="20"
              fill="#94a3b8"
              fontFamily="ui-monospace,monospace"
              fontSize="7.5"
              fontWeight="600"
            >
              UPLINK / 堆叠光学插槽
            </text>
            {highSpeedPorts.map((ifc, idx) => {
              const px = highBayX + 7 + idx * (highSlotW + 4)
              const py = 25
              const stk = isStackInterface(ifc)
              const linked = Boolean(ifc.peer_device_id)
              const isSel =
                ifc.id === selectedPortId ||
                ifc.id === matchedPortId ||
                (Boolean(matchedPortName) && ifc.name === matchedPortName)
              const clr = portColors(ifc, isSel, colorMode)
              const shortLbl = ifc.name.replace(/.*[/-]/, '')
              return (
                <g
                  key={ifc.id}
                  role="button"
                  tabIndex={0}
                  data-port-id={ifc.id}
                  data-port-name={ifc.name}
                  className="cursor-pointer focus:outline-none"
                  filter={isSel ? `url(#${filterId})` : undefined}
                  onClick={() => onSelectPort(ifc)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault()
                      onSelectPort(ifc)
                    }
                  }}
                >
                  <title>
                    {`${stk ? '[物理堆叠口] ' : ''}${ifc.name} (${ifc.oper_status.toUpperCase()}) · ${ifc.speed_mbps >= 1000 ? `${ifc.speed_mbps / 1000}G` : `${ifc.speed_mbps}M`} · 对端: ${ifc.peer_device_name || ifc.peer_label || '未接线'}`}
                  </title>
                  <rect
                    x={px}
                    y={py}
                    width={highSlotW}
                    height="35"
                    rx="2"
                    fill={clr.fill}
                    stroke={clr.stroke}
                    strokeWidth={isSel ? '1.9' : stk ? '1.3' : '1'}
                  />
                  {/* QSFP28/SFP+ Optical Transceiver Latch */}
                  <rect x={px + 4} y={py + 3} width={highSlotW - 8} height="3" rx="0.8" fill={clr.led} opacity={0.9} />
                  {stk && (
                    <text
                      x={px + highSlotW / 2}
                      y={py + 16}
                      textAnchor="middle"
                      fill="#ddd6fe"
                      fontFamily="ui-monospace,monospace"
                      fontSize="7.5"
                      fontWeight="700"
                    >
                      堆叠
                    </text>
                  )}
                  <text
                    x={px + highSlotW / 2}
                    y={stk ? py + 28 : py + 23}
                    textAnchor="middle"
                    fill={clr.text}
                    fontFamily="ui-monospace,monospace"
                    fontSize="9"
                    fontWeight="700"
                  >
                    {shortLbl}
                  </text>
                  {linked && !isSel && (
                    <circle cx={px + highSlotW - 4} cy={py + 4} r="1.9" fill={stk ? '#a78bfa' : '#38bdf8'} />
                  )}
                </g>
              )
            })}
          </g>
        )}
      </svg>
    </div>
  )
}
