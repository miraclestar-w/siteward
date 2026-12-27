import type { ReactNode } from 'react'
import {
  ChevronRight,
  LogOut,
  Menu,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  ShieldAlert,
  Sun,
  X,
} from 'lucide-react'
import type { AuthUser, Location } from '../../api/types'
import type { RoutePage } from '../../lib/navigation'
import { SiteWardLogo } from '../ui/SiteWardLogo'

export interface NavItem {
  key: RoutePage
  label: string
  icon: typeof ShieldAlert
  requiresTelemetry?: boolean
}

export interface NavGroup {
  id: string
  title: string
  items: NavItem[]
}

function renderLocationTree(
  nodes: Location[],
  activeRoomId: string,
  expandedIds: Set<string>,
  onToggleExpand: (id: string) => void,
  onPickRoom: (roomId: string) => void,
  depth = 0,
): ReactNode {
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
            onClick={() => hasChildren && onToggleExpand(node.id)}
            className="w-full text-left px-1.5 py-1 text-[11px] font-medium flex items-center gap-1 cursor-pointer hover:opacity-90"
            style={{ color: 'var(--text-3)' }}
          >
            <ChevronRight
              size={11}
              className={`shrink-0 transition-transform ${isExpanded ? 'rotate-90' : ''}`}
            />
            <span className="truncate">{node.name}</span>
          </button>
        )}
        {hasChildren && isExpanded && (
          <div className="space-y-0.5">
            {renderLocationTree(node.children!, activeRoomId, expandedIds, onToggleExpand, onPickRoom, depth + 1)}
          </div>
        )}
      </div>
    )
  })
}

export function AppTopBar({
  page,
  currentTitle,
  isDark,
  treeOpen,
  overdueCnt,
  user,
  demoNoAuth,
  onOpenMobileDrawer,
  onToggleTree,
  onGoHome,
  onOpenCmd,
  onGoRectifications,
  onGoWelcome,
  onToggleDark,
  onGoSettings,
  onLogout,
}: {
  page: RoutePage
  currentTitle: string
  isDark: boolean
  treeOpen: boolean
  overdueCnt: number
  user: AuthUser
  demoNoAuth: boolean
  onOpenMobileDrawer: () => void
  onToggleTree: () => void
  onGoHome: () => void
  onOpenCmd: () => void
  onGoRectifications: () => void
  onGoWelcome: () => void
  onToggleDark: () => void
  onGoSettings: () => void
  onLogout: () => void
}) {
  return (
    <header
      className="h-12 border-b px-3 sm:px-4 flex items-center justify-between gap-2 sm:gap-3 shrink-0 sticky top-0 z-30 backdrop-blur-md w-full min-w-0"
      style={{ background: 'var(--rail)', borderColor: 'var(--border)' }}
    >
      <div className="flex items-center gap-2 sm:gap-3 min-w-0 flex-1 md:flex-initial">
        {page !== 'mobile_inspect' && (
          <>
            <button
              type="button"
              onClick={onOpenMobileDrawer}
              className="md:hidden p-2 -ml-1 hover:opacity-80 cursor-pointer inline-flex items-center justify-center shrink-0"
              style={{ color: 'var(--text-2)' }}
              aria-label="打开导航菜单"
            >
              <Menu size={18} />
            </button>
            <button
              type="button"
              onClick={onToggleTree}
              className="hidden md:inline-flex p-1.5 hover:opacity-80 cursor-pointer shrink-0"
              style={{ color: 'var(--text-3)' }}
              aria-label="切换导航栏"
            >
              {treeOpen ? <PanelLeftClose size={15} /> : <PanelLeftOpen size={15} />}
            </button>
          </>
        )}

        <button onClick={onGoHome} className="flex items-center gap-2 cursor-pointer shrink-0">
          <SiteWardLogo size={22} inverse={!isDark} />
          <span className="text-sm font-semibold tracking-tight hidden sm:inline">SiteWard</span>
        </button>

        <span className="text-xs font-medium truncate min-w-0" style={{ color: 'var(--text-2)' }}>
          {currentTitle}
        </span>
      </div>

      <button
        onClick={onOpenCmd}
        className="hidden md:flex items-center justify-between gap-4 px-3 py-1.5 border text-xs w-64 cursor-pointer hover:border-[#4a4c52] transition"
        style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-3)' }}
      >
        <span className="flex items-center gap-2">
          <Search size={13} />
          <span>搜索...</span>
        </span>
        <kbd className="font-mono text-[10px] px-1.5 py-0.5 dcim-subcard">⌘K</kbd>
      </button>

      <div className="flex items-center gap-1.5 sm:gap-2.5 shrink-0">
        <button
          type="button"
          onClick={onOpenCmd}
          className="md:hidden p-1.5 border cursor-pointer hover:border-[#4a4c52] transition inline-flex items-center justify-center"
          style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-2)' }}
          aria-label="全局搜索"
        >
          <Search size={14} />
        </button>

        {overdueCnt > 0 && (
          <button
            onClick={onGoRectifications}
            className="px-2 py-1 text-[11px] sm:text-xs font-mono font-semibold cursor-pointer bg-rose-500/15 text-rose-500 border border-rose-500/30 alarm-glow shrink-0"
          >
            {overdueCnt} 逾期
          </button>
        )}

        <button
          onClick={onGoWelcome}
          className="hidden sm:inline-flex px-2.5 py-1.5 border text-xs cursor-pointer hover:border-[#4a4c52] transition"
          style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-2)' }}
        >
          系统门户
        </button>

        <button
          onClick={onToggleDark}
          className="p-1.5 border cursor-pointer hover:border-[#4a4c52] transition inline-flex items-center justify-center"
          style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-2)' }}
          aria-label="切换主题"
        >
          {isDark ? <Sun size={14} /> : <Moon size={14} />}
        </button>

        <div className="hidden sm:flex items-center gap-2 pl-2.5 border-l text-xs" style={{ borderColor: 'var(--border)' }}>
          <button
            type="button"
            onClick={onGoSettings}
            title="个人资料与系统设置"
            className="font-medium cursor-pointer hover:underline transition"
            style={{ color: 'var(--text-2)' }}
          >
            {user.display_name || user.username}
          </button>
          {demoNoAuth ? (
            <span className="px-1.5 py-0.5 text-[10px] font-mono border border-emerald-500/30 bg-emerald-500/10 text-emerald-400">
              免密演示
            </span>
          ) : (
            <button
              onClick={onLogout}
              className="p-1.5 cursor-pointer hover:text-rose-400 transition"
              style={{ color: 'var(--text-3)' }}
              aria-label="退出登录"
            >
              <LogOut size={14} />
            </button>
          )}
        </div>
      </div>
    </header>
  )
}

