import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { CornerDownLeft, Loader2, Search } from 'lucide-react'
import { api } from '../../api/client'
import type { RoutePage } from '../../lib/navigation'

interface Props {
  open: boolean
  onClose: () => void
  onPickRoom: (roomId: string) => void
  onPickDevice: (deviceId: string) => void
  onPickPage?: (page: RoutePage) => void
}

interface QuickAction {
  id: string
  kind: 'page' | 'room' | 'device' | 'rectification' | 'circuit' | 'incident' | 'wiki'
  title: string
  subtitle: string
  badge: string
  run: () => void
}

const NAV_SHORTCUTS: { page: RoutePage; title: string; subtitle: string; keywords: string }[] = [
  { page: 'governance', title: '风险总览', subtitle: '月度治理看板、必检任务与合规趋势', keywords: 'overview home dashboard 风险 总览 首页 看板' },
  { page: 'inspections', title: '飞检与现场验收', subtitle: '现场打卡、离线暂存与逐项验收', keywords: 'inspection check 飞检 巡检 验收 打卡' },
  { page: 'rectifications', title: '整改工单闭环', subtitle: '四眼复核、SLA 升级与外包整改', keywords: 'rectification ticket sla 整改 工单 复核' },
  { page: 'incidents', title: '故障复盘台账', subtitle: '故障时间线、根因归档与 MTTR 统计', keywords: 'incident outage postmortem 故障 复盘 事故' },
  { page: 'room', title: '机房与机柜视图', subtitle: '42U 机柜立面、供电路线图与二维码标签', keywords: 'room rack floorplan power qr 机房 机柜 供电 标签' },
  { page: 'ledger', title: '专线与责任台账', subtitle: '运营商专线、机房责任人与服务商通讯录', keywords: 'ledger circuit isp vendor 专线 台账 运营商 联系人' },
  { page: 'wiki', title: '运维知识库 Wiki', subtitle: '标准作业手册、应急预案与版本历史', keywords: 'wiki sop doc 知识库 手册 预案 文档' },
  { page: 'catalog', title: '设备型号与面板库', subtitle: 'YAML 设备画像、端口定义与立面图标', keywords: 'catalog profile yaml 型号 面板 设备库' },
  { page: 'settings', title: '系统设置与审计', subtitle: '账号权限、SSO、Webhook、API 令牌、备份与诊断', keywords: 'settings audit backup sso token openapi diagnostics 设置 权限 审计 备份 令牌 诊断' },
]

