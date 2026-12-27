import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import type { Device } from '../../api/types'
import { StatusBadge } from '../ui/StatusBadge'

interface CablingTabProps {
  canWrite: boolean
  showAdd: boolean
  onAdded: () => void
  devices: Device[]
  onOpenDevice: (deviceId: string) => void
}

export function LedgerCablingTab({ canWrite, showAdd, onAdded, devices, onOpenDevice }: CablingTabProps) {
  const qc = useQueryClient()
  const { data: cablesData } = useQuery({ queryKey: ['cables'], queryFn: api.cables })
  const { data: patchData } = useQuery({ queryKey: ['patch-ports'], queryFn: api.patchPorts })
  const { data: powerData } = useQuery({ queryKey: ['power-redundancy'], queryFn: api.powerRedundancy })

  const [cbLabel, setCbLabel] = useState('')
  const [cbType, setCbType] = useState<'cat6a' | 'fiber_sm' | 'fiber_mm' | 'power_ac' | 'dac'>('fiber_sm')
  const [cbADev, setCbADev] = useState('')
  const [cbAPort, setCbAPort] = useState('25GE1/0/1')
  const [cbBDev, setCbBDev] = useState('')
  const [cbBPort, setCbBPort] = useState('Eth1/1')

  const [pfDevId, setPfDevId] = useState('')
  const [pfSlot, setPfSlot] = useState<'A' | 'B'>('A')
  const [pfUpsId, setPfUpsId] = useState<string>()
  const [pfPduId, setPfPduId] = useState<string>()
  const [pfBreaker, setPfBreaker] = useState<string>()
  const powerDevice = devices.find((device) => device.id === pfDevId) ?? devices[0]
  const roomId = powerDevice?.room_id ?? ''
  const room = useQuery({ queryKey: ['room-view', roomId], queryFn: () => api.roomView(roomId), enabled: Boolean(canWrite && showAdd && roomId) })
  const savedFeed = room.data?.power_feeds?.find((feed) => feed.device_id === powerDevice?.id && feed.feed_slot === pfSlot)
  const resetPowerForm = () => {
    setPfUpsId(undefined)
    setPfPduId(undefined)
    setPfBreaker(undefined)
  }

  const [showPatchCSV, setShowPatchCSV] = useState(false)
  const [patchCsvText, setPatchCsvText] = useState(
    'SH-2F-ODF01,Port-01,front,SH-2F-CORE-SW01:25GE1/0/1,FIB-2F-01\nSH-2F-ODF01,Port-01,rear,Carrier-CT-OLT-01,TRK-CT-01',
  )
  const [patchCsvRes, setPatchCsvRes] = useState<{ applied: number; warnings: string[] } | null>(null)

  const verifyCableMut = useMutation({
    mutationFn: (args: { id: string; verified: boolean }) => api.verifyCable(args.id, args.verified),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['cables'] }),
  })

  const addCableMut = useMutation({
    mutationFn: () =>
      api.createCable({
        label: cbLabel || `CBL-${Date.now().toString().slice(-4)}`,
        cable_type: cbType,
        a_device_id: cbADev || devices[0]?.id,
        a_port_name: cbAPort,
        b_device_id: cbBDev || devices[1]?.id || devices[0]?.id,
        b_port_name: cbBPort,
      }),
    onSuccess: () => {
      onAdded()
      setCbLabel('')
      void qc.invalidateQueries({ queryKey: ['cables'] })
    },
  })

  const upsertPowerMut = useMutation({
    mutationFn: () =>
      api.upsertPowerFeed({
        device_id: powerDevice.id,
        feed_slot: pfSlot,
        upstream_ups_id: pfUpsId === '' ? null : pfUpsId,
        upstream_pdu_id: pfPduId === '' ? null : pfPduId,
        circuit_breaker: pfBreaker,
      }),
    onSuccess: async () => {
      void qc.invalidateQueries({ queryKey: ['power-redundancy'] })
      await qc.invalidateQueries({ queryKey: ['room-view', roomId] })
      resetPowerForm()
    },
  })

  const importPatchMut = useMutation({
    mutationFn: () => api.importPatchPorts(patchCsvText),
    onSuccess: (res) => {
      setPatchCsvRes({ applied: res.applied, warnings: res.warnings ?? [] })
      void qc.invalidateQueries({ queryKey: ['patch-ports'] })
    },
  })

  return (
    <div className="space-y-5">
      {showAdd && canWrite && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4 text-xs">
          <div className="dcim-card p-4 space-y-3">
            <div className="font-semibold">新增物理跳线 / 光缆</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <input value={cbLabel} onChange={(e) => setCbLabel(e.target.value)} placeholder="线缆标签号（如 FIB-A01-01）" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
              <select value={cbType} onChange={(e) => setCbType(e.target.value as typeof cbType)} className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }}>
                <option value="fiber_sm">单模光纤 (fiber_sm)</option>
                <option value="fiber_mm">多模光纤 (fiber_mm)</option>
                <option value="cat6a">超六类网线 (cat6a)</option>
                <option value="dac">高速铜缆 (dac)</option>
                <option value="power_ac">交流电源线 (power_ac)</option>
              </select>
              <select value={cbADev || devices[0]?.id || ''} onChange={(e) => setCbADev(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                {devices.map((d) => (
                  <option key={d.id} value={d.id}>A端: {d.name}</option>
                ))}
              </select>
              <input value={cbAPort} onChange={(e) => setCbAPort(e.target.value)} placeholder="A端端口" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
              <select value={cbBDev || devices[1]?.id || devices[0]?.id || ''} onChange={(e) => setCbBDev(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                {devices.map((d) => (
                  <option key={d.id} value={d.id}>B端: {d.name}</option>
                ))}
              </select>
              <input value={cbBPort} onChange={(e) => setCbBPort(e.target.value)} placeholder="B端端口" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </div>
            <button disabled={addCableMut.isPending} onClick={() => addCableMut.mutate()} className="sw-btn">
              保存跳线记录
            </button>
          </div>

          <div className="dcim-card p-4 space-y-3">
            <div className="font-semibold">绑定 / 更新设备 A/B 供电链路</div>
            <div className="grid grid-cols-2 gap-2">
              <select disabled={upsertPowerMut.isPending} value={powerDevice?.id ?? ''} onChange={(e) => { setPfDevId(e.target.value); resetPowerForm() }} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                {devices.map((d) => (
                  <option key={d.id} value={d.id}>{d.name}</option>
                ))}
              </select>
              <select disabled={upsertPowerMut.isPending} value={pfSlot} onChange={(e) => { setPfSlot(e.target.value as 'A' | 'B'); resetPowerForm() }} className="dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }}>
                <option value="A">A 路电源</option>
                <option value="B">B 路电源</option>
              </select>
              <select disabled={upsertPowerMut.isPending} value={pfUpsId ?? savedFeed?.upstream_ups_id ?? ''} onChange={(e) => setPfUpsId(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                <option value="">不绑定 UPS</option>
                {devices.filter((d) => d.category === 'ups').map((u) => (
                  <option key={u.id} value={u.id}>{u.name}</option>
                ))}
              </select>
              <select disabled={upsertPowerMut.isPending} value={pfPduId ?? savedFeed?.upstream_pdu_id ?? ''} onChange={(e) => setPfPduId(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                <option value="">不绑定 PDU</option>
                {devices.filter((device) => device.category === 'pdu').map((device) => (
                  <option key={device.id} value={device.id}>{device.name}</option>
                ))}
              </select>
              <input disabled={upsertPowerMut.isPending} value={pfBreaker ?? savedFeed?.circuit_breaker ?? ''} onChange={(e) => setPfBreaker(e.target.value)} placeholder="空开回路编号" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </div>
            <button disabled={upsertPowerMut.isPending || !roomId || !room.isSuccess || (pfUpsId === undefined && pfPduId === undefined && pfBreaker === undefined)} onClick={() => upsertPowerMut.mutate()} className="sw-btn">
              保存供电关系
            </button>
          </div>
        </div>
      )}

      {/* A/B Power Redundancy Audit */}
      <div className="dcim-card p-3.5 sm:p-5 space-y-3">
        <h3 className="text-sm font-semibold">A/B 双路供电冗余核查</h3>
        <div className="md:hidden space-y-2 text-xs">
          {(powerData?.items ?? []).map((p) => (
            <div key={p.device_id} className="dcim-subcard p-3 space-y-2">
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <button onClick={() => onOpenDevice(p.device_id)} className="text-sky-400 hover:underline font-mono font-semibold cursor-pointer">
                  {p.device_name}
                </button>
                <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>{p.location_name}</span>
              </div>
              <div className="flex flex-wrap">
                <StatusBadge
                  status={p.status === 'redundant' ? 'online' : p.status === 'pseudo_redundant' ? 'critical' : 'warning'}
                  label={p.detail}
                  wrap
                />
              </div>
              <div className="grid grid-cols-2 gap-2 font-mono text-[11px] pt-1 border-t" style={{ borderColor: 'var(--border)', color: 'var(--text-2)' }}>
                <span>A路：{p.feed_a_ups || '-'}</span>
                <span>B路：{p.feed_b_ups || '-'}</span>
              </div>
            </div>
          ))}
        </div>
        <div className="hidden md:block overflow-x-auto">
          <table className="w-full text-xs text-left">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">职场</th>
                <th className="py-2 pr-3">设备</th>
                <th className="py-2 pr-3">A 路电源</th>
                <th className="py-2 pr-3">B 路电源</th>
                <th className="py-2">冗余结论</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: 'var(--border)' }}>
              {(powerData?.items ?? []).map((p) => (
                <tr key={p.device_id}>
                  <td className="py-2.5 pr-3">{p.location_name}</td>
                  <td className="py-2.5 pr-3">
                    <button onClick={() => onOpenDevice(p.device_id)} className="text-sky-400 hover:underline font-mono cursor-pointer">
                      {p.device_name}
                    </button>
                  </td>
                  <td className="py-2.5 pr-3 font-mono">{p.feed_a_ups || '-'}</td>
                  <td className="py-2.5 pr-3 font-mono">{p.feed_b_ups || '-'}</td>
                  <td className="py-2.5">
                    <StatusBadge
                      status={p.status === 'redundant' ? 'online' : p.status === 'pseudo_redundant' ? 'critical' : 'warning'}
                      label={p.detail}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* Physical Cables + Patch Panel Mapping */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="dcim-card p-3.5 sm:p-5 lg:col-span-7 space-y-3 min-w-0">
          <h3 className="text-sm font-semibold">跳线与光缆台账</h3>
          <div className="md:hidden space-y-2 text-xs font-mono">
            {(cablesData?.items ?? []).map((cb) => (
              <div key={cb.id} className="dcim-subcard p-3 space-y-1.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold" style={{ color: 'var(--text)' }}>{cb.label}</span>
                  <button
                    disabled={!canWrite}
                    onClick={() => verifyCableMut.mutate({ id: cb.id, verified: !cb.verified_in_field })}
                    className={`px-2 py-0.5 text-[11px] cursor-pointer border ${
                      cb.verified_in_field
                        ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-400'
                        : 'border-amber-500/40 bg-amber-500/15 text-amber-400'
                    }`}
                  >
                    {cb.verified_in_field ? '已核对' : '待核对'}
                  </button>
                </div>
                <div className="text-[11px]" style={{ color: 'var(--text-2)' }}>A：{cb.a_device_name} · {cb.a_port_name}</div>
                <div className="text-[11px]" style={{ color: 'var(--text-2)' }}>B：{cb.b_device_name} · {cb.b_port_name}</div>
              </div>
            ))}
          </div>
          <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-xs text-left">
              <thead>
                <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                  <th className="py-2 pr-3">标签号</th>
                  <th className="py-2 pr-3">A 端</th>
                  <th className="py-2 pr-3">B 端</th>
                  <th className="py-2">现场核对</th>
                </tr>
              </thead>
              <tbody className="divide-y font-mono" style={{ borderColor: 'var(--border)' }}>
                {(cablesData?.items ?? []).map((cb) => (
                  <tr key={cb.id}>
                    <td className="py-2.5 pr-3 font-medium" style={{ color: 'var(--text)' }}>{cb.label}</td>
                    <td className="py-2.5 pr-3">{cb.a_device_name} · {cb.a_port_name}</td>
                    <td className="py-2.5 pr-3">{cb.b_device_name} · {cb.b_port_name}</td>
                    <td className="py-2.5">
                      <button
                        disabled={!canWrite}
                        onClick={() => verifyCableMut.mutate({ id: cb.id, verified: !cb.verified_in_field })}
                        className={`px-2 py-0.5 text-[11px] cursor-pointer border ${
                          cb.verified_in_field
                            ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-400'
                            : 'border-amber-500/40 bg-amber-500/15 text-amber-400'
                        }`}
                      >
                        {cb.verified_in_field ? '已核对' : '待核对'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        <div className="dcim-card p-3.5 sm:p-5 lg:col-span-5 space-y-3 min-w-0">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-semibold">配线架前后端口映射</h3>
            {canWrite && (
              <button
                type="button"
                onClick={() => setShowPatchCSV((v) => !v)}
                className="dcim-btn-secondary px-2.5 py-1 text-xs cursor-pointer"
              >
                {showPatchCSV ? '收起导入' : '导入跳接 CSV'}
              </button>
            )}
          </div>
          {showPatchCSV && canWrite && (
            <div className="dcim-subcard p-3 space-y-2 text-xs">
              <textarea
                rows={3}
                value={patchCsvText}
                onChange={(e) => setPatchCsvText(e.target.value)}
                placeholder="设备名称,端口,front/rear,对端标签,线缆编号"
                className="w-full p-2 font-mono text-[11px] bg-black/40 border"
                style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
              />
              <div className="flex items-center justify-between gap-2">
                <span style={{ color: 'var(--text-3)' }}>
                  格式：设备名称, 端口, front/rear, 对端端口, 线缆号
                </span>
                <button
                  type="button"
                  disabled={importPatchMut.isPending}
                  onClick={() => importPatchMut.mutate()}
                  className="dcim-btn-primary px-3 py-1 text-xs cursor-pointer"
                >
                  {importPatchMut.isPending ? '导入中...' : '批量导入'}
                </button>
              </div>
              {patchCsvRes && (
                <div className="font-mono text-[11px] space-y-1">
                  <div className="text-emerald-400">已导入/更新 {patchCsvRes.applied} 条端口映射</div>
                  {(patchCsvRes.warnings ?? []).map((w, i) => (
                    <div key={i} className="text-amber-400">
                      {w}
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
          <div className="space-y-2 text-xs font-mono">
            {(patchData?.items ?? []).map((pp) => (
              <div key={pp.id} className="dcim-subcard px-3 py-2 flex items-center justify-between gap-2">
                <span>
                  {pp.device_name} · {pp.port_name} ({pp.face === 'front' ? '前' : '后'})
                </span>
                <span style={{ color: 'var(--text-2)' }}>→ {pp.peer_port_label}</span>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}

interface PrintersTabProps {
  showAdd: boolean
  onAdded: () => void
  rooms: Array<{ id: string; code: string; name: string }>
}

export function LedgerPrintersTab({ showAdd, onAdded, rooms }: PrintersTabProps) {
  const qc = useQueryClient()
  const { data: printersData } = useQuery({ queryKey: ['gov-printers'], queryFn: api.printers })

  const [locId, setLocId] = useState('')
  const [prtName, setPrtName] = useState('')
  const [prtModel, setPrtModel] = useState('')
  const [prtIP, setPrtIP] = useState('')

  const addPrinterMut = useMutation({
    mutationFn: () =>
      api.createPrinter({
        location_id: locId || rooms[0]?.id || '',
        name: prtName,
        model: prtModel,
        ip_address: prtIP,
        availability_pct: 100,
        status: 'online',
      }),
    onSuccess: () => {
      onAdded()
      setPrtName('')
      setPrtModel('')
      setPrtIP('')
      void qc.invalidateQueries({ queryKey: ['gov-printers'] })
    },
  })

  return (
    <div className="space-y-4">
      {showAdd && (
        <div className="dcim-card p-4 grid grid-cols-1 sm:grid-cols-5 gap-3 text-xs items-end">
          <select
            value={locId || rooms[0]?.id || ''}
            onChange={(e) => setLocId(e.target.value)}
            className="dcim-subcard px-2.5 py-2"
            style={{ color: 'var(--text)' }}
          >
            {rooms.map((r) => (
              <option key={r.id} value={r.id}>
                {r.code} · {r.name}
              </option>
            ))}
          </select>
          <input value={prtName} onChange={(e) => setPrtName(e.target.value)} placeholder="打印机名称" className="dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
          <input value={prtModel} onChange={(e) => setPrtModel(e.target.value)} placeholder="型号" className="dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
          <input value={prtIP} onChange={(e) => setPrtIP(e.target.value)} placeholder="IP 地址" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
          <button
            disabled={!prtName.trim() || addPrinterMut.isPending}
            onClick={() => addPrinterMut.mutate()}
            className="sw-btn py-2"
          >
            保存
          </button>
        </div>
      )}

      <div className="dcim-card p-3.5 sm:p-5">
        <div className="md:hidden space-y-2 text-xs">
          {(printersData?.items ?? []).map((pr) => (
            <div key={pr.id} className="dcim-subcard p-3 space-y-1.5">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="font-semibold truncate">{pr.name}</div>
                  <div className="text-[11px] font-mono truncate" style={{ color: 'var(--text-3)' }}>
                    {pr.location_name} · {pr.model} · {pr.ip_address}
                  </div>
                </div>
                <StatusBadge
                  status={pr.status === 'online' ? 'online' : pr.status === 'warning' ? 'warning' : 'critical'}
                  label={pr.status === 'online' ? '正常' : pr.status === 'warning' ? '频繁故障' : '离线'}
                />
              </div>
              <div className="font-mono text-[11px] flex flex-wrap gap-3 pt-1 border-t" style={{ borderColor: 'var(--border)', color: 'var(--text-2)' }}>
                <span>30天：{pr.fault_count_30d} 故障 / {pr.jam_count_30d} 卡纸</span>
                <span>可用率：{pr.availability_pct.toFixed(1)}%</span>
              </div>
            </div>
          ))}
        </div>

        <div className="hidden md:block overflow-x-auto">
          <table className="w-full text-xs text-left">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">职场</th>
                <th className="py-2 pr-3">设备名称 / 型号</th>
                <th className="py-2 pr-3">IP</th>
                <th className="py-2 pr-3">30天故障 / 卡纸</th>
                <th className="py-2 pr-3">可用率</th>
                <th className="py-2">状态</th>
              </tr>
            </thead>
            <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
              {(printersData?.items ?? []).map((pr) => (
                <tr key={pr.id}>
                  <td className="py-3 pr-3 font-sans">{pr.location_name}</td>
                  <td className="py-3 pr-3 font-sans">
                    <div className="font-semibold">{pr.name}</div>
                    <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                      {pr.model}
                    </div>
                  </td>
                  <td className="py-3 pr-3">{pr.ip_address}</td>
                  <td className="py-3 pr-3">
                    {pr.fault_count_30d} 次 / {pr.jam_count_30d} 卡纸
                  </td>
                  <td className="py-3 pr-3">{pr.availability_pct.toFixed(1)}%</td>
                  <td className="py-3">
                    <StatusBadge
                      status={pr.status === 'online' ? 'online' : pr.status === 'warning' ? 'warning' : 'critical'}
                      label={pr.status === 'online' ? '正常' : pr.status === 'warning' ? '频繁故障' : '离线'}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
