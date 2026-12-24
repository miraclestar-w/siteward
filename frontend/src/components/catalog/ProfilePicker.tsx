import { useEffect, useMemo, useRef, useState } from 'react'
import { ChevronDown, Plus, Search, X } from 'lucide-react'
import type { DeviceProfile } from '../../api/types'
import { DeviceCategoryIcon, categoryMeta, formFactorMeta } from '../rack/DeviceCategoryIcon'
import { DynamicFaceplateSVG } from './DynamicFaceplateSVG'

export interface ProfilePickerProps {
  profiles: DeviceProfile[]
  value: string
  onChange: (profileId: string) => void
  onQuickCreate?: () => void
  placeholder?: string
  disabled?: boolean
}

export function ProfilePicker({
  profiles,
  value,
  onChange,
  onQuickCreate,
  placeholder = '搜索并选择硬件设备型号...',
  disabled = false,
}: ProfilePickerProps) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [catFilter, setCatFilter] = useState('all')
  const wrapRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)

  const activeProfiles = useMemo(
    () => profiles.filter((p) => !p.is_archived || p.id === value),
    [profiles, value],
  )

  const selected = useMemo(
    () => activeProfiles.find((p) => p.id === value) || activeProfiles[0],
    [activeProfiles, value],
  )

  const categories = useMemo(() => {
    const set = new Set<string>()
    for (const p of activeProfiles) set.add(p.category)
    return Array.from(set)
  }, [activeProfiles])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return activeProfiles.filter((p) => {
      if (catFilter !== 'all' && p.category !== catFilter) return false
      if (!q) return true
      return (
        p.model.toLowerCase().includes(q) ||
        p.vendor.toLowerCase().includes(q) ||
        p.slug.toLowerCase().includes(q) ||
        categoryMeta(p.category).label.toLowerCase().includes(q) ||
        formFactorMeta(p.form_factor, p.u_size).label.toLowerCase().includes(q)
      )
    })
  }, [activeProfiles, query, catFilter])

  useEffect(() => {
    if (!open) return
    const onDocClick = (e: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', onDocClick)
    return () => document.removeEventListener('mousedown', onDocClick)
  }, [open])

  useEffect(() => {
    if (open) {
      setTimeout(() => inputRef.current?.focus(), 0)
    }
  }, [open])

  return (
    <div ref={wrapRef} className="relative">
      <button
        type="button"
        disabled={disabled}
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="listbox"
        aria-expanded={open}
        className="w-full dcim-subcard px-2.5 py-1.5 flex items-center justify-between gap-2 text-left text-xs disabled:opacity-50"
        style={{ color: 'var(--text)' }}
      >
        {selected ? (
          <div className="flex items-center gap-2 min-w-0">
            <DeviceCategoryIcon category={selected.category} size={12} />
            <div className="min-w-0">
              <div className="truncate font-medium">
                {selected.vendor} · {selected.model}
              </div>
              <div className="text-[10px] font-mono truncate" style={{ color: 'var(--text-3)' }}>
                {categoryMeta(selected.category).label} · {selected.u_size > 0 ? `${selected.u_size}U` : formFactorMeta(selected.form_factor, selected.u_size).short} · {selected.rated_power_w}W
                {selected.weight_kg ? ` · ${selected.weight_kg}kg` : ''}
                {(selected.port_layout?.length || 0) > 0
                  ? ` · ${selected.port_layout.reduce((a, g) => a + g.count, 0)}口`
                  : ''}
              </div>
            </div>
          </div>
        ) : (
          <span style={{ color: 'var(--text-3)' }}>{placeholder}</span>
        )}
        <ChevronDown size={14} className={`shrink-0 transition-transform ${open ? 'rotate-180' : ''}`} />
      </button>

      {open && (
        <div
          className="absolute z-50 left-0 right-0 mt-1 border shadow-2xl p-2.5 space-y-2 min-w-[300px]"
          style={{ background: 'var(--surface-2, #111622)', borderColor: 'var(--border)' }}
        >
          {/* Search box */}
          <div className="relative">
            <Search size={12} className="absolute left-2.5 top-2.5" style={{ color: 'var(--text-3)' }} />
            <input
              ref={inputRef}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="输入厂商、型号、分类或 Slug..."
              className="w-full dcim-card pl-7 pr-7 py-1.5 text-xs"
              style={{ color: 'var(--text)' }}
            />
            {query && (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={() => setQuery('')}
                className="absolute right-2 top-2 text-slate-400 hover:text-slate-200"
              >
                <X size={12} />
              </button>
            )}
          </div>

          {/* Quick Category Pills */}
          <div className="flex flex-wrap gap-1 max-h-16 overflow-y-auto">
            <button
              type="button"
              onClick={() => setCatFilter('all')}
              className={`px-2 py-0.5 text-[10px] border cursor-pointer ${
                catFilter === 'all' ? 'border-sky-400 text-sky-300 bg-sky-500/10' : 'border-transparent text-slate-400'
              }`}
            >
              全部 ({activeProfiles.length})
            </button>
            {categories.map((cat) => (
              <button
                key={cat}
                type="button"
                onClick={() => setCatFilter(cat)}
                className={`px-2 py-0.5 text-[10px] border cursor-pointer ${
                  catFilter === cat ? 'border-sky-400 text-sky-300 bg-sky-500/10' : 'border-transparent text-slate-400'
                }`}
              >
                {categoryMeta(cat).label}
              </button>
            ))}
          </div>

          {/* Scrollable List */}
          <div role="listbox" className="max-h-60 overflow-y-auto divide-y" style={{ borderColor: 'var(--border)' }}>
            {filtered.map((p) => {
              const isSel = selected?.id === p.id
              const ports = (p.port_layout || []).reduce((a, g) => a + g.count, 0)
              return (
                <button
                  key={p.id}
                  type="button"
                  role="option"
                  aria-selected={isSel}
                  onClick={() => {
                    onChange(p.id)
                    setOpen(false)
                  }}
                  className={`w-full px-2 py-2 flex items-center justify-between gap-2 text-left hover:bg-white/[0.04] transition cursor-pointer ${
                    isSel ? 'bg-sky-500/10' : ''
                  }`}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <DeviceCategoryIcon category={p.category} size={12} />
                    <div className="min-w-0">
                      <div className="text-xs font-medium truncate" style={{ color: 'var(--text)' }}>
                        {p.vendor} · {p.model}
                      </div>
                      <div className="text-[10px] font-mono truncate" style={{ color: 'var(--text-3)' }}>
                        {categoryMeta(p.category).label} · {p.u_size > 0 ? `${p.u_size}U` : formFactorMeta(p.form_factor, p.u_size).short} · {p.rated_power_w}W
                        {p.weight_kg ? ` · ${p.weight_kg}kg` : ''}
                        {ports > 0 ? ` · ${ports}口` : ''}
                        {p.source === 'custom' ? ' · 自定义' : p.source === 'netbox' ? ' · NetBox' : ''}
                      </div>
                    </div>
                  </div>
                  <div className="w-20 h-7 shrink-0 hidden sm:flex items-center justify-center overflow-hidden">
                    <DynamicFaceplateSVG
                      category={p.category}
                      vendor={p.vendor}
                      model={p.model}
                      uSize={p.u_size}
                      formFactor={p.form_factor}
                      portLayout={p.port_layout}
                      frontImageUrl={p.front_image_url}
                      compact
                      className="w-full h-full"
                    />
                  </div>
                </button>
              )
            })}
            {filtered.length === 0 && (
              <div className="py-6 text-center text-[11px]" style={{ color: 'var(--text-3)' }}>
                未找到匹配的型号
              </div>
            )}
          </div>

          {onQuickCreate && (
            <div className="pt-1.5 border-t" style={{ borderColor: 'var(--border)' }}>
              <button
                type="button"
                onClick={() => {
                  setOpen(false)
                  onQuickCreate()
                }}
                className="w-full sw-btn-ghost py-1.5 text-[11px] inline-flex items-center justify-center gap-1 text-sky-400"
              >
                <Plus size={12} />
                <span>找不到型号？立即新建自定义设备型号</span>
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
