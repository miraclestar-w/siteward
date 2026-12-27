import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bell, BellOff, CheckSquare, Download, ShieldAlert } from 'lucide-react'
import { api, type BatchRectificationResult } from '../api/client'
import type { RectificationEscalationItem } from '../api/types'
import { StatusBadge } from '../components/ui/StatusBadge'
import { DonutBreakdownChart, HorizontalBarChart } from '../components/telemetry/GovernanceCharts'

interface Props {
  role: string
  onOpenDevice: (deviceId: string) => void
}

interface RectificationDraft {
  note: string
  evidenceURLs: string[]
  uploading: number
  error: string
}

const emptyDraft: RectificationDraft = { note: '', evidenceURLs: [], uploading: 0, error: '' }

export function RectificationsPage({ role, onOpenDevice }: Props) {
  const qc = useQueryClient()
  const [filter, setFilter] = useState('')
  const [activeId, setActiveId] = useState('')
  const [drafts, setDrafts] = useState<Record<string, RectificationDraft>>({})
  const [actionErr, setActionErr] = useState('')
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [batchNote, setBatchNote] = useState('')
  const [batchResult, setBatchResult] = useState<BatchRectificationResult | null>(null)

  const { data } = useQuery({
    queryKey: ['gov-rectifications', filter],
    queryFn: () => api.rectifications(filter || undefined),
  })
  const { data: escData } = useQuery({
    queryKey: ['gov-escalations'],
    queryFn: api.rectificationEscalations,
  })

  const escById = new Map<string, RectificationEscalationItem>()
  for (const e of escData?.items ?? []) {
    escById.set(e.rectification_id, e)
  }
  const escSum = escData?.summary

  const updateDraft = (key: string, update: (draft: RectificationDraft) => RectificationDraft) => {
    setDrafts((previous) => ({ ...previous, [key]: update(previous[key] ?? emptyDraft) }))
  }
  const finishDraft = (id: string, key: string) => {
    setDrafts((previous) => {
      const next = { ...previous }
      delete next[key]
      return next
    })
    setActiveId((current) => current === id ? '' : current)
    void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
    void qc.invalidateQueries({ queryKey: ['gov-overview'] })
  }

  const startMut = useMutation({
    mutationFn: (id: string) => api.startRectification(id, '已接单并启动现场整改'),
    onSuccess: () => {
      setActionErr('')
      void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
    onError: (e: Error) => setActionErr(e.message),
  })

  const submitMut = useMutation({
    mutationFn: (args: { id: string; key: string; note: string; evidenceURLs: string[] }) =>
      api.submitRectification(args.id, args.note, args.evidenceURLs),
    onSuccess: (_, args) => finishDraft(args.id, args.key),
    onError: (error, args) => updateDraft(args.key, (draft) => ({ ...draft, error: error.message })),
  })

  const verifyMut = useMutation({
    mutationFn: (args: { id: string; key: string; note: string; decision: 'verified' | 'rejected' }) =>
      api.verifyRectification(args.id, args.decision, args.note || (args.decision === 'verified' ? '复验通过，闭环' : '未达标，退回重改')),
    onSuccess: (_, args) => finishDraft(args.id, args.key),
    onError: (error, args) => updateDraft(args.key, (draft) => ({ ...draft, error: error.message })),
  })

  const batchMut = useMutation({
    mutationFn: (action: 'verify_approve' | 'remind') =>
      api.batchRectifications({
        ids: selectedIds.filter((id) => (data?.items ?? []).some((r) => r.id === id && r.status !== 'verified' && (action !== 'verify_approve' || r.status === 'submitted'))),
        action,
        notes: batchNote.trim() || undefined,
      }),
    onSuccess: (res) => {
      setActionErr('')
      setBatchResult(res)
      setSelectedIds([])
      setBatchNote('')
      void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
    onError: (e: Error) => setActionErr(e.message),
  })

  const canSubmit = role === 'admin' || role === 'reviewer' || role === 'site_owner' || role === 'vendor'
  const canVerify = role === 'admin' || role === 'reviewer'

  const allItems = data?.items ?? []
  const selectableIds = allItems.filter((r) => r.status !== 'verified').map((r) => r.id)
  const allSelected = selectableIds.length > 0 && selectableIds.every((id) => selectedIds.includes(id))
  const toggleSelect = (id: string) =>
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  const toggleSelectAll = () => setSelectedIds(allSelected ? [] : selectableIds)
  const overdueCnt = allItems.filter((r) => r.is_overdue).length
  const openCnt = allItems.filter((r) => !r.is_overdue && (r.status === 'open' || r.status === 'in_progress' || r.status === 'rejected')).length
  const submittedCnt = allItems.filter((r) => r.status === 'submitted').length
  const verifiedCnt = allItems.filter((r) => r.status === 'verified').length
  const bySite = new Map<string, number>()
  allItems.forEach((r) => {
    const key = r.location_name || '未分配职场'
    bySite.set(key, (bySite.get(key) || 0) + 1)
  })
  const siteBars = Array.from(bySite.entries()).map(([label, value]) => ({
    label,
    value,
    color: '#38bdf8',
  }))

  return (
    <div className="space-y-5">
      {/* Grafana-style Escalation & Maintenance Silence Summary Bar */}
      {escSum && (
        <div className="dcim-card px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs">
          <div className="flex flex-wrap items-center gap-3">
            <span className="inline-flex items-center gap-1.5 font-semibold">
              <ShieldAlert size={14} className="text-rose-400" />
              <span>分级逾期升级与静默路由</span>
            </span>
            <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              策略: {escSum.policy_enabled ? `L1 ≥ ${escSum.l1_overdue_days}天催办 / L2 ≥ ${escSum.l2_overdue_days}天升级本部` : '已停用'}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-2 font-mono text-[11px]">
            <span className="px-2 py-0.5 border border-rose-500/40 bg-rose-500/12 text-rose-400">
              L2 升级: {escSum.l2_escalate_count}
            </span>
            <span className="px-2 py-0.5 border border-amber-500/40 bg-amber-500/12 text-amber-400">
              L1 催办: {escSum.l1_remind_count}
            </span>
            <span className="px-2 py-0.5 border border-purple-500/40 bg-purple-500/12 text-purple-300 inline-flex items-center gap-1">
              <BellOff size={11} />
              <span>维护静默: {escSum.silenced_count}（生效窗 {escSum.active_silence_count}）</span>
            </span>
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="dcim-card p-5 lg:col-span-5">
          <h3 className="text-sm font-semibold mb-2">整改单闭环状态分布</h3>
          <DonutBreakdownChart
            height={190}
            centerValue={allItems.length}
            centerLabel="整改单"
            slices={[
              { name: '已逾期', value: overdueCnt, color: '#f43f5e' },
              { name: '待整改', value: openCnt, color: '#f59e0b' },
              { name: '待复验', value: submittedCnt, color: '#38bdf8' },
              { name: '已闭环', value: verifiedCnt, color: '#10b981' },
            ]}
          />
        </div>
        <div className="dcim-card p-5 lg:col-span-7">
          <h3 className="text-sm font-semibold mb-2">各职场整改单分布</h3>
          <HorizontalBarChart items={siteBars} unit="项" height={190} />
        </div>
      </div>

      <div className="dcim-card p-4 sm:p-6 space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
        <div className="flex items-center gap-3">
          <h2 className="text-sm font-semibold">整改单{role === 'vendor' ? '（本司负责）' : ''}</h2>
          <a
            href={api.rectificationsExportUrl({ status: filter || undefined })}
            download
            className="sw-btn-ghost py-1 px-2 text-[11px] inline-flex items-center gap-1"
          >
            <Download size={12} />
            导出 CSV
          </a>
        </div>
        <div className="sw-scroll-tabs text-xs pb-0.5">
          {(
            [
              ['', '全部'],
              ['overdue', '逾期告警'],
              ['open', '待整改'],
              ['in_progress', '整改中'],
              ['submitted', '待复验'],
              ['verified', '已闭环'],
            ] as const
          ).map(([k, label]) => (
            <button
              key={k}
              onClick={() => setFilter(k)}
              className={`sw-tab ${filter === k ? 'sw-tab-active' : ''}`}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      {actionErr && (
        <div className="px-3 py-2 border border-rose-500/45 bg-rose-500/12 text-rose-400 text-xs">
          操作受限：{actionErr}
        </div>
      )}

      {canVerify && selectableIds.length > 0 && (
        <div
          className="px-3 py-2.5 dcim-subcard flex flex-wrap items-center justify-between gap-2.5 text-xs"
          style={{ borderColor: selectedIds.length > 0 ? 'var(--accent)' : undefined }}
        >
          <div className="flex items-center gap-2.5 flex-wrap">
            <label className="inline-flex items-center gap-1.5 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={allSelected}
                onChange={toggleSelectAll}
                className="accent-sky-500 cursor-pointer"
              />
              <span>全选未闭环（{selectableIds.length}）</span>
            </label>
            {selectedIds.length > 0 && (
              <span className="font-mono text-[11px] text-sky-400">
                已选 {selectedIds.length} 项
              </span>
            )}
          </div>
          {selectedIds.length > 0 && (
            <div className="flex flex-wrap items-center gap-2">
              <input
                value={batchNote}
                onChange={(e) => setBatchNote(e.target.value)}
                placeholder="批量意见/催办备注（可选）"
                className="sw-input py-1 px-2 text-xs w-48 sm:w-56"
              />
              <button
                type="button"
                disabled={batchMut.isPending}
                onClick={() => batchMut.mutate('verify_approve')}
                className="sw-btn py-1 px-2.5 text-xs border-emerald-500/45 text-emerald-400 inline-flex items-center gap-1"
              >
                <CheckSquare size={12} />
                批量复验通过
              </button>
              <button
                type="button"
                disabled={batchMut.isPending}
                onClick={() => batchMut.mutate('remind')}
                className="sw-btn-ghost py-1 px-2.5 text-xs text-amber-400 inline-flex items-center gap-1"
              >
                <Bell size={12} />
                批量催办提醒
              </button>
              <button
                type="button"
                onClick={() => setSelectedIds([])}
                className="sw-btn-ghost py-1 px-2 text-xs"
              >
                清空
              </button>
            </div>
          )}
        </div>
      )}

      {batchResult && (
        <div className="px-3 py-2.5 border border-sky-500/35 bg-sky-500/10 text-xs space-y-1.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium text-sky-300">
              {batchResult.action === 'verify_approve' ? '批量复验结果' : '批量催办结果'}：成功 {batchResult.succeeded} / {batchResult.total}
              {batchResult.skipped > 0 ? `，跳过 ${batchResult.skipped} 项` : ''}
              {batchResult.notification_detail ? `（${batchResult.notification_detail}）` : ''}
            </span>
            <button
              type="button"
              onClick={() => setBatchResult(null)}
              className="text-[11px] font-mono hover:underline cursor-pointer"
              style={{ color: 'var(--text-3)' }}
            >
              关闭提示
            </button>
          </div>
          {batchResult.results.some((x) => !x.ok) && (
            <div className="space-y-0.5 font-mono text-[11px] text-amber-300">
              {batchResult.results
                .filter((x) => !x.ok)
                .map((x) => (
                  <div key={x.id}>
                    跳过 {x.code || x.id}：{x.error}
                  </div>
                ))}
            </div>
          )}
        </div>
      )}

      <div className="space-y-3 text-xs">
        {(data?.items ?? []).map((r) => {
          const riskSt = r.risk_level === 'critical' ? 'critical' : r.risk_level === 'high' ? 'warning' : 'online'
          const escItem = escById.get(r.id)
          const isSelected = selectedIds.includes(r.id)
          const draftKey = `${r.id}:${r.status === 'submitted' ? 'verify' : 'submit'}`
          const draft = drafts[draftKey] ?? emptyDraft
          const saving = (submitMut.isPending && submitMut.variables?.key === draftKey)
            || (verifyMut.isPending && verifyMut.variables?.key === draftKey)
          return (
            <div
              key={r.id}
              className={`dcim-subcard p-4 space-y-2.5 ${r.is_overdue ? 'border-rose-500/60' : ''}`}
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    {canVerify && r.status !== 'verified' && (
                      <input
                        type="checkbox"
                        checked={isSelected}
                        onChange={() => toggleSelect(r.id)}
                        aria-label={`选择整改单 ${r.code}`}
                        className="accent-sky-500 cursor-pointer"
                      />
                    )}
                    <span className="font-mono" style={{ color: 'var(--text-2)' }}>{r.code}</span>
                    <StatusBadge status={riskSt} label={r.risk_level.toUpperCase()} pulse={r.is_overdue && escItem?.tier !== 'silenced'} />
                    <span className="font-semibold text-sm">{r.title}</span>
                    {r.is_overdue && <span className="px-2 py-0.5 border border-rose-500/40 bg-rose-500/14 text-rose-400 font-mono">已逾期</span>}
                    {escItem?.tier === 'L2_escalate' && (
                      <span className="px-2 py-0.5 border border-rose-500/50 bg-rose-500/20 text-rose-300 font-mono">
                        {escItem.tier_label}（超期 {escItem.overdue_days}d）
                      </span>
                    )}
                    {escItem?.tier === 'L1_remind' && (
                      <span className="px-2 py-0.5 border border-amber-500/40 bg-amber-500/14 text-amber-300 font-mono">
                        {escItem.tier_label}（超期 {escItem.overdue_days}d）
                      </span>
                    )}
                    {escItem?.tier === 'silenced' && (
                      <span className="px-2 py-0.5 border border-purple-500/40 bg-purple-500/15 text-purple-300 font-mono inline-flex items-center gap-1">
                        <BellOff size={10} />
                        <span>维护静默：{escItem.silence_title}</span>
                      </span>
                    )}
                    {r.escalated_to_hq && <span className="px-2 py-0.5 border border-amber-500/35 bg-amber-500/14 text-amber-400 font-mono">已升级本部</span>}
                  </div>
                  <div style={{ color: 'var(--text-2)' }}>{r.description}</div>
                  <div className="font-mono text-[11px] flex flex-wrap gap-3" style={{ color: 'var(--text-3)' }}>
                    <span>职场: {r.location_name}</span>
                    <span>影响: {r.impact_scope}</span>
                    <span>责任方: {r.owner_name}{r.vendor_name ? ` / ${r.vendor_name}` : ''}</span>
                    <span>期限: {r.due_date}</span>
                    {r.device_id && (
                      <button onClick={() => onOpenDevice(r.device_id!)} className="text-sky-400 hover:underline cursor-pointer">
                        关联设备: {r.device_name} →
                      </button>
                    )}
                  </div>
                  {r.fix_notes && (
                    <div className="pt-1 text-sky-400">
                      整改说明（{r.submitted_by}）：{r.fix_notes}
                    </div>
                  )}
                  {r.verify_notes && (
                    <div className="text-emerald-500">
                      复验结论（{r.verified_by}）：{r.verify_notes}
                    </div>
                  )}
                  {r.fix_evidence_urls && r.fix_evidence_urls.length > 0 && (
                    <div className="flex items-center gap-2 pt-1 flex-wrap">
                      {r.fix_evidence_urls.map((url, idx) => (
                        <a key={idx} href={url} target="_blank" rel="noreferrer" className="px-2 py-0.5 border border-sky-500/35 bg-sky-500/12 text-sky-400 font-mono text-[11px]">
                          整改照片 #{idx + 1}
                        </a>
                      ))}
                    </div>
                  )}
                  {r.transitions && r.transitions.length > 0 && (
                    <div className="pt-2 mt-2 border-t space-y-1 font-mono text-[11px]" style={{ borderColor: 'var(--border)' }}>
                      <div style={{ color: 'var(--text-3)' }}>状态流转审计记录：</div>
                      {r.transitions.map((tr) => (
                        <div key={tr.id} className="flex flex-wrap items-center gap-2" style={{ color: 'var(--text-2)' }}>
                          <span style={{ color: 'var(--text-3)' }}>{new Date(tr.created_at).toLocaleString()}</span>
                          <span className="text-sky-400">{tr.actor}</span>
                          <span>{tr.from_status || 'create'} → {tr.to_status}</span>
                          {tr.notes && <span style={{ color: 'var(--text-3)' }}>({tr.notes})</span>}
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                <div className="flex items-center gap-2 shrink-0 flex-wrap">
                  <span className="px-2 py-0.5 dcim-card font-mono text-[11px]">
                    {r.status === 'verified'
                      ? '已通过'
                      : r.status === 'submitted'
                        ? '待复验'
                        : r.status === 'rejected'
                          ? '已退回'
                          : r.status === 'in_progress'
                            ? '整改中'
                            : '待整改'}
                  </span>
                  {canSubmit && (r.status === 'open' || r.status === 'rejected') && (
                    <button
                      disabled={startMut.isPending}
                      onClick={() => startMut.mutate(r.id)}
                      className="sw-btn-ghost py-1 px-2.5"
                    >
                      开始整改
                    </button>
                  )}
                  {canSubmit && (r.status === 'open' || r.status === 'in_progress' || r.status === 'rejected') && (
                    <button
                      onClick={() => {
                        setActionErr('')
                        setActiveId(activeId === r.id ? '' : r.id)
                      }}
                      className="sw-btn"
                    >
                      提交整改
                    </button>
                  )}
                  {canVerify && r.status === 'submitted' && (
                    <button
                      onClick={() => {
                        setActionErr('')
                        setActiveId(activeId === r.id ? '' : r.id)
                      }}
                      className="sw-btn border-emerald-500/45 text-emerald-400"
                    >
                      复验审核
                    </button>
                  )}
                </div>
              </div>

              {activeId === r.id && (
                <div className="pt-3 border-t space-y-2.5" style={{ borderColor: 'var(--border)' }}>
                  <input
                    value={draft.note}
                    disabled={saving}
                    onChange={(e) => {
                      const note = e.target.value
                      updateDraft(draftKey, (current) => ({ ...current, note, error: '' }))
                    }}
                    placeholder={r.status === 'submitted' ? '填写复验意见（如实测续航 50 分钟通过）' : '填写整改措施与现场完成情况'}
                    className="w-full dcim-card px-3 py-2"
                    style={{ color: 'var(--text)' }}
                  />
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    {r.status !== 'submitted' ? (
                      <>
                        <label className="sw-btn-ghost cursor-pointer">
                          📷 上传整改照片 ({draft.evidenceURLs.length})
                          <input
                            type="file"
                            accept="image/*"
                            className="hidden"
                            disabled={saving}
                            onChange={async (e) => {
                              const file = e.target.files?.[0]
                              if (file) {
                                e.target.value = ''
                                updateDraft(draftKey, (current) => ({ ...current, uploading: current.uploading + 1, error: '' }))
                                try {
                                  const res = await api.uploadAttachment(file, {
                                    location_id: r.location_id,
                                    entity_type: 'rectification',
                                    entity_id: r.id,
                                  })
                                  updateDraft(draftKey, (current) => ({ ...current, evidenceURLs: [...current.evidenceURLs, res.url] }))
                                } catch (err) {
                                  updateDraft(draftKey, (current) => ({ ...current, error: err instanceof Error ? err.message : '附件上传失败' }))
                                } finally {
                                  updateDraft(draftKey, (current) => ({ ...current, uploading: current.uploading - 1 }))
                                }
                              }
                            }}
                          />
                        </label>
                        <button
                          disabled={!draft.note.trim() || draft.uploading > 0 || submitMut.isPending}
                          onClick={() => submitMut.mutate({ id: r.id, key: draftKey, note: draft.note, evidenceURLs: draft.evidenceURLs })}
                          className="sw-btn px-4"
                        >
                          确认提交待复验
                        </button>
                      </>
                    ) : (
                      <div className="flex gap-2 ml-auto">
                        <button
                          disabled={verifyMut.isPending}
                          onClick={() => verifyMut.mutate({ id: r.id, key: draftKey, note: draft.note, decision: 'rejected' })}
                          className="sw-btn border-rose-500/45 text-rose-400"
                        >
                          退回重改
                        </button>
                        <button
                          disabled={verifyMut.isPending}
                          onClick={() => verifyMut.mutate({ id: r.id, key: draftKey, note: draft.note, decision: 'verified' })}
                          className="sw-btn border-emerald-500/45 text-emerald-400"
                        >
                          复验通过闭环
                        </button>
                      </div>
                    )}
                  </div>
                  {draft.error && <p role="alert" className="text-rose-400">{draft.error}</p>}
                </div>
              )}
            </div>
          )
        })}
      </div>
      </div>
    </div>
  )
}
