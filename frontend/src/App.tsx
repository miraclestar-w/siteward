import { Suspense, lazy, useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  BookCheck,
  BookOpenText,
  Box,
  ChevronRight,
  ClipboardCheck,
  FileBarChart2,
  FolderKanban,
  LayoutDashboard,
  LogOut,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Server,
  Settings,
  ShieldAlert,
  ShieldCheck,
  Sun,
  Wrench,
} from 'lucide-react'
import { AuthError, api } from './api/client'
import { useLiveWS } from './api/useLiveWS'
import { useUrlRouter, type RoutePage } from './app/router'
import type { AuthUser, Location } from './api/types'
import { CommandPalette } from './components/command/CommandPalette'
import { SiteWardLogo } from './components/ui/SiteWardLogo'

// Lazy-loaded pages keep entry bundle lightweight (~90KB gzip)
const WelcomePortalPage = lazy(() =>
  import('./pages/WelcomePortalPage').then((m) => ({ default: m.WelcomePortalPage })),
)
const GovernanceOverviewPage = lazy(() =>
  import('./pages/GovernanceOverviewPage').then((m) => ({ default: m.GovernanceOverviewPage })),
)
const LedgerPage = lazy(() => import('./pages/LedgerPage').then((m) => ({ default: m.LedgerPage })))
const ChecklistsPage = lazy(() => import('./pages/ChecklistsPage').then((m) => ({ default: m.ChecklistsPage })))
const InspectionsPage = lazy(() => import('./pages/InspectionsPage').then((m) => ({ default: m.InspectionsPage })))
const RectificationsPage = lazy(() => import('./pages/RectificationsPage').then((m) => ({ default: m.RectificationsPage })))
const IncidentsPage = lazy(() => import('./pages/IncidentsPage').then((m) => ({ default: m.IncidentsPage })))
const WikiPage = lazy(() => import('./pages/WikiPage').then((m) => ({ default: m.WikiPage })))

// Preserved optional DCIM real-time monitoring & HA plugin views
const DashboardPage = lazy(() => import('./pages/DashboardPage').then((m) => ({ default: m.DashboardPage })))
const RacksPage = lazy(() => import('./pages/RacksPage').then((m) => ({ default: m.RacksPage })))
const EventsPage = lazy(() => import('./pages/EventsPage').then((m) => ({ default: m.EventsPage })))
const ClusterPage = lazy(() => import('./pages/ClusterPage').then((m) => ({ default: m.ClusterPage })))
const CatalogPage = lazy(() => import('./pages/CatalogPage').then((m) => ({ default: m.CatalogPage })))
const SettingsPage = lazy(() => import('./pages/SettingsPage').then((m) => ({ default: m.SettingsPage })))
const DeviceInspectorDrawer = lazy(() =>
  import('./components/inspector/DeviceInspectorDrawer').then((m) => ({ default: m.DeviceInspectorDrawer })),
)

interface NavItem {
  key: RoutePage
  label: string
  icon: typeof ShieldAlert
}

interface NavGroup {
  id: string
  title: string
  items: NavItem[]
}

const MENU_GROUPS: NavGroup[] = [
  {
    id: 'overview',
    title: '总览',
    items: [
      { key: 'governance', label: '风险总览', icon: ShieldAlert },
      { key: 'monitoring', label: '监控总览', icon: LayoutDashboard },
    ],
  },
  {
    id: 'workflow',
    title: '巡检与整改',
    items: [
      { key: 'checklists', label: '验收标准', icon: BookCheck },
      { key: 'inspections', label: '现场飞检', icon: ClipboardCheck },
      { key: 'rectifications', label: '整改单', icon: Wrench },
      { key: 'incidents', label: '故障与月报', icon: FileBarChart2 },
      { key: 'wiki', label: '知识库与 QA', icon: BookOpenText },
    ],
  },
  {
    id: 'assets',
    title: '资产与机房',
    items: [
      { key: 'room', label: '机房与机柜', icon: Server },
      { key: 'ledger', label: '专线与供应商', icon: FolderKanban },
      { key: 'catalog', label: '设备型号', icon: Box },
    ],
  },
  {
    id: 'ops',
    title: '运维',
    items: [
      { key: 'alarms', label: '告警', icon: Activity },
      { key: 'system', label: '节点与采集', icon: ShieldCheck },
      { key: 'settings', label: '系统设置', icon: Settings },
    ],
  },
]

