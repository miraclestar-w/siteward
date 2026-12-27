import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Archive,
  ArchiveRestore,
  ChevronRight,
  Copy,
  Download,
  Edit3,
  FileUp,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  Trash2,
} from 'lucide-react'
import { api } from '../api/client'
import type { DeviceProfile } from '../api/types'
import { DynamicFaceplateSVG } from '../components/catalog/DynamicFaceplateSVG'
import { ProfileEditorModal } from '../components/catalog/ProfileEditorModal'
import { ProfileYamlModal } from '../components/catalog/ProfileYamlModal'
import { DeviceCategoryIcon, FORM_FACTOR_OPTIONS, categoryMeta, formFactorMeta } from '../components/rack/DeviceCategoryIcon'
import { ModalShell } from '../components/ui/ModalShell'
import { StatusBadge } from '../components/ui/StatusBadge'
import { downloadBlob } from '../lib/download'

const CATEGORY_ORDER = [
  'switch',
  'router',
  'firewall',
  'server',
  'storage',
  'kvm',
  'ups',
  'ups_battery',
  'pdu',
  'patch_panel',
  'odf',
  'cable_manager',
  'blank_panel',
  'shelf',
  'ap',
  'ac',
  'access_control',
  'camera',
  'nvr',
  'temp_humi',
  'water_leak',
  'io_module',
  'gateway',
]

function eolBadge(eolDate?: string | null): { label: string; color: string } | null {
  if (!eolDate) return null
  const t = Date.parse(eolDate)
  if (Number.isNaN(t)) return null
  const days = Math.ceil((t - Date.now()) / (24 * 3600 * 1000))
  if (days < 0) return { label: `已过保 (${eolDate})`, color: '#f43f5e' }
  if (days <= 180) return { label: `${days}天内过保`, color: '#f59e0b' }
  return null
}

function sourceLabel(src?: string): { label: string; color: string } {
  switch (src) {
    case 'custom':
      return { label: '自定义', color: '#38bdf8' }
    case 'netbox':
      return { label: 'NetBox', color: '#a78bfa' }
    default:
      return { label: '内置', color: '#94a3b8' }
  }
}

