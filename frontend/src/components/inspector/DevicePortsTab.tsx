import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight, GitBranch, Layers, Network, RefreshCw } from 'lucide-react'
import { api, formatBps } from '../../api/client'
import type { Device, EventItem, InterfaceItem, ProfilePortSyncResult, TelemetrySeries } from '../../api/types'
import { DeviceCategoryIcon } from '../rack/DeviceCategoryIcon'
import { EChartsAreaChart } from '../telemetry/EChartsAreaChart'
import { StatusBadge } from '../ui/StatusBadge'
import { InteractiveSwitchFaceplate, isStackInterface } from './InteractiveSwitchFaceplate'

export interface DevicePortsTabProps {
  dev?: Device
  interfaces: InterfaceItem[]
  stackMembers: Device[]
  stackGroup: string
  stackProtocol: string
  stackUnifiedView: boolean
  activeIf?: InterfaceItem
  peerDev?: Device
  peerInterfaces: InterfaceItem[]
  peerStackMembers: Device[]
  ifTel?: {
    granularity_sec?: number
    series: TelemetrySeries[]
    events?: EventItem[]
  }
  telMinutes: 15 | 45 | 180
  telStepSec: 5 | 15 | 60
  isDark: boolean
  canEdit: boolean
  telemetryEnabled: boolean
  isPatchingIf: boolean
  onToggleStackUnified: () => void
  onSelectDevice?: (deviceId: string, portId?: string) => void
  onSelectPort: (portId: string) => void
  onChangeTelMinutes: (m: 15 | 45 | 180) => void
  onChangeTelStepSec: (s: 5 | 15 | 60) => void
  onPatchInterface: (payload: { description: string; peer_label: string; admin_status: 'up' | 'down' }) => Promise<void>
  onSyncMissingPorts?: () => Promise<ProfilePortSyncResult>
}

