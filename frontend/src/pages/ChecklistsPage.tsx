import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Archive, ArchiveRestore, Copy, Download, Edit3, GitBranchPlus, Trash2 } from 'lucide-react'
import { api } from '../api/client'
import type { ChecklistItemSpec, ChecklistTemplate } from '../api/types'
import { acceptanceDrafts, buildAcceptanceDraft, missingCriteria, type ChecklistDraft } from '../features/inspection/acceptanceDrafts'
import { ChecklistEditorModal } from '../components/governance/ChecklistEditorModal'
import { StatusBadge } from '../components/ui/StatusBadge'
import { downloadJSON } from '../lib/download'

interface Props {
  canApprove: boolean
}

const CATEGORY_LABELS: Record<ChecklistTemplate['category'], string> = {
  network: '网络专线',
  power: '供电 UPS',
  access: '门禁安防',
  cabling: '综合布线',
  comprehensive: '综合巡检',
}

export function ChecklistsPage({ canApprove }: Props) {
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['gov-checklists'], queryFn: api.checklists })

  const [categoryFilter, setCategoryFilter] = useState<'all' | ChecklistTemplate['category']>('all')
  const [statusFilter, setStatusFilter] = useState<'all' | 'approved' | 'draft' | 'archived'>('all')
  const [editorState, setEditorState] = useState<{ open: boolean; editing: ChecklistDraft | null }>({
    open: false,
    editing: null,
  })
  const [notice, setNotice] = useState('')
  const [saveError, setSaveError] = useState('')

  const showNotice = (msg: string) => {
    setNotice(msg)
    setTimeout(() => setNotice((prev) => (prev === msg ? '' : prev)), 4500)
  }

  const saveMut = useMutation({
    mutationFn: async (payload: {
      id?: string
      code: string
      name: string
      category: ChecklistTemplate['category']
      description: string
      items: ChecklistItemSpec[]
    }) => {
      if (payload.id) {
        return api.updateChecklist(payload.id, payload)
      }
      return api.createChecklist(payload)
    },
    onSuccess: (saved, vars) => {
      setSaveError('')
      setEditorState({ open: false, editing: null })
      setStatusFilter('draft')
      setCategoryFilter('all')
      showNotice(vars.id ? `已保存草稿 ${saved.code} v${saved.version}（${saved.items.length} 条）` : `已创建草稿 ${saved.code} v${saved.version}`)
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
    },
    onError: (err: Error) => {
      setSaveError(err.message || '保存失败')
    },
  })

  const approveMut = useMutation({
    mutationFn: (id: string) => api.approveChecklist(id),
    onSuccess: () => {
      setStatusFilter('approved')
      showNotice('模板已评审通过并发布生效')
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
    },
  })

  const cloneMut = useMutation({
    mutationFn: ({ id, mode }: { id: string; mode: 'new_version' | 'copy' }) => api.cloneChecklist(id, { mode }),
    onSuccess: (cloned, vars) => {
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
      setSaveError('')
      setEditorState({ open: true, editing: cloned })
      showNotice(
        vars.mode === 'new_version'
          ? `已派生新版本草稿 ${cloned.code} v${cloned.version}，可直接修订条目`
          : `已复制为新模板草稿 ${cloned.code} v${cloned.version}`,
      )
    },
  })

  const archiveMut = useMutation({
    mutationFn: ({ id, archived }: { id: string; archived: boolean }) => api.archiveChecklist(id, archived),
    onSuccess: (updated) => {
      showNotice(updated.status === 'archived' ? `已归档 ${updated.code} v${updated.version}` : `已恢复 ${updated.code} v${updated.version}`)
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
    },
  })

  const deleteMut = useMutation({
    mutationFn: (id: string) => api.deleteChecklist(id),
    onSuccess: () => {
      showNotice('草稿模板已删除')
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
    },
  })

  const importBuiltinMut = useMutation({
    mutationFn: api.importBuiltinChecklists,
    onSuccess: (res) => {
      showNotice(
        res.inserted_count > 0
          ? `已导入 ${res.inserted_count} 套标准模板（跳过 ${res.skipped_count} 套已存在）`
          : '4 套内置标准模板均已存在',
      )
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
    },
  })

  const allItems = useMemo(() => (data?.items ?? []).map(tpl => tpl.items ? tpl : { ...tpl, items: [] }), [data?.items])
  const filteredItems = useMemo(
    () =>
      allItems.filter((tpl) => {
        if (categoryFilter !== 'all' && tpl.category !== categoryFilter) return false
        if (statusFilter !== 'all' && tpl.status !== statusFilter) return false
        return true
      }),
    [allItems, categoryFilter, statusFilter],
  )

  return (
    <div className="space-y-5">
      <div className="dcim-card p-5 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="text-sm font-semibold">验收标准模板中心</h2>
            <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
              共 {allItems.length} 套 · 当前显示 {filteredItems.length} 套
            </span>
            {notice && <span className="text-xs font-mono text-emerald-400">{notice}</span>}
          </div>
          <div className="flex flex-wrap items-center gap-2.5">
            {canApprove && (
              <>
                <button
                  type="button"
                  disabled={importBuiltinMut.isPending}
                  onClick={() => importBuiltinMut.mutate()}
                  className="sw-btn-ghost"
                >
                  {importBuiltinMut.isPending ? '导入中...' : '一键导入标准模板包'}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setSaveError('')
                    setEditorState({ open: true, editing: null })
                  }}
                  className="sw-btn"
                >
                  + 新建模板
                </button>
              </>
            )}
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 text-xs pt-1 border-t" style={{ borderColor: 'var(--border)' }}>
          <div className="flex flex-wrap items-center gap-1.5">
            {(['all', 'network', 'power', 'access', 'cabling', 'comprehensive'] as const).map((cat) => (
              <button
                key={cat}
                type="button"
                onClick={() => setCategoryFilter(cat)}
                className="px-2.5 py-1 border cursor-pointer"
                style={{
                  borderColor: categoryFilter === cat ? 'var(--accent)' : 'var(--border)',
                  color: categoryFilter === cat ? 'var(--accent)' : 'var(--text-2)',
                  background: categoryFilter === cat ? 'var(--accent-soft)' : 'transparent',
                }}
              >
                {cat === 'all' ? '全部分类' : CATEGORY_LABELS[cat]}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-1.5">
            {([
              ['all', '全部状态'],
              ['approved', '已发布'],
              ['draft', '草稿'],
              ['archived', '已归档'],
            ] as const).map(([st, label]) => (
              <button
                key={st}
                type="button"
                onClick={() => setStatusFilter(st)}
                className="px-2 py-1 border cursor-pointer"
                style={{
                  borderColor: statusFilter === st ? 'var(--accent)' : 'var(--border)',
                  color: statusFilter === st ? 'var(--accent)' : 'var(--text-3)',
                  background: statusFilter === st ? 'var(--accent-soft)' : 'transparent',
                }}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
      </div>

      {canApprove && (
        <section className="dcim-card px-5 py-4 flex flex-wrap gap-3 items-center justify-between" aria-label="专项验收草稿">
          <div>
            <h3 className="text-sm font-semibold">从专项样表新建</h3>
            <p className="mt-1 text-xs" style={{ color: 'var(--text-3)' }}>
              先试填，再保存为草稿。发布前请根据业务要求补齐通过条件。
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            {acceptanceDrafts.map((preset) => (
              <button
                type="button"
                key={preset.code}
                className="sw-btn-ghost text-xs"
                disabled={!data}
                onClick={() => {
                  setSaveError('')
                  setEditorState({ open: true, editing: buildAcceptanceDraft(preset, allItems) })
                }}
              >
                {preset.label}
              </button>
            ))}
          </div>
        </section>
      )}
      {approveMut.isError && <p role="alert" className="text-sm text-rose-500">{approveMut.error.message}</p>}
      {archiveMut.isError && <p role="alert" className="text-sm text-rose-500">{archiveMut.error.message}</p>}

      {filteredItems.length === 0 ? (
        <div className="dcim-card p-10 text-center space-y-2 text-xs" style={{ color: 'var(--text-3)' }}>
          <div>当前筛选条件下暂无验收标准模板</div>
          {canApprove && allItems.length === 0 && (
            <div className="pt-2">
              <button type="button" onClick={() => importBuiltinMut.mutate()} className="sw-btn">
                一键导入 4 套内置标准模板
              </button>
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-4">
          {filteredItems.map((tpl) => {
            const incomplete = tpl.items.filter(missingCriteria).length
            const publicationIssue = tpl.items.length === 0
              ? '请先添加检查项'
              : incomplete ? '待补 ' + incomplete + ' 项通过条件' : ''
            const statusTone = tpl.status === 'approved' ? 'online' : tpl.status === 'draft' ? 'warning' : 'offline'
            const statusLabel = tpl.status === 'approved' ? '已发布' : tpl.status === 'draft' ? '草稿' : '已归档'
            return (
              <div key={tpl.id} className="dcim-card p-5 space-y-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-mono text-xs px-2 py-0.5 dcim-subcard" style={{ color: 'var(--text-2)' }}>
                        {tpl.code} · v{tpl.version}
                      </span>
                      <span className="text-[11px] px-2 py-0.5 border" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                        {CATEGORY_LABELS[tpl.category] || tpl.category} · {tpl.items.length} 项
                      </span>
                      <h3 className="text-sm font-semibold">{tpl.name}</h3>
                      <StatusBadge status={statusTone} label={statusLabel} />
                    </div>
                    <p className="text-xs mt-1" style={{ color: 'var(--text-3)' }}>
                      {tpl.description || '暂无说明'} {tpl.approved_by ? `· 评审人: ${tpl.approved_by}` : ''}
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    <button
                      type="button"
                      onClick={() =>
                        downloadJSON(
                          {
                            code: tpl.code,
                            name: tpl.name,
                            category: tpl.category,
                            version: tpl.version,
                            description: tpl.description,
                            items: tpl.items,
                          },
                          `${tpl.code.toLowerCase()}-v${tpl.version}.json`,
                        )
                      }
                      className="sw-btn-ghost inline-flex items-center gap-1"
                    >
                      <Download size={12} />
                      导出 JSON
                    </button>

                    {canApprove && tpl.status === 'draft' && (
                      <>
                        <button
                          type="button"
                          onClick={() => {
                            setSaveError('')
                            setEditorState({ open: true, editing: tpl })
                          }}
                          className="sw-btn-ghost inline-flex items-center gap-1"
                        >
                          <Edit3 size={12} />
                          编辑条目
                        </button>
                        <button
                          type="button"
                          disabled={approveMut.isPending || Boolean(publicationIssue)}
                          onClick={() => approveMut.mutate(tpl.id)}
                          className="sw-btn"
                        >
                          {publicationIssue || '评审通过发布'}
                        </button>
                        <button
                          type="button"
                          disabled={deleteMut.isPending}
                          onClick={() => {
                            if (window.confirm(`确认删除草稿模板 ${tpl.code} v${tpl.version}？`)) {
                              deleteMut.mutate(tpl.id)
                            }
                          }}
                          className="sw-btn-ghost text-rose-400 inline-flex items-center gap-1"
                        >
                          <Trash2 size={12} />
                          删除
                        </button>
                      </>
                    )}

                    {canApprove && tpl.status === 'approved' && (
                      <>
                        <button
                          type="button"
                          disabled={cloneMut.isPending}
                          onClick={() => cloneMut.mutate({ id: tpl.id, mode: 'new_version' })}
                          className="sw-btn inline-flex items-center gap-1"
                        >
                          <GitBranchPlus size={12} />
                          派生新版本 (v{tpl.version + 1})
                        </button>
                        <button
                          type="button"
                          disabled={cloneMut.isPending}
                          onClick={() => cloneMut.mutate({ id: tpl.id, mode: 'copy' })}
                          className="sw-btn-ghost inline-flex items-center gap-1"
                        >
                          <Copy size={12} />
                          复制为新模板
                        </button>
                        <button
                          type="button"
                          disabled={archiveMut.isPending}
                          onClick={() => archiveMut.mutate({ id: tpl.id, archived: true })}
                          className="sw-btn-ghost inline-flex items-center gap-1"
                        >
                          <Archive size={12} />
                          归档
                        </button>
                      </>
                    )}

                    {canApprove && tpl.status === 'archived' && (
                      <>
                        <button
                          type="button"
                          disabled={archiveMut.isPending}
                          onClick={() => archiveMut.mutate({ id: tpl.id, archived: false })}
                          className="sw-btn-ghost inline-flex items-center gap-1"
                        >
                          <ArchiveRestore size={12} />
                          恢复
                        </button>
                        <button
                          type="button"
                          disabled={cloneMut.isPending}
                          onClick={() => cloneMut.mutate({ id: tpl.id, mode: 'new_version' })}
                          className="sw-btn-ghost inline-flex items-center gap-1"
                        >
                          <GitBranchPlus size={12} />
                          派生新版本
                        </button>
                      </>
                    )}
                  </div>
                </div>

                {/* Mobile Item Cards */}
                <div className="md:hidden space-y-2 text-xs">
                  {tpl.items.map((it) => (
                    <div key={it.key} className="dcim-subcard p-3 space-y-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono text-indigo-400 font-semibold">
                          {it.key} · {it.title}
                        </span>
                        <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                          {it.require_photo ? '📷 必拍' : '可选'}
                        </span>
                      </div>
                      <div className="text-[11px]" style={{ color: 'var(--text-2)' }}>
                        对象：{it.target || '—'}
                      </div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        方法：{it.method || '—'}
                      </div>
                      <div className="text-[11px] text-emerald-500">
                        标准：{it.pass_criteria || '—'}
                        {it.metric_unit ? ` (${it.metric_unit})` : ''}
                      </div>
                    </div>
                  ))}
                </div>

                <div className="hidden md:block overflow-x-auto">
                  <table className="w-full text-xs text-left">
                    <thead>
                      <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                        <th className="py-2 pr-3">项号</th>
                        <th className="py-2 pr-3">检查项</th>
                        <th className="py-2 pr-3">检查对象</th>
                        <th className="py-2 pr-3">验证方法</th>
                        <th className="py-2 pr-3">通过条件</th>
                        <th className="py-2">拍照要求</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y" style={{ borderColor: 'var(--border)' }}>
                      {tpl.items.map((it) => (
                        <tr key={it.key}>
                          <td className="py-2.5 pr-3 font-mono text-indigo-400">{it.key}</td>
                          <td className="py-2.5 pr-3 font-medium">
                            {it.title}
                            {it.metric_unit && (
                              <span className="ml-1.5 font-mono text-[10px] px-1 py-0.5 border" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                                {it.metric_unit}
                              </span>
                            )}
                          </td>
                          <td className="py-2.5 pr-3" style={{ color: 'var(--text-2)' }}>
                            {it.target || '—'}
                          </td>
                          <td className="py-2.5 pr-3" style={{ color: 'var(--text-2)' }}>
                            {it.method || '—'}
                          </td>
                          <td className="py-2.5 pr-3 text-emerald-500">{it.pass_criteria || '—'}</td>
                          <td className="py-2.5 font-mono">{it.require_photo ? '📷 必拍' : '可选'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {editorState.open && (
        <ChecklistEditorModal
          initial={editorState.editing}
          saving={saveMut.isPending}
          error={saveError}
          onClose={() => setEditorState({ open: false, editing: null })}
          onSave={(payload) => saveMut.mutate(payload)}
        />
      )}
    </div>
  )
}
