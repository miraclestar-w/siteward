import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { StatusBadge } from '../components/ui/StatusBadge'
import { DonutBreakdownChart, GroupedBarChart, HorizontalBarChart } from '../components/telemetry/GovernanceCharts'

interface Props {
  canWrite: boolean
  onOpenRoom: (roomId: string) => void
  onOpenDevice: (deviceId: string) => void
}

export function LedgerPage({ canWrite, onOpenRoom, onOpenDevice }: Props) {
  const qc = useQueryClient()
  const [tab, setTab] = useState<'circuits' | 'vendors' | 'zones' | 'cabling' | 'printers'>('circuits')
  const { data: circuitsData } = useQuery({ queryKey: ['gov-circuits'], queryFn: () => api.circuits() })
  const { data: peak95Data } = useQuery({ queryKey: ['gov-peak95'], queryFn: () => api.peak95Reports(), enabled: tab === 'circuits' })
  const { data: vendorsData } = useQuery({ queryKey: ['gov-vendors'], queryFn: api.vendors })
  const { data: zonesData } = useQuery({ queryKey: ['gov-zones'], queryFn: () => api.zones() })
  const { data: cablesData } = useQuery({ queryKey: ['cables'], queryFn: api.cables, enabled: tab === 'cabling' })
  const { data: patchData } = useQuery({ queryKey: ['patch-ports'], queryFn: api.patchPorts, enabled: tab === 'cabling' })
  const { data: powerData } = useQuery({ queryKey: ['power-redundancy'], queryFn: api.powerRedundancy, enabled: tab === 'cabling' })
  const { data: printersData } = useQuery({ queryKey: ['gov-printers'], queryFn: api.printers, enabled: tab === 'printers' })
  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree })
  const { data: devicesData } = useQuery({
    queryKey: ['devices-all'],
    queryFn: () => api.devices(),
    enabled: tab === 'cabling' || tab === 'zones',
  })

  // Quick Add Circuit / CSV Import / Vendor / Zone / Printer Forms
  const [showAdd, setShowAdd] = useState(false)
  const [showCSV, setShowCSV] = useState(false)
  const [csvText, setCsvText] = useState('ROOM-BJ-A3F,中国电信,BJA-CT-888,backup,500,active,2.1')
  const [csvRes, setCsvRes] = useState<{ applied: number; warnings?: string[] } | null>(null)
  const [showPatchCSV, setShowPatchCSV] = useState(false)
  const [patchCsvText, setPatchCsvText] = useState('BJ-A3F-ODF-01,LC-12,front,BJ-A3F-CORE01/10GE1/0/12,FBR-BJ-012')
  const [patchCsvRes, setPatchCsvRes] = useState<{ applied: number; warnings?: string[] } | null>(null)
  const [locId, setLocId] = useState('')
  const [carrier, setCarrier] = useState('中国联通')
  const [code, setCode] = useState('')
  const [role, setRole] = useState<'primary' | 'backup' | 'dedicated'>('backup')
  const [bw, setBw] = useState(500)

  const [vName, setVName] = useState('')
  const [vCode, setVCode] = useState('')
  const [vType, setVType] = useState<'carrier' | 'ups_power' | 'network_hw' | 'cabling' | 'access_security' | 'integrated'>('ups_power')
  const [vContact, setVContact] = useState('')
  const [vPhone, setVPhone] = useState('')
  const [vSla, setVSla] = useState(4)

  const [zName, setZName] = useState('')
  const [zWorkstations, setZWorkstations] = useState(60)
  const [zTargetMin, setZTargetMin] = useState(45)
  const [zActualMin, setZActualMin] = useState(45)

  const addCircuitMut = useMutation({
    mutationFn: () =>
      api.createCircuit({
        location_id: locId || locData?.rooms[0]?.id,
        carrier,
        circuit_code: code,
        role,
        bandwidth_mbps: bw,
        status: 'active',
      }),
    onSuccess: () => {
      setShowAdd(false)
      setCode('')
      void qc.invalidateQueries({ queryKey: ['gov-circuits'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
  })

  const importCsvMut = useMutation({
    mutationFn: () => api.importCircuitsCSV(csvText),
    onSuccess: (res) => {
      setCsvRes(res)
      void qc.invalidateQueries({ queryKey: ['gov-circuits'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
  })

  const importPatchMut = useMutation({
    mutationFn: () => api.importPatchPorts(patchCsvText),
    onSuccess: (res) => {
      setPatchCsvRes(res)
      void qc.invalidateQueries({ queryKey: ['patch-ports'] })
    },
  })

  const addVendorMut = useMutation({
    mutationFn: () =>
      api.createVendor({
        code: vCode || `VND-${Date.now().toString().slice(-4)}`,
        name: vName,
        service_type: vType,
        contact_name: vContact,
        contact_phone: vPhone,
        sla_hours: vSla,
      }),
    onSuccess: () => {
      setShowAdd(false)
      setVName('')
      setVCode('')
      setVContact('')
      setVPhone('')
      void qc.invalidateQueries({ queryKey: ['gov-vendors'] })
    },
  })

  const addZoneMut = useMutation({
    mutationFn: () =>
      api.createZone({
        location_id: locId || locData?.rooms[0]?.id,
        name: zName,
        workstation_count: zWorkstations,
        target_runtime_min: zTargetMin,
        actual_runtime_min: zActualMin,
      }),
    onSuccess: () => {
      setShowAdd(false)
      setZName('')
      void qc.invalidateQueries({ queryKey: ['gov-zones'] })
    },
  })

  const [prtName, setPrtName] = useState('')
  const [prtModel, setPrtModel] = useState('')
  const [prtIP, setPrtIP] = useState('')
  const addPrinterMut = useMutation({
    mutationFn: () =>
      api.createPrinter({
        location_id: locId || locData?.rooms[0]?.id || '',
        name: prtName,
        model: prtModel,
        ip_address: prtIP,
        availability_pct: 100,
        status: 'online',
      }),
    onSuccess: () => {
      setShowAdd(false)
      setPrtName('')
      setPrtModel('')
      setPrtIP('')
      void qc.invalidateQueries({ queryKey: ['gov-printers'] })
    },
  })

  const verifyCableMut = useMutation({
    mutationFn: (args: { id: string; verified: boolean }) => api.verifyCable(args.id, args.verified),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['cables'] }),
  })

  // Cable & A/B Power Feed creation state
  const [cbLabel, setCbLabel] = useState('')
  const [cbType, setCbType] = useState<'cat6a' | 'fiber_sm' | 'fiber_mm' | 'power_ac' | 'dac'>('fiber_sm')
  const [cbADev, setCbADev] = useState('')
  const [cbAPort, setCbAPort] = useState('25GE1/0/1')
  const [cbBDev, setCbBDev] = useState('')
  const [cbBPort, setCbBPort] = useState('Eth1/1')

  const [pfDevId, setPfDevId] = useState('')
  const [pfSlot, setPfSlot] = useState<'A' | 'B'>('A')
  const [pfUpsId, setPfUpsId] = useState('')
  const [pfBreaker, setPfBreaker] = useState('QF-A1')

  const addCableMut = useMutation({
    mutationFn: () =>
      api.createCable({
        label: cbLabel || `CBL-${Date.now().toString().slice(-4)}`,
        cable_type: cbType,
        a_device_id: cbADev || devicesData?.items[0]?.id,
        a_port_name: cbAPort,
        b_device_id: cbBDev || devicesData?.items[1]?.id || devicesData?.items[0]?.id,
        b_port_name: cbBPort,
      }),
    onSuccess: () => {
      setShowAdd(false)
      setCbLabel('')
      void qc.invalidateQueries({ queryKey: ['cables'] })
    },
  })

  const upsertPowerMut = useMutation({
    mutationFn: () =>
      api.upsertPowerFeed({
        device_id: pfDevId || devicesData?.items[0]?.id || '',
        feed_slot: pfSlot,
        upstream_ups_id: pfUpsId || undefined,
        circuit_breaker: pfBreaker,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['power-redundancy'] })
    },
  })

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-2.5">
        <div className="sw-scroll-tabs text-xs pb-0.5">
          {(
            [
              ['circuits', `专线与95峰值 (${circuitsData?.items.length ?? 0})`],
              ['vendors', `供应商与 SLA (${vendorsData?.items.length ?? 0})`],
              ['zones', `UPS 保障工位 (${zonesData?.items.length ?? 0})`],
              ['cabling', '线缆与双路供电'],
              ['printers', '办公打印机'],
            ] as const
          ).map(([k, label]) => (
            <button key={k} onClick={() => setTab(k)} className={`sw-tab ${tab === k ? 'sw-tab-active' : ''}`}>
              {label}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <button onClick={() => onOpenRoom(locData?.rooms[0]?.id || '')} className="sw-btn-ghost">
            机房与设备 →
          </button>
          {canWrite && tab === 'circuits' && (
            <>
              <label className="sw-btn-ghost cursor-pointer">
                导入 Excel (.xlsx)
                <input
                  type="file"
                  accept=".xlsx"
                  className="hidden"
                  onChange={async (e) => {
                    const f = e.target.files?.[0]
                    if (!f) return
                    try {
                      const res = await api.importExcelFile(f)
                      setCsvRes(res)
                      setShowCSV(true)
                      void qc.invalidateQueries({ queryKey: ['gov-circuits'] })
                      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
                    } catch (err) {
                      setCsvRes({ applied: 0, warnings: [err instanceof Error ? err.message : '导入失败'] })
                      setShowCSV(true)
                    } finally {
                      e.target.value = ''
                    }
                  }}
                />
              </label>
              <button
                onClick={() => {
                  setShowCSV(!showCSV)
                  setShowAdd(false)
                }}
                className="sw-btn-ghost"
              >
                导入 CSV
              </button>
            </>
          )}
          {canWrite && (
            <button
              onClick={() => {
                setShowAdd(!showAdd)
                setShowCSV(false)
              }}
              className="sw-btn"
            >
              {tab === 'circuits'
                ? '+ 新增专线'
                : tab === 'vendors'
                  ? '+ 新增供应商'
                  : tab === 'printers'
                    ? '+ 新增打印机'
                    : tab === 'cabling'
                      ? '+ 新增跳线 / 双路绑定'
                      : '+ 新增保障区域'}
            </button>
          )}
        </div>
      </div>

      {showCSV && tab === 'circuits' && (
        <div className="dcim-card p-4 space-y-3 text-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="font-semibold">批量导入专线与切换实测（CSV）</span>
            <label className="sw-btn-ghost cursor-pointer">
              选择 CSV 文件
              <input
                type="file"
                accept=".csv,.txt"
                className="hidden"
                onChange={async (e) => {
                  const f = e.target.files?.[0]
                  if (f) setCsvText(await f.text())
                }}
              />
            </label>
          </div>
          <textarea
            rows={4}
            value={csvText}
            onChange={(e) => setCsvText(e.target.value)}
            placeholder="职场编码,运营商,专线号,主备(primary/backup),带宽(Mbps),状态(active/degraded/down),切换耗时(秒)"
            className="w-full dcim-subcard p-2.5 font-mono"
            style={{ color: 'var(--text)' }}
          />
          <div className="flex items-center justify-between gap-3">
            <span className="font-mono" style={{ color: 'var(--text-3)' }}>
              {csvRes
                ? `已导入/更新 ${csvRes.applied} 条${csvRes.warnings?.length ? ` · 提示：${csvRes.warnings.join('；')}` : ''}`
                : '格式：职场编码,运营商,专线号,主备,带宽,状态,切换秒数'}
            </span>
            <button
              disabled={!csvText.trim() || importCsvMut.isPending}
              onClick={() => importCsvMut.mutate()}
              className="sw-btn px-4"
            >
              确认导入
            </button>
          </div>
        </div>
      )}

      {showAdd && tab === 'vendors' && (
        <div className="dcim-card p-4 grid grid-cols-1 sm:grid-cols-6 gap-3 text-xs items-end">
          <label className="space-y-1 sm:col-span-2">
            <span style={{ color: 'var(--text-3)' }}>供应商名称</span>
            <input value={vName} onChange={(e) => setVName(e.target.value)} className="w-full dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>编码 / 服务类型</span>
            <div className="flex gap-1.5">
              <input value={vCode} onChange={(e) => setVCode(e.target.value)} placeholder="编码" className="w-20 dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
              <select value={vType} onChange={(e) => setVType(e.target.value as typeof vType)} className="flex-1 dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                <option value="ups_power">UPS 维保</option>
                <option value="carrier">运营商</option>
                <option value="network_hw">网络硬件</option>
                <option value="cabling">综合布线</option>
                <option value="access_security">门禁安防</option>
                <option value="integrated">弱电总包</option>
              </select>
            </div>
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>接口人</span>
            <input value={vContact} onChange={(e) => setVContact(e.target.value)} className="w-full dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>电话 / SLA(h)</span>
            <div className="flex gap-1.5">
              <input value={vPhone} onChange={(e) => setVPhone(e.target.value)} className="flex-1 dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
              <input type="number" value={vSla} onChange={(e) => setVSla(Number(e.target.value))} className="w-16 dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </div>
          </label>
          <button
            disabled={!vName.trim() || addVendorMut.isPending}
            onClick={() => addVendorMut.mutate()}
            className="sw-btn py-2"
          >
            保存
          </button>
        </div>
      )}

      {showAdd && tab === 'zones' && (
        <div className="dcim-card p-4 grid grid-cols-1 sm:grid-cols-6 gap-3 text-xs items-end">
          <label className="space-y-1 sm:col-span-2">
            <span style={{ color: 'var(--text-3)' }}>所属职场</span>
            <select
              value={locId || locData?.rooms[0]?.id || ''}
              onChange={(e) => setLocId(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2"
              style={{ color: 'var(--text)' }}
            >
              {(locData?.rooms ?? []).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code} · {r.name}
                </option>
              ))}
            </select>
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>保障区域</span>
            <input value={zName} onChange={(e) => setZName(e.target.value)} placeholder="如 3F 交易区" className="w-full dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>覆盖工位数</span>
            <input type="number" value={zWorkstations} onChange={(e) => setZWorkstations(Number(e.target.value))} className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>目标 / 实测(分)</span>
            <div className="flex gap-1.5">
              <input type="number" value={zTargetMin} onChange={(e) => setZTargetMin(Number(e.target.value))} className="w-1/2 dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
              <input type="number" value={zActualMin} onChange={(e) => setZActualMin(Number(e.target.value))} className="w-1/2 dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </div>
          </label>
          <button
            disabled={!zName.trim() || addZoneMut.isPending}
            onClick={() => addZoneMut.mutate()}
            className="sw-btn py-2"
          >
            保存
          </button>
        </div>
      )}

      {showAdd && tab === 'circuits' && (
        <div className="dcim-card p-4 grid grid-cols-1 sm:grid-cols-6 gap-3 text-xs items-end">
          <label className="space-y-1 sm:col-span-2">
            <span style={{ color: 'var(--text-3)' }}>所属职场</span>
            <select
              value={locId || locData?.rooms[0]?.id || ''}
              onChange={(e) => setLocId(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-2"
              style={{ color: 'var(--text)' }}
            >
              {(locData?.rooms ?? []).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code} · {r.name}
                </option>
              ))}
            </select>
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>运营商</span>
            <input value={carrier} onChange={(e) => setCarrier(e.target.value)} className="w-full dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>专线号</span>
            <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="如 BJB-CU-002" className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
          </label>
          <label className="space-y-1">
            <span style={{ color: 'var(--text-3)' }}>角色 / 带宽(M)</span>
            <div className="flex gap-1.5">
              <select value={role} onChange={(e) => setRole(e.target.value as 'primary' | 'backup' | 'dedicated')} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                <option value="primary">主线</option>
                <option value="backup">备线</option>
                <option value="dedicated">专线</option>
              </select>
              <input type="number" value={bw} onChange={(e) => setBw(Number(e.target.value))} className="w-20 dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </div>
          </label>
          <button
            disabled={!code || addCircuitMut.isPending}
            onClick={() => addCircuitMut.mutate()}
            className="sw-btn py-2"
          >
            保存专线
          </button>
        </div>
      )}

      {tab === 'circuits' && (
        <div className="space-y-4">
          {(() => {
            const items = circuitsData?.items ?? []
            const carrierBw = new Map<string, number>()
            let tested = 0
            let untested = 0
            items.forEach((c) => {
              carrierBw.set(c.carrier, (carrierBw.get(c.carrier) || 0) + c.bandwidth_mbps)
              if (c.last_failover_sec && c.last_failover_sec > 0) tested++
              else untested++
            })
            const palette = ['#6366f1', '#38bdf8', '#10b981', '#f59e0b', '#a855f7']
            const bwBars = Array.from(carrierBw.entries()).map(([name, val], idx) => ({
              label: name,
              value: val,
              color: palette[idx % palette.length],
            }))
            return (
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
                <div className="dcim-card p-5 lg:col-span-7">
                  <h3 className="text-sm font-semibold mb-2">运营商总带宽分布 (Mbps)</h3>
                  <HorizontalBarChart items={bwBars} unit="M" height={190} />
                </div>
                <div className="dcim-card p-5 lg:col-span-5">
                  <h3 className="text-sm font-semibold mb-2">主备切换实测覆盖</h3>
                  <DonutBreakdownChart
                    height={190}
                    centerValue={items.length}
                    centerLabel="专线总数"
                    slices={[
                      { name: '已实测切换', value: tested, color: '#10b981' },
                      { name: '待实测', value: untested, color: '#f59e0b' },
                    ]}
                  />
                </div>
              </div>
            )
          })()}

          <div className="dcim-card p-3.5 sm:p-5">
            {/* Mobile Circuit Cards */}
            <div className="md:hidden space-y-2.5 text-xs">
              {(circuitsData?.items ?? []).map((c) => (
                <div key={c.id} className="dcim-subcard p-3 space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="font-semibold truncate">{c.location_name} · {c.carrier}</div>
                      <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                        {c.circuit_code} · {c.role.toUpperCase()} · {c.bandwidth_mbps} Mbps
                      </div>
                    </div>
                    <StatusBadge status={c.status === 'active' ? 'online' : 'warning'} label={c.status} />
                  </div>
                  <div className="grid grid-cols-2 gap-1.5 text-[11px] font-mono pt-1.5 border-t" style={{ borderColor: 'var(--border)' }}>
                    <div className={c.last_failover_sec && c.last_failover_sec > 0 ? 'text-emerald-500' : 'text-amber-500'}>
                      切换：{c.last_failover_sec && c.last_failover_sec > 0 ? `${c.last_failover_sec.toFixed(1)} 秒` : '未实测'}
                    </div>
                    <div style={{ color: 'var(--text-3)' }}>到期：{c.contract_expire || '-'}</div>
                    {c.gateway_device_id && (
                      <div className="col-span-2 truncate">
                        <button onClick={() => onOpenDevice(c.gateway_device_id!)} className="text-sky-400 hover:underline cursor-pointer">
                          {c.gateway_device_name} · {c.gateway_interface} →
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>

            <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-xs text-left">
              <thead>
                <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                  <th className="py-2 pr-3">职场</th>
                  <th className="py-2 pr-3">运营商 / 专线号</th>
                <th className="py-2 pr-3">主备 / 带宽</th>
                <th className="py-2 pr-3">接入设备与端口</th>
                <th className="py-2 pr-3">上次切换耗时</th>
                <th className="py-2 pr-3">合同到期</th>
                <th className="py-2">状态</th>
              </tr>
            </thead>
            <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
              {(circuitsData?.items ?? []).map((c) => (
                <tr key={c.id}>
                  <td className="py-3 pr-3 font-sans font-medium">{c.location_name}</td>
                  <td className="py-3 pr-3">
                    <div className="font-sans font-semibold">{c.carrier}</div>
                    <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                      {c.circuit_code}
                    </div>
                  </td>
                  <td className="py-3 pr-3">
                    <span className="px-1.5 py-0.5 dcim-subcard mr-1.5">{c.role.toUpperCase()}</span>
                    {c.bandwidth_mbps} Mbps
                  </td>
                  <td className="py-3 pr-3">
                    {c.gateway_device_id ? (
                      <button onClick={() => onOpenDevice(c.gateway_device_id!)} className="text-sky-400 hover:underline cursor-pointer">
                        {c.gateway_device_name} · {c.gateway_interface}
                      </button>
                    ) : (
                      '-'
                    )}
                  </td>
                  <td className="py-3 pr-3">
                    {c.last_failover_sec && c.last_failover_sec > 0 ? (
                      <span className="text-emerald-500">{c.last_failover_sec.toFixed(1)} 秒</span>
                    ) : (
                      <span className="text-amber-500">未实测</span>
                    )}
                  </td>
                  <td className="py-3 pr-3">{c.contract_expire || '-'}</td>
                  <td className="py-3">
                    <StatusBadge status={c.status === 'active' ? 'online' : 'warning'} label={c.status} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          </div>
          </div>

          {/* 95th Percentile Bandwidth Billing Verification */}
          {(peak95Data?.items.length ?? 0) > 0 && (
            <div className="dcim-card p-3.5 sm:p-5 space-y-3">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-semibold">本月 95 消峰计费核算</h3>
                <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                  {peak95Data?.items[0]?.month}
                </span>
              </div>
              <div className="md:hidden space-y-2 text-xs font-mono">
                {(peak95Data?.items ?? []).map((p) => (
                  <div key={p.id} className="dcim-subcard p-3 space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-semibold" style={{ color: 'var(--text)' }}>{p.circuit_code}</span>
                      <span className={p.utilization_pct >= 80 ? 'text-rose-500 font-semibold' : 'text-emerald-500'}>
                        {p.utilization_pct.toFixed(1)}%
                      </span>
                    </div>
                    <div className="font-sans text-[11px]" style={{ color: 'var(--text-3)' }}>
                      {p.location_name} · {p.carrier}
                    </div>
                    <div className="flex flex-wrap gap-3 text-[11px]">
                      <span>签约 {p.committed_mbps}M</span>
                      <span>峰值 {p.raw_peak_mbps.toFixed(1)}M</span>
                      <span className="font-semibold">95值 {p.peak95_mbps.toFixed(1)}M</span>
                    </div>
                  </div>
                ))}
              </div>
              <div className="hidden md:block overflow-x-auto">
              <table className="w-full text-xs text-left">
                <thead>
                  <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                    <th className="py-2 pr-3">专线号</th>
                    <th className="py-2 pr-3">职场 / 运营商</th>
                    <th className="py-2 pr-3">签约带宽</th>
                    <th className="py-2 pr-3">原始峰值 (消峰前)</th>
                    <th className="py-2 pr-3">95 峰值 (消峰后)</th>
                    <th className="py-2">95 利用率</th>
                  </tr>
                </thead>
                <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
                  {(peak95Data?.items ?? []).map((p) => (
                    <tr key={p.id}>
                      <td className="py-2.5 pr-3 font-medium" style={{ color: 'var(--text)' }}>{p.circuit_code}</td>
                      <td className="py-2.5 pr-3 font-sans">
                        {p.location_name} · {p.carrier}
                      </td>
                      <td className="py-2.5 pr-3">{p.committed_mbps} Mbps</td>
                      <td className="py-2.5 pr-3">{p.raw_peak_mbps.toFixed(1)} Mbps</td>
                      <td className="py-2.5 pr-3 font-semibold">{p.peak95_mbps.toFixed(1)} Mbps</td>
                      <td className="py-2.5">
                        <span className={p.utilization_pct >= 80 ? 'text-rose-500 font-semibold' : 'text-emerald-500'}>
                          {p.utilization_pct.toFixed(1)}%
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              </div>
            </div>
          )}
        </div>
      )}

      {tab === 'vendors' && (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {(vendorsData?.items ?? []).map((v) => (
            <div key={v.id} className="dcim-card p-5 space-y-2.5 text-xs">
              <div className="flex items-center justify-between">
                <span className="px-2 py-0.5 font-mono text-[11px] dcim-subcard" style={{ color: 'var(--text-2)' }}>{v.service_type}</span>
                <span className="font-mono" style={{ color: 'var(--text-3)' }}>
                  SLA {v.sla_hours}h
                </span>
              </div>
              <div className="text-sm font-semibold">{v.name}</div>
              <div className="font-mono pt-2 border-t flex justify-between" style={{ borderColor: 'var(--border)', color: 'var(--text-2)' }}>
                <span>接口人：{v.contact_name}</span>
                <span>{v.contact_phone}</span>
              </div>
            </div>
          ))}
        </div>
      )}

      {tab === 'zones' && (
        <div className="space-y-4">
          {(() => {
            const zItems = zonesData?.items ?? []
            return (
              <div className="dcim-card p-5">
                <div className="flex items-center justify-between mb-2">
                  <h3 className="text-sm font-semibold">各职场 UPS 目标续航 vs 实测续航对比 (分钟)</h3>
                  <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                    实测低于目标值将触发整改项
                  </span>
                </div>
                <GroupedBarChart
                  height={210}
                  unit="m"
                  categories={zItems.map((z) => `${z.location_name}·${z.name}`)}
                  series={[
                    { name: '目标续航', color: '#6366f1', values: zItems.map((z) => z.target_runtime_min) },
                    { name: '实测续航', color: '#10b981', values: zItems.map((z) => z.actual_runtime_min ?? 0) },
                  ]}
                />
              </div>
            )
          })()}

          <div className="dcim-card p-3.5 sm:p-5">
            <div className="md:hidden space-y-2 text-xs">
              {(zonesData?.items ?? []).map((z) => {
                const ok = z.actual_runtime_min === undefined || z.actual_runtime_min >= z.target_runtime_min
                return (
                  <div key={z.id} className="dcim-subcard p-3 space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-semibold">{z.location_name} · {z.name}</span>
                      <StatusBadge status={ok ? 'online' : 'critical'} label={ok ? '达标' : '续航不足'} />
                    </div>
                    <div className="font-mono text-[11px] flex flex-wrap gap-3" style={{ color: 'var(--text-2)' }}>
                      <span>{z.workstation_count} 工位</span>
                      <span>目标 {z.target_runtime_min}m / 实测 {z.actual_runtime_min ?? '-'}m</span>
                    </div>
                    {z.ups_device_id && (
                      <button onClick={() => onOpenDevice(z.ups_device_id!)} className="text-sky-400 text-[11px] font-mono hover:underline cursor-pointer">
                        {z.ups_device_name} →
                      </button>
                    )}
                  </div>
                )
              })}
            </div>
            <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-xs text-left">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">职场</th>
                <th className="py-2 pr-3">保障区域</th>
                <th className="py-2 pr-3">覆盖工位数</th>
                <th className="py-2 pr-3">绑定 UPS 设备</th>
                <th className="py-2 pr-3">目标续航 / 实测续航</th>
                <th className="py-2">达标状态</th>
              </tr>
            </thead>
            <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
              {(zonesData?.items ?? []).map((z) => {
                const ok = z.actual_runtime_min === undefined || z.actual_runtime_min >= z.target_runtime_min
                return (
                  <tr key={z.id}>
                    <td className="py-3 pr-3 font-sans font-medium">{z.location_name}</td>
                    <td className="py-3 pr-3 font-sans">{z.name}</td>
                    <td className="py-3 pr-3">{z.workstation_count} 工位</td>
                    <td className="py-3 pr-3">
                      {z.ups_device_id ? (
                        <button onClick={() => onOpenDevice(z.ups_device_id!)} className="text-sky-400 hover:underline cursor-pointer">
                          {z.ups_device_name} →
                        </button>
                      ) : (
                        '-'
                      )}
                    </td>
                    <td className="py-3 pr-3">
                      {z.target_runtime_min} min / <strong>{z.actual_runtime_min ?? '-'} min</strong>
                    </td>
                    <td className="py-3">
                      <StatusBadge status={ok ? 'online' : 'critical'} label={ok ? '达标' : '续航不足'} />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          </div>
          </div>
        </div>
      )}

      {tab === 'cabling' && (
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
                  <select value={cbADev || devicesData?.items[0]?.id || ''} onChange={(e) => setCbADev(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                    {(devicesData?.items ?? []).map((d) => (
                      <option key={d.id} value={d.id}>A端: {d.name}</option>
                    ))}
                  </select>
                  <input value={cbAPort} onChange={(e) => setCbAPort(e.target.value)} placeholder="A端端口" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
                  <select value={cbBDev || devicesData?.items[1]?.id || devicesData?.items[0]?.id || ''} onChange={(e) => setCbBDev(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                    {(devicesData?.items ?? []).map((d) => (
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
                  <select value={pfDevId || devicesData?.items[0]?.id || ''} onChange={(e) => setPfDevId(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                    {(devicesData?.items ?? []).map((d) => (
                      <option key={d.id} value={d.id}>{d.name}</option>
                    ))}
                  </select>
                  <select value={pfSlot} onChange={(e) => setPfSlot(e.target.value as 'A' | 'B')} className="dcim-subcard px-2 py-2 font-mono" style={{ color: 'var(--text)' }}>
                    <option value="A">A 路电源</option>
                    <option value="B">B 路电源</option>
                  </select>
                  <select value={pfUpsId} onChange={(e) => setPfUpsId(e.target.value)} className="dcim-subcard px-2 py-2" style={{ color: 'var(--text)' }}>
                    <option value="">选择上级 UPS...</option>
                    {(devicesData?.items ?? []).filter((d) => d.category === 'ups').map((u) => (
                      <option key={u.id} value={u.id}>{u.name}</option>
                    ))}
                  </select>
                  <input value={pfBreaker} onChange={(e) => setPfBreaker(e.target.value)} placeholder="空开回路编号" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
                </div>
                <button disabled={upsertPowerMut.isPending} onClick={() => upsertPowerMut.mutate()} className="sw-btn">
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
                      <td className="py-2.5 pr-3">
                        {cb.a_device_name} · {cb.a_port_name}
                      </td>
                      <td className="py-2.5 pr-3">
                        {cb.b_device_name} · {cb.b_port_name}
                      </td>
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
      )}

      {tab === 'printers' && (
        <div className="space-y-4">
          {showAdd && (
            <div className="dcim-card p-4 grid grid-cols-1 sm:grid-cols-5 gap-3 text-xs items-end">
              <select
                value={locId || locData?.rooms[0]?.id || ''}
                onChange={(e) => setLocId(e.target.value)}
                className="dcim-subcard px-2.5 py-2"
                style={{ color: 'var(--text)' }}
              >
                {(locData?.rooms ?? []).map((r) => (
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
            {/* Mobile Printer Cards */}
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
                      <StatusBadge status={pr.status === 'online' ? 'online' : pr.status === 'warning' ? 'warning' : 'critical'} label={pr.status === 'online' ? '正常' : pr.status === 'warning' ? '频繁故障' : '离线'} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