const ALL_NAV_ITEMS = MENU_GROUPS.flatMap((g) => g.items)

function findAncestorIds(nodes: Location[], targetId: string, path: string[] = []): string[] | null {
  for (const n of nodes) {
    if (n.id === targetId) return path
    if (n.children && n.children.length > 0) {
      const hit = findAncestorIds(n.children, targetId, [...path, n.id])
      if (hit) return hit
    }
  }
  return null
}

function renderLocationTree(
  nodes: Location[],
  activeRoomId: string,
  expandedIds: Set<string>,
  onToggleExpand: (id: string) => void,
  onPickRoom: (roomId: string) => void,
  depth = 0,
): React.ReactNode {
  return nodes.map((node) => {
    const isRoom = node.type === 'room'
    const hasAlert = (node.alert_count ?? 0) > 0
    const active = isRoom && node.id === activeRoomId
    const isExpanded = expandedIds.has(node.id)
    const hasChildren = Boolean(node.children && node.children.length > 0)
    return (
      <div key={node.id} style={{ paddingLeft: depth > 0 ? 10 : 0 }}>
        {isRoom ? (
          <button
            onClick={() => onPickRoom(node.id)}
            className="w-full text-left px-2 py-1.5 text-xs flex items-center justify-between gap-2 cursor-pointer transition border"
            style={{
              background: active ? 'var(--surface-2)' : 'transparent',
              borderColor: active ? 'var(--border-strong)' : 'transparent',
              color: active ? 'var(--text)' : 'var(--text-2)',
            }}
          >
            <span className="truncate">{node.name}</span>
            <span className={`w-2 h-2 rounded-full shrink-0 ${hasAlert ? 'bg-rose-500' : 'bg-emerald-500'}`} />
          </button>
        ) : (
          <button
            type="button"
            onClick={() => onToggleExpand(node.id)}
            className="w-full px-2 py-1 text-[11px] font-medium flex items-center gap-1 cursor-pointer hover:opacity-80 text-left"
            style={{ color: 'var(--text-3)' }}
          >
            <ChevronRight size={11} className={`shrink-0 transition-transform ${isExpanded ? 'rotate-90' : ''}`} />
            <span className="truncate">{node.name}</span>
          </button>
        )}
        {isExpanded &&
          hasChildren &&
          renderLocationTree(node.children!, activeRoomId, expandedIds, onToggleExpand, onPickRoom, depth + 1)}
      </div>
    )
  })
}

