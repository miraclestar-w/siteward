import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, ExternalLink, Pencil, RotateCcw } from 'lucide-react'
import { api } from '../../api/client'
import type { WikiSyncPage } from '../../api/types'
import { MarkdownPreview } from '../wiki/MarkdownPreview'

// eslint-disable-next-line react-refresh/only-export-components
export const WIKI_SECTION_ORDER = ['01-活台账', '02-验收标准', '03-飞检与整改', '04-故障与QA', '05-月报归档']

export function WikiPageDocViewer({
  activeDoc,
  creatingDoc,
  onFinishCreate,
  onCancelCreate,
  selectedVersion,
  onSelectVersion,
  canEdit,
  canViewHistory,
  copiedKey,
  onCopy,
}: {
  activeDoc?: WikiSyncPage
  creatingDoc: boolean
  onFinishCreate: (docKey?: string) => void
  onCancelCreate: () => void
  selectedVersion: number | null
  onSelectVersion: (v: number | null) => void
  canEdit: boolean
  canViewHistory: boolean
  copiedKey: string
  onCopy: (md: string, key: string) => void
}) {
  const qc = useQueryClient()
  const [editing, setEditing] = useState(false)
  const [editPreview, setEditPreview] = useState(false)
  const [draftKey, setDraftKey] = useState('')
  const [draftSection, setDraftSection] = useState('01-活台账')
  const [draftTitle, setDraftTitle] = useState('')
  const [draftMD, setDraftMD] = useState('')

  const { data: verData } = useQuery({
    queryKey: ['wiki-page-versions', activeDoc?.doc_key],
    queryFn: () => api.wikiPageVersions(activeDoc!.doc_key),
    enabled: canViewHistory && Boolean(activeDoc?.doc_key) && !creatingDoc,
  })
  const versions = canViewHistory ? (verData?.items ?? []) : []
  const pickedVer = selectedVersion !== null ? versions.find((v) => v.version === selectedVersion) : undefined
  const displayedMD = pickedVer ? pickedVer.markdown : activeDoc?.markdown || ''
  const copyToken = pickedVer ? `${activeDoc?.doc_key}@v${pickedVer.version}` : activeDoc?.doc_key || ''

  const savePageMut = useMutation({
    mutationFn: () =>
      api.saveWikiPage({
        doc_key: creatingDoc ? draftKey.trim() : activeDoc!.doc_key,
        section: creatingDoc ? draftSection : activeDoc!.section,
        title: draftTitle.trim(),
        markdown: draftMD,
      }),
    onSuccess: (saved) => {
      setEditing(false)
      setEditPreview(false)
      void qc.invalidateQueries({ queryKey: ['gov-wiki-overview'] })
      void qc.invalidateQueries({ queryKey: ['wiki-page-versions', saved.doc_key] })
      if (creatingDoc) {
        onFinishCreate(saved.doc_key)
      } else {
        onSelectVersion(null)
      }
    },
  })

  const resetPageMut = useMutation({
    mutationFn: () => api.resetWikiPage(activeDoc!.doc_key),
    onSuccess: () => {
      setEditing(false)
      void qc.invalidateQueries({ queryKey: ['gov-wiki-overview'] })
      void qc.invalidateQueries({ queryKey: ['wiki-page-versions', activeDoc?.doc_key] })
      onSelectVersion(null)
    },
  })

  function openEditMode() {
    if (!activeDoc) return
    setEditing(true)
    setEditPreview(false)
    setDraftKey(activeDoc.doc_key)
    setDraftSection(activeDoc.section)
    setDraftTitle(activeDoc.title)
    setDraftMD(displayedMD)
  }

  const isEditingOrCreating = (creatingDoc && canEdit) || (editing && canEdit && Boolean(activeDoc))
  const activeTitleVal = creatingDoc ? draftTitle : editing ? draftTitle : activeDoc?.title || ''
  const activeMDVal = creatingDoc ? draftMD : editing ? draftMD : displayedMD

  return (
    <div className="dcim-card p-3.5 sm:p-5 lg:col-span-9 space-y-3 min-w-0 w-full overflow-hidden">
      {isEditingOrCreating ? (
        <div className="space-y-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 pb-3 border-b" style={{ borderColor: 'var(--border)' }}>
            <div>
              <div className="text-sm font-semibold">
                {creatingDoc ? '新建 Wiki 文档（Markdown 源文件模式）' : `手动编辑：${activeDoc?.title}`}
              </div>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                保存后自动写入不可变版本快照（v+1），日常浏览默认呈现渲染预览
              </div>
            </div>
            <div className="flex items-center gap-1">
              <button
                type="button"
                onClick={() => setEditPreview(false)}
                className={`sw-tab py-1 px-2.5 text-[11px] ${!editPreview ? 'sw-tab-active' : ''}`}
              >
                Markdown 源文件
              </button>
              <button
                type="button"
                onClick={() => setEditPreview(true)}
                className={`sw-tab py-1 px-2.5 text-[11px] ${editPreview ? 'sw-tab-active' : ''}`}
              >
                实时预览
              </button>
            </div>
          </div>

          {creatingDoc && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <label className="block space-y-1">
                <span style={{ color: 'var(--text-3)' }}>所属目录</span>
                <select
                  value={draftSection}
                  onChange={(e) => setDraftSection(e.target.value)}
                  className="w-full dcim-subcard px-3 py-2"
                  style={{ color: 'var(--text)' }}
                >
                  {WIKI_SECTION_ORDER.map((sec) => (
                    <option key={sec} value={sec}>
                      {sec}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block space-y-1">
                <span style={{ color: 'var(--text-3)' }}>文档路径 Key（不含 .md）</span>
                <input
                  value={draftKey}
                  onChange={(e) => setDraftKey(e.target.value)}
                  placeholder="例如：01-ledger/custom-notes"
                  className="w-full dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </label>
            </div>
          )}

          <label className="block space-y-1">
            <span style={{ color: 'var(--text-3)' }}>文档标题</span>
            <input
              value={activeTitleVal}
              onChange={(e) => setDraftTitle(e.target.value)}
              placeholder="输入文档标题"
              className="w-full dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
          </label>

          {editPreview ? (
            <div className="dcim-subcard p-5 overflow-auto max-h-[54vh] min-h-[260px]">
              <MarkdownPreview markdown={activeMDVal} />
            </div>
          ) : (
            <textarea
              value={activeMDVal}
              onChange={(e) => setDraftMD(e.target.value)}
              rows={16}
              placeholder="# 文档标题&#10;&#10;在此编辑 Markdown 源文件（支持表格、标题、列表、代码块）..."
              className="w-full dcim-subcard p-4 font-mono text-xs leading-relaxed"
              style={{ color: 'var(--text)' }}
            />
          )}

          {savePageMut.isError && (
            <div className="text-rose-400 font-mono text-[11px]">
              保存失败：{(savePageMut.error as Error).message}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => {
                setEditing(false)
                setEditPreview(false)
                if (creatingDoc) onCancelCreate()
              }}
              className="sw-btn-ghost py-1.5 px-3"
            >
              取消
            </button>
            <button
              type="button"
              disabled={
                !activeTitleVal.trim() ||
                !activeMDVal.trim() ||
                (creatingDoc && !draftKey.trim()) ||
                savePageMut.isPending
              }
              onClick={() => savePageMut.mutate()}
              className="sw-btn py-1.5 px-4"
            >
              {savePageMut.isPending ? '保存中...' : '保存为新版本'}
            </button>
          </div>
        </div>
      ) : activeDoc ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 pb-3 border-b" style={{ borderColor: 'var(--border)' }}>
            <div>
              <div className="flex items-center gap-2 flex-wrap">
                <span className="text-sm font-semibold">{activeDoc.title}</span>
                <span className="px-2 py-0.5 dcim-subcard font-mono text-[11px] text-sky-400">
                  {pickedVer ? `历史快照 v${pickedVer.version}` : `当前版本 v${activeDoc.current_version ?? 1}`}
                </span>
                {activeDoc.manual_override && !pickedVer && (
                  <span className="px-2 py-0.5 border border-amber-500/35 bg-amber-500/10 text-amber-400 font-mono text-[11px]">
                    人工修订
                  </span>
                )}
              </div>
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                路径: {activeDoc.doc_key}.md · Hash: {(pickedVer?.content_hash || activeDoc.content_hash).slice(0, 12)}
                {pickedVer
                  ? ` · 同步于 ${new Date(pickedVer.created_at).toLocaleString()} (${pickedVer.synced_by} / ${pickedVer.change_summary})`
                  : ''}
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2 text-xs">
              {canEdit && (
                <button
                  type="button"
                  onClick={openEditMode}
                  className="sw-btn py-1 px-2.5 inline-flex items-center gap-1"
                >
                  <Pencil size={12} />
                  <span>编辑</span>
                </button>
              )}
              {canEdit && activeDoc.manual_override && (
                <button
                  type="button"
                  disabled={resetPageMut.isPending}
                  onClick={() => resetPageMut.mutate()}
                  className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1"
                >
                  <RotateCcw size={12} />
                  <span>{resetPageMut.isPending ? '恢复中...' : '恢复自动台账'}</span>
                </button>
              )}
              <button
                type="button"
                onClick={() => onCopy(displayedMD, copyToken)}
                className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1"
              >
                <Copy size={12} />
                <span>{copiedKey === copyToken ? '已复制 Markdown' : '复制文档'}</span>
              </button>
              {activeDoc.external_url && (
                <a
                  href={activeDoc.external_url}
                  target="_blank"
                  rel="noreferrer"
                  className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1 text-sky-400"
                >
                  <ExternalLink size={12} />
                  <span>外链 Wiki</span>
                </a>
              )}
            </div>
          </div>

          {versions.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5 text-[11px] font-mono">
              <span style={{ color: 'var(--text-3)' }}>历史版本：</span>
              <button
                type="button"
                onClick={() => onSelectVersion(null)}
                className={`sw-tab py-0.5 px-2 ${selectedVersion === null ? 'sw-tab-active' : ''}`}
              >
                实时最新
              </button>
              {versions.map((v) => (
                <button
                  key={v.id}
                  type="button"
                  onClick={() => onSelectVersion(v.version)}
                  title={`${new Date(v.created_at).toLocaleString()} · ${v.synced_by} (${v.change_summary})`}
                  className={`sw-tab py-0.5 px-2 ${selectedVersion === v.version ? 'sw-tab-active' : ''}`}
                >
                  v{v.version} (
                  {v.change_summary === 'manual_edit'
                    ? '人工'
                    : v.change_summary === 'reset_auto'
                      ? '恢复'
                      : v.change_summary.startsWith('auto:')
                        ? '自动'
                        : v.change_summary}
                  )
                </button>
              ))}
            </div>
          )}

          <div className="dcim-subcard p-5 overflow-auto max-h-[64vh]">
            <MarkdownPreview markdown={displayedMD} />
          </div>
        </>
      ) : (
        <div className="p-8 text-center text-xs" style={{ color: 'var(--text-3)' }}>
          暂无可预览的文档页面
        </div>
      )}
    </div>
  )
}
