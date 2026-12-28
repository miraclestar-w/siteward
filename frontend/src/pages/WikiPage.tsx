import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BookOpen, Download, FolderTree, Pencil, Plus, RefreshCw, Search, Settings2 } from 'lucide-react'
import { api } from '../api/client'
import type { KnowledgeQA, WikiSyncPage } from '../api/types'
import { StatusBadge } from '../components/ui/StatusBadge'
import { MarkdownPreview } from '../components/wiki/MarkdownPreview'
import { WIKI_SECTION_ORDER, WikiPageDocViewer } from '../components/wiki/WikiPageDocViewer'

interface Props {
  canWrite: boolean
  canApprove: boolean
  isAdmin: boolean
}

const QA_CATEGORIES = [
  ['', '全部类别'],
  ['ups_power', 'UPS 与供电'],
  ['circuit_outage', '专线与网络'],
  ['access_control', '门禁与安防'],
  ['cabling', '布线与 ODF'],
  ['switch_hw', '交换/防火墙'],
  ['governance_policy', '治理制度'],
] as const

const SECTION_ORDER = WIKI_SECTION_ORDER

export function WikiPage({ canWrite, canApprove, isAdmin }: Props) {
  const qc = useQueryClient()
  const [tab, setTab] = useState<'docs' | 'qa' | 'sync'>('docs')
  const [selectedDocKey, setSelectedDocKey] = useState('')
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null)
  const [creatingDoc, setCreatingDoc] = useState(false)
  const [copiedKey, setCopiedKey] = useState('')
  const [syncNotice, setSyncNotice] = useState('')

  // QA filter + creation/edit state
  const [qaCat, setQaCat] = useState('')
  const [qaKeyword, setQaKeyword] = useState('')
  const [showNewQA, setShowNewQA] = useState(false)
  const [newQAPreview, setNewQAPreview] = useState(false)
  const [qCategory, setQCategory] = useState('ups_power')
  const [qTitle, setQTitle] = useState('')
  const [qAnswer, setQAnswer] = useState('')
  const [qModel, setQModel] = useState('')
  const [qCarrier, setQCarrier] = useState('')
  const [qTags, setQTags] = useState('')

  const [editingQAId, setEditingQAId] = useState('')
  const [editQAPreview, setEditQAPreview] = useState(false)
  const [editCategory, setEditCategory] = useState('ups_power')
  const [editTitle, setEditTitle] = useState('')
  const [editAnswer, setEditAnswer] = useState('')
  const [editModel, setEditModel] = useState('')
  const [editCarrier, setEditCarrier] = useState('')
  const [editTags, setEditTags] = useState('')

  // Wiki config form state
  const [cfgEdits, setCfgEdits] = useState<Partial<Awaited<ReturnType<typeof api.wikiConfig>>>>({})
  const [cfgMsg, setCfgMsg] = useState('')

  const { data: wikiOv, isLoading } = useQuery({
    queryKey: ['gov-wiki-overview'],
    queryFn: api.wikiOverview,
  })

  const cfgQuery = useQuery({
    queryKey: ['gov-wiki-config'], queryFn: api.wikiConfig,
    enabled: isAdmin && tab === 'sync',
  })
  const cfg = { ...cfgQuery.data, ...cfgEdits }
  const cfgProvider = cfg.provider ?? 'builtin_markdown'
  const cfgBaseURL = cfg.base_url ?? ''
  const cfgSpace = cfg.space_key ?? 'siteward-kb'
  const cfgToken = cfg.api_token ?? ''
  const cfgAuto = cfg.auto_sync_on_close ?? true

  const syncMut = useMutation({
    mutationFn: api.wikiSync,
    onSuccess: (run) => {
      setSyncNotice(run.summary || `同步完成：更新 ${run.pages_updated} 篇，跳过 ${run.pages_skipped} 篇`)
      void qc.invalidateQueries({ queryKey: ['gov-wiki-overview'] })
    },
    onError: (e: Error) => setSyncNotice(`同步失败：${e.message}`),
  })

  const createQAMut = useMutation({
    mutationFn: () =>
      api.createQA({
        category: qCategory,
        question: qTitle.trim(),
        answer_md: qAnswer.trim(),
        device_model: qModel.trim(),
        carrier: qCarrier.trim(),
        tags: qTags
          .split(/[,，\s]+/)
          .map((t) => t.trim())
          .filter(Boolean),
      }),
    onSuccess: () => {
      setShowNewQA(false)
      setNewQAPreview(false)
      setQTitle('')
      setQAnswer('')
      setQModel('')
      setQCarrier('')
      setQTags('')
      void qc.invalidateQueries({ queryKey: ['gov-wiki-overview'] })
    },
  })

  const updateQAMut = useMutation({
    mutationFn: () =>
      api.updateQA(editingQAId, {
        category: editCategory,
        question: editTitle.trim(),
        answer_md: editAnswer.trim(),
        device_model: editModel.trim(),
        carrier: editCarrier.trim(),
        tags: editTags
          .split(/[,，\s]+/)
          .map((t) => t.trim())
          .filter(Boolean),
      }),
    onSuccess: () => {
      setEditingQAId('')
      setEditQAPreview(false)
      void qc.invalidateQueries({ queryKey: ['gov-wiki-overview'] })
    },
  })

  function startEditQA(qa: KnowledgeQA) {
    setEditingQAId(qa.id)
    setEditQAPreview(false)
    setEditCategory(qa.category || 'ups_power')
    setEditTitle(qa.question || '')
    setEditAnswer(qa.answer_md || '')
    setEditModel(qa.device_model || '')
    setEditCarrier(qa.carrier || '')
    setEditTags((qa.tags || []).join(', '))
  }

  const saveCfgMut = useMutation({
    mutationFn: () =>
      api.saveWikiConfig({
        provider: cfgProvider,
        base_url: cfgBaseURL,
        space_key: cfgSpace,
        api_token: cfgToken,
        auto_sync_on_close: cfgAuto,
        enabled: true,
      }),
    onSuccess: () => {
      setCfgEdits({})
      setCfgMsg('Wiki 外部同步通道配置已保存')
      void qc.invalidateQueries({ queryKey: ['gov-wiki-config'] })
    },
    onError: (e: Error) => setCfgMsg(`保存失败：${e.message}`),
  })

  const pages = useMemo(() => wikiOv?.pages ?? [], [wikiOv?.pages])
  const qas = useMemo(() => wikiOv?.qas ?? [], [wikiOv?.qas])
  const runs = wikiOv?.runs ?? []
  const sharedAccess = wikiOv?.shared_access === true
  const canEditWiki = sharedAccess && canApprove

  const groupedSections = useMemo(() => {
    const map = new Map<string, WikiSyncPage[]>()
    for (const p of pages) {
      const arr = map.get(p.section) ?? []
      arr.push(p)
      map.set(p.section, arr)
    }
    return SECTION_ORDER.filter((s) => map.has(s))
      .concat(Array.from(map.keys()).filter((s) => !SECTION_ORDER.includes(s)))
      .map((sec) => ({ section: sec, items: map.get(sec)! }))
  }, [pages])

  const activeDoc = pages.find((p) => p.doc_key === selectedDocKey) ?? pages[0]

  const filteredQAs = useMemo(() => {
    const q = qaKeyword.trim().toLowerCase()
    return qas.filter((item) => {
      if (qaCat && item.category !== qaCat) return false
      if (!q) return true
      return (
        item.question.toLowerCase().includes(q) ||
        item.answer_md.toLowerCase().includes(q) ||
        item.device_model.toLowerCase().includes(q) ||
        item.carrier.toLowerCase().includes(q) ||
        item.tags.some((t) => t.toLowerCase().includes(q))
      )
    })
  }, [qas, qaCat, qaKeyword])

  const lastRun = runs[0]

  return (
    <div className="space-y-5">
      {/* Top Action & Archive Health Bar */}
      <div className="dcim-card p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold">Wiki 知识库、活台账存档与 QA 手册</h2>
            <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
              变更自动触发增量同步与历史版本留存 · 共 {pages.length} 篇活文档 · {qas.length} 条标准 QA
              {lastRun ? ` · 最近（${lastRun.trigger_mode}）：${lastRun.pages_updated} 更新 / ${lastRun.pages_skipped} 跳过` : ''}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 text-xs">
            <a
              href="/api/v1/governance/wiki/export.zip"
              className="sw-btn-ghost py-1.5 px-3 inline-flex items-center gap-1.5"
            >
              <Download size={13} />
              <span>导出 Markdown 知识库 (.zip)</span>
            </a>
            {canEditWiki && (
              <button
                type="button"
                disabled={syncMut.isPending}
                onClick={() => syncMut.mutate()}
                className="sw-btn py-1.5 px-3 inline-flex items-center gap-1.5"
              >
                <RefreshCw size={13} className={syncMut.isPending ? 'animate-spin' : ''} />
                <span>{syncMut.isPending ? '同步归档中...' : '立即同步归档到 Wiki'}</span>
              </button>
            )}
          </div>
        </div>

        {syncNotice && (
          <div className="px-3 py-2 border border-emerald-500/35 bg-emerald-500/10 text-emerald-400 text-xs font-mono">
            {syncNotice}
          </div>
        )}

        {/* Section Switch Tabs */}
        <div className="sw-scroll-tabs text-xs pt-1 pb-0.5">
          <button
            type="button"
            onClick={() => setTab('docs')}
            className={`sw-tab py-1.5 px-3 inline-flex items-center gap-1.5 ${tab === 'docs' ? 'sw-tab-active' : ''}`}
          >
            <FolderTree size={13} />
            <span>Wiki 活台账与归档 ({pages.length})</span>
          </button>
          <button
            type="button"
            onClick={() => setTab('qa')}
            className={`sw-tab py-1.5 px-3 inline-flex items-center gap-1.5 ${tab === 'qa' ? 'sw-tab-active' : ''}`}
          >
            <BookOpen size={13} />
            <span>运维 QA 知识库 ({qas.length})</span>
          </button>
          {sharedAccess && (
            <button
              type="button"
              onClick={() => setTab('sync')}
              className={`sw-tab py-1.5 px-3 inline-flex items-center gap-1.5 ${tab === 'sync' ? 'sw-tab-active' : ''}`}
            >
              <Settings2 size={13} />
              <span>同步通道与历史 ({runs.length})</span>
            </button>
          )}
        </div>
      </div>

      {/* Tab 1: 5-Section Wiki Archive & Live Ledger Viewer */}
      {tab === 'docs' && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
          <div className="dcim-card p-4 lg:col-span-3 space-y-4 min-w-0">
            <div className="flex items-center justify-between gap-2">
              <div className="text-xs font-semibold">5 大知识库目录树</div>
              {canEditWiki && (
                <button
                  type="button"
                  onClick={() => {
                    setCreatingDoc(true)
                    setSelectedVersion(null)
                  }}
                  className="sw-btn-ghost py-1 px-2 text-[11px] inline-flex items-center gap-1"
                >
                  <Plus size={12} />
                  <span>新建文档</span>
                </button>
              )}
            </div>
            {isLoading && (
              <div className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
                正在生成活台账与归档目录...
              </div>
            )}
            <div className="space-y-3">
              {groupedSections.map((grp) => (
                <div key={grp.section} className="space-y-1">
                  <div className="px-2 text-[11px] font-mono font-semibold" style={{ color: 'var(--text-3)' }}>
                    {grp.section}
                  </div>
                  {grp.items.map((p) => {
                    const isSel = !creatingDoc && activeDoc?.doc_key === p.doc_key
                    return (
                      <button
                        key={p.doc_key}
                        type="button"
                        onClick={() => {
                          setCreatingDoc(false)
                          setSelectedDocKey(p.doc_key)
                          setSelectedVersion(null)
                        }}
                        className="w-full text-left px-2.5 py-2 text-xs border transition cursor-pointer flex items-center justify-between gap-2"
                        style={{
                          background: isSel ? 'var(--surface-2)' : 'transparent',
                          borderColor: isSel ? 'var(--border-strong)' : 'var(--border)',
                          color: isSel ? 'var(--text)' : 'var(--text-2)',
                        }}
                      >
                        <span className="truncate">{p.title}</span>
                        <span className="text-[10px] font-mono shrink-0" style={{ color: p.manual_override ? '#f59e0b' : 'var(--text-3)' }}>
                          {p.manual_override ? '人工·' : ''}v{p.current_version ?? 1} · {p.content_hash.slice(0, 6)}
                        </span>
                      </button>
                    )
                  })}
                </div>
              ))}
            </div>
          </div>

          <WikiPageDocViewer
            key={creatingDoc ? '__new__' : (activeDoc?.doc_key || '__none__')}
            activeDoc={activeDoc}
            creatingDoc={creatingDoc && canEditWiki}
            onFinishCreate={(docKey) => {
              setCreatingDoc(false)
              if (docKey) setSelectedDocKey(docKey)
              setSelectedVersion(null)
            }}
            onCancelCreate={() => setCreatingDoc(false)}
            selectedVersion={selectedVersion}
            onSelectVersion={setSelectedVersion}
            canEdit={canEditWiki}
            canViewHistory={sharedAccess}
            copiedKey={copiedKey}
            onCopy={(md, key) => {
              void navigator.clipboard.writeText(md)
              setCopiedKey(key)
              setTimeout(() => setCopiedKey(''), 1800)
            }}
          />
        </div>
      )}

      {/* Tab 2: Operational Q&A Knowledge Library */}
      {tab === 'qa' && (
        <div className="dcim-card p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-1.5 text-xs">
              {QA_CATEGORIES.map(([key, label]) => (
                <button
                  key={key || 'all'}
                  type="button"
                  onClick={() => setQaCat(key)}
                  className={`sw-tab py-1 px-2.5 ${qaCat === key ? 'sw-tab-active' : ''}`}
                >
                  {label}
                </button>
              ))}
            </div>

            <div className="flex flex-wrap items-center gap-2 text-xs w-full sm:w-auto">
              <div className="relative flex-1 sm:flex-initial min-w-0">
                <Search size={13} className="absolute left-2.5 top-2.5" style={{ color: 'var(--text-3)' }} />
                <input
                  value={qaKeyword}
                  onChange={(e) => setQaKeyword(e.target.value)}
                  placeholder="搜索症状 / 设备型号 / 标签..."
                  className="dcim-subcard pl-8 pr-3 py-1.5 w-full sm:w-56 text-xs"
                  style={{ color: 'var(--text)' }}
                />
              </div>
              {canWrite && (
                <button
                  type="button"
                  onClick={() => setShowNewQA((v) => !v)}
                  className="sw-btn py-1.5 px-3 inline-flex items-center gap-1"
                >
                  <Plus size={13} />
                  <span>新增 QA 条目</span>
                </button>
              )}
            </div>
          </div>

          {showNewQA && canWrite && (
            <div className="dcim-subcard p-4 space-y-3 text-xs">
              <div className="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
                <select
                  value={qCategory}
                  onChange={(e) => setQCategory(e.target.value)}
                  className="dcim-card px-2.5 py-2"
                  style={{ color: 'var(--text)' }}
                >
                  {QA_CATEGORIES.filter(([k]) => k !== '').map(([k, lbl]) => (
                    <option key={k} value={k}>
                      {lbl}
                    </option>
                  ))}
                </select>
                <input
                  value={qModel}
                  onChange={(e) => setQModel(e.target.value)}
                  placeholder="关联型号（如 APC SRT10K）"
                  className="dcim-card px-2.5 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  value={qCarrier}
                  onChange={(e) => setQCarrier(e.target.value)}
                  placeholder="关联运营商（可选）"
                  className="dcim-card px-2.5 py-2"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  value={qTags}
                  onChange={(e) => setQTags(e.target.value)}
                  placeholder="标签（逗号分隔，如 UPS, 伪双电）"
                  className="dcim-card px-2.5 py-2"
                  style={{ color: 'var(--text)' }}
                />
              </div>
              <input
                value={qTitle}
                onChange={(e) => setQTitle(e.target.value)}
                placeholder="高频问题标题（例如：如何快速验证防火墙主备线路切换耗时？）"
                className="w-full dcim-card px-3 py-2"
                style={{ color: 'var(--text)' }}
              />
              <div className="flex items-center justify-between">
                <span style={{ color: 'var(--text-3)' }}>处置正文（编辑时展示 Markdown 源文件）</span>
                <div className="flex gap-1">
                  <button
                    type="button"
                    onClick={() => setNewQAPreview(false)}
                    className={`sw-tab py-0.5 px-2 text-[11px] ${!newQAPreview ? 'sw-tab-active' : ''}`}
                  >
                    Markdown 源文件
                  </button>
                  <button
                    type="button"
                    onClick={() => setNewQAPreview(true)}
                    className={`sw-tab py-0.5 px-2 text-[11px] ${newQAPreview ? 'sw-tab-active' : ''}`}
                  >
                    实时预览
                  </button>
                </div>
              </div>
              {newQAPreview ? (
                <div className="dcim-card p-3.5 min-h-[112px]">
                  <MarkdownPreview markdown={qAnswer} />
                </div>
              ) : (
                <textarea
                  value={qAnswer}
                  onChange={(e) => setQAnswer(e.target.value)}
                  rows={5}
                  placeholder="标准排查与处置步骤（支持 Markdown 标题、表格、列表与代码块）"
                  className="w-full dcim-card px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              )}
              <div className="flex justify-end gap-2">
                <button type="button" onClick={() => setShowNewQA(false)} className="sw-btn-ghost">
                  取消
                </button>
                <button
                  type="button"
                  disabled={!qTitle.trim() || !qAnswer.trim() || createQAMut.isPending}
                  onClick={() => createQAMut.mutate()}
                  className="sw-btn px-4"
                >
                  {createQAMut.isPending ? '写入中...' : '发布到 QA 知识库'}
                </button>
              </div>
            </div>
          )}

          <div className="space-y-3 text-xs">
            {filteredQAs.map((qa) => {
              const isEditing = canWrite && editingQAId === qa.id
              return (
                <div key={qa.id} className="dcim-subcard p-4 space-y-2.5">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono" style={{ color: 'var(--text-3)' }}>
                          {qa.code}
                        </span>
                        <span className="px-2 py-0.5 border border-sky-500/35 bg-sky-500/12 text-sky-400 font-mono text-[11px]">
                          {qa.category}
                        </span>
                        {qa.device_model && (
                          <span className="px-2 py-0.5 dcim-card font-mono text-[11px]">{qa.device_model}</span>
                        )}
                        {qa.carrier && (
                          <span className="px-2 py-0.5 dcim-card font-mono text-[11px]">{qa.carrier}</span>
                        )}
                      </div>
                      <h3 className="text-sm font-semibold">{qa.question}</h3>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {qa.tags.map((t) => (
                        <span
                          key={t}
                          className="px-2 py-0.5 border text-[10px] font-mono"
                          style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}
                        >
                          #{t}
                        </span>
                      ))}
                      {canWrite && !isEditing && (
                        <button
                          type="button"
                          onClick={() => startEditQA(qa)}
                          className="sw-btn-ghost py-0.5 px-2 inline-flex items-center gap-1 text-[11px]"
                        >
                          <Pencil size={11} />
                          <span>编辑</span>
                        </button>
                      )}
                    </div>
                  </div>
                  {isEditing ? (
                    <div className="dcim-card p-3.5 space-y-3">
                      <div className="grid grid-cols-1 sm:grid-cols-4 gap-2">
                        <select
                          value={editCategory}
                          onChange={(e) => setEditCategory(e.target.value)}
                          className="dcim-subcard px-2.5 py-1.5"
                          style={{ color: 'var(--text)' }}
                        >
                          {QA_CATEGORIES.filter(([k]) => k !== '').map(([k, lbl]) => (
                            <option key={k} value={k}>
                              {lbl}
                            </option>
                          ))}
                        </select>
                        <input
                          value={editModel}
                          onChange={(e) => setEditModel(e.target.value)}
                          placeholder="关联型号"
                          className="dcim-subcard px-2.5 py-1.5 font-mono"
                          style={{ color: 'var(--text)' }}
                        />
                        <input
                          value={editCarrier}
                          onChange={(e) => setEditCarrier(e.target.value)}
                          placeholder="关联运营商"
                          className="dcim-subcard px-2.5 py-1.5"
                          style={{ color: 'var(--text)' }}
                        />
                        <input
                          value={editTags}
                          onChange={(e) => setEditTags(e.target.value)}
                          placeholder="标签（逗号分隔）"
                          className="dcim-subcard px-2.5 py-1.5"
                          style={{ color: 'var(--text)' }}
                        />
                      </div>
                      <input
                        value={editTitle}
                        onChange={(e) => setEditTitle(e.target.value)}
                        placeholder="QA 问题标题"
                        className="w-full dcim-subcard px-3 py-1.5"
                        style={{ color: 'var(--text)' }}
                      />
                      <div className="flex items-center justify-between">
                        <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                          编辑状态 · Markdown 源文件
                        </span>
                        <div className="flex gap-1">
                          <button
                            type="button"
                            onClick={() => setEditQAPreview(false)}
                            className={`sw-tab py-0.5 px-2 text-[11px] ${!editQAPreview ? 'sw-tab-active' : ''}`}
                          >
                            Markdown 源文件
                          </button>
                          <button
                            type="button"
                            onClick={() => setEditQAPreview(true)}
                            className={`sw-tab py-0.5 px-2 text-[11px] ${editQAPreview ? 'sw-tab-active' : ''}`}
                          >
                            实时预览
                          </button>
                        </div>
                      </div>
                      {editQAPreview ? (
                        <div className="p-3.5 border min-h-[120px]" style={{ borderColor: 'var(--border)', background: 'var(--bg)' }}>
                          <MarkdownPreview markdown={editAnswer} />
                        </div>
                      ) : (
                        <textarea
                          value={editAnswer}
                          onChange={(e) => setEditAnswer(e.target.value)}
                          rows={6}
                          className="w-full dcim-subcard px-3 py-2 font-mono text-xs leading-relaxed"
                          style={{ color: 'var(--text)' }}
                        />
                      )}
                      {updateQAMut.isError && (
                        <div className="text-rose-400 text-[11px] font-mono">
                          保存失败：{(updateQAMut.error as Error).message}
                        </div>
                      )}
                      <div className="flex justify-end gap-2">
                        <button
                          type="button"
                          onClick={() => {
                            setEditingQAId('')
                            setEditQAPreview(false)
                          }}
                          className="sw-btn-ghost py-1 px-3"
                        >
                          取消
                        </button>
                        <button
                          type="button"
                          disabled={!editTitle.trim() || !editAnswer.trim() || updateQAMut.isPending}
                          onClick={() => updateQAMut.mutate()}
                          className="sw-btn py-1 px-4"
                        >
                          {updateQAMut.isPending ? '保存中...' : '保存修改'}
                        </button>
                      </div>
                    </div>
                  ) : (
                    <div
                      className="p-3.5 border"
                      style={{ borderColor: 'var(--border)', background: 'var(--bg)' }}
                    >
                      <MarkdownPreview markdown={qa.answer_md} />
                    </div>
                  )}
                </div>
              )
            })}
            {filteredQAs.length === 0 && (
              <div className="p-8 text-center text-xs" style={{ color: 'var(--text-3)' }}>
                当前筛选下暂无匹配的 QA 条目
              </div>
            )}
          </div>
        </div>
      )}

      {/* Tab 3: External Wiki Adapter Config & Sync History */}
      {sharedAccess && tab === 'sync' && (
        <div className="space-y-5 text-xs">
          {isAdmin && (
            <div className="dcim-card p-5 space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-sm font-semibold">外部 Wiki 同步通道（管理员）</h3>
                <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  Token 脱敏保护
                </span>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-3.5">
                <label className="block space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>目标平台适配器</span>
                  <select
                    value={cfgProvider}
                    onChange={(e) => setCfgEdits((prev) => ({ ...prev, provider: e.target.value }))}
                    className="w-full dcim-subcard px-3 py-2"
                    style={{ color: 'var(--text)' }}
                  >
                    <option value="builtin_markdown">内置 Markdown 知识库包（零外部依赖）</option>
                    <option value="feishu_wiki">飞书知识库 Webhook / OpenAPI</option>
                    <option value="notion">Notion Database / Pages</option>
                    <option value="confluence">Confluence REST API</option>
                    <option value="webhook">通用企业知识库 Webhook</option>
                  </select>
                </label>
                <label className="block space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>知识空间标识 (Space Key)</span>
                  <input
                    value={cfgSpace}
                    onChange={(e) => setCfgEdits((prev) => ({ ...prev, space_key: e.target.value }))}
                    className="w-full dcim-subcard px-3 py-2 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="block space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>推送地址 / Base URL（内置模式可留空）</span>
                  <input
                    value={cfgBaseURL}
                    onChange={(e) => setCfgEdits((prev) => ({ ...prev, base_url: e.target.value }))}
                    placeholder="https://open.feishu.cn/..."
                    className="w-full dcim-subcard px-3 py-2 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="block space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>API Token（未更改可保留 ******）</span>
                  <input
                    type="password"
                    value={cfgToken}
                    onChange={(e) => setCfgEdits((prev) => ({ ...prev, api_token: e.target.value }))}
                    placeholder="输入新 Bearer Token"
                    className="w-full dcim-subcard px-3 py-2 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-3 pt-1 border-t" style={{ borderColor: 'var(--border)' }}>
                <label className="flex items-center gap-2 cursor-pointer">
                  <input type="checkbox" checked={cfgAuto} onChange={(e) => setCfgEdits((prev) => ({ ...prev, auto_sync_on_close: e.target.checked }))} />
                  <span>飞检完结 / 整改闭环 / 月报存档时自动触发增量同步</span>
                </label>
                <div className="flex items-center gap-3">
                  {cfgMsg && <span className="text-emerald-400 font-mono">{cfgMsg}</span>}
                  <button
                    type="button"
                    disabled={saveCfgMut.isPending || !cfgQuery.isSuccess}
                    onClick={() => saveCfgMut.mutate()}
                    className="sw-btn px-5 py-1.5"
                  >
                    {saveCfgMut.isPending ? '保存中...' : '保存通道配置'}
                  </button>
                </div>
              </div>
            </div>
          )}

          <div className="dcim-card p-5 space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">幂等同步归档流水</h3>
              <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                最近 {runs.length} 条记录
              </span>
            </div>
            <div className="overflow-x-auto border" style={{ borderColor: 'var(--border)' }}>
              <table className="sw-table">
                <thead>
                  <tr style={{ background: 'var(--surface-2)' }}>
                    <th>同步时间</th>
                    <th>适配器</th>
                    <th>触发方式</th>
                    <th>变更统计</th>
                    <th>状态</th>
                    <th>摘要</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map((r) => (
                    <tr key={r.id}>
                      <td className="font-mono whitespace-nowrap">{new Date(r.created_at).toLocaleString()}</td>
                      <td className="font-mono whitespace-nowrap">{r.provider}</td>
                      <td className="font-mono whitespace-nowrap">{r.trigger_mode}</td>
                      <td className="font-mono whitespace-nowrap tabular-nums">
                        总 {r.pages_total} · 写 {r.pages_updated} · 跳 {r.pages_skipped}
                      </td>
                      <td className="whitespace-nowrap">
                        <StatusBadge
                          status={r.status === 'success' ? 'online' : r.status === 'partial' ? 'warning' : 'critical'}
                          label={r.status === 'success' ? '成功' : r.status === 'partial' ? '局部降级' : '失败'}
                        />
                      </td>
                      <td style={{ color: 'var(--text-2)' }}>{r.summary}</td>
                    </tr>
                  ))}
                  {runs.length === 0 && (
                    <tr>
                      <td colSpan={6} className="text-center py-6" style={{ color: 'var(--text-3)' }}>
                        暂无 Wiki 同步执行记录
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