export function CommandPalette({ open, onClose, onPickRoom, onPickDevice, onPickPage }: Props) {
  const [query, setQuery] = useState('')
  const [debouncedQuery, setDebouncedQuery] = useState('')
  const [activeIdx, setActiveIdx] = useState(0)

  useEffect(() => {
    if (!open) {
      setQuery('')
      setDebouncedQuery('')
      setActiveIdx(0)
      return
    }
    const trimmed = query.trim()
    if (!trimmed) {
      setDebouncedQuery('')
      return
    }
    const timer = setTimeout(() => setDebouncedQuery(trimmed), 150)
    return () => clearTimeout(timer)
  }, [open, query])

  const { data: locData } = useQuery({
    queryKey: ['locations'],
    queryFn: api.locationsTree,
    enabled: open && debouncedQuery === '',
  })

  const { data: searchData, isFetching: searching } = useQuery({
    queryKey: ['global-search', debouncedQuery],
    queryFn: () => api.globalSearch(debouncedQuery, 6),
    enabled: open && debouncedQuery.length > 0,
    staleTime: 15_000,
  })

  const sections = useMemo(() => {
    const q = query.trim().toLowerCase()
    const jumpPage = (page: RoutePage) => () => {
      onPickPage?.(page)
      onClose()
    }

    const pages: QuickAction[] = onPickPage
      ? NAV_SHORTCUTS.filter(
          (n) =>
            !q ||
            n.title.toLowerCase().includes(q) ||
            n.subtitle.toLowerCase().includes(q) ||
            n.keywords.toLowerCase().includes(q),
        )
          .slice(0, q ? 5 : 4)
          .map((n) => ({
            id: `page:${n.page}`,
            kind: 'page',
            title: n.title,
            subtitle: n.subtitle,
            badge: '模块',
            run: jumpPage(n.page),
          }))
      : []

    const rooms: QuickAction[] =
      debouncedQuery.length > 0
        ? (searchData?.rooms ?? []).map((rm) => ({
            id: `room:${rm.id}`,
            kind: 'room',
            title: rm.title,
            subtitle: rm.subtitle,
            badge: rm.badge,
            run: () => {
              onPickRoom(rm.id)
              onClose()
            },
          }))
        : (locData?.rooms ?? [])
            .filter((r) => !q || r.name.toLowerCase().includes(q) || r.code.toLowerCase().includes(q))
            .slice(0, 6)
            .map((rm) => ({
              id: `room:${rm.id}`,
              kind: 'room',
              title: rm.name,
              subtitle: rm.code,
              badge: `${rm.rack_count} 柜`,
              run: () => {
                onPickRoom(rm.id)
                onClose()
              },
            }))

    const devs: QuickAction[] = (searchData?.devices ?? []).map((d) => ({
      id: `dev:${d.id}`,
      kind: 'device',
      title: d.title,
      subtitle: d.subtitle,
      badge: d.badge || d.status || '设备',
      run: () => {
        onPickDevice(d.id)
        onClose()
      },
    }))

    const rects: QuickAction[] = (searchData?.rectifications ?? []).map((r) => ({
      id: `rect:${r.id}`,
      kind: 'rectification',
      title: r.title,
      subtitle: r.subtitle,
      badge: r.badge,
      run: jumpPage('rectifications'),
    }))

    const circuits: QuickAction[] = (searchData?.circuits ?? []).map((c) => ({
      id: `circ:${c.id}`,
      kind: 'circuit',
      title: c.title,
      subtitle: c.subtitle,
      badge: c.badge,
      run: jumpPage('ledger'),
    }))

    const incidents: QuickAction[] = (searchData?.incidents ?? []).map((inc) => ({
      id: `inc:${inc.id}`,
      kind: 'incident',
      title: inc.title,
      subtitle: inc.subtitle,
      badge: inc.badge,
      run: jumpPage('incidents'),
    }))

    const wikis: QuickAction[] = (searchData?.wiki_pages ?? []).map((w) => ({
      id: `wiki:${w.id}`,
      kind: 'wiki',
      title: w.title,
      subtitle: w.subtitle,
      badge: w.badge,
      run: jumpPage('wiki'),
    }))

    const groups: { label: string; items: QuickAction[] }[] = [
      { label: '快速跳转', items: pages },
      { label: '机房', items: rooms },
      { label: '设备与传感器', items: devs },
      { label: '整改工单', items: rects },
      { label: '运营商专线', items: circuits },
      { label: '故障复盘', items: incidents },
      { label: '运维知识库 Wiki', items: wikis },
    ].filter((g) => g.items.length > 0)

    const flat = groups.flatMap((g) => g.items)
    return { groups, flat }
  }, [query, debouncedQuery, locData, searchData, onPickPage, onPickRoom, onPickDevice, onClose])

  useEffect(() => {
    setActiveIdx(0)
  }, [query, debouncedQuery])

  if (!open) return null

  const boundedIdx = sections.flat.length > 0 ? Math.min(activeIdx, sections.flat.length - 1) : -1

  let offset = 0

  return (
    <div
      className="fixed inset-0 bg-black/60 backdrop-blur-xs z-50 flex items-start justify-center pt-8 sm:pt-20 p-3 sm:p-4"
      onClick={onClose}
    >
      <div
        className="dcim-card w-full max-w-lg min-w-0 overflow-hidden shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="px-3.5 sm:px-4 py-3 border-b flex items-center gap-2.5 min-w-0" style={{ borderColor: 'var(--border)' }}>
          {searching ? (
            <Loader2 size={15} className="shrink-0 animate-spin text-sky-400" />
          ) : (
            <Search size={15} className="shrink-0" style={{ color: 'var(--text-3)' }} />
          )}
          <input
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                onClose()
              } else if (e.key === 'ArrowDown') {
                e.preventDefault()
                if (sections.flat.length > 0) {
                  setActiveIdx((i) => (i + 1) % sections.flat.length)
                }
              } else if (e.key === 'ArrowUp') {
                e.preventDefault()
                if (sections.flat.length > 0) {
                  setActiveIdx((i) => (i - 1 + sections.flat.length) % sections.flat.length)
                }
              } else if (e.key === 'Enter' && boundedIdx >= 0 && sections.flat[boundedIdx]) {
                e.preventDefault()
                sections.flat[boundedIdx].run()
              }
            }}
            placeholder="全站检索：模块、机房、设备/IP、整改单、专线、故障或 Wiki..."
            className="flex-1 min-w-0 bg-transparent text-sm outline-none"
            style={{ color: 'var(--text)' }}
          />
          <button
            type="button"
            onClick={onClose}
            className="text-[11px] font-mono px-2 py-1 dcim-subcard shrink-0 cursor-pointer"
            style={{ color: 'var(--text-3)' }}
          >
            Esc
          </button>
        </div>

        <div className="max-h-96 overflow-y-auto p-2 space-y-3 text-xs">
          {sections.groups.map((grp) => {
            const startOffset = offset
            offset += grp.items.length
            return (
              <div key={grp.label}>
                <div className="px-2.5 py-1 text-[11px] font-medium" style={{ color: 'var(--text-3)' }}>
                  {grp.label}
                </div>
                {grp.items.map((item, localIdx) => {
                  const globalIdx = startOffset + localIdx
                  const isActive = globalIdx === boundedIdx
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onMouseEnter={() => setActiveIdx(globalIdx)}
                      onClick={item.run}
                      className="w-full px-2.5 py-2 flex items-center justify-between gap-2 cursor-pointer transition text-left"
                      style={{
                        background: isActive ? 'var(--surface-2)' : 'transparent',
                      }}
                    >
                      <div className="min-w-0">
                        <div className="font-medium truncate">{item.title}</div>
                        {item.subtitle && (
                          <div className="text-[11px] font-mono truncate" style={{ color: 'var(--text-3)' }}>
                            {item.subtitle}
                          </div>
                        )}
                      </div>
                      <span className="font-mono text-[11px] shrink-0" style={{ color: 'var(--text-2)' }}>
                        {item.badge}
                      </span>
                    </button>
                  )
                })}
              </div>
            )
          })}

          {sections.flat.length === 0 && !searching && (
            <div className="py-8 text-center" style={{ color: 'var(--text-3)' }}>
              没有匹配的模块、机房、设备、整改单、专线、故障或知识库文档
            </div>
          )}
        </div>

        <div
          className="px-3.5 py-2 border-t flex items-center justify-between text-[10px] font-mono"
          style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}
        >
          <span>↑↓ 切换选中项 · 输入关键词自动全站检索</span>
          <span className="inline-flex items-center gap-1">
            <CornerDownLeft size={10} /> Enter 直达
          </span>
        </div>
      </div>
    </div>
  )
}