export function DevicePortsTab({
  dev,
  interfaces,
  stackMembers,
  stackGroup,
  stackProtocol,
  stackUnifiedView,
  activeIf,
  peerDev,
  peerInterfaces,
  peerStackMembers,
  ifTel,
  telMinutes,
  telStepSec,
  isDark,
  canEdit,
  telemetryEnabled,
  isPatchingIf,
  onToggleStackUnified,
  onSelectDevice,
  onSelectPort,
  onChangeTelMinutes,
  onChangeTelStepSec,
  onPatchInterface,
  onSyncMissingPorts,
}: DevicePortsTabProps) {
  const [portViewMode, setPortViewMode] = useState<'grid' | 'table'>('grid')
  const [portFilter, setPortFilter] = useState<'all' | 'up' | 'down' | 'uplink'>('all')
  const [portColorMode, setPortColorMode] = useState<'status' | 'util'>('status')
  const [editingIf, setEditingIf] = useState(false)
  const [ifDesc, setIfDesc] = useState('')
  const [ifPeer, setIfPeer] = useState('')
  const [ifAdmin, setIfAdmin] = useState<'up' | 'down'>('up')
  const [syncingPorts, setSyncingPorts] = useState(false)
  const [syncNotice, setSyncNotice] = useState('')
  const [traceOpen, setTraceOpen] = useState(false)

  const { data: traceData, isFetching: traceFetching, refetch: refetchTrace } = useQuery({
    queryKey: ['interface-trace', activeIf?.id],
    queryFn: () => api.interfaceTrace(activeIf!.id),
    enabled: Boolean(activeIf?.id && traceOpen),
  })

  const handleSyncPorts = async () => {
    if (!onSyncMissingPorts) return
    setSyncingPorts(true)
    setSyncNotice('')
    try {
      const res = await onSyncMissingPorts()
      setSyncNotice(res.ports_added > 0 ? `已安全补齐 ${res.ports_added} 个缺失端口` : '当前端口与设备型号模板一致，无需补口')
    } catch (e) {
      setSyncNotice(`补口失败：${e instanceof Error ? e.message : String(e)}`)
    } finally {
      setSyncingPorts(false)
    }
  }

  if (interfaces.length === 0) {
    return (
      <div className="dcim-subcard p-5 text-xs text-center space-y-2.5" style={{ color: 'var(--text-3)' }}>
        <div>此设备当前无网络交换端口，请在「设备概览与编辑」中维护参数或查看事件。</div>
        {onSyncMissingPorts && (dev?.profile?.port_layout?.length || 0) > 0 && (
          <div className="flex flex-col items-center gap-1.5">
            <button
              type="button"
              disabled={syncingPorts}
              onClick={() => void handleSyncPorts()}
              className="sw-btn-ghost px-3 py-1.5 inline-flex items-center gap-1.5 text-sky-400"
            >
              <RefreshCw size={12} className={syncingPorts ? 'animate-spin' : ''} />
              <span>{syncingPorts ? '补口中...' : '从型号模板增量生成缺失端口'}</span>
            </button>
            {syncNotice && <span className="font-mono text-[11px] text-emerald-400">{syncNotice}</span>}
          </div>
        )}
      </div>
    )
  }

  const allLocalIfaces =
    stackUnifiedView && stackMembers.length > 1
      ? stackMembers.flatMap((m) => m.interfaces ?? [])
      : interfaces

  const filterIface = (i: InterfaceItem) => {
    if (portFilter === 'up') return i.oper_status === 'up'
    if (portFilter === 'down') return i.oper_status === 'down'
    if (portFilter === 'uplink') return i.port_category !== 'ethernet' && i.port_category !== 'mgmt'
    return true
  }

  const filteredIfaces = allLocalIfaces.filter(filterIface)

  const ifAttrs = (activeIf?.attrs || {}) as Record<string, unknown>
  const vlanMode = String((activeIf?.vlan_info as Record<string, unknown>)?.mode || '-')
  const vlanPvid = (activeIf?.vlan_info as Record<string, unknown>)?.pvid
  const vlanAllowed = String((activeIf?.vlan_info as Record<string, unknown>)?.allowed || '-')
  const rxOptDbm =
    activeIf?.optical_rx_dbm ??
    (typeof ifAttrs.optical_rx_dbm === 'number' && ifAttrs.optical_rx_dbm !== 0 ? ifAttrs.optical_rx_dbm : undefined)
  const txOptDbm = typeof ifAttrs.optical_tx_dbm === 'number' && ifAttrs.optical_tx_dbm !== 0 ? ifAttrs.optical_tx_dbm : undefined
  const refInMbps = typeof ifAttrs.ref_in_mbps === 'number' ? ifAttrs.ref_in_mbps : undefined
  const refOutMbps = typeof ifAttrs.ref_out_mbps === 'number' ? ifAttrs.ref_out_mbps : undefined

  return (
    <>
      {stackMembers.length > 1 && (
        <div className="dcim-subcard p-3 flex flex-wrap items-center justify-between gap-2.5 border-violet-500/40 bg-violet-500/5">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <span className="inline-flex items-center gap-1.5 font-semibold text-violet-200">
              <Layers size={13} className="text-violet-400" />
              <span>{stackProtocol}</span>
            </span>
            <span className="text-[11px] font-mono text-slate-400">
              组 {stackGroup} · {stackMembers.length} 台堆叠成员:
            </span>
            <div className="flex flex-wrap gap-1.5">
              {stackMembers.map((m) => {
                const ma = (m.attrs || {}) as Record<string, unknown>
                const mSlot = ma.stack_member_id ?? '-'
                const mRole = ma.stack_role === 'master' ? '主' : ma.stack_role === 'standby' ? '备' : '成员'
                const isCur = m.id === dev?.id
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => !isCur && onSelectDevice?.(m.id)}
                    className={`px-2 py-1 text-[11px] font-mono border transition cursor-pointer ${
                      isCur
                        ? 'bg-violet-500/25 border-violet-400 text-violet-100 font-semibold'
                        : 'bg-[#12151c] border-[#2d323e] text-slate-300 hover:border-violet-400/60'
                    }`}
                  >
                    #{String(mSlot)} {m.name} ({mRole})
                  </button>
                )
              })}
            </div>
          </div>
          <button
            type="button"
            onClick={onToggleStackUnified}
            className={`px-2.5 py-1 text-[11px] font-mono border cursor-pointer transition ${
              stackUnifiedView
                ? 'bg-violet-500/25 border-violet-400 text-violet-100'
                : 'bg-[#12151c] border-[#2d323e] text-slate-300 hover:border-violet-400/60'
            }`}
          >
            {stackUnifiedView ? '✓ 联合全堆叠端口视图' : '展开全堆叠联合视图'}
          </button>
        </div>
      )}

      <div className="dcim-card p-4 space-y-3">
        {onSyncMissingPorts && (
          <div className="flex flex-wrap items-center justify-between gap-2 pb-2 border-b text-[11px]" style={{ borderColor: 'var(--border)' }}>
            <span style={{ color: 'var(--text-3)' }}>
              {syncNotice || '型号端口模板新增端口时，可安全增量补口（只增不删，不破坏已有跳线）'}
            </span>
            <button
              type="button"
              disabled={syncingPorts}
              onClick={() => void handleSyncPorts()}
              className="sw-btn-ghost px-2.5 py-1 inline-flex items-center gap-1 text-sky-400"
            >
              <RefreshCw size={11} className={syncingPorts ? 'animate-spin' : ''} />
              <span>{syncingPorts ? '补口中...' : '安全增量补口'}</span>
            </button>
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex flex-wrap items-center gap-1">
            {(
              [
                ['all', '全部'],
                ['up', '在线 up'],
                ['down', '异常/down'],
                ['uplink', '高速/堆叠口'],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                onClick={() => setPortFilter(k)}
                className={`sw-tab py-1 px-2 text-[11px] ${portFilter === k ? 'sw-tab-active' : ''}`}
              >
                {lbl}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-1">
            {portViewMode === 'grid' && (
              <>
                <button
                  onClick={() => setPortColorMode('status')}
                  className={`sw-tab py-1 px-2 text-[11px] ${portColorMode === 'status' ? 'sw-tab-active' : ''}`}
                >
                  状态
                </button>
                <button
                  onClick={() => setPortColorMode('util')}
                  className={`sw-tab py-1 px-2 text-[11px] ${portColorMode === 'util' ? 'sw-tab-active' : ''}`}
                >
                  利用率
                </button>
              </>
            )}
            <button
              onClick={() => setPortViewMode(portViewMode === 'grid' ? 'table' : 'grid')}
              className="sw-btn-ghost py-1 px-2 text-[11px]"
            >
              {portViewMode === 'grid' ? '切明细列表' : '切面板视图'}
            </button>
          </div>
        </div>

        {portViewMode === 'grid' ? (
          stackUnifiedView && stackMembers.length > 1 ? (
            <div className="space-y-2.5">
              {stackMembers.map((member) => {
                const ma = (member.attrs || {}) as Record<string, unknown>
                const mSlot = ma.stack_member_id ?? '-'
                const mRole = ma.stack_role === 'master' ? '主控' : ma.stack_role === 'standby' ? '备控' : '成员'
                const mIfaces = (member.interfaces ?? []).filter(filterIface)
                return (
                  <div
                    key={member.id}
                    className="p-2.5 border space-y-1.5"
                    style={{
                      background: '#080a0f',
                      borderColor: member.id === dev?.id ? 'rgba(139,92,246,0.55)' : 'var(--border)',
                    }}
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono">
                      <div className="flex items-center gap-2">
                        <span className="px-1.5 py-0.5 bg-violet-500/20 border border-violet-400/50 text-violet-200">
                          Slot #{String(mSlot)} · {mRole}
                        </span>
                        <span className="font-semibold text-slate-100">{member.name}</span>
                        <span style={{ color: 'var(--text-3)' }}>{member.mgmt_ip}</span>
                      </div>
                      <span style={{ color: 'var(--text-3)' }}>{mIfaces.length} 端口 · 点击图片接口切换</span>
                    </div>
                    <InteractiveSwitchFaceplate
                      device={member}
                      interfaces={mIfaces}
                      selectedPortId={activeIf?.id}
                      colorMode={portColorMode}
                      onSelectPort={(ifc) => onSelectPort(ifc.id)}
                    />
                  </div>
                )
              })}
            </div>
          ) : (
            <div className="p-2.5 border space-y-1.5" style={{ background: '#080a0f', borderColor: 'var(--border)' }}>
              {dev && (
                <InteractiveSwitchFaceplate
                  device={dev}
                  interfaces={filteredIfaces}
                  selectedPortId={activeIf?.id}
                  colorMode={portColorMode}
                  onSelectPort={(ifc) => onSelectPort(ifc.id)}
                />
              )}
              <div className="flex items-center justify-between text-[10px] font-mono px-1" style={{ color: 'var(--text-3)' }}>
                <span>直接点击面板 SVG 中的电口 / 光口 / 堆叠插槽查看明细与对端</span>
                <div className="flex items-center gap-3">
                  <span className="inline-flex items-center gap-1">
                    <span className="w-2 h-2 bg-emerald-500 inline-block" /> up
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <span className="w-2 h-2 bg-violet-400 inline-block" /> 堆叠
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <span className="w-2 h-2 bg-rose-500 inline-block" /> down
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <span className="w-2 h-2 bg-sky-400 inline-block" /> 当前选中
                  </span>
                </div>
              </div>
            </div>
          )
        ) : (
          <div className="max-h-56 overflow-y-auto border" style={{ borderColor: 'var(--border)' }}>
            <table className="w-full text-[11px] text-left font-mono">
              <thead>
                <tr style={{ color: 'var(--text-3)' }}>
                  <th className="p-2">端口</th>
                  <th className="p-2">状态</th>
                  <th className="p-2">速率</th>
                  <th className="p-2">VLAN</th>
                  <th className="p-2">对端设备与端口</th>
                </tr>
              </thead>
              <tbody>
                {filteredIfaces.map((ifc) => (
                  <tr
                    key={ifc.id}
                    onClick={() => onSelectPort(ifc.id)}
                    className={`cursor-pointer ${activeIf?.id === ifc.id ? 'bg-white/10' : ''}`}
                  >
                    <td className="p-2 font-semibold">{ifc.name}</td>
                    <td className={`p-2 ${ifc.oper_status === 'up' ? 'text-emerald-400' : 'text-rose-400'}`}>
                      {ifc.oper_status}
                    </td>
                    <td className="p-2">{ifc.speed_mbps ? `${ifc.speed_mbps}M` : '-'}</td>
                    <td className="p-2">{String((ifc.vlan_info as Record<string, unknown>)?.pvid || '-')}</td>
                    <td className="p-2 font-sans">
                      {ifc.peer_device_name ? `${ifc.peer_device_name} · ${ifc.peer_port_name}` : ifc.peer_label || '-'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {activeIf && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
          <div className="lg:col-span-7 dcim-card p-4 space-y-3">
            <div className="flex items-start justify-between gap-2">
              <div>
                <div className="flex items-center gap-2">
                  <span className="text-xs font-mono font-semibold">{activeIf.name}</span>
                  <span
                    className={`px-1.5 py-0.5 text-[10px] font-mono border ${
                      activeIf.oper_status === 'up' ? 'border-emerald-500/40 text-emerald-400' : 'border-rose-500/40 text-rose-400'
                    }`}
                  >
                    {activeIf.oper_status.toUpperCase()}
                  </span>
                  {canEdit && (
                    <button
                      onClick={() => {
                        setIfDesc(activeIf.description || '')
                        setIfPeer(activeIf.peer_label || '')
                        setIfAdmin((activeIf.admin_status as 'up' | 'down') || 'up')
                        setEditingIf((v) => !v)
                      }}
                      className="sw-btn-ghost py-0.5 px-2 text-[11px]"
                    >
                      {editingIf ? '收起编辑' : '编辑端口'}
                    </button>
                  )}
                </div>
                <div className="text-[11px] font-mono mt-1" style={{ color: 'var(--text-3)' }}>
                  {activeIf.description || '通用业务端口'}
                </div>
              </div>
              <div className="text-right font-mono tabular-nums text-xs">
                <div className="text-sky-400 font-semibold">
                  {telemetryEnabled
                    ? `${formatBps(activeIf.in_bps)} / ${formatBps(activeIf.out_bps)}`
                    : refInMbps !== undefined
                      ? `${refInMbps.toFixed(0)} / ${(refOutMbps ?? 0).toFixed(0)} Mbps`
                      : `${activeIf.speed_mbps} Mbps`}
                </div>
                <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                  {telemetryEnabled ? '实时 Rx / Tx' : '基线入 / 出参考速率'}
                </div>
              </div>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 text-[11px] font-mono">
              <div className="dcim-subcard p-2">
                <div style={{ color: 'var(--text-3)' }}>协商速率 / 双工</div>
                <div className="font-semibold mt-0.5">
                  {activeIf.speed_mbps ? `${activeIf.speed_mbps}M` : '-'} · {String(ifAttrs.duplex || 'full')}
                </div>
              </div>
              <div className="dcim-subcard p-2">
                <div style={{ color: 'var(--text-3)' }}>VLAN 划分</div>
                <div className="font-semibold mt-0.5 truncate" title={vlanAllowed}>
                  {vlanMode} (PVID {String(vlanPvid ?? '-')})
                </div>
              </div>
              <div className="dcim-subcard p-2">
                <div style={{ color: 'var(--text-3)' }}>MTU / CRC 误码</div>
                <div className="font-semibold mt-0.5">
                  {String(ifAttrs.mtu || 9216)} / {String(ifAttrs.crc_errors ?? 0)}
                </div>
              </div>
              <div className="dcim-subcard p-2">
                <div style={{ color: 'var(--text-3)' }}>MAC 地址</div>
                <div className="font-semibold mt-0.5">{activeIf.mac_address || '-'}</div>
              </div>
              <div className="dcim-subcard p-2">
                <div style={{ color: 'var(--text-3)' }}>光模块 / 媒介</div>
                <div className="font-semibold mt-0.5 truncate" title={String(ifAttrs.sfp_module || activeIf.cable_type)}>
                  {String(ifAttrs.sfp_module || activeIf.cable_type || 'cat6a')}
                </div>
              </div>
              <div className="dcim-subcard p-2">
                <div style={{ color: 'var(--text-3)' }}>收 / 发光功率</div>
                <div className="font-semibold mt-0.5 text-emerald-400">
                  {rxOptDbm !== undefined
                    ? `${rxOptDbm.toFixed(1)} / ${txOptDbm !== undefined ? txOptDbm.toFixed(1) : '-'} dBm`
                    : '电口无光功率'}
                </div>
              </div>
            </div>

            {editingIf && canEdit && (
              <div className="dcim-subcard p-3 grid grid-cols-1 sm:grid-cols-3 gap-2 text-xs items-end">
                <input
                  value={ifPeer}
                  onChange={(e) => setIfPeer(e.target.value)}
                  placeholder="对端设备与端口"
                  className="dcim-card px-2 py-1.5 font-mono"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  value={ifDesc}
                  onChange={(e) => setIfDesc(e.target.value)}
                  placeholder="端口用途说明"
                  className="dcim-card px-2 py-1.5"
                  style={{ color: 'var(--text)' }}
                />
                <div className="flex gap-1.5">
                  <select
                    value={ifAdmin}
                    onChange={(e) => setIfAdmin(e.target.value as 'up' | 'down')}
                    className="flex-1 dcim-card px-2 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  >
                    <option value="up">up</option>
                    <option value="down">down</option>
                  </select>
                  <button
                    disabled={isPatchingIf}
                    onClick={async () => {
                      await onPatchInterface({ description: ifDesc, peer_label: ifPeer, admin_status: ifAdmin })
                      setEditingIf(false)
                    }}
                    className="sw-btn py-1.5 px-2.5"
                  >
                    保存
                  </button>
                </div>
              </div>
            )}

            {telemetryEnabled && (
              <div className="space-y-1.5">
                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono">
                  <span style={{ color: 'var(--text-3)' }}>速率粒度 ({ifTel?.granularity_sec ?? telStepSec}s/点)</span>
                  <div className="flex items-center gap-2">
                    <div className="inline-flex items-center gap-0.5">
                      {([5, 15, 60] as const).map((s) => (
                        <button
                          key={s}
                          onClick={() => onChangeTelStepSec(s)}
                          className={`sw-tab py-0.5 px-1.5 ${telStepSec === s ? 'sw-tab-active' : ''}`}
                        >
                          {s}s
                        </button>
                      ))}
                    </div>
                    <div className="inline-flex items-center gap-0.5">
                      {([15, 45, 180] as const).map((m) => (
                        <button
                          key={m}
                          onClick={() => onChangeTelMinutes(m)}
                          className={`sw-tab py-0.5 px-1.5 ${telMinutes === m ? 'sw-tab-active' : ''}`}
                        >
                          {m >= 60 ? `${m / 60}h` : `${m}m`}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
                <EChartsAreaChart series={ifTel?.series ?? []} events={ifTel?.events ?? []} height={160} isDark={isDark} />
              </div>
            )}
          </div>

          <div className="lg:col-span-5 dcim-card p-4 flex flex-col justify-between gap-3">
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold flex items-center gap-1.5">
                  <Network size={13} className={isStackInterface(activeIf) ? 'text-violet-400' : 'text-sky-400'} />
                  <span>{peerStackMembers.length > 1 ? '对端堆叠集群与端口' : '对端互联设备与端口'}</span>
                </span>
                <span className={`text-[10px] font-mono ${isStackInterface(activeIf) ? 'text-violet-300' : 'text-sky-400'}`}>
                  {isStackInterface(activeIf) ? '物理堆叠直连' : activeIf.cable_type || '物理直连'}
                </span>
              </div>

              {activeIf.peer_device_id ? (
                <div className="dcim-subcard p-3 space-y-3 text-xs">
                  {isStackInterface(activeIf) && (
                    <div className="px-2 py-1.5 border border-violet-500/45 bg-violet-500/10 text-[11px] font-mono text-violet-200 flex items-center justify-between gap-2">
                      <span>物理堆叠线缆 (Stack Cable)</span>
                      <span>{String(ifAttrs.stack_link || stackGroup || '集群直连')}</span>
                    </div>
                  )}

                  {peerStackMembers.length > 1 ? (
                    <div className="space-y-2">
                      <div className="flex items-center justify-between text-[10px] font-mono px-2 py-1 border border-violet-500/35 bg-violet-500/10 text-violet-200">
                        <span>
                          对端堆叠 · {String((peerDev?.attrs as Record<string, unknown> | undefined)?.stack_protocol || '堆叠')}
                        </span>
                        <span>
                          {peerStackMembers.length} 台成员 · 高亮 {activeIf.peer_port_name}
                        </span>
                      </div>
                      {peerStackMembers.map((pm) => {
                        const isTargetChassis = pm.id === activeIf.peer_device_id
                        const pmIfs = pm.interfaces ?? []
                        return (
                          <div
                            key={pm.id}
                            className={`p-2 border space-y-1.5 ${
                              isTargetChassis ? 'border-sky-400/75 bg-sky-500/5' : 'border-[#252a36] bg-[#0a0c12]'
                            }`}
                          >
                            <div className="flex items-center justify-between gap-2">
                              <button
                                type="button"
                                onClick={() => onSelectDevice?.(pm.id)}
                                className="font-semibold text-xs truncate hover:text-sky-300 cursor-pointer"
                              >
                                {pm.name}
                              </button>
                              <StatusBadge status={pm.status} />
                            </div>
                            <InteractiveSwitchFaceplate
                              compact
                              device={pm}
                              interfaces={pmIfs}
                              matchedPortId={isTargetChassis ? activeIf.peer_interface_id : undefined}
                              matchedPortName={isTargetChassis ? activeIf.peer_port_name : undefined}
                              onSelectPort={(pif) => onSelectDevice?.(pm.id, pif.id)}
                            />
                          </div>
                        )
                      })}
                    </div>
                  ) : (
                    <>
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <DeviceCategoryIcon category={peerDev?.category || 'switch'} size={15} />
                          <div className="min-w-0">
                            <div className="font-semibold text-sm truncate">{activeIf.peer_device_name}</div>
                            <div className="text-[11px] font-mono truncate" style={{ color: 'var(--text-3)' }}>
                              {activeIf.peer_device_model || peerDev?.model || '网络设备'} · {activeIf.peer_device_ip || '-'}
                            </div>
                          </div>
                        </div>
                        {peerDev && <StatusBadge status={peerDev.status} />}
                      </div>

                      {peerInterfaces.length > 0 ? (
                        <div className="p-1.5 border" style={{ background: '#080a0f', borderColor: 'var(--border)' }}>
                          <InteractiveSwitchFaceplate
                            compact
                            device={
                              peerDev || {
                                id: activeIf.peer_device_id,
                                name: activeIf.peer_device_name || '对端设备',
                                model: activeIf.peer_device_model,
                                mgmt_ip: activeIf.peer_device_ip,
                              }
                            }
                            interfaces={peerInterfaces}
                            matchedPortId={activeIf.peer_interface_id}
                            matchedPortName={activeIf.peer_port_name}
                            onSelectPort={(pif) => onSelectDevice?.(activeIf.peer_device_id!, pif.id)}
                          />
                        </div>
                      ) : (
                        peerDev?.front_image_url && (
                          <div className="p-1.5 border" style={{ background: '#090b0f', borderColor: 'var(--border)' }}>
                            <img src={peerDev.front_image_url} alt={peerDev.model} className="h-8 w-full min-w-0 object-contain" />
                          </div>
                        )
                      )}
                    </>
                  )}

                  <div
                    className={`px-2.5 py-2 border text-[11px] font-mono flex items-center justify-between gap-2 ${
                      isStackInterface(activeIf) ? 'border-violet-500/40 bg-violet-500/10' : 'border-sky-500/35 bg-sky-500/10'
                    }`}
                  >
                    <span className="truncate text-slate-200">{activeIf.name.replace(/.*[/-]/, '')}</span>
                    <span className={`${isStackInterface(activeIf) ? 'text-violet-300' : 'text-sky-400'} shrink-0`}>
                      ◀━━ {activeIf.speed_mbps >= 1000 ? `${activeIf.speed_mbps / 1000}G` : `${activeIf.speed_mbps}M`} ━━▶
                    </span>
                    <span className={`truncate font-semibold ${isStackInterface(activeIf) ? 'text-violet-200' : 'text-sky-300'}`}>
                      {activeIf.peer_port_name || '-'}
                    </span>
                  </div>
                </div>
              ) : (
                <div className="dcim-subcard p-4 text-xs space-y-1.5">
                  <div className="font-mono" style={{ color: 'var(--text-2)' }}>
                    标识：{activeIf.peer_label || '未接线 / 预留端口'}
                  </div>
                  <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                    可在「专线与供应商 → 线缆与双路供电」中添加物理跳线以绑定对端交换机。
                  </div>
                </div>
              )}

              {/* End-to-End Multi-Hop Path Trace (ODF / Patch Panel Pass-Through) */}
              <div className="dcim-subcard p-3 space-y-2">
                <div className="flex items-center justify-between gap-2 text-[11px]">
                  <span className="font-semibold inline-flex items-center gap-1.5">
                    <GitBranch size={12} className="text-emerald-400" />
                    <span>端到端多跳追踪 (ODF / 配线架穿透)</span>
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      if (!traceOpen) {
                        setTraceOpen(true)
                      } else {
                        void refetchTrace()
                      }
                    }}
                    className="sw-btn-ghost py-0.5 px-2 text-[11px] font-mono"
                  >
                    {traceFetching ? '追踪中...' : traceOpen ? '刷新链路' : '追踪全链路'}
                  </button>
                </div>

                {traceOpen && traceData && (
                  <div className="space-y-2 text-[11px]">
                    <div className="font-mono" style={{ color: 'var(--text-3)' }}>
                      {traceData.summary}
                      {traceData.loop_detected ? ' · 检测到环路已中止' : ''}
                    </div>
                    <div className="space-y-1.5">
                      {traceData.hops.map((hop, idx) => (
                        <div key={`${hop.interface_id}-${idx}`} className="flex items-center gap-2">
                          <span className="w-5 text-center font-mono text-[10px] px-1 py-0.5 border border-slate-700 text-slate-400 shrink-0">
                            {hop.hop}
                          </span>
                          <button
                            type="button"
                            onClick={() => onSelectDevice?.(hop.device_id, hop.interface_id)}
                            className={`flex-1 min-w-0 px-2 py-1 border text-left flex items-center justify-between gap-2 cursor-pointer transition ${
                              hop.is_passive
                                ? 'border-amber-500/40 bg-amber-500/10 hover:border-amber-400'
                                : 'border-slate-700/80 bg-slate-900/40 hover:border-sky-400'
                            }`}
                          >
                            <div className="min-w-0 truncate">
                              <span className="font-semibold">{hop.device_name}</span>
                              <span className="font-mono text-sky-400 ml-1.5">{hop.interface_name}</span>
                              {hop.rack_code && (
                                <span className="font-mono text-[10px] ml-1.5" style={{ color: 'var(--text-3)' }}>
                                  [{hop.rack_code}]
                                </span>
                              )}
                            </div>
                            <span className="font-mono text-[10px] shrink-0" style={{ color: hop.is_passive ? '#fbbf24' : 'var(--text-3)' }}>
                              {hop.is_passive ? '无源跳接' : hop.step_kind === 'origin' ? '起点' : '终点'}
                            </span>
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            </div>

            {activeIf.peer_device_id && onSelectDevice && (
              <button
                onClick={() => onSelectDevice(activeIf.peer_device_id!, activeIf.peer_interface_id)}
                className="sw-btn w-full justify-between"
              >
                <span>切入对端设备：{activeIf.peer_device_name}</span>
                <ArrowRight size={13} />
              </button>
            )}
          </div>
        </div>
      )}
    </>
  )
}