export function App() {
  const qc = useQueryClient()
  const { state, navigate } = useUrlRouter()
  const [isDark, setIsDark] = useState(() => localStorage.getItem('siteward_theme') !== 'light')
  const [refreshSec, setRefreshSec] = useState(() => {
    const raw = Number(localStorage.getItem('siteward_refresh_sec') || '15')
    return Number.isFinite(raw) ? raw : 15
  })
  const [treeOpen, setTreeOpen] = useState(() => (typeof window === 'undefined' ? true : window.innerWidth >= 768))
  const [roomsExpanded, setRoomsExpanded] = useState(false)
  const [inspectorInitialTab, setInspectorInitialTab] = useState<'ports' | 'overview' | undefined>(undefined)
  const [expandedLocIds, setExpandedLocIds] = useState<Set<string>>(() => new Set())
  const treeInitedRef = useRef(false)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [phoneModalOpen, setPhoneModalOpen] = useState(false)
  const [notifyPhone, setNotifyPhone] = useState('')
  const [phoneSaved, setPhoneSaved] = useState('')

  // Clean empty login form (zero prefilled passwords)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [loginErr, setLoginErr] = useState('')
  const [loggingIn, setLoggingIn] = useState(false)

  useEffect(() => {
    const mq = window.matchMedia('(max-width: 767px)')
    const onChange = (e: MediaQueryListEvent) => {
      if (e.matches) setTreeOpen(false)
    }
    if (mq.matches) setTreeOpen(false)
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [])

  useEffect(() => {
    document.documentElement.classList.toggle('mode-dark', isDark)
    document.documentElement.classList.toggle('mode-light', !isDark)
    localStorage.setItem('siteward_theme', isDark ? 'dark' : 'light')
  }, [isDark])

  const updateRefreshSec = (sec: number) => {
    setRefreshSec(sec)
    localStorage.setItem('siteward_refresh_sec', String(sec))
  }

  const toggleLocExpand = (id: string) => {
    setExpandedLocIds((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCmdOpen((v) => !v)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const {
    data: session,
    isLoading: authLoading,
    error: authError,
    refetch: refetchSession,
  } = useQuery({
    queryKey: ['auth-me'],
    queryFn: api.me,
    retry: false,
  })

  const user: AuthUser | null = session?.user ?? null
  const simulatorEnabled = session?.simulator_enabled ?? false
  const telemetryEnabled = session?.telemetry_enabled ?? false
  const isAuthenticated = Boolean(user) && !(authError instanceof AuthError)

  // Only open live WS when authenticated & telemetry plugin is enabled
  useLiveWS(isAuthenticated && telemetryEnabled, state.page === 'room' ? state.roomId : undefined)

  const { data: govOv } = useQuery({
    queryKey: ['gov-overview'],
    queryFn: api.govOverview,
    enabled: isAuthenticated,
  })

  const { data: locTree } = useQuery({
    queryKey: ['locations'],
    queryFn: api.locationsTree,
    enabled: isAuthenticated,
  })

  // Keep sidebar location tree collapsed to ONLY the active room ancestor branch (never flat-dumping all cities/floors)
  useEffect(() => {
    const tree = locTree?.tree
    if (!tree || tree.length === 0) return
    const targetRoomId = state.roomId || locTree?.rooms?.[0]?.id || ''
    const pathIds = targetRoomId ? findAncestorIds(tree, targetRoomId) : null
    if (!treeInitedRef.current) {
      treeInitedRef.current = true
      if (pathIds && pathIds.length > 0) {
        setExpandedLocIds(new Set(pathIds))
      } else {
        const first = tree[0]
        const seed = [first.id]
        if (first.children?.[0]) seed.push(first.children[0].id)
        setExpandedLocIds(new Set(seed))
      }
      return
    }
    if (pathIds && pathIds.length > 0) {
      setExpandedLocIds((prev) => {
        let missing = false
        for (const id of pathIds) {
          if (!prev.has(id)) {
            missing = true
            break
          }
        }
        if (!missing) return prev
        const next = new Set(prev)
        for (const id of pathIds) next.add(id)
        return next
      })
    }
  }, [locTree, state.roomId])

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoginErr('')
    setLoggingIn(true)
    try {
      await api.login(username.trim(), password)
      setPassword('')
      await refetchSession()
    } catch {
      setLoginErr('用户名或密码无效，请重试')
    } finally {
      setLoggingIn(false)
    }
  }

  const handleLogout = async () => {
    await api.logout()
    qc.clear()
    await refetchSession()
  }

  if (state.page === 'welcome') {
    return (
      <Suspense
        fallback={
          <div className="min-h-screen flex items-center justify-center text-xs font-mono" style={{ color: 'var(--text-3)' }}>
            加载门户中...
          </div>
        }
      >
        <WelcomePortalPage
          isAuthenticated={isAuthenticated}
          overview={govOv}
          onEnterConsole={(targetPage) =>
            navigate({ page: (targetPage as RoutePage) || 'governance', deviceId: '', portId: '', inspectionId: '' })
          }
        />
      </Suspense>
    )
  }

  if (authLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center text-xs font-mono" style={{ color: 'var(--text-3)' }}>
        正在校验会话...
      </div>
    )
  }

  if (!isAuthenticated || !user) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4 login-grid-bg siteward-glow-stage">
        <form onSubmit={handleLogin} className="dcim-card p-8 w-full max-w-sm space-y-6 relative z-10">
          <div className="flex items-center gap-3.5">
            <SiteWardLogo size={36} inverse={!isDark} />
            <div>
              <h1 className="text-base font-semibold tracking-tight">SiteWard</h1>
              <p className="text-xs mt-0.5" style={{ color: 'var(--text-3)' }}>
                职场与机房基础设施治理平台
              </p>
            </div>
          </div>

          <div className="space-y-3.5 text-xs">
            <label className="block space-y-1.5">
              <span style={{ color: 'var(--text-2)' }}>用户名</span>
              <input
                autoFocus
                required
                autoComplete="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="输入账号"
                className="w-full dcim-subcard px-3.5 py-2.5 font-mono outline-none focus:border-white/40 transition"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <label className="block space-y-1.5">
              <span style={{ color: 'var(--text-2)' }}>密码</span>
              <input
                required
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="输入密码"
                className="w-full dcim-subcard px-3.5 py-2.5 font-mono outline-none focus:border-white/40 transition"
                style={{ color: 'var(--text)' }}
              />
            </label>
            {loginErr && <div className="text-rose-500 text-xs">{loginErr}</div>}
          </div>

          <div className="space-y-2.5">
            <button
              type="submit"
              disabled={loggingIn}
              className="w-full py-2.5 border text-xs font-semibold cursor-pointer disabled:opacity-50 transition hover:border-[#5b5e68]"
              style={{ background: '#16161a', borderColor: '#383a42', color: '#fcfcfd' }}
            >
              {loggingIn ? '登录中...' : '登录'}
            </button>
            <button
              type="button"
              onClick={() => navigate({ page: 'welcome' })}
              className="w-full py-2 text-xs cursor-pointer hover:underline"
              style={{ color: 'var(--text-3)' }}
            >
              系统门户与能力概览 →
            </button>
          </div>
        </form>
      </div>
    )
  }

  const canWrite = user.role === 'admin' || user.role === 'reviewer' || user.role === 'site_owner'
  const canApprove = user.role === 'admin' || user.role === 'reviewer'
  const overdueCnt = govOv?.overdue_rectifications ?? 0
  const visibleGroups =
    user.role === 'vendor'
      ? MENU_GROUPS.filter((g) => g.id === 'workflow' || g.id === 'ops')
          .map((g) => ({
            ...g,
            items: g.items.filter(
              (i) => i.key === 'rectifications' || i.key === 'incidents' || i.key === 'wiki' || i.key === 'settings',
            ),
          }))
          .filter((g) => g.items.length > 0)
      : MENU_GROUPS
  const currentNav = ALL_NAV_ITEMS.find((n) => n.key === state.page)
  const currentTitle =
    state.page === 'mobile_inspect' ? '现场飞检' : currentNav?.label || '风险总览'

  return (
    <div className="h-screen flex flex-col overflow-hidden">
      {/* 48px Global Topbar */}
      <header
        className="h-12 border-b px-4 flex items-center justify-between gap-3 shrink-0 sticky top-0 z-30 backdrop-blur-md"
        style={{ background: 'var(--rail)', borderColor: 'var(--border)' }}
      >
        <div className="flex items-center gap-3 min-w-0">
          <button
            onClick={() => navigate({ page: 'governance', deviceId: '', portId: '', inspectionId: '' })}
            className="flex items-center gap-2.5 cursor-pointer shrink-0"
          >
            <SiteWardLogo size={24} inverse={!isDark} />
            <span className="text-sm font-semibold tracking-tight hidden sm:inline">SiteWard</span>
          </button>

          {state.page !== 'mobile_inspect' && (
            <button
              onClick={() => setTreeOpen((v) => !v)}
              className="p-1.5 hover:opacity-80 cursor-pointer inline-flex"
              style={{ color: 'var(--text-3)' }}
              aria-label="切换导航栏"
            >
              {treeOpen ? <PanelLeftClose size={15} /> : <PanelLeftOpen size={15} />}
            </button>
          )}

          <span className="text-xs font-medium truncate" style={{ color: 'var(--text-2)' }}>
            {currentTitle}
          </span>
        </div>

        <button
          onClick={() => setCmdOpen(true)}
          className="hidden md:flex items-center justify-between gap-4 px-3 py-1.5 border text-xs w-64 cursor-pointer hover:border-[#4a4c52] transition"
          style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-3)' }}
        >
          <span className="flex items-center gap-2">
            <Search size={13} />
            <span>搜索...</span>
          </span>
          <kbd className="font-mono text-[10px] px-1.5 py-0.5 dcim-subcard">⌘K</kbd>
        </button>

        <div className="flex items-center gap-2.5 shrink-0">
          {overdueCnt > 0 && (
            <button
              onClick={() => navigate({ page: 'rectifications' })}
              className="px-2.5 py-1 text-xs font-mono font-semibold cursor-pointer bg-rose-500/15 text-rose-500 border border-rose-500/30 alarm-glow"
            >
              {overdueCnt} 逾期
            </button>
          )}

          <button
            onClick={() => navigate({ page: 'welcome' })}
            className="hidden sm:inline-flex px-2.5 py-1.5 border text-xs cursor-pointer hover:border-[#4a4c52] transition"
            style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-2)' }}
          >
            系统门户
          </button>

          <button
            onClick={() => setIsDark(!isDark)}
            className="p-1.5 border cursor-pointer hover:border-[#4a4c52] transition"
            style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-2)' }}
            aria-label="切换主题"
          >
            {isDark ? <Sun size={14} /> : <Moon size={14} />}
          </button>

          <div className="hidden sm:flex items-center gap-2 pl-2.5 border-l text-xs" style={{ borderColor: 'var(--border)' }}>
            <button
              onClick={() => {
                setNotifyPhone(user.notify_phone || '')
                setPhoneSaved('')
                setPhoneModalOpen((v) => !v)
              }}
              className="font-medium cursor-pointer hover:underline transition"
              style={{ color: 'var(--text-2)' }}
            >
              {user.display_name || user.username}
              {user.notify_phone ? '' : ' · 设手机'}
            </button>
            <button
              onClick={() => void handleLogout()}
              className="p-1.5 cursor-pointer hover:text-rose-400 transition"
              style={{ color: 'var(--text-3)' }}
              aria-label="退出登录"
            >
              <LogOut size={14} />
            </button>
          </div>
        </div>
      </header>

      {phoneModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={() => setPhoneModalOpen(false)}>
          <div className="dcim-card p-5 w-full max-w-sm space-y-3 text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="font-semibold text-sm">个人钉钉通知设置</div>
            <label className="block space-y-1">
              <span style={{ color: 'var(--text-3)' }}>钉钉接收手机号（告警与逾期将 @ 本号码）</span>
              <input
                value={notifyPhone}
                onChange={(e) => setNotifyPhone(e.target.value)}
                placeholder="例如 13800138000"
                className="w-full dcim-subcard px-3 py-2 font-mono"
                style={{ color: 'var(--text)' }}
              />
            </label>
            {phoneSaved && <div className="text-emerald-500">{phoneSaved}</div>}
            <div className="flex justify-end gap-2">
              <button onClick={() => setPhoneModalOpen(false)} className="sw-btn-ghost">
                取消
              </button>
              <button
                onClick={async () => {
                  await api.updateProfile({ notify_phone: notifyPhone })
                  setPhoneSaved('已保存')
                  await refetchSession()
                }}
                className="sw-btn"
              >
                保存
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Main Body */}
      <div className="flex-1 flex min-h-0">
        {state.page !== 'mobile_inspect' && (
          <aside
            className={`${
              treeOpen ? 'w-56 px-2.5' : 'w-14 px-1.5 items-center'
            } shrink-0 border-r py-3.5 flex flex-col gap-4 transition-all duration-150 overflow-y-auto`}
            style={{ background: 'var(--rail)', borderColor: 'var(--border)' }}
          >
            {visibleGroups.map((group) => (
              <div key={group.id} className="space-y-1 w-full">
                {treeOpen && (
                  <div className="px-2.5 pb-1 text-[11px] font-semibold tracking-wide" style={{ color: 'var(--text-3)' }}>
                    {group.title}
                  </div>
                )}
                {group.items.map(({ key, label, icon: Icon }) => {
                  const active = state.page === key
                  const isRoomMenu = key === 'room'
                  const showSubRooms = isRoomMenu && treeOpen && roomsExpanded
                  return (
                    <div key={key}>
                      <div
                        className="w-full flex items-center justify-between border transition"
                        style={{
                          background: active ? 'var(--surface-2)' : 'transparent',
                          borderColor: active ? 'var(--border-strong)' : 'transparent',
                        }}
                      >
                        <button
                          onClick={() => {
                            if (isRoomMenu && state.page === 'room' && treeOpen) {
                              setRoomsExpanded((v) => !v)
                              return
                            }
                            navigate({ page: key, inspectionId: '' })
                          }}
                          title={treeOpen ? undefined : label}
                          className={`flex-1 flex items-center ${
                            treeOpen ? 'justify-start px-2.5 py-1.5' : 'justify-center py-2'
                          } text-[13px] cursor-pointer min-w-0`}
                          style={{
                            color: active ? 'var(--text)' : 'var(--text-2)',
                            fontWeight: active ? 500 : 400,
                          }}
                        >
                          <span className="flex items-center gap-2.5 min-w-0">
                            <Icon size={15} style={{ color: active ? 'var(--text)' : 'var(--text-3)' }} className="shrink-0" />
                            {treeOpen && <span className="truncate">{label}</span>}
                          </span>
                        </button>
                        {treeOpen && key === 'rectifications' && overdueCnt > 0 && (
                          <span className="mr-2 px-1.5 py-0.5 text-[10px] font-mono border border-rose-500/40 bg-rose-500/14 text-rose-400 shrink-0">
                            {overdueCnt}
                          </span>
                        )}
                        {treeOpen && isRoomMenu && (
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              setRoomsExpanded((v) => !v)
                            }}
                            aria-label={showSubRooms ? '折叠机房列表' : '展开机房列表'}
                            className="px-2 py-1.5 cursor-pointer hover:opacity-80 shrink-0"
                            style={{ color: 'var(--text-3)' }}
                          >
                            <ChevronRight
                              size={13}
                              className={`transition-transform ${showSubRooms ? 'rotate-90' : ''}`}
                            />
                          </button>
                        )}
                      </div>

                      {showSubRooms && (
                        <div className="mt-1 ml-4 pl-2.5 border-l space-y-0.5" style={{ borderColor: 'var(--border)' }}>
                          {renderLocationTree(locTree?.tree ?? [], state.roomId, expandedLocIds, toggleLocExpand, (rid) =>
                            navigate({ page: 'room', roomId: rid, rackId: '' }),
                          )}
                        </div>
                      )}
                    </div>
                  )
                })}
              </div>
            ))}
          </aside>
        )}

        {/* Primary View Area */}
        <main key={state.page} className="flex-1 p-5 sm:p-7 max-w-[1440px] w-full mx-auto overflow-y-auto overflow-x-hidden page-enter">
          <Suspense
            fallback={
              <div className="dcim-card p-8 text-center text-xs font-mono" style={{ color: 'var(--text-3)' }}>
                加载模块中...
              </div>
            }
          >
            {state.page === 'governance' && (
              <GovernanceOverviewPage
                canWrite={canWrite}
                refreshSec={refreshSec}
                onOpenRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
                onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })}
                onStartMobileInspect={(insId) => navigate({ page: 'mobile_inspect', inspectionId: insId })}
                onOpenRectifications={() => navigate({ page: 'rectifications' })}
                onOpenMonitoring={() => navigate({ page: 'monitoring' })}
                onOpenSettings={() => navigate({ page: 'settings' })}
              />
            )}
            {state.page === 'ledger' && (
              <LedgerPage
                canWrite={canWrite}
                onOpenRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
                onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })}
              />
            )}
            {state.page === 'checklists' && <ChecklistsPage canApprove={canApprove} />}
            {(state.page === 'inspections' || state.page === 'mobile_inspect') && (
              <InspectionsPage
                activeInspectionId={state.inspectionId}
                mobileMode={state.page === 'mobile_inspect'}
                canWrite={canWrite}
                onSelectInspection={(id, mobile) =>
                  navigate({ page: mobile ? 'mobile_inspect' : 'inspections', inspectionId: id })
                }
                onBackToList={() => navigate({ page: 'inspections', inspectionId: '' })}
                onOpenRectifications={() => navigate({ page: 'rectifications', inspectionId: '' })}
              />
            )}
            {state.page === 'rectifications' && (
              <RectificationsPage role={user.role} onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })} />
            )}
            {state.page === 'incidents' && (
              <IncidentsPage canWrite={canWrite} onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })} />
            )}
            {state.page === 'wiki' && (
              <WikiPage canWrite={canWrite} canApprove={canApprove} isAdmin={user.role === 'admin'} />
            )}
            {state.page === 'monitoring' && (
              <DashboardPage
                isDark={isDark}
                telemetryEnabled={telemetryEnabled}
                onSelectRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
                onOpenDevice={(did, tab) => {
                  setInspectorInitialTab(tab)
                  navigate({ deviceId: did, portId: '' })
                }}
                onOpenClusterView={() => navigate({ page: 'system' })}
                onOpenAlarms={() => navigate({ page: 'alarms' })}
                onOpenGovernance={() => navigate({ page: 'governance' })}
              />
            )}
            {state.page === 'room' && (
              <RacksPage
                roomId={state.roomId}
                selectedRackId={state.rackId}
                layer={state.layer}
                canEdit={canWrite}
                onSelectRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
                onSelectRack={(rkId) => navigate({ rackId: rkId }, true)}
                onSelectLayer={(layer) => navigate({ layer }, true)}
                onOpenDevice={(did, tab) => {
                  setInspectorInitialTab(tab)
                  navigate({ deviceId: did, portId: '' })
                }}
              />
            )}
            {state.page === 'alarms' && (
              <EventsPage canEdit={canWrite} onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })} />
            )}
            {state.page === 'catalog' && <CatalogPage isAdmin={user.role === 'admin'} />}
            {state.page === 'system' && <ClusterPage isAdmin={user.role === 'admin'} simulatorEnabled={simulatorEnabled} />}
            {state.page === 'settings' && (
              <SettingsPage
                user={user}
                isDark={isDark}
                onToggleDark={setIsDark}
                refreshSec={refreshSec}
                onChangeRefreshSec={updateRefreshSec}
                telemetryEnabled={telemetryEnabled}
                simulatorEnabled={simulatorEnabled}
                onProfileSaved={() => void refetchSession()}
              />
            )}
          </Suspense>
        </main>
      </div>

      {/* Global Right-Hand Device Inspector Drawer */}
      {state.deviceId && (
        <Suspense fallback={null}>
          <DeviceInspectorDrawer
            deviceId={state.deviceId}
            selectedPortId={state.portId}
            initialTab={inspectorInitialTab}
            isDark={isDark}
            canEdit={canWrite}
            telemetryEnabled={telemetryEnabled}
            onSelectDevice={(did, pid) => {
              setInspectorInitialTab(undefined)
              navigate({ deviceId: did, portId: pid || '' })
            }}
            onSelectPort={(pid) => navigate({ portId: pid }, true)}
            onClose={() => {
              setInspectorInitialTab(undefined)
              navigate({ deviceId: '', portId: '' })
            }}
            onLocateRoom={(rid, rkId) => navigate({ page: 'room', roomId: rid, rackId: rkId || '' })}
          />
        </Suspense>
      )}

      {/* Global ⌘K Command Palette */}
      <CommandPalette
        open={cmdOpen}
        onClose={() => setCmdOpen(false)}
        onPickRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
        onPickDevice={(did) => navigate({ deviceId: did, portId: '' })}
      />
    </div>
  )
}
