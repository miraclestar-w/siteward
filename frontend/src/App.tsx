import { readOfflineAccess, saveOfflineAccess, clearOfflineAccess } from './features/inspection/offlineAccess'
import { setOfflineOwner, isLikelyNetworkError } from './features/inspection/offlineInspectStore'
import { Suspense, lazy, useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  BookCheck,
  BookOpenText,
  Box,
  ClipboardCheck,
  FileBarChart2,
  FolderKanban,
  LayoutDashboard,
  Server,
  Settings,
  ShieldAlert,
  ShieldCheck,
  Wrench,
} from 'lucide-react'
import { AuthError, api, setUnauthorizedHandler } from './api/client'
import { useLiveWS } from './api/useLiveWS'
import { useUrlRouter, type RoutePage } from './app/router'
import type { AuthUser, Location } from './api/types'
import { AppTopBar, DesktopSidebar, MobileNavDrawer, type NavGroup } from './components/layout/AppChrome'
import { LoginView } from './components/layout/LoginView'
import { ErrorBoundary } from './components/ui/ErrorBoundary'

const CommandPalette = lazy(() =>
  import('./components/command/CommandPalette').then((m) => ({ default: m.CommandPalette })),
)

// Lazy-loaded pages keep entry bundle lightweight (~90KB gzip)
const WelcomePortalPage = lazy(() =>
  import('./pages/WelcomePortalPage').then((m) => ({ default: m.WelcomePortalPage })),
)
const GovernanceOverviewPage = lazy(() =>
  import('./pages/GovernanceOverviewPage').then((m) => ({ default: m.GovernanceOverviewPage })),
)
const SnapshotViewPage = lazy(() =>
  import('./pages/SnapshotViewPage').then((m) => ({ default: m.SnapshotViewPage })),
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

const TELEMETRY_ONLY_PAGES: ReadonlySet<RoutePage> = new Set(['monitoring', 'alarms', 'system'])

const MENU_GROUPS: NavGroup[] = [
  {
    id: 'overview',
    title: '总览',
    items: [
      { key: 'governance', label: '风险总览', icon: ShieldAlert },
      { key: 'monitoring', label: '监控总览', icon: LayoutDashboard, requiresTelemetry: true },
    ],
  },
  {
    id: 'workflow',
    title: '职场治理',
    items: [
      { key: 'checklists', label: '验收标准', icon: BookCheck },
      { key: 'inspections', label: '验收与飞检', icon: ClipboardCheck },
      { key: 'rectifications', label: '整改单', icon: Wrench },
      { key: 'incidents', label: '故障与月报', icon: FileBarChart2 },
      { key: 'wiki', label: '知识库与 QA', icon: BookOpenText },
    ],
  },
  {
    id: 'assets',
    title: '机房 DCIM',
    items: [
      { key: 'room', label: '机房与机柜', icon: Server },
      { key: 'ledger', label: '专线与供应商', icon: FolderKanban },
      { key: 'catalog', label: '设备型号', icon: Box },
    ],
  },
  {
    id: 'ops',
    title: '系统设置',
    items: [
      { key: 'alarms', label: '告警', icon: Activity, requiresTelemetry: true },
      { key: 'system', label: '节点与采集', icon: ShieldCheck, requiresTelemetry: true },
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

export function App() {
  const [online, setOnline] = useState(() => navigator.onLine)
  useEffect(() => {
    const refresh = () => setOnline(navigator.onLine)
    window.addEventListener('online',refresh); window.addEventListener('offline',refresh)
    return () => { window.removeEventListener('online',refresh); window.removeEventListener('offline',refresh) }
  }, [])
  const qc = useQueryClient()
  const { state, navigate } = useUrlRouter()
  let invalidPath = false
  try { decodeURIComponent(window.location.pathname) } catch { invalidPath = true }
  const [isDark, setIsDark] = useState(() => localStorage.getItem('siteward_theme') !== 'light')
  const [refreshSec, setRefreshSec] = useState(() => {
    const raw = Number(localStorage.getItem('siteward_refresh_sec') || '15')
    return Number.isFinite(raw) ? raw : 15
  })
  const [treeOpen, setTreeOpen] = useState(true)
  const [mobileDrawerOpen, setMobileDrawerOpen] = useState(false)
  const [allowArchivedTelemetryView, setAllowArchivedTelemetryView] = useState(false)
  const [roomsExpanded, setRoomsExpanded] = useState(false)
  const [inspectorInitialTab, setInspectorInitialTab] = useState<'ports' | 'overview' | undefined>(undefined)

  useEffect(() => {
    setAllowArchivedTelemetryView(false)
  }, [state.page])
  const [expandedLocIds, setExpandedLocIds] = useState<Set<string>>(() => new Set())
  const treeInitedRef = useRef(false)
  const [cmdOpen, setCmdOpen] = useState(false)

  // Clean empty login form (zero prefilled passwords)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [loginErr, setLoginErr] = useState('')
  const [loggingIn, setLoggingIn] = useState(false)

  useEffect(() => {
    const mq = window.matchMedia('(max-width: 767px)')
    const onChange = (e: MediaQueryListEvent) => {
      if (!e.matches) setMobileDrawerOpen(false)
    }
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
      } else if (e.key === 'Escape') {
        setMobileDrawerOpen(false)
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

  const [transportOffline, setTransportOffline] = useState(false)
  useEffect(() => {
    if (authError && isLikelyNetworkError(authError) && !(authError instanceof AuthError)) setTransportOffline(true)
    else if (session?.user && !authError) setTransportOffline(false)
  }, [authError, session])
  const offlineMode = !online || transportOffline
  useEffect(() => {
    if (!online || !transportOffline) return
    const retry = window.setInterval(() => void refetchSession(), 15000)
    return () => window.clearInterval(retry)
  }, [online, transportOffline, refetchSession])
  const user: AuthUser | null = session?.user ?? null
  const userScope = user ? JSON.stringify([user.role, user.vendor_id ?? '', [...(user.site_scopes ?? [])].sort()]) : ''
  const identityScope = user ? `${user.id}:${userScope}` : ''
  const [boundScope, setBoundScope] = useState('')
  useEffect(() => {
    if (identityScope && identityScope !== boundScope) {
      qc.removeQueries({ predicate: (query) => query.queryKey[0] !== 'auth-me' })
      setBoundScope(identityScope)
    }
  }, [identityScope, boundScope, qc])
  const offlineAccess = offlineMode && !(authError instanceof AuthError) ? readOfflineAccess() : null
  const [, refreshOfflineAccess] = useState(0)
  useEffect(() => {
    if (!offlineAccess) return
    const timer = window.setTimeout(() => refreshOfflineAccess((n) => n + 1), Math.max(0, offlineAccess.expiresAt - Date.now()))
    return () => window.clearTimeout(timer)
  }, [offlineAccess])
  if (offlineAccess) setOfflineOwner(offlineAccess.owner, offlineAccess.scopeKey)
  else if (user && !(authError instanceof AuthError)) setOfflineOwner(user.id, userScope)
  useEffect(() => {
    if (session?.user && online && !authError) saveOfflineAccess(session.user.id, ['admin','reviewer','site_owner'].includes(session.user.role), JSON.stringify([session.user.role, session.user.vendor_id ?? '', [...(session.user.site_scopes ?? [])].sort()]))
  }, [session, online, authError])
  const simulatorEnabled = session?.simulator_enabled ?? false
  const telemetryEnabled = session?.telemetry_enabled ?? false
  const demoNoAuth = session?.demo_no_auth ?? false
  const isAuthenticated = Boolean(user) && !(authError instanceof AuthError) && !offlineMode

  useEffect(() => {
    setUnauthorizedHandler(() => {
      clearOfflineAccess()
      setOfflineOwner('')
      if (qc.getQueryData(['auth-me'])) {
        qc.setQueryData(['auth-me'], null)
        qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'auth-me' })
        setLoginErr('当前会话已过期或被管理员吊销，请重新登录')
      }
    })
    return () => setUnauthorizedHandler(null)
  }, [qc])

  // Only open live WS when authenticated & telemetry plugin is enabled
  useLiveWS(isAuthenticated && telemetryEnabled, state.page === 'room' ? state.roomId : undefined)

  // TV Kiosk Esc exit shortcut
  useEffect(() => {
    if (!state.kiosk) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') navigate({ kiosk: false, playlistSec: 0 }, true)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [state.kiosk, navigate])

  // Grafana-style Playlist rotation across governance views when playlistSec > 0
  useEffect(() => {
    if (!isAuthenticated || state.playlistSec <= 0) return
    const seq: RoutePage[] = telemetryEnabled
      ? ['governance', 'rectifications', 'incidents', 'monitoring']
      : ['governance', 'rectifications', 'incidents']
    const timer = setInterval(() => {
      const idx = seq.indexOf(state.page)
      const nextPage = seq[(idx + 1 + seq.length) % seq.length]
      navigate({ page: nextPage, inspectionId: '' }, true)
    }, state.playlistSec * 1000)
    return () => clearInterval(timer)
  }, [isAuthenticated, state.playlistSec, state.page, telemetryEnabled, navigate])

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
    clearOfflineAccess()
    setOfflineOwner('')
    await api.logout()
    qc.clear()
    await refetchSession()
  }

  if (state.page === 'snapshot' && state.snapshotToken) {
    return (
      <Suspense
        fallback={
          <div className="min-h-screen flex items-center justify-center text-xs font-mono" style={{ color: 'var(--text-3)' }}>
            加载只读治理快照...
          </div>
        }
      >
        <SnapshotViewPage
          token={state.snapshotToken}
          onBackHome={() => navigate({ page: 'governance', snapshotToken: '', kiosk: false, playlistSec: 0 })}
        />
      </Suspense>
    )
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

  if (invalidPath) return <main className="p-6"><p role="alert">链接格式无效，请返回总览或重新扫描。</p><button className="sw-btn" onClick={() => navigate({ page: 'governance', inspectionId: '', roomId: '' }, true)}>返回总览</button></main>

  if (offlineMode && offlineAccess) {
    const requested = offlineAccess.inspections.includes(state.inspectionId) ? state.inspectionId : offlineAccess.inspections[0]
    return <main className="max-w-3xl mx-auto p-4 space-y-4">
      <p role="status" className="dcim-card p-3 text-sm">离线工作区：仅能处理此前已获授权并缓存的飞检单。联网后将重新校验身份与权限。</p>
      <select aria-label="缓存飞检单" value={requested ?? ''} onChange={(event) => navigate({page:'mobile_inspect', inspectionId:event.target.value})}>
        {offlineAccess.inspections.map((id) => <option key={id} value={id}>{id}</option>)}
      </select>
      {requested ? <Suspense fallback={<p>正在加载离线工作区...</p>}>
        <InspectionsPage activeInspectionId={requested} mobileMode canWrite={offlineAccess.canWrite} offlineOnly
          onSelectInspection={(id) => { if (offlineAccess.inspections.includes(id)) navigate({page:'mobile_inspect',inspectionId:id}) }}
          onBackToList={() => undefined} onOpenRectifications={() => undefined}/>
      </Suspense> : <p>此账号尚未缓存飞检单，请联网准备。</p>}
    </main>
  }

  if (offlineMode) return <main className="p-6"><p role="alert">离线授权不可用或已过期，请联网重新验证后准备飞检工作区。</p></main>

  if (user && boundScope !== identityScope) return <p role="status" className="p-6">正在校验当前账号工作区...</p>

  if (authLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center text-xs font-mono" style={{ color: 'var(--text-3)' }}>
        正在校验会话...
      </div>
    )
  }

  if (!isAuthenticated || !user) {
    return (
      <LoginView
        isDark={isDark}
        username={username}
        password={password}
        loginErr={loginErr}
        loggingIn={loggingIn}
        onUsernameChange={setUsername}
        onPasswordChange={setPassword}
        onSubmit={handleLogin}
        onOpenWelcome={() => navigate({ page: 'welcome' })}
      />
    )
  }

  const canWrite = user.role === 'admin' || user.role === 'reviewer' || user.role === 'site_owner'
  const canApprove = user.role === 'admin' || user.role === 'reviewer'
  const overdueCnt = govOv?.overdue_rectifications ?? 0
  const baseGroups =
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
  // Pure governance mode (ENABLE_TELEMETRY=false) converges sidebar by hiding optional real-time telemetry menus
  const visibleGroups = baseGroups
    .map((g) => ({
      ...g,
      items: g.items.filter((i) => telemetryEnabled || !i.requiresTelemetry),
    }))
    .filter((g) => g.items.length > 0)
  const isGatedTelemetryPage = !telemetryEnabled && TELEMETRY_ONLY_PAGES.has(state.page) && !allowArchivedTelemetryView
  const currentNav = ALL_NAV_ITEMS.find((n) => n.key === state.page)
  const currentTitle =
    state.page === 'mobile_inspect' ? '现场飞检' : currentNav?.label || '风险总览'

  const handleNavPick = (key: RoutePage) => {
    navigate({ page: key, inspectionId: '' })
    setMobileDrawerOpen(false)
  }

  const handleRoomPick = (rid: string) => {
    navigate({ page: 'room', roomId: rid, rackId: '' })
    setMobileDrawerOpen(false)
  }

  const navProps = {
    visibleGroups,
    activePage: state.page,
    activeRoomId: state.roomId,
    overdueCnt,
    roomsExpanded,
    expandedLocIds,
    locTreeNodes: locTree?.tree ?? [],
    onToggleRooms: () => setRoomsExpanded((v) => !v),
    onToggleLocExpand: toggleLocExpand,
    onPickNav: handleNavPick,
    onPickRoom: handleRoomPick,
  }

  return (
    <div className="h-screen flex flex-col overflow-hidden w-full max-w-full">
      {/* Top Bar (hidden in TV Kiosk mode) */}
      {!state.kiosk && (
        <AppTopBar
          page={state.page}
          currentTitle={currentTitle}
          isDark={isDark}
          treeOpen={treeOpen}
          overdueCnt={overdueCnt}
          user={user}
          demoNoAuth={demoNoAuth}
          onOpenMobileDrawer={() => setMobileDrawerOpen(true)}
          onToggleTree={() => setTreeOpen((v) => !v)}
          onGoHome={() => navigate({ page: 'governance', deviceId: '', portId: '', inspectionId: '' })}
          onOpenCmd={() => setCmdOpen(true)}
          onGoRectifications={() => navigate({ page: 'rectifications' })}
          onGoWelcome={() => navigate({ page: 'welcome' })}
          onToggleDark={() => setIsDark(!isDark)}
          onGoSettings={() => navigate({ page: 'settings' })}
          onLogout={() => void handleLogout()}
        />
      )}

      {/* Kiosk Floating Minimal Exit Pill */}
      {state.kiosk && (
        <div className="fixed bottom-4 right-4 z-40 flex items-center gap-2 px-3 py-1.5 dcim-card text-[11px] font-mono opacity-75 hover:opacity-100 transition">
          <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" />
          <span>大屏模式{state.playlistSec > 0 ? ` · 轮播 ${state.playlistSec}s` : ''}</span>
          <button
            type="button"
            onClick={() => navigate({ kiosk: false, playlistSec: 0 }, true)}
            className="sw-btn-ghost py-0.5 px-2 text-[11px]"
          >
            退出 (Esc)
          </button>
        </div>
      )}

      {/* Mobile Slide-Over Navigation Drawer */}
      {mobileDrawerOpen && state.page !== 'mobile_inspect' && (
        <MobileNavDrawer
          {...navProps}
          isDark={isDark}
          user={user}
          demoNoAuth={demoNoAuth}
          telemetryEnabled={telemetryEnabled}
          onClose={() => setMobileDrawerOpen(false)}
          onLogout={() => void handleLogout()}
        />
      )}

      {/* Main Body */}
      <div className="flex-1 flex min-h-0 min-w-0">
        {state.page !== 'mobile_inspect' && !state.kiosk && (
          <DesktopSidebar {...navProps} treeOpen={treeOpen} telemetryEnabled={telemetryEnabled} />
        )}

        {/* Primary View Area (min-w-0 prevents wide tables/charts from blowing out mobile viewport) */}
        <main key={state.page} className="flex-1 min-w-0 px-3 py-3.5 sm:p-6 max-w-[1440px] w-full mx-auto overflow-y-auto overflow-x-hidden page-enter">
          <ErrorBoundary resetKey={`${state.page}:${state.roomId}:${state.inspectionId}`}>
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
                canApprove={canApprove}
                refreshSec={refreshSec}
                telemetryEnabled={telemetryEnabled}
                cityFilter={state.city}
                riskFilter={state.riskFilter}
                windowDays={state.windowDays}
                kiosk={state.kiosk}
                playlistSec={state.playlistSec}
                onChangeFilters={(patch) => navigate(patch, true)}
                onOpenRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
                onOpenRooms={() => navigate({ page: 'room', rackId: '' })}
                onOpenInspections={() => navigate({ page: 'inspections', inspectionId: '' })}
                onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })}
                onStartMobileInspect={(insId) => navigate({ page: 'mobile_inspect', inspectionId: insId })}
                onOpenRectifications={() => navigate({ page: 'rectifications' })}
                onOpenMonitoring={() => navigate({ page: 'monitoring' })}
                onOpenSettings={() => navigate({ page: 'settings' })}
                onOpenSnapshot={(tok) => navigate({ page: 'snapshot', snapshotToken: tok })}
              />
            )}
            {state.page === 'ledger' && (
              <LedgerPage
                canApprove={canApprove}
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
            {isGatedTelemetryPage && (
              <div className="dcim-card p-6 max-w-2xl mx-auto space-y-4">
                <div className="space-y-1.5">
                  <div className="inline-flex items-center gap-1.5 px-2 py-0.5 border border-emerald-500/35 bg-emerald-500/12 text-emerald-400 font-mono text-[11px]">
                    纯治理轻量模式（ENABLE_TELEMETRY=false）
                  </div>
                  <h2 className="text-base font-semibold">实时采集插件未启用，「{currentTitle}」已自动收敛</h2>
                  <p className="text-xs leading-relaxed" style={{ color: 'var(--text-2)' }}>
                    当前实例聚焦多职场飞检、整改闭环、资产台账、故障复盘与知识库治理，未开启 SNMP/Ping 实时轮询。
                    钉钉机器人通知、运维静默期等治理能力已内置在「系统设置」中；如需恢复完整监控总览、实时告警与节点采集，请在服务端配置
                    <code className="mx-1 px-1.5 py-0.5 dcim-subcard font-mono">ENABLE_TELEMETRY=true</code>
                    并重启服务。
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2.5 pt-1">
                  <button
                    type="button"
                    onClick={() => navigate({ page: 'governance', inspectionId: '' })}
                    className="sw-btn"
                  >
                    返回风险总览
                  </button>
                  <button
                    type="button"
                    onClick={() => navigate({ page: 'settings', inspectionId: '' })}
                    className="sw-btn-ghost"
                  >
                    前往系统设置
                  </button>
                  <button
                    type="button"
                    onClick={() => setAllowArchivedTelemetryView(true)}
                    className="text-xs font-mono cursor-pointer hover:underline ml-auto"
                    style={{ color: 'var(--text-3)' }}
                  >
                    仍要查看历史归档页面 →
                  </button>
                </div>
              </div>
            )}
            {!isGatedTelemetryPage && state.page === 'monitoring' && (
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
                scanMode={state.scan}
                canEdit={canWrite}
                onSelectRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '', scan: false })}
                onSelectRack={(rkId) => navigate({ rackId: rkId }, true)}
                onSelectLayer={(layer) => navigate({ layer }, true)}
                onDismissScan={() => navigate({ scan: false }, true)}
                onOpenDevice={(did, tab) => {
                  setInspectorInitialTab(tab)
                  navigate({ deviceId: did, portId: '' })
                }}
              />
            )}
            {!isGatedTelemetryPage && state.page === 'alarms' && (
              <EventsPage canEdit={canWrite} onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })} />
            )}
            {state.page === 'catalog' && (
              <CatalogPage
                isAdmin={user.role === 'admin'}
                canEdit={canWrite}
                onOpenDevice={(did) => navigate({ deviceId: did, portId: '' })}
                onOpenRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
              />
            )}
            {!isGatedTelemetryPage && state.page === 'system' && (
              <ClusterPage isAdmin={user.role === 'admin'} simulatorEnabled={simulatorEnabled} />
            )}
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
          </ErrorBoundary>
        </main>
      </div>

      {/* Global Right-Hand Device Inspector Drawer */}
      {state.deviceId && (
        <ErrorBoundary resetKey={state.deviceId} title="设备检查抽屉加载异常">
          <Suspense fallback={null}>
            <DeviceInspectorDrawer
              deviceId={state.deviceId}
              selectedPortId={state.portId}
              initialTab={inspectorInitialTab}
              scanMode={state.scan}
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
                navigate({ deviceId: '', portId: '', scan: false })
              }}
              onLocateRoom={(rid, rkId) => navigate({ page: 'room', roomId: rid, rackId: rkId || '' })}
            />
          </Suspense>
        </ErrorBoundary>
      )}

      {/* Global ⌘K Command Palette (lazy-loaded on first open) */}
      {cmdOpen && (
        <Suspense fallback={null}>
          <CommandPalette
            open={cmdOpen}
            onClose={() => setCmdOpen(false)}
            onPickPage={(page) => navigate({ page, rackId: '' })}
            onPickRoom={(rid) => navigate({ page: 'room', roomId: rid, rackId: '' })}
            onPickDevice={(did) => navigate({ deviceId: did, portId: '' })}
          />
        </Suspense>
      )}
    </div>
  )
}
