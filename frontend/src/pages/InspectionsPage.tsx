import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Camera, CheckCircle2, Smartphone, Wrench } from 'lucide-react'
import { api } from '../api/client'
import type { AccessAuditResult, InspectionItem } from '../api/types'
import { StatusBadge } from '../components/ui/StatusBadge'

interface Props {
  activeInspectionId: string
  mobileMode: boolean
  canWrite: boolean
  onSelectInspection: (id: string, mobile?: boolean) => void
  onBackToList: () => void
  onOpenRectifications: () => void
}

export function InspectionsPage({
  activeInspectionId,
  mobileMode,
  canWrite,
  onSelectInspection,
  onBackToList,
  onOpenRectifications,
}: Props) {
  const qc = useQueryClient()
  const [inspErr, setInspErr] = useState('')
  const [offlineQueue, setOfflineQueue] = useState<{ inspectionId: string; itemId: string; body: Record<string, unknown>; title: string }[]>(() => {
    try {
      const raw = localStorage.getItem('siteward_inspect_offline_queue')
      return raw ? JSON.parse(raw) : []
    } catch {
      return []
    }
  })

  const saveOfflineQueue = (next: typeof offlineQueue) => {
    setOfflineQueue(next)
    localStorage.setItem('siteward_inspect_offline_queue', JSON.stringify(next))
  }

  const { data: listData } = useQuery({ queryKey: ['gov-inspections'], queryFn: () => api.inspections() })
  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree })
  const { data: tplData } = useQuery({ queryKey: ['gov-checklists'], queryFn: api.checklists })

  const { data: detail } = useQuery({
    queryKey: ['gov-inspection-detail', activeInspectionId],
    queryFn: () => api.inspectionDetail(activeInspectionId),
    enabled: Boolean(activeInspectionId),
  })

  // Create new task form
  const [newLoc, setNewLoc] = useState('')
  const [newTpl, setNewTpl] = useState('')
  const [newType, setNewType] = useState<'spot_check' | 'acceptance' | 'recheck'>('spot_check')

  // Built-in Access Control Badge vs Departed Staff Audit Tool
  const [showAccessTool, setShowAccessTool] = useState(false)
  const [badgeText, setBadgeText] = useState('张三, 研发部\n李四, 运维部\n王五, 外包测试')
  const [departedText, setDepartedText] = useState('李四\n赵六')
  const [auditRes, setAuditRes] = useState<AccessAuditResult | null>(null)

  const createMut = useMutation({
    mutationFn: () =>
      api.createInspection({
        location_id: newLoc || locData?.rooms[0]?.id || '',
        template_id: newTpl || tplData?.items[0]?.id || '',
        inspection_type: newType,
        schedule_reason: newType === 'acceptance' ? 'acceptance' : 'risk_priority',
      }),
    onSuccess: (created) => {
      void qc.invalidateQueries({ queryKey: ['gov-inspections'] })
      onSelectInspection(created.id, true)
    },
  })

  const itemMut = useMutation({
    mutationFn: (args: { itemId: string; title?: string; body: { result?: string; measured_value?: string; scanned_code?: string; notes?: string; photo_urls?: string[] } }) =>
      api.updateInspectionItem(activeInspectionId, args.itemId, args.body),
    onSuccess: () => {
      setInspErr('')
      void qc.invalidateQueries({ queryKey: ['gov-inspection-detail', activeInspectionId] })
    },
    onError: (err: Error, vars) => {
      setInspErr(err.message)
      if (!navigator.onLine || /failed to fetch|network/i.test(err.message)) {
        saveOfflineQueue([
          ...offlineQueue.filter((q) => !(q.inspectionId === activeInspectionId && q.itemId === vars.itemId)),
          { inspectionId: activeInspectionId, itemId: vars.itemId, body: vars.body, title: vars.title || '检查项草稿' },
        ])
      }
    },
  })

  const completeMut = useMutation({
    mutationFn: () => api.completeInspection(activeInspectionId, detail?.summary || '现场检查完成'),
    onSuccess: () => {
      setInspErr('')
      void qc.invalidateQueries({ queryKey: ['gov-inspection-detail', activeInspectionId] })
      void qc.invalidateQueries({ queryKey: ['gov-inspections'] })
      void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
    onError: (err: Error) => setInspErr(err.message),
  })

  const toRectMut = useMutation({
    mutationFn: (it: InspectionItem) =>
      api.createRectification({
        location_id: detail!.location_id,
        inspection_id: detail!.id,
        title: `[飞检不合格] ${it.title}`,
        description: `实测结果: ${it.measured_value || '不合格'}；备注: ${it.notes || '现场核验未通过'}`,
        impact_scope: it.target,
        risk_level: 'high',
        owner_name: '属地负责人',
        due_date: new Date(Date.now() + 7 * 86400_000).toISOString().slice(0, 10),
        verify_criteria: it.pass_criteria,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
      onOpenRectifications()
    },
  })

  const compressAndWatermarkPhoto = async (file: File, watermarkText: string): Promise<File> => {
    if (!file.type.startsWith('image/')) return file
    try {
      const bitmap = await createImageBitmap(file)
      const maxEdge = 1600
      const ratio = Math.min(1, maxEdge / Math.max(bitmap.width, bitmap.height))
      const w = Math.max(1, Math.round(bitmap.width * ratio))
      const h = Math.max(1, Math.round(bitmap.height * ratio))
      const canvas = document.createElement('canvas')
      canvas.width = w
      canvas.height = h
      const ctx = canvas.getContext('2d')
      if (!ctx) return file
      ctx.drawImage(bitmap, 0, 0, w, h)
      // Tamper-resistant evidence watermark strip
      const barH = Math.max(28, Math.round(h * 0.045))
      ctx.fillStyle = 'rgba(9, 11, 15, 0.72)'
      ctx.fillRect(0, h - barH, w, barH)
      ctx.fillStyle = '#38bdf8'
      ctx.font = `600 ${Math.max(12, Math.round(barH * 0.5))}px ui-monospace, monospace`
      ctx.fillText(watermarkText, 12, h - Math.round(barH * 0.32))
      const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.76))
      if (!blob) return file
      return new File([blob], file.name.replace(/\.[^.]+$/, '') + '.jpg', { type: 'image/jpeg' })
    } catch {
      return file
    }
  }

  const handlePhotoUpload = async (it: InspectionItem, file: File | undefined) => {
    if (!file) return
    const ts = new Date().toLocaleString('zh-CN', { hour12: false })
    const wm = `SiteWard · ${ts} · ${detail?.location_name || ''} · ${detail?.code || ''}`
    const processed = await compressAndWatermarkPhoto(file, wm)
    try {
      const uploaded = await api.uploadAttachment(processed, {
        location_id: detail?.location_id,
        entity_type: 'inspection',
        entity_id: detail?.id,
      })
      const nextPhotos = [...(it.photo_urls || []), uploaded.url]
      itemMut.mutate({ itemId: it.id, title: it.title, body: { photo_urls: nextPhotos } })
    } catch (e) {
      setInspErr((e as Error).message)
    }
  }

  const flushOfflineQueue = async () => {
    const remaining: typeof offlineQueue = []
    for (const q of offlineQueue) {
      try {
        await api.updateInspectionItem(q.inspectionId, q.itemId, q.body)
      } catch {
        remaining.push(q)
      }
    }
    saveOfflineQueue(remaining)
    void qc.invalidateQueries({ queryKey: ['gov-inspection-detail', activeInspectionId] })
  }

  // Mobile-optimized field execution view
  if (activeInspectionId && detail) {
    return (
      <div className={`space-y-4 ${mobileMode ? 'max-w-xl mx-auto' : ''}`}>
        {offlineQueue.length > 0 && (
          <div className="dcim-card p-3 border-amber-500/60 flex items-center justify-between gap-2 text-xs">
            <span className="text-amber-400 font-mono">
              弱网/离线草稿待同步：{offlineQueue.length} 项
            </span>
            <button type="button" onClick={() => void flushOfflineQueue()} className="sw-btn py-1 px-2.5">
              立即重试上传
            </button>
          </div>
        )}
        {inspErr && (
          <div className="dcim-card p-3 border-rose-500/60 text-xs text-rose-400 font-mono">
            {inspErr}
          </div>
        )}
        <div className="dcim-card p-3.5 sm:p-4 flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <button onClick={onBackToList} className="sw-btn-ghost py-1 px-2">
                ← 返回列表
              </button>
              <span className="font-mono text-xs" style={{ color: 'var(--text-2)' }}>{detail.code}</span>
              <StatusBadge status={detail.status === 'completed' ? 'online' : 'warning'} label={detail.status === 'completed' ? '已完成' : '进行中'} />
            </div>
            <h2 className="text-sm font-semibold mt-1.5">
              {detail.location_name} · {detail.template_name}
            </h2>
            <p className="text-xs font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
              通过 {detail.pass_count ?? 0} / 不通过 {detail.fail_count ?? 0} / 共 {detail.total_count ?? 0} 项
              {detail.score_pct !== undefined ? ` · 得分 ${detail.score_pct.toFixed(1)}%` : ''}
            </p>
          </div>
          {canWrite && detail.status !== 'completed' && (
            <button disabled={completeMut.isPending} onClick={() => completeMut.mutate()} className="sw-btn border-emerald-500/45 text-emerald-400 w-full sm:w-auto">
              <CheckCircle2 size={15} />
              <span>完成并归档</span>
            </button>
          )}
        </div>

        {/* Checklist Items Execution Cards (Large touch targets for mobile field work!) */}
        <div className="space-y-3">
          {(detail.items ?? []).map((it) => (
            <div key={it.id} className="dcim-card p-4 space-y-3 text-xs">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <span className="font-mono text-[11px] text-indigo-400 mr-1.5">{it.item_key}</span>
                  <span className="font-semibold text-sm">{it.title}</span>
                  <div className="mt-1" style={{ color: 'var(--text-3)' }}>
                    方法：{it.method} | 标准：<span className="text-emerald-500">{it.pass_criteria}</span>
                  </div>
                </div>
                {it.require_photo && <span className="text-[11px] font-mono text-amber-400 shrink-0">📷 必拍</span>}
              </div>

              {/* Large Touch Result Toggle Buttons */}
              <div className="grid grid-cols-3 gap-1.5 sm:gap-2">
                {(
                  [
                    ['pass', '✓ 通过', '#10b981'],
                    ['fail', '✕ 不通过', '#f43f5e'],
                    ['na', '— 不适用', '#64748b'],
                  ] as const
                ).map(([val, label, col]) => {
                  const active = it.result === val
                  return (
                    <button
                      key={val}
                      disabled={!canWrite}
                      onClick={() => itemMut.mutate({ itemId: it.id, body: { result: val } })}
                      className="py-2.5 px-1 font-medium border cursor-pointer transition disabled:opacity-50 text-xs sm:text-[13px] truncate"
                      style={{
                        background: active ? 'var(--surface)' : 'var(--surface-2)',
                        borderColor: active ? col : 'var(--border)',
                        color: active ? col : 'var(--text-2)',
                      }}
                    >
                      {label}
                    </button>
                  )
                })}
              </div>

              {/* Measured Value + Asset/Cable Barcode + Photo Upload */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                <input
                  defaultValue={it.measured_value}
                  onBlur={(e) => {
                    if (e.target.value !== it.measured_value) {
                      itemMut.mutate({ itemId: it.id, body: { measured_value: e.target.value } })
                    }
                  }}
                  placeholder="实测数值（如 1.8 秒 / 负载 42% / 0 人）"
                  className="w-full min-w-0 dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  defaultValue={it.scanned_code}
                  onBlur={(e) => {
                    if (e.target.value !== it.scanned_code) {
                      itemMut.mutate({ itemId: it.id, body: { scanned_code: e.target.value } })
                    }
                  }}
                  placeholder="扫码/核对资产码或线缆标签码"
                  className="w-full min-w-0 dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <div className="flex items-center gap-2 flex-wrap">
                  {canWrite && (
                    <label className="sw-btn-ghost cursor-pointer">
                      <Camera size={14} />
                      <span>现场拍照 / 上传证据</span>
                      <input
                        type="file"
                        accept="image/*"
                        capture="environment"
                        className="hidden"
                        onChange={(e) => void handlePhotoUpload(it, e.target.files?.[0])}
                      />
                    </label>
                  )}
                  {(it.photo_urls ?? []).map((url, idx) => (
                    <a
                      key={idx}
                      href={url}
                      target="_blank"
                      rel="noreferrer"
                      className="px-2 py-1 border border-sky-500/35 bg-sky-500/12 text-sky-400 font-mono text-[11px]"
                    >
                      证据照片 #{idx + 1}
                    </a>
                  ))}
                </div>

                {canWrite && it.result === 'fail' && (
                  <button
                    disabled={toRectMut.isPending}
                    onClick={() => toRectMut.mutate(it)}
                    className="sw-btn border-rose-500/45 text-rose-400"
                  >
                    <Wrench size={13} />
                    <span>一键转整改单</span>
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-5">
      {/* Create Inspection Bar + Access Audit Helper Toggle */}
      <div className="dcim-card p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-sm font-semibold">飞检与现场验收</h2>
          <button onClick={() => setShowAccessTool(!showAccessTool)} className="sw-btn-ghost">
            {showAccessTool ? '收起门禁核对' : '门禁离职核对'}
          </button>
        </div>

        {canWrite && (
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 text-xs pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
            <select
              value={newLoc || locData?.rooms[0]?.id || ''}
              onChange={(e) => setNewLoc(e.target.value)}
              className="w-full min-w-0 dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              {(locData?.rooms ?? []).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code} · {r.name}
                </option>
              ))}
            </select>
            <select
              value={newTpl || tplData?.items[0]?.id || ''}
              onChange={(e) => setNewTpl(e.target.value)}
              className="w-full min-w-0 dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              {(tplData?.items ?? []).map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
            <select
              value={newType}
              onChange={(e) => setNewType(e.target.value as 'spot_check' | 'acceptance' | 'recheck')}
              className="w-full min-w-0 dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              <option value="spot_check">月度飞检</option>
              <option value="acceptance">新职场现场验收</option>
              <option value="recheck">整改复验</option>
            </select>
            <button disabled={createMut.isPending} onClick={() => createMut.mutate()} className="sw-btn py-2">
              + 发起任务并进入现场打卡
            </button>
          </div>
        )}
      </div>

      {/* Door Access Audit Utility */}
      {showAccessTool && (
        <div className="dcim-card p-5 space-y-3 text-xs">
          <div className="font-semibold">门禁权限与离职名单交叉核对</div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <label className="space-y-1">
              <div className="flex items-center justify-between">
                <span style={{ color: 'var(--text-3)' }}>门禁导出名单（每行：姓名, 部门）</span>
                <label className="text-[11px] cursor-pointer hover:underline" style={{ color: 'var(--accent-2)' }}>
                  导入 CSV
                  <input
                    type="file"
                    accept=".csv,.txt"
                    className="hidden"
                    onChange={async (e) => {
                      const f = e.target.files?.[0]
                      if (f) setBadgeText(await f.text())
                    }}
                  />
                </label>
              </div>
              <textarea
                rows={4}
                value={badgeText}
                onChange={(e) => setBadgeText(e.target.value)}
                className="w-full dcim-subcard p-2.5 font-mono"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <label className="space-y-1">
              <div className="flex items-center justify-between">
                <span style={{ color: 'var(--text-3)' }}>离职 / 转岗名单（每行一人）</span>
                <label className="text-[11px] cursor-pointer hover:underline" style={{ color: 'var(--accent-2)' }}>
                  导入 CSV
                  <input
                    type="file"
                    accept=".csv,.txt"
                    className="hidden"
                    onChange={async (e) => {
                      const f = e.target.files?.[0]
                      if (f) setDepartedText(await f.text())
                    }}
                  />
                </label>
              </div>
              <textarea
                rows={4}
                value={departedText}
                onChange={(e) => setDepartedText(e.target.value)}
                className="w-full dcim-subcard p-2.5 font-mono"
                style={{ color: 'var(--text)' }}
              />
            </label>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <button onClick={async () => setAuditRes(await api.accessAudit(badgeText, departedText))} className="sw-btn">
              交叉比对
            </button>
            {auditRes && (
              <span className={`font-mono ${auditRes.violation_count > 0 ? 'text-rose-500 font-semibold' : 'text-emerald-500'}`}>
                核对 {auditRes.total_badge_holders} 人 · 异常 {auditRes.violation_count} 人
              </span>
            )}
          </div>
          {auditRes && auditRes.violations.length > 0 && (
            <div className="space-y-1.5">
              {auditRes.violations.map((v, idx) => (
                <div key={idx} className="px-3 py-2 border border-rose-500/40 bg-rose-500/12 text-rose-400 flex justify-between font-mono">
                  <span>
                    ◆ {v.badge_holder} ({v.department || '未知部门'})
                  </span>
                  <span>{v.reason}</span>
                </div>
              ))}
              {canWrite && (
                <button
                  onClick={async () => {
                    const roomId = newLoc || locData?.rooms[0]?.id || ''
                    if (!roomId) return
                    await api.createRectification({
                      location_id: roomId,
                      title: `门禁权限未及时回收（${auditRes.violations.length} 人）`,
                      description: auditRes.violations.map((v) => `${v.badge_holder}(${v.department})`).join('、'),
                      impact_scope: '弱电间物理门禁安全',
                      risk_level: 'high',
                      owner_name: '行政/安防负责人',
                      due_date: new Date(Date.now() + 3 * 86400_000).toISOString().slice(0, 10),
                      verify_criteria: '删除异常人员门禁卡权限并导出新名单复核',
                    })
                    void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
                    onOpenRectifications()
                  }}
                  className="sw-btn border-rose-500/45 text-rose-400"
                >
                  生成门禁清理整改单 →
                </button>
              )}
            </div>
          )}
        </div>
      )}

      {/* Inspection Tasks List */}
      <div className="dcim-card p-5 divide-y text-xs" style={{ borderColor: 'var(--border)' }}>
        {(listData?.items ?? []).map((ins) => (
          <div key={ins.id} className="py-3.5 flex flex-wrap items-center justify-between gap-3" style={{ borderColor: 'var(--border)' }}>
            <div className="space-y-1">
              <div className="flex items-center gap-2 flex-wrap">
                <span className="font-mono" style={{ color: 'var(--text-2)' }}>{ins.code}</span>
                <span className="font-semibold text-sm">{ins.location_name}</span>
                <StatusBadge status={ins.status === 'completed' ? 'online' : 'warning'} label={ins.status === 'completed' ? '已完成' : '进行中'} />
                {ins.score_pct !== undefined && <span className="font-mono text-emerald-500">{ins.score_pct.toFixed(1)}%</span>}
              </div>
              <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                模板: {ins.template_name} · 日期: {ins.scheduled_date} · 通过 {ins.pass_count ?? 0} / 不通过 {ins.fail_count ?? 0} / 共 {ins.total_count ?? 0}
              </div>
            </div>
            <button onClick={() => onSelectInspection(ins.id, true)} className="sw-btn">
              <Smartphone size={14} />
              <span>{ins.status === 'completed' ? '查看明细' : '现场打卡'}</span>
            </button>
          </div>
        ))}
      </div>
    </div>
  )
}
