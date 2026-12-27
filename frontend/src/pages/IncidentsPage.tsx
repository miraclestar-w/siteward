import { downloadBlob } from '../lib/download'
import { shanghaiMonth } from '../lib/shanghaiMonth'
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, Printer, Search } from 'lucide-react'
import { api } from '../api/client'
import { StatusBadge } from '../components/ui/StatusBadge'
import { DonutBreakdownChart, HorizontalBarChart } from '../components/telemetry/GovernanceCharts'

interface Props {
  canWrite: boolean
  onOpenDevice: (deviceId: string) => void
}

export function IncidentsPage({ canWrite, onOpenDevice }: Props) {
  const qc = useQueryClient()
  const [carrier, setCarrier] = useState('')
  const [model, setModel] = useState('')
  const [category, setCategory] = useState('')
  const [showReport, setShowReport] = useState(false)
  const [showCreate, setShowCreate] = useState(false)

  const [newLocCode, setNewLocCode] = useState('BJ-A-MDF')
  const [newSource, setNewSource] = useState('人工登记')
  const [newTitle, setNewTitle] = useState('')
  const [newSev, setNewSev] = useState('p2')
  const [newCat, setNewCat] = useState('circuit_outage')
  const [newCarrier, setNewCarrier] = useState('')
  const [newModel, setNewModel] = useState('')
  const [newDownMin, setNewDownMin] = useState(15)
  const [newWorkstations, setNewWorkstations] = useState(40)
  const [newRootCause, setNewRootCause] = useState('')
  const [newAction, setNewAction] = useState('')

  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree })
  const { data: durData } = useQuery({ queryKey: ['gov-monthly-durations'], queryFn: () => api.monthlyDurations() })
  const { data: ispData } = useQuery({ queryKey: ['gov-isp-summaries'], queryFn: api.ispSummaries })
  const { data: syncData } = useQuery({ queryKey: ['gov-sync-jobs'], queryFn: api.syncJobs })
  const { data: incData } = useQuery({
    queryKey: ['gov-incidents', category, carrier, model],
    queryFn: () => api.incidents({ category, carrier, device_model: model }),
  })

  const createIncMut = useMutation({
    mutationFn: () =>
      api.ingestExternalIncident({
        source: newSource,
        location_code: newLocCode,
        title: newTitle,
        severity: newSev,
        category: newCat,
        carrier: newCarrier,
        device_model: newModel,
        downtime_minutes: newDownMin,
        affected_workstations: newWorkstations,
        root_cause: newRootCause,
        action_items: newAction,
      }),
    onSuccess: () => {
      setShowCreate(false)
      setNewTitle('')
      setNewRootCause('')
      setNewAction('')
      void qc.invalidateQueries({ queryKey: ['gov-incidents'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
  })

  const [promotedMap, setPromotedMap] = useState<Record<string, string>>({})

  const promoteMut = useMutation({
    mutationFn: (incidentId: string) => api.promoteIncidentToQA(incidentId),
    onSuccess: (qa, incidentId) => {
      setPromotedMap((prev) => ({ ...prev, [incidentId]: qa.code }))
      void qc.invalidateQueries({ queryKey: ['gov-wiki-overview'] })
    },
  })

  const [reportMonth, setReportMonth] = useState(() => shanghaiMonth())
  const [selectedSnapshotId, setSelectedSnapshotId] = useState('')

  const { data: report } = useQuery({
    queryKey: ['gov-monthly-report', reportMonth],
    queryFn: () => api.monthlyReport(reportMonth),
    enabled: showReport,
  })

  const { data: snapData, refetch: refetchSnaps } = useQuery({
    queryKey: ['gov-monthly-snapshots'],
    queryFn: api.monthlyReportSnapshots,
    enabled: showReport,
  })

  const selectedSnapshot = snapData?.items.find((item) => item.id === selectedSnapshotId)
  const selectedSnapshotMd = selectedSnapshot?.markdown ?? ''

  const archiveMut = useMutation({
    mutationFn: () => api.archiveMonthlyReport(reportMonth),
    onSuccess: (snap) => {
      setSelectedSnapshotId(snap.id)
      void refetchSnaps()
    },
  })

  const downloadMarkdown = () => {
    if (selectedSnapshot) { downloadBlob(selectedSnapshot.markdown, `${selectedSnapshot.month}-v${selectedSnapshot.version}.md`, 'text/markdown;charset=utf-8'); return }
    window.open(`/api/v1/governance/reports/monthly?month=${encodeURIComponent(reportMonth)}&format=markdown`, '_blank')
  }

  const exportPrintPDF = () => {
    if (selectedSnapshot) { const view = window.open('', '_blank'); if (!view) return; view.document.title = selectedSnapshot.title; view.document.body.textContent = selectedSnapshot.markdown; view.document.body.style.whiteSpace = 'pre-wrap'; view.print(); return }
    window.open(`/api/v1/governance/reports/monthly?month=${encodeURIComponent(reportMonth)}&format=pdf`, '_blank')
  }

  return (
    <div className="space-y-5">
      {/* Cross-Workplace Similar-Cause Search + Monthly Report Export */}
      <div className="dcim-card p-4 sm:p-5 space-y-4">
        <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-3">
          <h2 className="text-sm font-semibold">故障复盘与月报</h2>
          <div className="flex items-center gap-2 text-xs flex-wrap w-full sm:w-auto">
            <input
              type="month"
              aria-label="月报月份"
              value={selectedSnapshot?.month ?? reportMonth}
              onChange={(e) => {
                { setReportMonth(e.target.value); setSelectedSnapshotId('') }
                setSelectedSnapshotId('')
              }}
              className="dcim-subcard px-2.5 py-1.5 font-mono text-xs"
              style={{ color: 'var(--text)' }}
            />
            {canWrite && (
              <button onClick={() => setShowCreate(!showCreate)} className="sw-btn-ghost">
                + 登记故障 / 导入外部告警
              </button>
            )}
            <button onClick={() => setShowReport(!showReport)} className="sw-btn-ghost">
              {showReport ? '收起月报' : '预览月报'}
            </button>
            <button onClick={downloadMarkdown} className="sw-btn-ghost">
              <Download size={14} />
              <span>导出 MD</span>
            </button>
            <a
              href={selectedSnapshot ? undefined : api.monthlyEvidenceBundleUrl(reportMonth)}
              aria-disabled={Boolean(selectedSnapshot)}
              title={selectedSnapshot ? '历史快照仅含已归档正文，不提供实时证据包' : undefined}
              download
              className="sw-btn-ghost inline-flex items-center gap-1"
            >
              <Download size={14} />
              <span>合规证据包 ZIP</span>
            </a>
            <button onClick={exportPrintPDF} className="sw-btn">
              <Printer size={14} />
              <span>导出月报 PDF</span>
            </button>
          </div>
        </div>

        {showCreate && canWrite && (
          <div className="dcim-subcard p-4 space-y-3 text-xs">
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
              <select value={newLocCode} onChange={(e) => setNewLocCode(e.target.value)} className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }}>
                {(locData?.rooms ?? []).map((r) => (
                  <option key={r.id} value={r.code}>
                    {r.code} · {r.name}
                  </option>
                ))}
              </select>
              <select value={newSource} onChange={(e) => setNewSource(e.target.value)} className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }}>
                <option value="人工登记">来源：人工登记</option>
                <option value="Zabbix">来源：Zabbix 告警导入</option>
                <option value="运营商通告">来源：运营商通告</option>
              </select>
              <select value={newCat} onChange={(e) => setNewCat(e.target.value)} className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }}>
                <option value="circuit_outage">专线/网络</option>
                <option value="ups_power">UPS / 供电</option>
                <option value="switch_hw">交换机硬件</option>
                <option value="access_control">门禁安防</option>
                <option value="cabling">综合布线</option>
              </select>
              <select value={newSev} onChange={(e) => setNewSev(e.target.value)} className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }}>
                <option value="p1">P1 严重中断</option>
                <option value="p2">P2 局部中断</option>
                <option value="p3">P3 降级/抖动</option>
              </select>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
              <input value={newTitle} onChange={(e) => setNewTitle(e.target.value)} placeholder="故障标题" className="sm:col-span-2 dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }} />
              <input value={newCarrier} onChange={(e) => setNewCarrier(e.target.value)} placeholder="关联运营商" className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }} />
              <input value={newModel} onChange={(e) => setNewModel(e.target.value)} placeholder="关联设备型号" className="dcim-card px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
              <input value={newRootCause} onChange={(e) => setNewRootCause(e.target.value)} placeholder="根因分析" className="sm:col-span-2 dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }} />
              <input value={newAction} onChange={(e) => setNewAction(e.target.value)} placeholder="改进措施" className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }} />
              <div className="flex gap-1.5">
                <input type="number" value={newDownMin} onChange={(e) => setNewDownMin(Number(e.target.value))} title="中断分钟" className="w-1/2 dcim-card px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
                <input type="number" value={newWorkstations} onChange={(e) => setNewWorkstations(Number(e.target.value))} title="影响工位" className="w-1/2 dcim-card px-2 py-2 font-mono" style={{ color: 'var(--text)' }} />
              </div>
            </div>
            <div className="flex justify-end">
              <button disabled={!newTitle.trim() || createIncMut.isPending} onClick={() => createIncMut.mutate()} className="sw-btn px-4">
                保存故障记录
              </button>
            </div>
          </div>
        )}

        {/* Cross-Workplace Filter Bar */}
        <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 text-xs">
          <div className="relative">
            <Search size={13} className="absolute left-3 top-2.5" style={{ color: 'var(--text-3)' }} />
            <input
              value={carrier}
              onChange={(e) => setCarrier(e.target.value)}
              placeholder="同运营商排查（如 中国电信）"
              className="w-full dcim-subcard pl-8 pr-3 py-2"
              style={{ color: 'var(--text)' }}
            />
          </div>
          <input
            value={model}
            onChange={(e) => setModel(e.target.value)}
            placeholder="同型号/UPS排查（如 APC SRT10K）"
            className="dcim-subcard px-3 py-2 font-mono"
            style={{ color: 'var(--text)' }}
          />
          <select
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            className="dcim-subcard px-3 py-2"
            style={{ color: 'var(--text)' }}
          >
            <option value="">全部故障类型</option>
            <option value="circuit_outage">专线/网络中断</option>
            <option value="ups_power">UPS / 供电故障</option>
            <option value="switch_hw">交换机硬件</option>
            <option value="access_control">门禁安防</option>
            <option value="cabling">综合布线</option>
          </select>
          <div className="flex items-center gap-1.5">
            <button onClick={() => { setCarrier('中国电信'); setModel('') }} className="sw-btn-ghost py-1.5 px-2.5">
              查同运营商
            </button>
            <button onClick={() => { setCarrier(''); setModel('APC SRT10K') }} className="sw-btn-ghost py-1.5 px-2.5">
              查同款 UPS
            </button>
            {(carrier || model || category) && (
              <button onClick={() => { setCarrier(''); setModel(''); setCategory('') }} className="px-2 py-1.5 text-rose-400 cursor-pointer">
                清空
              </button>
            )}
          </div>
        </div>
      </div>

      {/* Monthly Report Preview Card */}
      {showReport && report && (
        <div className="dcim-card p-5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <span className="font-semibold">
              月报预览（{report.month} · 滚动飞检覆盖率 {report.rolling_coverage_pct.toFixed(1)}%）
            </span>
            <div className="flex items-center gap-2">
              {canWrite && (
                <button
                  disabled={archiveMut.isPending || Boolean(selectedSnapshot)}
                  onClick={() => archiveMut.mutate()}
                  className="sw-btn-ghost py-1 px-2.5 text-emerald-400 border-emerald-500/40"
                >
                  {archiveMut.isPending ? '存档中...' : '存档不可变快照'}
                </button>
              )}
              <button
                onClick={() => void navigator.clipboard.writeText(selectedSnapshotMd || report.markdown)}
                className="sw-btn-ghost py-1 px-2.5"
              >
                复制全文
              </button>
            </div>
          </div>

          {(snapData?.items ?? []).length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5 text-[11px] font-mono">
              <span style={{ color: 'var(--text-3)' }}>已存档快照：</span>
              <button
                onClick={() => setSelectedSnapshotId('')}
                className={`sw-tab py-0.5 px-2 ${selectedSnapshotMd === '' ? 'sw-tab-active' : ''}`}
              >
                实时统计 ({report.month})
              </button>
              {(snapData?.items ?? []).map((s) => (
                <button
                  key={s.id}
                  onClick={() => setSelectedSnapshotId(s.id)}
                  className={`sw-tab py-0.5 px-2 ${selectedSnapshotId === s.id ? 'sw-tab-active' : ''}`}
                >
                  {s.month} · v{s.version}
                </button>
              ))}
            </div>
          )}

          <pre className="dcim-subcard p-4 text-xs font-mono leading-relaxed overflow-auto max-h-80 m-0 whitespace-pre-wrap">
            {selectedSnapshotMd || report.markdown}
          </pre>
        </div>
      )}

      {/* Visual Incident Analytics Strip */}
      {(() => {
        const items = incData?.items ?? []
        const catLabels: Record<string, string> = {
          circuit_outage: '专线/网络',
          ups_power: 'UPS/供电',
          switch_hw: '交换机硬件',
          access_control: '门禁安防',
          cabling: '综合布线',
        }
        const catColors: Record<string, string> = {
          circuit_outage: '#6366f1',
          ups_power: '#f43f5e',
          switch_hw: '#f59e0b',
          access_control: '#38bdf8',
          cabling: '#10b981',
        }
        const catMap = new Map<string, number>()
        items.forEach((inc) => catMap.set(inc.category, (catMap.get(inc.category) || 0) + 1))
        const slices = Array.from(catMap.entries()).map(([k, v]) => ({
          name: catLabels[k] || k,
          value: v,
          color: catColors[k] || '#94a3b8',
        }))
        const downtimeBars = items.slice(0, 6).map((inc) => ({
          label: `${inc.location_name || inc.code}`,
          value: inc.downtime_minutes,
          color: inc.severity === 'p1' || inc.severity === 'p2' ? '#f43f5e' : '#f59e0b',
          detail: `${inc.title} · 影响 ${inc.affected_workstations} 工位`,
        }))
        return (
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
            <div className="dcim-card p-5 lg:col-span-5">
              <h3 className="text-sm font-semibold mb-2">故障根因分类分布</h3>
              <DonutBreakdownChart height={195} centerValue={items.length} centerLabel="故障总数" slices={slices} />
            </div>
            <div className="dcim-card p-5 lg:col-span-7">
              <h3 className="text-sm font-semibold mb-2">各故障业务中断时长对比 (分钟)</h3>
              <HorizontalBarChart items={downtimeBars} unit="m" height={195} />
            </div>
          </div>
        )
      })()}

      {/* Monthly Duration Stats + ISP on_anomaly Evidence + External Sync Watermarks */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 text-xs">
        <div className="dcim-card p-5 lg:col-span-4 space-y-3">
          <h3 className="text-sm font-semibold">本月中断/报警时长统计</h3>
          <div className="space-y-2">
            {(durData?.items ?? []).map((st, idx) => (
              <div key={idx} className="dcim-subcard p-2.5 flex items-center justify-between font-mono">
                <div>
                  <div className="font-sans font-medium">{st.location_name}</div>
                  <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                    {st.category} · {st.event_count} 次
                  </div>
                </div>
                <div className="text-right">
                  <div className="font-semibold text-rose-400">累计 {st.total_minutes}m</div>
                  <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                    最长 {st.max_single_minutes}m
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className="dcim-card p-5 lg:col-span-4 space-y-3">
          <h3 className="text-sm font-semibold">专线秒级异常现场 (on_anomaly)</h3>
          <div className="space-y-2">
            {(ispData?.items ?? []).slice(0, 4).map((m) => (
              <div key={m.id} className="dcim-subcard p-2.5 space-y-1 font-mono">
                <div className="flex items-center justify-between">
                  <span className="font-sans font-medium">
                    {m.location_name} · {m.target}
                  </span>
                  <StatusBadge status={m.is_anomaly ? 'critical' : 'online'} label={m.is_anomaly ? '异常已留存' : '正常汇总'} />
                </div>
                <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                  延迟 {m.avg_latency_ms.toFixed(1)}ms · 抖动 {m.jitter_std_ms.toFixed(1)}ms · 丢包 {m.loss_pct.toFixed(1)}%
                  {m.raw_samples && m.raw_samples.length > 0 ? ` · 秒级样本 ${m.raw_samples.length} 条` : ''}
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className="dcim-card p-5 lg:col-span-4 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold">外部数据同步与水位线</h3>
            {canWrite && (
              <button disabled title="尚未配置可执行的外部同步适配器" className="sw-btn-ghost py-1 px-2.5">
                同步未配置
              </button>
            )}
          </div>
          <div className="space-y-2">
            {(syncData?.items ?? []).slice(0, 4).map((j) => (
              <div key={j.id} className="dcim-subcard p-2.5 space-y-1 font-mono">
                <div className="flex items-center justify-between">
                  <span>{j.source}</span>
                  <StatusBadge
                    status={j.status === 'success' ? 'online' : j.status === 'partial' ? 'warning' : 'critical'}
                    label={j.status === 'success' ? '成功' : j.status === 'partial' ? '部分成功' : '失败'}
                  />
                </div>
                <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                  成功 {j.records_ok} / 失败 {j.records_failed}
                  {j.last_success_watermark ? ` · 水位 ${new Date(j.last_success_watermark).toLocaleTimeString()}` : ''}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Incidents List */}
      <div className="space-y-3 text-xs">
        {(incData?.items ?? []).map((inc) => (
          <div key={inc.id} className="dcim-card p-5 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 flex-wrap">
                <span className="font-mono" style={{ color: 'var(--text-2)' }}>{inc.code}</span>
                <StatusBadge
                  status={inc.severity === 'p1' || inc.severity === 'p2' ? 'critical' : 'warning'}
                  label={inc.severity.toUpperCase()}
                />
                <span className="text-sm font-semibold">{inc.title}</span>
              </div>
              <span className="font-mono" style={{ color: 'var(--text-3)' }}>
                {inc.location_name} · 中断 {inc.downtime_minutes} 分钟 · 影响 {inc.affected_workstations} 工位
              </span>
            </div>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-1">
              <div className="dcim-subcard p-3">
                <div className="text-[11px] font-mono mb-1" style={{ color: 'var(--text-3)' }}>
                  根因分析
                </div>
                <div>{inc.root_cause}</div>
              </div>
              <div className="dcim-subcard p-3">
                <div className="text-[11px] font-mono mb-1" style={{ color: 'var(--text-3)' }}>
                  改进措施与防复发
                </div>
                <div>{inc.action_items}</div>
              </div>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 pt-1 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              <div className="flex flex-wrap gap-3">
                {inc.carrier && <span>运营商: {inc.carrier}</span>}
                {inc.device_model && <span>设备型号: {inc.device_model}</span>}
                {inc.vendor_name && <span>关联供应商: {inc.vendor_name}</span>}
                {inc.device_id && (
                  <button onClick={() => onOpenDevice(inc.device_id!)} className="text-sky-400 hover:underline cursor-pointer">
                    查看设备监控证据 →
                  </button>
                )}
              </div>
              <div className="flex items-center gap-2 flex-wrap">
                {inc.hq_coordination_note && <span className="text-amber-400">本部协调：{inc.hq_coordination_note}</span>}
                {canWrite && (
                  <button
                    type="button"
                    disabled={promoteMut.isPending}
                    onClick={() => promoteMut.mutate(inc.id)}
                    className="sw-btn-ghost py-0.5 px-2 text-emerald-400 border-emerald-500/35"
                  >
                    {promotedMap[inc.id] ? `已沉淀 ${promotedMap[inc.id]}` : '沉淀为 QA'}
                  </button>
                )}
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