interface SidebarNavProps {
  visibleGroups: NavGroup[]
  activePage: RoutePage
  activeRoomId: string
  overdueCnt: number
  roomsExpanded: boolean
  expandedLocIds: Set<string>
  locTreeNodes: Location[]
  onToggleRooms: () => void
  onToggleLocExpand: (id: string) => void
  onPickNav: (key: RoutePage) => void
  onPickRoom: (roomId: string) => void
}

function SidebarNavGroups({
  expanded,
  isMobileDrawer,
  visibleGroups,
  activePage,
  activeRoomId,
  overdueCnt,
  roomsExpanded,
  expandedLocIds,
  locTreeNodes,
  onToggleRooms,
  onToggleLocExpand,
  onPickNav,
  onPickRoom,
}: SidebarNavProps & { expanded: boolean; isMobileDrawer: boolean }) {
  return (
    <>
      {visibleGroups.map((group) => (
        <div key={group.id} className="space-y-1 w-full">
          {expanded && (
            <div className="px-2.5 pb-1 text-[11px] font-semibold tracking-wide" style={{ color: 'var(--text-3)' }}>
              {group.title}
            </div>
          )}
          {group.items.map(({ key, label, icon: Icon }) => {
            const active = activePage === key
            const isRoomMenu = key === 'room'
            const showSubRooms = isRoomMenu && expanded && roomsExpanded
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
                      if (isRoomMenu && activePage === 'room' && expanded && !isMobileDrawer) {
                        onToggleRooms()
                        return
                      }
                      onPickNav(key)
                    }}
                    title={expanded ? undefined : label}
                    className={`flex-1 flex items-center ${
                      expanded ? 'justify-start px-2.5 py-2 md:py-1.5' : 'justify-center py-2'
                    } text-[13px] cursor-pointer min-w-0`}
                    style={{
                      color: active ? 'var(--text)' : 'var(--text-2)',
                      fontWeight: active ? 500 : 400,
                    }}
                  >
                    <span className="flex items-center gap-2.5 min-w-0">
                      <Icon size={15} style={{ color: active ? 'var(--text)' : 'var(--text-3)' }} className="shrink-0" />
                      {expanded && <span className="truncate">{label}</span>}
                    </span>
                  </button>
                  {expanded && key === 'rectifications' && overdueCnt > 0 && (
                    <span className="mr-2 px-1.5 py-0.5 text-[10px] font-mono border border-rose-500/40 bg-rose-500/14 text-rose-400 shrink-0">
                      {overdueCnt}
                    </span>
                  )}
                  {expanded && isRoomMenu && (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation()
                        onToggleRooms()
                      }}
                      aria-label={showSubRooms ? '折叠机房列表' : '展开机房列表'}
                      className="px-2.5 py-2 md:py-1.5 cursor-pointer hover:opacity-80 shrink-0"
                      style={{ color: 'var(--text-3)' }}
                    >
                      <ChevronRight size={13} className={`transition-transform ${showSubRooms ? 'rotate-90' : ''}`} />
                    </button>
                  )}
                </div>

                {showSubRooms && (
                  <div className="mt-1 ml-4 pl-2.5 border-l space-y-0.5" style={{ borderColor: 'var(--border)' }}>
                    {renderLocationTree(locTreeNodes, activeRoomId, expandedLocIds, onToggleLocExpand, onPickRoom)}
                  </div>
                )}
              </div>
            )
          })}
        </div>
      ))}
    </>
  )
}