export function CatalogPage({
  isAdmin = false,
  canEdit = false,
  onOpenDevice,
  onOpenRoom,
}: {
  isAdmin?: boolean
  canEdit?: boolean
  onOpenDevice?: (deviceId: string) => void
  onOpenRoom?: (roomId: string) => void
}) {
  const qc = useQueryClient()
  const allowEdit = canEdit || isAdmin
  const { data } = useQuery({ queryKey: ['profiles'], queryFn: api.profiles })
  const items = useMemo(() => data?.items ?? [], [data?.items])

  const [keyword, setKeyword] = useState('')
  const [catFilter, setCatFilter] = useState('all')
  const [vendorFilter, setVendorFilter] = useState('all')
  const [formFactorFilter, setFormFactorFilter] = useState<string>('all')
  const [sourceFilter, setSourceFilter] = useState<'all' | 'builtin' | 'custom' | 'netbox'>('all')
  const [eolOnly, setEolOnly] = useState(false)
  const [showArchived, setShowArchived] = useState(false)
  const [expandedCats, setExpandedCats] = useState<Set<string>>(() => new Set(['switch', 'server', 'ups', 'ups_battery', 'patch_panel']))
  const [expandedSlug, setExpandedSlug] = useState<string>('')
  const [usageTarget, setUsageTarget] = useState<DeviceProfile | null>(null)

  const { data: usageData, isLoading: usageLoading } = useQuery({
    queryKey: ['profile-devices', usageTarget?.id],
    queryFn: () => api.profileDevices(usageTarget!.id),
    enabled: Boolean(usageTarget?.id),
  })

  const [editorTarget, setEditorTarget] = useState<{ open: boolean; profile: DeviceProfile | null }>({
    open: false,
    profile: null,
  })
  const [yamlModalOpen, setYamlModalOpen] = useState(false)
  const [toast, setToast] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null)

  const notify = (kind: 'ok' | 'err', text: string) => {
    setToast({ kind, text })
  }

  const cloneMut = useMutation({
    mutationFn: (p: DeviceProfile) => api.cloneProfile(p.id),
    onSuccess: (cloned) => {
      void qc.invalidateQueries({ queryKey: ['profiles'] })
      notify('ok', `已克隆为自定义型号：${cloned.vendor} ${cloned.model}`)
      setEditorTarget({ open: true, profile: cloned })
    },
    onError: (e: Error) => notify('err', `克隆失败：${e.message}`),
  })

  const resetMut = useMutation({
    mutationFn: (p: DeviceProfile) => api.resetProfileDefault(p.id),
    onSuccess: (p) => {
      void qc.invalidateQueries({ queryKey: ['profiles'] })
      notify('ok', `已将 ${p.vendor} ${p.model} 恢复为出厂标准参数`)
    },
    onError: (e: Error) => notify('err', `恢复失败：${e.message}`),
  })

  const archiveMut = useMutation({
    mutationFn: ({ id, archived }: { id: string; archived: boolean }) => api.archiveProfile(id, archived),
    onSuccess: (p) => {
      void qc.invalidateQueries({ queryKey: ['profiles'] })
      notify('ok', p.is_archived ? `已归档 ${p.model}` : `已恢复启用 ${p.model}`)
    },
    onError: (e: Error) => notify('err', `操作失败：${e.message}`),
  })

  const deleteMut = useMutation({
    mutationFn: (id: string) => api.deleteProfile(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['profiles'] })
      notify('ok', '已删除未引用的自定义型号')
    },
    onError: (e: Error) => notify('err', `删除失败：${e.message}`),
  })

  const syncPortsMut = useMutation({
    mutationFn: (id: string) => api.syncProfilePorts(id),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['devices'] })
      void qc.invalidateQueries({ queryKey: ['devices-all'] })
      notify('ok', `安全增量补口完成：检查 ${res.devices_checked} 台设备，新增 ${res.ports_added} 个缺失端口`)
    },
    onError: (e: Error) => notify('err', `增量补口失败：${e.message}`),
  })

  const handleExportYaml = async (p: DeviceProfile) => {
    try {
      const res = await api.exportProfileYaml(p.id)
      downloadBlob(res.yaml, `${res.slug}.yaml`, 'application/x-yaml;charset=utf-8')
      notify('ok', `已导出 ${res.slug}.yaml`)
    } catch (e) {
      notify('err', `导出失败：${e instanceof Error ? e.message : String(e)}`)
    }
  }

  const stats = useMemo(() => {
    let builtin = 0
    let custom = 0
    let netbox = 0
    let customized = 0
    let eolWarn = 0
    let archived = 0
    let nonRack = 0
    for (const p of items) {
      if (p.is_archived) archived++
      if (p.source === 'custom') custom++
      else if (p.source === 'netbox') netbox++
      else builtin++
      if (p.is_customized) customized++
      if (eolBadge(p.eol_date)) eolWarn++
      if (p.form_factor && p.form_factor !== 'rack') nonRack++
    }
    return { total: items.length, builtin, custom, netbox, customized, eolWarn, archived, nonRack }
  }, [items])

  const vendors = useMemo(
    () => Array.from(new Set(items.map((p) => p.vendor))).sort((a, b) => a.localeCompare(b)),
    [items],
  )

  const categoriesPresent = useMemo(() => {
    const present = new Set(items.filter((p) => showArchived || !p.is_archived).map((p) => p.category))
    return CATEGORY_ORDER.filter((c) => present.has(c)).concat(
      Array.from(present).filter((c) => !CATEGORY_ORDER.includes(c)),
    )
  }, [items, showArchived])

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return items.filter((p) => {
      if (!showArchived && p.is_archived) return false
      if (catFilter !== 'all' && p.category !== catFilter) return false
      if (vendorFilter !== 'all' && p.vendor !== vendorFilter) return false
      if (formFactorFilter !== 'all' && (p.form_factor || (p.u_size > 0 ? 'rack' : 'desktop')) !== formFactorFilter) {
        return false
      }
      if (sourceFilter !== 'all' && (p.source || 'builtin') !== sourceFilter) return false
      if (eolOnly && !eolBadge(p.eol_date)) return false
      if (!q) return true
      return (
        p.model.toLowerCase().includes(q) ||
        p.vendor.toLowerCase().includes(q) ||
        p.slug.toLowerCase().includes(q) ||
        categoryMeta(p.category).label.toLowerCase().includes(q) ||
        formFactorMeta(p.form_factor, p.u_size).label.toLowerCase().includes(q) ||
        JSON.stringify(p.specs || {}).toLowerCase().includes(q)
      )
    })
  }, [items, showArchived, catFilter, vendorFilter, formFactorFilter, sourceFilter, eolOnly, keyword])

  const grouped = useMemo(() => {
    const map = new Map<string, DeviceProfile[]>()
    for (const p of filtered) {
      const list = map.get(p.category) ?? []
      list.push(p)
      map.set(p.category, list)
    }
    const order = CATEGORY_ORDER.filter((c) => map.has(c)).concat(
      Array.from(map.keys()).filter((c) => !CATEGORY_ORDER.includes(c)),
    )
    return order.map((cat) => ({
      category: cat,
      label: categoryMeta(cat).label,
      items: map.get(cat)!,
    }))
  }, [filtered])

  const hasActiveFilter =
    keyword.trim() !== '' ||
    catFilter !== 'all' ||
    vendorFilter !== 'all' ||
    formFactorFilter !== 'all' ||
    sourceFilter !== 'all' ||
    eolOnly

  const toggleCategory = (cat: string) => {
    setExpandedCats((prev) => {
      const next = new Set(prev)
      if (next.has(cat)) next.delete(cat)
      else next.add(cat)
      return next
    })
  }

  return (
    <div className="space-y-4">
      {/* Header & Summary Strip */}
      <div className="dcim-card p-4 sm:p-5 space-y-4">
        <div className="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold">设备型号中心 · Device Model Hub</h2>
            <div className="text-[11px] font-mono mt-0.5 flex flex-wrap gap-x-3 gap-y-1" style={{ color: 'var(--text-3)' }}>
              <span>总计 {stats.total} 款</span>
              <span>内置 {stats.builtin}</span>
              <span className="text-amber-400">塔式/落地/非机架 {stats.nonRack}</span>
              <span className="text-sky-400">自定义 {stats.custom}</span>
              <span className="text-violet-400">NetBox {stats.netbox}</span>
              {stats.customized > 0 && <span className="text-amber-400">已改写内置 {stats.customized}</span>}
              {stats.eolWarn > 0 && <span className="text-rose-400">过保/临保 {stats.eolWarn}</span>}
              <span>当前匹配 {filtered.length} 款</span>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 text-xs">
            {allowEdit && (
              <>
                <button
                  type="button"
                  onClick={() => setEditorTarget({ open: true, profile: null })}
                  className="sw-btn py-1.5 px-3 inline-flex items-center gap-1.5"
                >
                  <Plus size={13} />
                  <span>新建型号</span>
                </button>
                <button
                  type="button"
                  onClick={() => setYamlModalOpen(true)}
                  className="sw-btn-ghost py-1.5 px-3 inline-flex items-center gap-1.5"
                >
                  <FileUp size={13} />
                  <span>导入 YAML / NetBox</span>
                </button>
              </>
            )}
          </div>
        </div>

        {/* Filter Controls */}
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <div className="relative flex-1 min-w-[180px] max-w-xs">
            <Search size={13} className="absolute left-2.5 top-2.5" style={{ color: 'var(--text-3)' }} />
            <input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="搜索型号 / 厂商 / Slug / 规格..."
              className="dcim-subcard pl-8 pr-3 py-1.5 w-full text-xs"
              style={{ color: 'var(--text)' }}
            />
          </div>

          <select
            value={vendorFilter}
            onChange={(e) => setVendorFilter(e.target.value)}
            className="dcim-subcard px-2.5 py-1.5 text-xs"
            style={{ color: 'var(--text-2)' }}
          >
            <option value="all">全部厂商 ({vendors.length})</option>
            {vendors.map((v) => (
              <option key={v} value={v}>
                {v}
              </option>
            ))}
          </select>

          <select
            value={formFactorFilter}
            onChange={(e) => setFormFactorFilter(e.target.value)}
            aria-label="按安装形态筛选"
            className="dcim-subcard px-2.5 py-1.5 text-xs"
            style={{ color: 'var(--text-2)' }}
          >
            <option value="all">全部形态</option>
            {FORM_FACTOR_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>

          <select
            value={sourceFilter}
            onChange={(e) => setSourceFilter(e.target.value as 'all' | 'builtin' | 'custom' | 'netbox')}
            className="dcim-subcard px-2.5 py-1.5 text-xs"
            style={{ color: 'var(--text-2)' }}
          >
            <option value="all">全部来源</option>
            <option value="builtin">内置标准</option>
            <option value="custom">自定义</option>
            <option value="netbox">NetBox 导入</option>
          </select>

          <label className="inline-flex items-center gap-1.5 px-2.5 py-1.5 dcim-subcard cursor-pointer select-none">
            <input type="checkbox" checked={eolOnly} onChange={(e) => setEolOnly(e.target.checked)} />
            <span>仅过保/临保</span>
          </label>

          {stats.archived > 0 && (
            <label className="inline-flex items-center gap-1.5 px-2.5 py-1.5 dcim-subcard cursor-pointer select-none">
              <input type="checkbox" checked={showArchived} onChange={(e) => setShowArchived(e.target.checked)} />
              <span>显示已归档 ({stats.archived})</span>
            </label>
          )}

          <div className="ml-auto flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => setExpandedCats(new Set(grouped.map((g) => g.category)))}
              className="sw-btn-ghost py-1 px-2.5 text-[11px]"
            >
              全部展开
            </button>
            <button
              type="button"
              onClick={() => setExpandedCats(new Set())}
              className="sw-btn-ghost py-1 px-2.5 text-[11px]"
            >
              全部收起
            </button>
          </div>
        </div>

        {toast && (
          <div
            className={`px-3 py-2 text-xs font-mono border flex items-center justify-between gap-2 ${
              toast.kind === 'err'
                ? 'border-rose-500/40 bg-rose-500/10 text-rose-300'
                : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
            }`}
          >
            <span>{toast.text}</span>
            <button type="button" onClick={() => setToast(null)} className="underline text-[11px]">
              关闭
            </button>
          </div>
        )}

        {/* Category Filter Tabs */}
        <div className="sw-scroll-tabs text-xs pb-0.5">
          <button
            type="button"
            onClick={() => setCatFilter('all')}
            className={`sw-tab py-1 px-2.5 ${catFilter === 'all' ? 'sw-tab-active' : ''}`}
          >
            全部分类 ({items.filter((p) => showArchived || !p.is_archived).length})
          </button>
          {categoriesPresent.map((cat) => {
            const cnt = items.filter((p) => (showArchived || !p.is_archived) && p.category === cat).length
            return (
              <button
                key={cat}
                type="button"
                onClick={() => {
                  setCatFilter(cat)
                  setExpandedCats((prev) => new Set(prev).add(cat))
                }}
                className={`sw-tab py-1 px-2.5 inline-flex items-center gap-1.5 ${catFilter === cat ? 'sw-tab-active' : ''}`}
              >
                <DeviceCategoryIcon category={cat} size={12} />
                <span>
                  {categoryMeta(cat).label} ({cnt})
                </span>
              </button>
            )
          })}
        </div>
      </div>

      {/* Collapsible Category Groups */}
      <div className="space-y-3">
        {grouped.map((grp) => {
          const isOpen = hasActiveFilter || expandedCats.has(grp.category)
          return (
            <div key={grp.category} className="dcim-card overflow-hidden">
              <button
                type="button"
                onClick={() => toggleCategory(grp.category)}
                className="w-full px-5 py-3.5 flex items-center justify-between text-left cursor-pointer hover:bg-white/[0.02] transition"
              >
                <div className="flex items-center gap-2.5">
                  <ChevronRight size={14} className={`transition-transform ${isOpen ? 'rotate-90' : ''}`} />
                  <DeviceCategoryIcon category={grp.category} size={15} />
                  <span className="text-sm font-semibold">{grp.label}</span>
                  <span className="px-2 py-0.5 text-[11px] font-mono dcim-subcard" style={{ color: 'var(--text-2)' }}>
                    {grp.items.length} 款
                  </span>
                </div>
                <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                  {isOpen ? '点击收起' : '点击展开型号卡片'}
                </span>
              </button>

              {isOpen && (
                <div
                  className="px-5 pb-5 pt-3 border-t grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4"
                  style={{ borderColor: 'var(--border)' }}
                >
                  {grp.items.map((p) => {
                    const detailOpen = expandedSlug === p.slug
                    const src = sourceLabel(p.source)
                    const eol = eolBadge(p.eol_date)
                    const ff = formFactorMeta(p.form_factor, p.u_size)
                    const totalPorts = (p.port_layout || []).reduce((acc, g) => acc + g.count, 0)
                    return (
                      <div
                        key={p.id}
                        className={`dcim-subcard p-4 flex flex-col justify-between gap-3 ${
                          p.is_archived ? 'opacity-65' : ''
                        }`}
                      >
                        {/* Card Title & Badges */}
                        <div className="space-y-1.5">
                          <div className="flex flex-wrap items-center justify-between gap-1.5 text-[10px] font-mono">
                            <span style={{ color: 'var(--text-3)' }}>
                              {p.vendor} · {p.u_size > 0 ? `${p.u_size}U` : ff.short} · {p.rated_power_w}W
                              {p.weight_kg ? ` · ${p.weight_kg}kg` : ''}
                            </span>
                            <div className="flex flex-wrap items-center gap-1">
                              {p.form_factor && p.form_factor !== 'rack' && (
                                <span
                                  className="px-1.5 py-0.5 border"
                                  style={{ borderColor: `${ff.color}66`, color: ff.color }}
                                >
                                  {ff.short}
                                </span>
                              )}
                              <span
                                className="px-1.5 py-0.5 border"
                                style={{ borderColor: `${src.color}55`, color: src.color }}
                              >
                                {src.label}
                              </span>
                              {p.is_customized && (
                                <span className="px-1.5 py-0.5 border border-amber-500/40 text-amber-400">
                                  已定制
                                </span>
                              )}
                              {p.is_archived && (
                                <span className="px-1.5 py-0.5 border border-slate-500/40 text-slate-400">
                                  已归档
                                </span>
                              )}
                              {(p.power_inputs || 0) >= 2 && (
                                <span className="px-1.5 py-0.5 border border-emerald-500/40 text-emerald-400">
                                  {p.power_inputs}×PSU
                                </span>
                              )}
                              {eol && (
                                <span
                                  className="px-1.5 py-0.5 border"
                                  style={{ borderColor: `${eol.color}66`, color: eol.color }}
                                >
                                  {eol.label}
                                </span>
                              )}
                            </div>
                          </div>
                          <div className="text-xs font-semibold flex items-center justify-between gap-2">
                            <span className="truncate">{p.model}</span>
                            <span className="text-[10px] font-mono shrink-0" style={{ color: 'var(--text-3)' }}>
                              {p.slug}
                            </span>
                          </div>
                        </div>

                        {/* Parametric Dynamic SVG (or custom uploaded real photo) */}
                        <div
                          className="p-2 border flex items-center justify-center h-[88px] overflow-hidden"
                          style={{ background: '#070b14', borderColor: 'var(--border)' }}
                        >
                          <DynamicFaceplateSVG
                            category={p.category}
                            vendor={p.vendor}
                            model={p.model}
                            uSize={p.u_size}
                            formFactor={p.form_factor}
                            portLayout={p.port_layout}
                            frontImageUrl={p.front_image_url}
                            powerInputs={p.power_inputs}
                            className="w-full h-full"
                          />
                        </div>

                        {/* Zero-Noise Fleet & Governance Linkage Strip */}
                        <div
                          className="flex items-center justify-between text-[11px] font-mono px-2.5 py-1.5 border"
                          style={{ borderColor: 'var(--border)', background: 'rgba(255,255,255,0.02)' }}
                        >
                          <button
                            type="button"
                            onClick={() => setUsageTarget(p)}
                            disabled={(p.device_count || 0) === 0}
                            className={`text-left ${(p.device_count || 0) > 0 ? 'text-sky-400 hover:underline cursor-pointer' : 'cursor-default'}`}
                            style={(p.device_count || 0) === 0 ? { color: 'var(--text-3)' } : undefined}
                            title={(p.device_count || 0) > 0 ? '点击下钻查看该型号全网在役设备分布' : '暂无在役设备'}
                          >
                            在役 <strong>{p.device_count || 0}</strong> 台{(p.device_count || 0) > 0 ? ' ↗' : ''}
                          </button>
                          <span style={{ color: (p.incident_count || 0) > 0 ? '#fb7185' : 'var(--text-3)' }}>
                            故障 <strong>{p.incident_count || 0}</strong> 次
                          </span>
                          <span style={{ color: 'var(--text-2)' }}>
                            {totalPorts} 口 / {p.is_full_depth ? '满深' : '半深'}
                          </span>
                        </div>

                        {/* Expandable Specs */}
                        {Object.keys(p.specs || {}).length > 0 && (
                          <div
                            className="text-[11px] space-y-1 pt-2 border-t font-mono"
                            style={{ borderColor: 'var(--border)', color: 'var(--text-2)' }}
                          >
                            {Object.entries(p.specs || {})
                              .slice(0, detailOpen ? 10 : 2)
                              .map(([k, v]) => (
                                <div key={k} className="flex justify-between gap-2">
                                  <span style={{ color: 'var(--text-3)' }}>{k}</span>
                                  <span className="truncate">{String(v)}</span>
                                </div>
                              ))}
                          </div>
                        )}

                        {/* Card Action Footer */}
                        <div
                          className="flex flex-wrap items-center justify-between gap-1.5 pt-2 border-t text-[11px]"
                          style={{ borderColor: 'var(--border)' }}
                        >
                          <div className="flex flex-wrap items-center gap-1">
                            {allowEdit && (
                              <button
                                type="button"
                                onClick={() => setEditorTarget({ open: true, profile: p })}
                                className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1 text-sky-400"
                              >
                                <Edit3 size={11} />
                                <span>编辑</span>
                              </button>
                            )}
                            {allowEdit && (
                              <button
                                type="button"
                                onClick={() => cloneMut.mutate(p)}
                                className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1"
                                title="基于此型号克隆为自定义型号"
                              >
                                <Copy size={11} />
                                <span>克隆</span>
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() => void handleExportYaml(p)}
                              className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1"
                              title="导出 SiteWard YAML 以便团队共享"
                            >
                              <Download size={11} />
                              <span>YAML</span>
                            </button>
                            {allowEdit && (p.device_count || 0) > 0 && totalPorts > 0 && (
                              <button
                                type="button"
                                onClick={() => syncPortsMut.mutate(p.id)}
                                className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1"
                                title="安全增量补口到在役设备（只增不删，不破坏已有连线）"
                              >
                                <RefreshCw size={11} />
                                <span>补口</span>
                              </button>
                            )}
                            {allowEdit && p.source === 'builtin' && p.is_customized && (
                              <button
                                type="button"
                                onClick={() => resetMut.mutate(p)}
                                className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1 text-amber-400"
                                title="恢复为出厂 YAML 标准定义"
                              >
                                <RotateCcw size={11} />
                                <span>恢复默认</span>
                              </button>
                            )}
                            {allowEdit && (
                              <button
                                type="button"
                                onClick={() => archiveMut.mutate({ id: p.id, archived: !p.is_archived })}
                                className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1"
                                title={p.is_archived ? '取消归档' : '归档（新上架选择器将隐藏）'}
                              >
                                {p.is_archived ? <ArchiveRestore size={11} /> : <Archive size={11} />}
                              </button>
                            )}
                            {isAdmin && p.source !== 'builtin' && (p.device_count || 0) === 0 && (
                              <button
                                type="button"
                                onClick={() => {
                                  if (window.confirm(`确认删除自定义型号「${p.vendor} ${p.model}」？`)) {
                                    deleteMut.mutate(p.id)
                                  }
                                }}
                                className="sw-btn-ghost px-2 py-1 inline-flex items-center gap-1 text-rose-400"
                                title="仅允许管理员删除未被设备引用的自定义型号"
                              >
                                <Trash2 size={11} />
                              </button>
                            )}
                          </div>

                          {Object.keys(p.specs || {}).length > 2 && (
                            <button
                              type="button"
                              onClick={() => setExpandedSlug(detailOpen ? '' : p.slug)}
                              className="text-sky-400 hover:underline font-mono text-[10px]"
                            >
                              {detailOpen ? '收起' : '更多规格'}
                            </button>
                          )}
                        </div>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          )
        })}

        {grouped.length === 0 && (
          <div className="dcim-card p-10 text-center text-xs" style={{ color: 'var(--text-3)' }}>
            未找到匹配的设备型号，请更换关键词或点击右上角「新建型号」快速录入
          </div>
        )}
      </div>

      {editorTarget.open && (
        <ProfileEditorModal
          profile={editorTarget.profile}
          onClose={() => setEditorTarget({ open: false, profile: null })}
          onSaved={(saved) => notify('ok', `已保存设备型号：${saved.vendor} ${saved.model}`)}
        />
      )}

      {yamlModalOpen && <ProfileYamlModal isAdmin={isAdmin} onClose={() => setYamlModalOpen(false)} />}

      {usageTarget && (
        <ModalShell
          onClose={() => setUsageTarget(null)}
          title={`型号在役设备下钻 · ${usageTarget.vendor} ${usageTarget.model}`}
          subtitle={`${usageTarget.slug} · ${formFactorMeta(usageTarget.form_factor, usageTarget.u_size).label}${usageTarget.weight_kg ? ` · ${usageTarget.weight_kg}kg` : ''}`}
          maxWidthClass="max-w-3xl"
        >
          <div className="space-y-3 text-xs">
            {usageLoading ? (
              <div className="py-8 text-center font-mono" style={{ color: 'var(--text-3)' }}>
                加载全网在役设备分布...
              </div>
            ) : !usageData || usageData.items.length === 0 ? (
              <div className="py-8 text-center font-mono" style={{ color: 'var(--text-3)' }}>
                当前权限范围内暂无采用该型号的在役设备
              </div>
            ) : (
              <div className="overflow-x-auto border" style={{ borderColor: 'var(--border)' }}>
                <table className="w-full text-left border-collapse text-xs">
                  <thead>
                    <tr className="border-b font-mono text-[11px]" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                      <th className="py-2 px-3">设备名称 / 资产编码</th>
                      <th className="py-2 px-3">所属机房</th>
                      <th className="py-2 px-3">安装位置</th>
                      <th className="py-2 px-3">管理 IP</th>
                      <th className="py-2 px-3">状态</th>
                      <th className="py-2 px-3 text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {usageData.items.map((u) => (
                      <tr key={u.id} className="border-b hover:bg-white/[0.02]" style={{ borderColor: 'var(--border)' }}>
                        <td className="py-2 px-3">
                          <div className="font-semibold">{u.name}</div>
                          {u.asset_tag && (
                            <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                              {u.asset_tag}
                            </div>
                          )}
                        </td>
                        <td className="py-2 px-3">
                          {onOpenRoom ? (
                            <button
                              type="button"
                              onClick={() => {
                                setUsageTarget(null)
                                onOpenRoom(u.room_id)
                              }}
                              className="text-sky-400 hover:underline text-left"
                            >
                              {u.room_name} ({u.room_code})
                            </button>
                          ) : (
                            <span>{u.room_name}</span>
                          )}
                        </td>
                        <td className="py-2 px-3 font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
                          {u.rack_code ? `${u.rack_code} · U${u.u_position || '-'} (${u.mount_face})` : '机房落地/独立部署'}
                        </td>
                        <td className="py-2 px-3 font-mono text-[11px]">{u.mgmt_ip || '-'}</td>
                        <td className="py-2 px-3">
                          <StatusBadge status={u.status as 'online' | 'warning' | 'critical' | 'offline' | 'maintenance' | 'unknown'} />
                        </td>
                        <td className="py-2 px-3 text-right">
                          {onOpenDevice && (
                            <button
                              type="button"
                              onClick={() => {
                                setUsageTarget(null)
                                onOpenDevice(u.id)
                              }}
                              className="sw-btn-ghost px-2 py-0.5 text-[11px] text-sky-400"
                            >
                              检查设备 →
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </ModalShell>
      )}
    </div>
  )
}
