import { useState } from 'react'
import { ChevronRight, Layers, Plus } from 'lucide-react'
import type { Device, JSONMap, Rack } from '../../api/types'

export interface DeviceOverviewTabProps {
  dev: Device
  canEdit: boolean
  roomRacks: Rack[]
  editName: string
  editAsset: string
  editSerial: string
  editIP: string
  editRackId: string
  editUPos: number
  editFace: 'front' | 'rear' | 'side' | 'room'
  editStatus: 'online' | 'warning' | 'critical' | 'offline' | 'maintenance' | 'unknown'
  editAttrs: JSONMap
  confirmDelete: boolean
  saveMsg: string
  isSaving: boolean
  onChangeName: (v: string) => void
  onChangeAsset: (v: string) => void
  onChangeSerial: (v: string) => void
  onChangeIP: (v: string) => void
  onChangeRackId: (v: string) => void
  onChangeUPos: (v: number) => void
  onChangeFace: (v: 'front' | 'rear' | 'side' | 'room') => void
  onChangeStatus: (v: 'online' | 'warning' | 'critical' | 'offline' | 'maintenance' | 'unknown') => void
  onChangeAttrs: (next: JSONMap) => void
  onChangeConfirmDelete: (v: boolean) => void
  onSave: () => void
  onDelete: () => void
}