export function MobileNavDrawer({
  isDark,
  user,
  demoNoAuth,
  telemetryEnabled,
  onClose,
  onLogout,
  ...navProps
}: SidebarNavProps & {
  isDark: boolean
  user: AuthUser
  demoNoAuth: boolean
  telemetryEnabled: boolean
  onClose: () => void
  onLogout: () => void
}) {
  return (
    <div
      className="fixed inset-0 z-50 md:hidden flex bg-black/65 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <aside
        className="w-[272px] max-w-[82vw] h-full border-r flex flex-col shadow-2xl"
        style={{ background: 'var(--rail)', borderColor: 'var(--border-strong)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="h-12 px-4 border-b flex items-center justify-between shrink-0" style={{ borderColor: 'var(--border)' }}>
          <div className="flex items-center gap-2.5">
            <SiteWardLogo size={22} inverse={!isDark} />
            <span className="text-sm font-semibold">SiteWard</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1.5 cursor-pointer"
            style={{ color: 'var(--text-3)' }}
            aria-label="关闭导航菜单"
          >
            <X size={17} />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-3 py-3.5 space-y-4">
          <SidebarNavGroups {...navProps} expanded={true} isMobileDrawer={true} />
          {!telemetryEnabled && (
            <button
              type="button"
              onClick={() => navProps.onPickNav('settings')}
              className="w-full text-left px-2.5 py-2 border text-[11px] font-mono cursor-pointer transition hover:opacity-90"
              style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-3)' }}
            >
              <div className="text-emerald-400 font-semibold">纯治理轻量模式</div>
              <div className="mt-0.5 text-[10px]">已隐藏监控/告警/采集节点入口</div>
            </button>
          )}
        </div>
        <div className="p-3 border-t space-y-2 text-xs shrink-0" style={{ borderColor: 'var(--border)' }}>
          <div className="flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={() => navProps.onPickNav('settings')}
              className="font-medium truncate hover:underline cursor-pointer"
              style={{ color: 'var(--text-2)' }}
            >
              {user.display_name || user.username}
            </button>
            {demoNoAuth ? (
              <span className="px-1.5 py-0.5 text-[10px] font-mono border border-emerald-500/30 bg-emerald-500/10 text-emerald-400">
                免密演示
              </span>
            ) : (
              <button
                type="button"
                onClick={() => {
                  onClose()
                  onLogout()
                }}
                className="text-rose-400 font-mono cursor-pointer"
              >
                退出登录
              </button>
            )}
          </div>
          <button
            type="button"
            onClick={() => navProps.onPickNav('welcome')}
            className="w-full sw-btn-ghost py-1.5 text-xs"
          >
            查看系统门户概览 →
          </button>
        </div>
      </aside>
    </div>
  )
}

export function DesktopSidebar({
  treeOpen,
  telemetryEnabled,
  ...navProps
}: SidebarNavProps & {
  treeOpen: boolean
  telemetryEnabled: boolean
}) {
  return (
    <aside
      className={`hidden md:flex ${
        treeOpen ? 'w-56 px-2.5' : 'w-14 px-1.5 items-center'
      } shrink-0 border-r py-3.5 flex-col gap-4 transition-all duration-150 overflow-y-auto`}
      style={{ background: 'var(--rail)', borderColor: 'var(--border)' }}
    >
      <div className="flex-1 flex flex-col gap-4 w-full">
        <SidebarNavGroups {...navProps} expanded={treeOpen} isMobileDrawer={false} />
      </div>
      {treeOpen && !telemetryEnabled && (
        <button
          type="button"
          onClick={() => navProps.onPickNav('settings')}
          title="点击查看运行模式与系统配置"
          className="w-full text-left px-2.5 py-2 border text-[11px] font-mono cursor-pointer transition hover:border-[#4a4c52]"
          style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-3)' }}
        >
          <div className="flex items-center justify-between gap-1">
            <span className="text-emerald-400 font-semibold">纯治理模式</span>
            <span className="text-[10px]">轻量</span>
          </div>
          <div className="mt-0.5 text-[10px] truncate">已收敛实时采集菜单</div>
        </button>
      )}
    </aside>
  )
}
