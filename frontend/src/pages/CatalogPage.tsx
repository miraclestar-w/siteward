import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronRight, FileUp, Search } from 'lucide-react'
import { api } from '../api/client'
import type { DeviceProfile } from '../api/types'
import { DeviceCategoryIcon, categoryMeta } from '../components/rack/DeviceCategoryIcon'

const CATEGORY_ORDER = [
  'switch',
  'router',
  'firewall',
  'server',
  'ups',
  'ups_battery',
  'pdu',
  'odf',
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

export function CatalogPage({ isAdmin = false }: { isAdmin?: boolean }) {
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['profiles'], queryFn: api.profiles })
  const items = useMemo(() => data?.items ?? [], [data?.items])

  const [keyword, setKeyword] = useState('')
  const [catFilter, setCatFilter] = useState('all')
  const [vendorFilter, setVendorFilter] = useState('all')
  const [expandedCats, setExpandedCats] = useState<Set<string>>(() => new Set(['switch', 'ups']))
  const [expandedSlug, setExpandedSlug] = useState<string>('')
  const [importOpen, setImportOpen] = useState(false)
  const [netboxYaml, setNetboxYaml] = useState('')
  const [importCat, setImportCat] = useState('switch')
  const [importResult, setImportResult] = useState('')

  const importMut = useMutation({
    mutationFn: () => api.importNetBoxProfile(netboxYaml, importCat),
    onSuccess: (res) => {
      setImportResult(`已转换并导入物模型：${res.slug}`)
      setNetboxYaml('')
      void qc.invalidateQueries({ queryKey: ['profiles'] })
    },
    onError: (e: Error) => setImportResult(`导入失败：${e.message}`),
  })

  const vendors = useMemo(
    () => Array.from(new Set(items.map((p) => p.vendor))).sort((a, b) => a.localeCompare(b)),
    [items],
  )

  const categoriesPresent = useMemo(() => {
    const present = new Set(items.map((p) => p.category))
    return CATEGORY_ORDER.filter((c) => present.has(c)).concat(
      Array.from(present).filter((c) => !CATEGORY_ORDER.includes(c)),
    )
  }, [items])

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return items.filter((p) => {
      if (catFilter !== 'all' && p.category !== catFilter) return false
      if (vendorFilter !== 'all' && p.vendor !== vendorFilter) return false
      if (!q) return true
      return (
        p.model.toLowerCase().includes(q) ||
        p.vendor.toLowerCase().includes(q) ||
        p.slug.toLowerCase().includes(q) ||
        JSON.stringify(p.specs || {}).toLowerCase().includes(q)
      )
    })
  }, [items, keyword, catFilter, vendorFilter])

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

  const hasActiveFilter = keyword.trim() !== '' || catFilter !== 'all' || vendorFilter !== 'all'

  const toggleCategory = (cat: string) => {
    setExpandedCats((prev) => {
      const next = new Set(prev)
      if (next.has(cat)) next.delete(cat)
      else next.add(cat)
      return next
    })
  }

  return (
    <div className="space-y-5">
      {/* Search & Filter Header */}
      <div className="dcim-card p-4 sm:p-5 space-y-4">
        <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold">标准设备物模型库</h2>
            <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
              按设备类型分组折叠展示 · 共 {items.length} 款标准型号（当前匹配 {filtered.length} 款）
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 text-xs w-full sm:w-auto">
            <div className="relative flex-1 sm:flex-initial min-w-[160px]">
              <Search size={13} className="absolute left-2.5 top-2.5" style={{ color: 'var(--text-3)' }} />
              <input
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder="搜索型号 / 厂商 / 规格..."
                className="dcim-subcard pl-8 pr-3 py-1.5 w-full sm:w-52 text-xs"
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

            <button
              type="button"
              onClick={() => setExpandedCats(new Set(grouped.map((g) => g.category)))}
              className="sw-btn-ghost py-1.5 px-2.5"
            >
              全部展开
            </button>
            <button
              type="button"
              onClick={() => setExpandedCats(new Set())}
              className="sw-btn-ghost py-1.5 px-2.5"
            >
              全部收起
            </button>
            {isAdmin && (
              <button
                type="button"
                onClick={() => setImportOpen((v) => !v)}
                className="sw-btn py-1.5 px-2.5 inline-flex items-center gap-1"
              >
                <FileUp size={13} />
                <span>导入 NetBox YAML</span>
              </button>
            )}
          </div>
        </div>

        {importOpen && isAdmin && (
          <div className="dcim-subcard p-4 space-y-3 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-semibold">从 NetBox devicetype-library 导入设备模板</span>
              <select
                value={importCat}
                onChange={(e) => setImportCat(e.target.value)}
                className="dcim-card px-2.5 py-1 text-xs"
                style={{ color: 'var(--text)' }}
              >
                {CATEGORY_ORDER.map((c) => (
                  <option key={c} value={c}>
                    {categoryMeta(c).label} ({c})
                  </option>
                ))}
              </select>
            </div>
            <textarea
              value={netboxYaml}
              onChange={(e) => setNetboxYaml(e.target.value)}
              rows={5}
              placeholder="粘贴 NetBox devicetype YAML（含 manufacturer / model / u_height / interfaces / console-ports）"
              className="w-full dcim-card p-2.5 font-mono text-[11px]"
              style={{ color: 'var(--text)' }}
            />
            <div className="flex items-center justify-between gap-2">
              <span className="font-mono text-[11px]" style={{ color: importResult.includes('失败') ? '#f43f5e' : '#10b981' }}>
                {importResult}
              </span>
              <button
                type="button"
                disabled={!netboxYaml.trim() || importMut.isPending}
                onClick={() => importMut.mutate()}
                className="sw-btn px-4"
              >
                {importMut.isPending ? '转换入库中...' : '转换并入库'}
              </button>
            </div>
          </div>
        )}

        {/* Category Filter Tabs */}
        <div className="sw-scroll-tabs text-xs pb-0.5">
          <button
            type="button"
            onClick={() => setCatFilter('all')}
            className={`sw-tab py-1 px-2.5 ${catFilter === 'all' ? 'sw-tab-active' : ''}`}
          >
            全部分类 ({items.length})
          </button>
          {categoriesPresent.map((cat) => {
            const cnt = items.filter((p) => p.category === cat).length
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

      {/* Collapsible Category Groups (Never flat-dumped) */}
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
                  {isOpen ? '点击收起' : '点击展开型号与采集参数'}
                </span>
              </button>

              {isOpen && (
                <div className="px-5 pb-5 pt-2 border-t grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4" style={{ borderColor: 'var(--border)' }}>
                  {grp.items.map((p) => {
                    const detailOpen = expandedSlug === p.slug
                    const proto = String((p.collect_template as Record<string, unknown>)?.primary_protocol || 'snmp')
                    return (
                      <div key={p.id} className="dcim-subcard p-4 flex flex-col justify-between gap-3">
                        <div className="space-y-1.5">
                          <div className="flex items-center justify-between gap-2 text-[11px] font-mono">
                            <span style={{ color: 'var(--text-3)' }}>
                              {p.vendor} · {p.u_size}U · {p.rated_power_w}W
                            </span>
                            <span className="px-1.5 py-0.5 border border-[#2c313c] text-sky-400">
                              {proto.toUpperCase()}
                            </span>
                          </div>
                          <div className="text-xs font-semibold">{p.model}</div>
                        </div>

                        {p.front_image_url && (
                          <div
                            className="p-2.5 border flex items-center justify-center"
                            style={{ background: '#0a0a0c', borderColor: 'var(--border)' }}
                          >
                            <img src={p.front_image_url} alt={p.model} className="max-h-11 w-auto object-contain" />
                          </div>
                        )}

                        <div className="text-[11px] space-y-1 pt-2 border-t font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-2)' }}>
                          {Object.entries(p.specs || {})
                            .slice(0, detailOpen ? 8 : 2)
                            .map(([k, v]) => (
                              <div key={k} className="flex justify-between gap-2">
                                <span style={{ color: 'var(--text-3)' }}>{k}</span>
                                <span className="truncate">{String(v)}</span>
                              </div>
                            ))}
                        </div>

                        <div className="flex items-center justify-between text-[11px] font-mono pt-1" style={{ color: 'var(--text-3)' }}>
                          <span>{p.port_layout?.length || 0} 组端口模板</span>
                          <button
                            type="button"
                            onClick={() => setExpandedSlug(detailOpen ? '' : p.slug)}
                            className="text-sky-400 hover:underline cursor-pointer"
                          >
                            {detailOpen ? '收起参数' : '更多规格'}
                          </button>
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
            未找到匹配的标准设备型号，请更换关键词或重置筛选条件
          </div>
        )}
      </div>
    </div>
  )
}