export function DeviceOverviewTab({
  dev,
  canEdit,
  roomRacks,
  editName,
  editAsset,
  editSerial,
  editIP,
  editRackId,
  editUPos,
  editFace,
  editStatus,
  editAttrs,
  confirmDelete,
  saveMsg,
  isSaving,
  onChangeName,
  onChangeAsset,
  onChangeSerial,
  onChangeIP,
  onChangeRackId,
  onChangeUPos,
  onChangeFace,
  onChangeStatus,
  onChangeAttrs,
  onChangeConfirmDelete,
  onSave,
  onDelete,
}: DeviceOverviewTabProps) {
  const [stackCfgOpen, setStackCfgOpen] = useState(false)
  const [customAttrsOpen, setCustomAttrsOpen] = useState(false)
  const [newAttrKey, setNewAttrKey] = useState('')
  const [newAttrVal, setNewAttrVal] = useState('')

  const devAttrs = (dev.attrs || {}) as Record<string, unknown>

  const domainCards: Record<string, { label: string; value: string; cls: string }[]> = {
    access_control: [
      { label: '门禁管控区', value: String(devAttrs.door_zone || devAttrs.role || '-'), cls: 'text-slate-100' },
      { label: '实时门锁状态', value: String(devAttrs.lock_state || 'closed'), cls: String(devAttrs.lock_state) === 'alarm' ? 'text-amber-400' : 'text-emerald-400' },
      { label: '合规留存周期', value: `${String(devAttrs.log_retention_days ?? 180)} 天`, cls: 'text-sky-400' },
    ],
    camera: [
      { label: '监控视角区域', value: String(devAttrs.watch_zone || devAttrs.role || '-'), cls: 'text-slate-100' },
      { label: '实时录像状态', value: String(devAttrs.record_status || 'recording'), cls: 'text-emerald-400' },
      { label: '编码码流分辨率', value: String(devAttrs.stream_res || '2560×1440 @25fps'), cls: 'text-sky-400' },
    ],
    nvr: [
      { label: '磁盘阵列架构', value: String(devAttrs.raid_level || 'RAID5'), cls: 'text-slate-100' },
      { label: '已接入通道', value: `${String(devAttrs.active_channels ?? 16)} 路在线`, cls: 'text-emerald-400' },
      { label: '合规留存周期', value: `${String(devAttrs.retention_days ?? 90)} 天`, cls: 'text-sky-400' },
    ],
    ups: [
      { label: 'UPS 主机容量', value: `${String(devAttrs.capacity_kva ?? 10)} kVA`, cls: 'text-slate-100' },
      { label: '输入供电回路', value: String(devAttrs.input_phase || '双路市电输入'), cls: 'text-emerald-400' },
      { label: '配对电池扩展柜', value: String(devAttrs.paired_battery_name || '内置电池组'), cls: 'text-sky-400' },
    ],
    ups_battery: [
      { label: '配对 UPS 主机', value: String(devAttrs.paired_ups_name || '-'), cls: 'text-slate-100' },
      { label: '健康度 SOH', value: `${String(devAttrs.battery_soh_pct ?? 98)} %`, cls: 'text-emerald-400' },
      { label: '直流母线 / 续航', value: `${String(devAttrs.battery_voltage_v ?? 192)}V DC · ${String(devAttrs.autonomy_min ?? 45)}m`, cls: 'text-sky-400' },
    ],
    ap: [
      { label: '广播 SSID', value: String(devAttrs.ssid || 'SiteWard-Corp-5G'), cls: 'text-slate-100' },
      { label: '射频 / 在线终端', value: `${String(devAttrs.channel || 'CH 149')} · ${String(devAttrs.connected_clients ?? 18)} 台`, cls: 'text-emerald-400' },
      { label: '归属控制器 AC', value: String(devAttrs.ac_controller || '本地自治'), cls: 'text-sky-400' },
    ],
    ac: [
      { label: '纳管 AP 规模', value: `${String(devAttrs.online_aps ?? 12)} / ${String(devAttrs.managed_aps ?? 12)} 在线`, cls: 'text-emerald-400' },
      { label: '热备模式', value: String(devAttrs.ha_mode || '主备 VRRP'), cls: 'text-slate-100' },
      { label: '协议', value: 'CAPWAP + SNMP', cls: 'text-sky-400' },
    ],
    odf: [
      { label: '主干光缆编号', value: String(devAttrs.trunk_cable || '-'), cls: 'text-slate-100' },
      { label: '已熔接芯数', value: `${String(devAttrs.used_cores ?? 24)} / 48 芯`, cls: 'text-emerald-400' },
      { label: '对端引接去向', value: String(devAttrs.destination || '弱电井主干'), cls: 'text-sky-400' },
    ],
    firewall: [
      { label: '双机热备组', value: String(devAttrs.ha_group || '主备集群'), cls: 'text-slate-100' },
      { label: '安全策略状态', value: 'IPS/VPN 运行中', cls: 'text-emerald-400' },
      { label: '安全责任人', value: String(devAttrs.owner || '安全运维组'), cls: 'text-sky-400' },
    ],
  }
  const cards = dev.category ? domainCards[dev.category] : undefined

  return (
    <div className="space-y-4 text-xs">
      {cards && (
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 font-mono">
          {cards.map((c) => (
            <div key={c.label} className="dcim-card p-3">
              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                {c.label}
              </div>
              <div className={`font-semibold mt-1 truncate ${c.cls}`}>{c.value}</div>
            </div>
          ))}
        </div>
      )}

      <div className="dcim-card p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="font-semibold">核心台账与机柜槽位</span>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              v{dev.version}
            </span>
          </div>
          {canEdit && (
            <div className="flex items-center gap-2">
              {saveMsg && (
                <span className="text-[11px]" style={{ color: saveMsg.includes('失败') ? '#f43f5e' : '#10b981' }}>
                  {saveMsg}
                </span>
              )}
              <button type="button" disabled={isSaving} onClick={onSave} className="sw-btn py-1 px-2.5">
                {isSaving ? '保存中...' : '保存修改'}
              </button>
            </div>
          )}
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>设备名称</span>
            <input
              value={editName}
              disabled={!canEdit}
              onChange={(e) => onChangeName(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>运行状态</span>
            <select
              value={editStatus}
              disabled={!canEdit}
              onChange={(e) => onChangeStatus(e.target.value as typeof editStatus)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            >
              <option value="online">online（正常）</option>
              <option value="warning">warning（告警）</option>
              <option value="critical">critical（严重故障）</option>
              <option value="maintenance">maintenance（维护中）</option>
              <option value="offline">offline（离线）</option>
            </select>
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>管理 IP</span>
            <input
              value={editIP}
              disabled={!canEdit}
              onChange={(e) => onChangeIP(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>资产编号</span>
            <input
              value={editAsset}
              disabled={!canEdit}
              onChange={(e) => onChangeAsset(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>设备序列号</span>
            <input
              value={editSerial}
              disabled={!canEdit}
              onChange={(e) => onChangeSerial(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>所属机柜</span>
            <select
              value={editRackId}
              disabled={!canEdit}
              onChange={(e) => onChangeRackId(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            >
              <option value="">暂存未上架</option>
              {roomRacks.map((rk) => (
                <option key={rk.id} value={rk.id}>
                  {rk.code} · {rk.name}
                </option>
              ))}
            </select>
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>起始 U 位</span>
            <input
              type="number"
              min={1}
              max={48}
              disabled={!canEdit || !editRackId}
              value={editUPos}
              onChange={(e) => onChangeUPos(Number(e.target.value))}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>安装面</span>
            <select
              value={editFace}
              disabled={!canEdit}
              onChange={(e) => onChangeFace(e.target.value as typeof editFace)}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            >
              <option value="front">前面板 (front)</option>
              <option value="rear">后面板 (rear)</option>
              <option value="side">侧装 PDU (side)</option>
              <option value="room">机房独立安装 (room)</option>
            </select>
          </label>
          <label className="space-y-1">
            <span className="flex items-center justify-between gap-1" style={{ color: 'var(--text-3)' }}>
              <span>维保到期日</span>
              {typeof editAttrs.warranty_expire === 'string' && editAttrs.warranty_expire && (
                <span
                  className={`font-mono text-[10px] ${
                    new Date(editAttrs.warranty_expire).getTime() < Date.now()
                      ? 'text-rose-400'
                      : new Date(editAttrs.warranty_expire).getTime() - Date.now() < 60 * 86400 * 1000
                        ? 'text-amber-400'
                        : 'text-emerald-400'
                  }`}
                >
                  {new Date(editAttrs.warranty_expire).getTime() < Date.now() ? '已过保' : '在保'}
                </span>
              )}
            </span>
            <input
              type="date"
              disabled={!canEdit}
              value={typeof editAttrs.warranty_expire === 'string' ? editAttrs.warranty_expire : ''}
              onChange={(e) => onChangeAttrs({ ...editAttrs, warranty_expire: e.target.value })}
              className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
              style={{ color: 'var(--text)' }}
            />
          </label>
        </div>
      </div>

      {(dev.category === 'switch' || Boolean(editAttrs.stack_group)) && (
        <div className="dcim-card p-4 space-y-3">
          <button
            type="button"
            onClick={() => setStackCfgOpen((v) => !v)}
            className="w-full flex items-center justify-between text-left cursor-pointer"
          >
            <div className="font-semibold flex items-center gap-1.5">
              <ChevronRight size={13} className={`transition-transform ${stackCfgOpen ? 'rotate-90' : ''}`} />
              <Layers size={13} className="text-violet-400" />
              <span>交换机堆叠配置</span>
            </div>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              {editAttrs.stack_group
                ? `${String(editAttrs.stack_group)} · #${String(editAttrs.stack_member_id ?? '-')}`
                : '点击展开编辑'}
            </span>
          </button>
          {stackCfgOpen && (
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 pt-1">
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>堆叠组标识</span>
                <input
                  value={String(editAttrs.stack_group ?? '')}
                  disabled={!canEdit}
                  placeholder="如 BJ-A3F-CORE-CSS"
                  onChange={(e) => {
                    const next = { ...editAttrs }
                    if (e.target.value.trim()) next.stack_group = e.target.value.trim()
                    else delete next.stack_group
                    onChangeAttrs(next)
                  }}
                  className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>堆叠槽位号</span>
                <input
                  type="number"
                  min={1}
                  max={16}
                  value={editAttrs.stack_member_id !== undefined ? String(editAttrs.stack_member_id) : ''}
                  disabled={!canEdit}
                  placeholder="1"
                  onChange={(e) => {
                    const next = { ...editAttrs }
                    if (e.target.value) next.stack_member_id = Number(e.target.value)
                    else delete next.stack_member_id
                    onChangeAttrs(next)
                  }}
                  className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>堆叠角色</span>
                <select
                  value={String(editAttrs.stack_role ?? '')}
                  disabled={!canEdit}
                  onChange={(e) => {
                    const next = { ...editAttrs }
                    if (e.target.value) next.stack_role = e.target.value
                    else delete next.stack_role
                    onChangeAttrs(next)
                  }}
                  className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                  style={{ color: 'var(--text)' }}
                >
                  <option value="">独立单机</option>
                  <option value="master">主控框 (Master)</option>
                  <option value="standby">备控框 (Standby)</option>
                  <option value="member">扩展成员 (Member)</option>
                </select>
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>堆叠协议</span>
                <input
                  value={String(editAttrs.stack_protocol ?? '')}
                  disabled={!canEdit}
                  placeholder="Huawei CSS / iStack / IRF"
                  onChange={(e) => {
                    const next = { ...editAttrs }
                    if (e.target.value.trim()) next.stack_protocol = e.target.value.trim()
                    else delete next.stack_protocol
                    onChangeAttrs(next)
                  }}
                  className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                  style={{ color: 'var(--text)' }}
                />
              </label>
            </div>
          )}
        </div>
      )}

      <div className="dcim-card p-4 space-y-3">
        <button
          type="button"
          onClick={() => setCustomAttrsOpen((v) => !v)}
          className="w-full flex items-center justify-between text-left cursor-pointer"
        >
          <div className="font-semibold flex items-center gap-1.5">
            <ChevronRight size={13} className={`transition-transform ${customAttrsOpen ? 'rotate-90' : ''}`} />
            <span>自定义扩展属性</span>
          </div>
          <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
            {Object.keys(editAttrs).filter((k) => !['stack_group', 'stack_member_id', 'stack_role', 'stack_protocol'].includes(k)).length}{' '}
            项
          </span>
        </button>
        {customAttrsOpen && (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-1">
              {Object.entries(editAttrs)
                .filter(([k]) => !['stack_group', 'stack_member_id', 'stack_role', 'stack_protocol'].includes(k))
                .map(([k, v]) => (
                  <label key={k} className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>{k}</span>
                    <input
                      value={String(v ?? '')}
                      disabled={!canEdit}
                      onChange={(e) => onChangeAttrs({ ...editAttrs, [k]: e.target.value })}
                      className="w-full dcim-subcard px-2.5 py-2 disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                ))}
            </div>
            {canEdit && (
              <div className="dcim-subcard p-2.5 flex flex-wrap sm:flex-nowrap gap-2 items-center">
                <input
                  value={newAttrKey}
                  onChange={(e) => setNewAttrKey(e.target.value)}
                  placeholder="新增字段名（如 维保厂商）"
                  className="flex-1 dcim-card px-2 py-1.5"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  value={newAttrVal}
                  onChange={(e) => setNewAttrVal(e.target.value)}
                  placeholder="字段值"
                  className="flex-1 dcim-card px-2 py-1.5"
                  style={{ color: 'var(--text)' }}
                />
                <button
                  type="button"
                  onClick={() => {
                    if (!newAttrKey.trim()) return
                    onChangeAttrs({ ...editAttrs, [newAttrKey.trim()]: newAttrVal })
                    setNewAttrKey('')
                    setNewAttrVal('')
                  }}
                  className="sw-btn-ghost py-1.5 px-2.5 inline-flex items-center gap-1"
                >
                  <Plus size={12} />
                  <span>添加</span>
                </button>
              </div>
            )}
          </>
        )}
      </div>

      {canEdit && (
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          {confirmDelete ? (
            <div className="flex items-center gap-2">
              <button onClick={onDelete} className="sw-btn border-rose-500 text-rose-400">
                确认删除设备
              </button>
              <button onClick={() => onChangeConfirmDelete(false)} className="sw-btn-ghost">
                取消
              </button>
            </div>
          ) : (
            <button onClick={() => onChangeConfirmDelete(true)} className="sw-btn-ghost text-rose-400">
              下架删除设备
            </button>
          )}

          <div className="flex items-center gap-3">
            {saveMsg && (
              <span className="text-[11px]" style={{ color: saveMsg.includes('失败') ? '#f43f5e' : '#10b981' }}>
                {saveMsg}
              </span>
            )}
            <button disabled={isSaving} onClick={onSave} className="sw-btn">
              {isSaving ? '保存中...' : '保存修改'}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
