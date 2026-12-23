import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import type { AuthUser, BackupRestoreResult, Location } from '../api/types'
import { StatusBadge } from '../components/ui/StatusBadge'
import { GovernancePolicyPanel } from '../components/settings/GovernancePolicyPanel'
import { EnterpriseGovernancePanel } from '../components/settings/EnterpriseGovernancePanel'

interface Props {
  user: AuthUser
  isDark: boolean
  onToggleDark: (dark: boolean) => void
  refreshSec: number
  onChangeRefreshSec: (sec: number) => void
  telemetryEnabled: boolean
  simulatorEnabled: boolean
  onProfileSaved: () => void
}

function flattenRooms(nodes: Location[]): Location[] {
  const out: Location[] = []
  const walk = (arr: Location[]) => {
    for (const n of arr) {
      if (n.type === 'room') out.push(n)
      if (n.children) walk(n.children)
    }
  }
  walk(nodes)
  return out
}

export function SettingsPage({
  user,
  isDark,
  onToggleDark,
  refreshSec,
  onChangeRefreshSec,
  telemetryEnabled,
  simulatorEnabled,
  onProfileSaved,
}: Props) {
  const qc = useQueryClient()
  const isAdmin = user.role === 'admin'
  const canAudit = user.role === 'admin' || user.role === 'reviewer' || user.role === 'site_owner'
  const [tab, setTab] = useState<'account' | 'alerts' | 'governance' | 'enterprise' | 'users' | 'audit'>('account')
  const [msg, setMsg] = useState('')
  const [errMsg, setErrMsg] = useState('')

  // Account & Preferences
  const [displayName, setDisplayName] = useState(user.display_name || '')
  const [notifyPhone, setNotifyPhone] = useState(user.notify_phone || '')
  const [oldPwd, setOldPwd] = useState('')
  const [newPwd, setNewPwd] = useState('')

  // Alert Config & Maintenance Windows (alert-config strictly admin-only)
  const { data: alertCfg } = useQuery({ queryKey: ['alert-config'], queryFn: api.alertConfig, enabled: isAdmin })
  const { data: mwData } = useQuery({ queryKey: ['maintenance-windows'], queryFn: api.maintenanceWindows })
  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree })
  const [webhook, setWebhook] = useState('')
  const [dtEnabled, setDtEnabled] = useState(false)
  const [wecomWebhook, setWecomWebhook] = useState('')
  const [wecomEnabled, setWecomEnabled] = useState(false)
  const [feishuWebhook, setFeishuWebhook] = useState('')
  const [feishuEnabled, setFeishuEnabled] = useState(false)
  const [throttleMin, setThrottleMin] = useState(15)
  const [notifyRecover, setNotifyRecover] = useState(true)
  const [mwTitle, setMwTitle] = useState('')
  const [mwLocId, setMwLocId] = useState('')
  const [mwHours, setMwHours] = useState(2)

  // User Management (Admin)
  const { data: usersData } = useQuery({ queryKey: ['system-users'], queryFn: api.users, enabled: isAdmin && tab === 'users' })
  const { data: vendorsData } = useQuery({ queryKey: ['gov-vendors'], queryFn: api.vendors, enabled: isAdmin && tab === 'users' })
  const [showNewUser, setShowNewUser] = useState(false)
  const [uUsername, setUUsername] = useState('')
  const [uPass, setUPass] = useState('')
  const [uName, setUName] = useState('')
  const [uRole, setURole] = useState<'admin' | 'reviewer' | 'site_owner' | 'vendor' | 'viewer'>('site_owner')
  const [uVendorId, setUVendorId] = useState('')
  const [uScopes, setUScopes] = useState<string[]>([])

  // Audit Logs + Runtime Telemetry + Full Backup/Restore
  const { data: auditData, refetch: refetchAudit } = useQuery({
    queryKey: ['system-audit-logs'],
    queryFn: api.auditLogs,
    enabled: canAudit && tab === 'audit',
  })
  const { data: runtimeData } = useQuery({
    queryKey: ['telemetry-runtime'],
    queryFn: api.telemetryRuntime,
    enabled: canAudit && tab === 'audit',
    refetchInterval: 10000,
  })
  const [backupBusy, setBackupBusy] = useState(false)
  const [backupRes, setBackupRes] = useState<BackupRestoreResult | null>(null)
  const [backupErr, setBackupErr] = useState('')

  useEffect(() => {
    setDisplayName(user.display_name || '')
    setNotifyPhone(user.notify_phone || '')
  }, [user.display_name, user.notify_phone])

  useEffect(() => {
    if (alertCfg) {
      setWebhook(alertCfg.dingtalk_webhook)
      setDtEnabled(alertCfg.dingtalk_enabled)
      setWecomWebhook(alertCfg.wecom_webhook || '')
      setWecomEnabled(Boolean(alertCfg.wecom_enabled))
      setFeishuWebhook(alertCfg.feishu_webhook || '')
      setFeishuEnabled(Boolean(alertCfg.feishu_enabled))
      setThrottleMin(alertCfg.throttle_minutes)
      setNotifyRecover(alertCfg.notify_on_recover)
    }
  }, [alertCfg])

  const flashMsg = (text: string, isErr = false) => {
    if (isErr) {
      setErrMsg(text)
      setMsg('')
    } else {
      setMsg(text)
      setErrMsg('')
    }
    setTimeout(() => {
      setMsg('')
      setErrMsg('')
    }, 3500)
  }

  const profileMut = useMutation({
    mutationFn: () => api.updateProfile({ display_name: displayName.trim(), notify_phone: notifyPhone.trim() }),
    onSuccess: () => {
      onProfileSaved()
      flashMsg('个人资料已保存')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const pwdMut = useMutation({
    mutationFn: () => api.changePassword(oldPwd, newPwd),
    onSuccess: () => {
      setOldPwd('')
      setNewPwd('')
      flashMsg('密码已更新')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const saveAlertMut = useMutation({
    mutationFn: () =>
      api.saveAlertConfig({
        dingtalk_webhook: webhook,
        dingtalk_enabled: dtEnabled,
        wecom_webhook: wecomWebhook,
        wecom_enabled: wecomEnabled,
        feishu_webhook: feishuWebhook,
        feishu_enabled: feishuEnabled,
        throttle_minutes: throttleMin,
        notify_on_recover: notifyRecover,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['alert-config'] })
      flashMsg('多通道告警与督办推送规则已保存')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const mwMut = useMutation({
    mutationFn: () =>
      api.createMaintenanceWindow({
        title: mwTitle.trim() || '计划维护窗口',
        location_id: mwLocId || locData?.rooms[0]?.id,
        hours: mwHours,
      }),
    onSuccess: () => {
      setMwTitle('')
      void qc.invalidateQueries({ queryKey: ['maintenance-windows'] })
      flashMsg('维护窗口已创建')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const delMwMut = useMutation({
    mutationFn: (id: string) => api.deleteMaintenanceWindow(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['maintenance-windows'] })
      flashMsg('维护窗口已结束')
    },
  })

  const createUserMut = useMutation({
    mutationFn: () =>
      api.createUser({
        username: uUsername,
        password: uPass,
        display_name: uName || uUsername,
        role: uRole,
        vendor_id: uVendorId || undefined,
        site_scopes: uScopes,
      }),
    onSuccess: () => {
      setShowNewUser(false)
      setUUsername('')
      setUPass('')
      setUName('')
      setUScopes([])
      void qc.invalidateQueries({ queryKey: ['system-users'] })
      flashMsg('账号已创建')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const toggleUserActiveMut = useMutation({
    mutationFn: (args: { id: string; is_active: boolean }) => api.updateUser(args.id, { is_active: args.is_active }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['system-users'] })
      flashMsg('账号状态已更新')
    },
  })

  const rooms = flattenRooms(locData?.tree ?? [])

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-2.5">
        <div className="sw-scroll-tabs text-xs pb-0.5">
          {(
            [
              ['account', '个人与偏好'],
              ['governance', '升级策略与规则包'],
              ['alerts', '告警与维护'],
              ...(canAudit ? [['enterprise', '投递审计·SSO·灾备'] as const] : []),
              ...(isAdmin ? [['users', '账号与权限范围'] as const] : []),
              ...(canAudit ? [['audit', '系统状态与审计'] as const] : []),
            ] as const
          ).map(([k, label]) => (
            <button key={k} onClick={() => setTab(k)} className={`sw-tab ${tab === k ? 'sw-tab-active' : ''}`}>
              {label}
            </button>
          ))}
        </div>

        {(msg || errMsg) && (
          <span className={`text-xs font-mono ${errMsg ? 'text-rose-500' : 'text-emerald-500'}`}>{errMsg || msg}</span>
        )}
      </div>

      {tab === 'governance' && <GovernancePolicyPanel isAdmin={isAdmin} />}

      {tab === 'enterprise' && canAudit && <EnterpriseGovernancePanel isAdmin={isAdmin} onNotify={flashMsg} />}

      {tab === 'account' && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
          <div className="dcim-card p-4 sm:p-6 space-y-4 text-xs min-w-0">
            <h2 className="text-sm font-semibold">个人资料与通知方式</h2>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>账号</span>
                <input disabled value={user.username} className="w-full dcim-subcard px-3 py-2 font-mono opacity-60" />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>当前角色</span>
                <input disabled value={user.role} className="w-full dcim-subcard px-3 py-2 font-mono opacity-60" />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>显示名称</span>
                <input
                  name="profile_display_name"
                  autoComplete="off"
                  value={displayName}
                  onChange={(e) => setDisplayName(e.target.value)}
                  className="w-full dcim-subcard px-3 py-2"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>钉钉通知手机号</span>
                <input
                  type="tel"
                  name="notify_phone"
                  autoComplete="tel"
                  value={notifyPhone}
                  onChange={(e) => setNotifyPhone(e.target.value)}
                  placeholder="13800138000"
                  className="w-full dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </label>
            </div>
            <div className="flex justify-end">
              <button disabled={profileMut.isPending} onClick={() => profileMut.mutate()} className="sw-btn">
                保存资料
              </button>
            </div>

            <div className="pt-4 border-t space-y-3" style={{ borderColor: 'var(--border)' }}>
              <h3 className="text-sm font-semibold">修改登录密码</h3>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <input
                  type="password"
                  name="current_password_change"
                  autoComplete="off"
                  value={oldPwd}
                  onChange={(e) => setOldPwd(e.target.value)}
                  placeholder="当前密码"
                  className="dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  type="password"
                  name="new_password_change"
                  autoComplete="new-password"
                  value={newPwd}
                  onChange={(e) => setNewPwd(e.target.value)}
                  placeholder="新密码（至少 8 位）"
                  className="dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </div>
              <div className="flex justify-end">
                <button disabled={pwdMut.isPending || !oldPwd || !newPwd} onClick={() => pwdMut.mutate()} className="sw-btn-ghost">
                  更新密码
                </button>
              </div>
            </div>
          </div>

          <div className="dcim-card p-6 space-y-5 text-xs">
            <h2 className="text-sm font-semibold">工作台显示与动态刷新</h2>
            <div className="space-y-4">
              <div className="dcim-subcard p-4 flex items-center justify-between">
                <div>
                  <div className="font-medium">界面主题模式</div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    切换深色夜视与浅色日间对比度主题
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <button onClick={() => onToggleDark(true)} className={`sw-tab ${isDark ? 'sw-tab-active' : ''}`}>
                    深色
                  </button>
                  <button onClick={() => onToggleDark(false)} className={`sw-tab ${!isDark ? 'sw-tab-active' : ''}`}>
                    浅色
                  </button>
                </div>
              </div>

              <div className="dcim-subcard p-4 flex items-center justify-between gap-3">
                <div>
                  <div className="font-medium">首页面板自动轮询频率</div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    控制首页风险评分、实时脉搏和指标趋势的自动更新周期
                  </div>
                </div>
                <select
                  value={refreshSec}
                  onChange={(e) => {
                    onChangeRefreshSec(Number(e.target.value))
                    flashMsg('刷新频率偏好已保存')
                  }}
                  className="dcim-card px-2.5 py-1.5 font-mono"
                  style={{ color: 'var(--text)' }}
                >
                  <option value={10}>10 秒</option>
                  <option value={15}>15 秒</option>
                  <option value={30}>30 秒</option>
                  <option value={60}>60 秒</option>
                  <option value={0}>关闭自动刷新</option>
                </select>
              </div>
            </div>
          </div>
        </div>
      )}

      {tab === 'alerts' && (
        <div className="space-y-6 text-xs">
          <div className="dcim-card p-6 space-y-4">
            <div>
              <h2 className="text-sm font-semibold">多通道告警与分级督办推送（钉钉 / 企业微信 / 飞书）</h2>
              <p className="text-[11px] mt-1" style={{ color: 'var(--text-3)' }}>
                超期整改 L1/L2 分级督办与系统告警将自动按各通道格式推送（钉钉 Markdown、企业微信 Markdown、飞书交互卡片），并遵循维护静默窗口。
              </p>
            </div>

            <div className="space-y-3">
              <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-end">
                <label className="space-y-1 md:col-span-8">
                  <span style={{ color: 'var(--text-3)' }}>钉钉机器人 Webhook</span>
                  <input
                    disabled={!isAdmin}
                    value={webhook}
                    onChange={(e) => setWebhook(e.target.value)}
                    placeholder="https://oapi.dingtalk.com/robot/send?access_token=..."
                    className="w-full dcim-subcard px-3 py-2 font-mono disabled:opacity-60"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <div className="md:col-span-4 flex items-center justify-between gap-2 pb-1.5">
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input disabled={!isAdmin} type="checkbox" checked={dtEnabled} onChange={(e) => setDtEnabled(e.target.checked)} />
                    <span>启用钉钉</span>
                  </label>
                  {isAdmin && (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await api.testDingTalk('dingtalk')
                          flashMsg('钉钉测试通知已发送')
                        } catch (e) {
                          flashMsg(e instanceof Error ? e.message : '钉钉发送失败', true)
                        }
                      }}
                      className="sw-btn-ghost py-1 px-2 text-[11px]"
                    >
                      测钉钉
                    </button>
                  )}
                </div>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-end">
                <label className="space-y-1 md:col-span-8">
                  <span style={{ color: 'var(--text-3)' }}>企业微信机器人 Webhook</span>
                  <input
                    disabled={!isAdmin}
                    value={wecomWebhook}
                    onChange={(e) => setWecomWebhook(e.target.value)}
                    placeholder="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..."
                    className="w-full dcim-subcard px-3 py-2 font-mono disabled:opacity-60"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <div className="md:col-span-4 flex items-center justify-between gap-2 pb-1.5">
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input disabled={!isAdmin} type="checkbox" checked={wecomEnabled} onChange={(e) => setWecomEnabled(e.target.checked)} />
                    <span>启用企微</span>
                  </label>
                  {isAdmin && (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await api.testDingTalk('wecom')
                          flashMsg('企业微信测试通知已发送')
                        } catch (e) {
                          flashMsg(e instanceof Error ? e.message : '企微发送失败', true)
                        }
                      }}
                      className="sw-btn-ghost py-1 px-2 text-[11px]"
                    >
                      测企微
                    </button>
                  )}
                </div>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-end">
                <label className="space-y-1 md:col-span-8">
                  <span style={{ color: 'var(--text-3)' }}>飞书自定义机器人 Webhook</span>
                  <input
                    disabled={!isAdmin}
                    value={feishuWebhook}
                    onChange={(e) => setFeishuWebhook(e.target.value)}
                    placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..."
                    className="w-full dcim-subcard px-3 py-2 font-mono disabled:opacity-60"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <div className="md:col-span-4 flex items-center justify-between gap-2 pb-1.5">
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input disabled={!isAdmin} type="checkbox" checked={feishuEnabled} onChange={(e) => setFeishuEnabled(e.target.checked)} />
                    <span>启用飞书</span>
                  </label>
                  {isAdmin && (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await api.testDingTalk('feishu')
                          flashMsg('飞书测试卡片已发送')
                        } catch (e) {
                          flashMsg(e instanceof Error ? e.message : '飞书发送失败', true)
                        }
                      }}
                      className="sw-btn-ghost py-1 px-2 text-[11px]"
                    >
                      测飞书
                    </button>
                  )}
                </div>
              </div>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-4 gap-3 items-end pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>告警节流间隔（分钟）</span>
                <input
                  disabled={!isAdmin}
                  type="number"
                  value={throttleMin}
                  onChange={(e) => setThrottleMin(Number(e.target.value))}
                  className="w-full dcim-subcard px-3 py-2 font-mono disabled:opacity-60"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <div className="flex items-center gap-3 pb-2 md:col-span-3">
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input disabled={!isAdmin} type="checkbox" checked={notifyRecover} onChange={(e) => setNotifyRecover(e.target.checked)} />
                  <span>告警恢复通知</span>
                </label>
              </div>
            </div>
            {isAdmin && (
              <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t" style={{ borderColor: 'var(--border)' }}>
                <div className="flex items-center gap-2">
                  <button onClick={() => saveAlertMut.mutate()} className="sw-btn">
                    保存推送规则
                  </button>
                  <button
                    onClick={async () => {
                      try {
                        const res = await api.testDingTalk('all')
                        flashMsg(`已向 ${res.report?.total_sent ?? 1} 个已启用通道发送测试通知`)
                      } catch (e) {
                        flashMsg(e instanceof Error ? e.message : '发送失败', true)
                      }
                    }}
                    className="sw-btn-ghost"
                  >
                    测试全部已启用通道
                  </button>
                </div>
                <button
                  onClick={async () => {
                    const res = await api.archiveEvents(30)
                    flashMsg(`已归档 ${res.archived_count} 条 30 天前历史事件`)
                  }}
                  className="sw-btn-ghost"
                >
                  归档 30 天前已恢复事件
                </button>
              </div>
            )}
          </div>

          <div className="dcim-card p-6 space-y-4">
            <h2 className="text-sm font-semibold">维护静默窗口</h2>
            {canAudit && (
              <div className="grid grid-cols-1 md:grid-cols-5 gap-3 items-end">
                <input
                  value={mwTitle}
                  onChange={(e) => setMwTitle(e.target.value)}
                  placeholder="维护说明（如 上海机房电源割接）"
                  className="md:col-span-2 dcim-subcard px-3 py-2"
                  style={{ color: 'var(--text)' }}
                />
                <select
                  value={mwLocId || locData?.rooms[0]?.id || ''}
                  onChange={(e) => setMwLocId(e.target.value)}
                  className="dcim-subcard px-2.5 py-2"
                  style={{ color: 'var(--text)' }}
                >
                  {rooms.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.code} · {r.name}
                    </option>
                  ))}
                </select>
                <input
                  type="number"
                  min={1}
                  max={72}
                  value={mwHours}
                  onChange={(e) => setMwHours(Number(e.target.value))}
                  className="dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
                <button disabled={mwMut.isPending} onClick={() => mwMut.mutate()} className="sw-btn">
                  添加静默窗口
                </button>
              </div>
            )}
            <div className="space-y-2">
              {(mwData?.items ?? []).map((mw) => (
                <div key={mw.id} className="dcim-subcard px-4 py-2.5 flex items-center justify-between gap-2">
                  <div>
                    <div className="font-medium">{mw.title}</div>
                    <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                      {new Date(mw.start_at).toLocaleString()} → {new Date(mw.end_at).toLocaleString()} · 创建人 {mw.created_by}
                    </div>
                  </div>
                  {canAudit && (
                    <button onClick={() => delMwMut.mutate(mw.id)} className="sw-btn-ghost py-1 px-2 text-rose-400">
                      结束
                    </button>
                  )}
                </div>
              ))}
              {(mwData?.items ?? []).length === 0 && (
                <div className="dcim-subcard p-4 text-center" style={{ color: 'var(--text-3)' }}>
                  暂无生效维护窗口
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {tab === 'users' && isAdmin && (
        <div className="dcim-card p-6 space-y-4 text-xs">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">平台账号与职场归属范围</h2>
            <button onClick={() => setShowNewUser((v) => !v)} className="sw-btn">
              {showNewUser ? '取消' : '+ 新增账号'}
            </button>
          </div>

          {showNewUser && (
            <div className="dcim-subcard p-4 grid grid-cols-1 sm:grid-cols-3 gap-3 items-end">
              <input
                value={uUsername}
                onChange={(e) => setUUsername(e.target.value)}
                placeholder="登录用户名"
                className="dcim-card px-2.5 py-2 font-mono"
                style={{ color: 'var(--text)' }}
              />
              <input
                type="password"
                value={uPass}
                onChange={(e) => setUPass(e.target.value)}
                placeholder="初始密码（>=6位）"
                className="dcim-card px-2.5 py-2 font-mono"
                style={{ color: 'var(--text)' }}
              />
              <input
                value={uName}
                onChange={(e) => setUName(e.target.value)}
                placeholder="显示姓名"
                className="dcim-card px-2.5 py-2"
                style={{ color: 'var(--text)' }}
              />
              <select value={uRole} onChange={(e) => setURole(e.target.value as typeof uRole)} className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }}>
                <option value="admin">admin（系统管理员）</option>
                <option value="reviewer">reviewer（本部评审）</option>
                <option value="site_owner">site_owner（职场负责人）</option>
                <option value="vendor">vendor（供应商）</option>
                <option value="viewer">viewer（只读访客）</option>
              </select>
              <select value={uVendorId} onChange={(e) => setUVendorId(e.target.value)} className="dcim-card px-2.5 py-2" style={{ color: 'var(--text)' }}>
                <option value="">不绑定供应商</option>
                {(vendorsData?.items ?? []).map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.name}
                  </option>
                ))}
              </select>
              <button disabled={createUserMut.isPending} onClick={() => createUserMut.mutate()} className="sw-btn">
                创建账号
              </button>
              <div className="sm:col-span-3 flex flex-wrap gap-2 pt-1">
                {rooms.map((r) => {
                  const checked = uScopes.includes(r.id)
                  return (
                    <label key={r.id} className="flex items-center gap-1.5 dcim-card px-2 py-1 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() =>
                          setUScopes((prev) => (checked ? prev.filter((id) => id !== r.id) : [...prev, r.id]))
                        }
                      />
                      <span>{r.name}</span>
                    </label>
                  )
                })}
              </div>
            </div>
          )}

          {/* Mobile User Cards */}
          <div className="md:hidden space-y-2">
            {(usersData?.items ?? []).map((u) => (
              <div key={u.id} className="dcim-subcard p-3 space-y-1.5">
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <span className="font-mono font-semibold">{u.username}</span>
                    <span className="ml-2" style={{ color: 'var(--text-2)' }}>{u.display_name}</span>
                  </div>
                  <StatusBadge status={u.is_active ? 'online' : 'offline'} label={u.is_active ? '启用' : '停用'} />
                </div>
                <div className="flex items-center justify-between gap-2 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  <span>角色：{u.role} · 范围：{u.site_scopes?.length || '全局'}</span>
                  {u.username !== user.username && (
                    <button
                      onClick={() => toggleUserActiveMut.mutate({ id: u.id, is_active: !u.is_active })}
                      className="sw-btn-ghost py-1 px-2"
                    >
                      {u.is_active ? '停用' : '启用'}
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>

          <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-left">
              <thead>
                <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                  <th className="py-2 pr-3">用户名</th>
                  <th className="py-2 pr-3">姓名</th>
                  <th className="py-2 pr-3">角色</th>
                  <th className="py-2 pr-3">归属职场数</th>
                  <th className="py-2 pr-3">状态</th>
                  <th className="py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y font-mono" style={{ borderColor: 'var(--border)' }}>
                {(usersData?.items ?? []).map((u) => (
                  <tr key={u.id}>
                    <td className="py-2.5 pr-3 font-semibold">{u.username}</td>
                    <td className="py-2.5 pr-3 font-sans">{u.display_name}</td>
                    <td className="py-2.5 pr-3">{u.role}</td>
                    <td className="py-2.5 pr-3">{u.site_scopes?.length || '全局'}</td>
                    <td className="py-2.5 pr-3">
                      <StatusBadge status={u.is_active ? 'online' : 'offline'} label={u.is_active ? '启用' : '停用'} />
                    </td>
                    <td className="py-2.5 text-right">
                      {u.username !== user.username && (
                        <button
                          onClick={() => toggleUserActiveMut.mutate({ id: u.id, is_active: !u.is_active })}
                          className="sw-btn-ghost py-1 px-2"
                        >
                          {u.is_active ? '停用' : '启用'}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'audit' && canAudit && (
        <div className="space-y-6 text-xs">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="dcim-card p-4">
              <div style={{ color: 'var(--text-3)' }}>平台模式</div>
              <div className="font-mono text-sm font-semibold mt-1">职场治理核心 + 可选实时采集</div>
            </div>
            <div className="dcim-card p-4">
              <div style={{ color: 'var(--text-3)' }}>实时遥测通道</div>
              <div className="mt-1">
                <StatusBadge status={telemetryEnabled ? 'online' : 'offline'} label={telemetryEnabled ? '已开启实时采集' : '治理轻量降级模式'} />
              </div>
            </div>
            <div className="dcim-card p-4">
              <div style={{ color: 'var(--text-3)' }}>仿真故障演练</div>
              <div className="mt-1">
                <StatusBadge status={simulatorEnabled ? 'warning' : 'offline'} label={simulatorEnabled ? '已启用演练' : '未启用'} />
              </div>
            </div>
          </div>

          {runtimeData && (
            <div className="dcim-card p-5 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-sm font-semibold">内置采集与时序引擎运行状态（单进程免外部组件）</h2>
                <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  Node: {runtimeData.served_by}
                </span>
              </div>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 font-mono tabular-nums text-[11px]">
                <div className="dcim-subcard p-3">
                  <div style={{ color: 'var(--text-3)' }}>TSDB 时序引擎</div>
                  <div className="font-semibold mt-1">
                    {runtimeData.tsdb_mode === 'embedded_tstorage'
                      ? '内置 tstorage'
                      : runtimeData.tsdb_mode === 'external_vm'
                        ? '外部 VictoriaMetrics'
                        : '已关闭'}
                  </div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    序列 {runtimeData.tsdb_series_count} · 占用 {((runtimeData.tsdb_disk_bytes ?? 0) / 1024 / 1024).toFixed(2)} MB · 留存{' '}
                    {runtimeData.tsdb_retention_days ?? 7} 天
                  </div>
                </div>
                <div className="dcim-subcard p-3">
                  <div style={{ color: 'var(--text-3)' }}>SNMP 轮询池</div>
                  <div className="font-semibold mt-1">
                    {runtimeData.poller?.enabled ? `${runtimeData.poller.worker_count} 并发 (${runtimeData.poller.interval_sec}s)` : '未启用'}
                  </div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    周期 {runtimeData.poller?.cycles_total ?? 0} ({runtimeData.poller?.last_cycle_ms ?? 0}ms) · 样本 {runtimeData.poller?.samples_written ?? 0}
                    {(runtimeData.poller?.cooldown_devices ?? 0) > 0 ? ` · 熔断 ${runtimeData.poller?.cooldown_devices}` : ''}
                  </div>
                </div>
                <div className="dcim-subcard p-3">
                  <div style={{ color: 'var(--text-3)' }}>PG 批量攒批保护</div>
                  <div className="font-semibold mt-1">连接池上限 {runtimeData.batch_ingestor?.max_pool_conns ?? 32}</div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    落盘 {runtimeData.batch_ingestor?.flushed_events ?? 0} · 窗内去重 {runtimeData.batch_ingestor?.deduped_in_batch ?? 0}
                  </div>
                </div>
                <div className="dcim-subcard p-3">
                  <div style={{ color: 'var(--text-3)' }}>事件广播总线</div>
                  <div className="font-semibold mt-1">
                    {runtimeData.pubsub_mode === 'local_bus'
                      ? '内置 LocalBus'
                      : runtimeData.pubsub_mode === 'external_nats'
                        ? '外部 NATS'
                        : '未启用'}
                  </div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    丢弃保护: {runtimeData.batch_ingestor?.dropped_overload ?? 0}
                  </div>
                </div>
              </div>
            </div>
          )}

          {isAdmin && (
            <div className="dcim-card p-6 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h2 className="text-sm font-semibold">全量数据备份、Excel 报表与安全还原</h2>
                  <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                    全量导出涵盖职场、专线、机柜设备、飞检整改、故障 QA 与 Wiki 历史版本（已剥离账号密码与设备密钥）
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <a href="/api/v1/system/backup/export.xlsx" className="sw-btn py-1.5 px-3">
                    导出多 Sheet Excel (.xlsx)
                  </a>
                  <a href="/api/v1/system/backup/export.zip" className="sw-btn-ghost py-1.5 px-3">
                    下载全量灾备包 (.zip)
                  </a>
                  <a href="/api/v1/system/backup/export.json" className="sw-btn-ghost py-1.5 px-3">
                    导出 JSON 迁移清单
                  </a>
                  <label className="sw-btn-ghost py-1.5 px-3 cursor-pointer">
                    {backupBusy ? '正在校验并还原...' : '导入备份包还原 (.zip/.json)'}
                    <input
                      type="file"
                      accept=".zip,.json,application/zip,application/json"
                      className="hidden"
                      disabled={backupBusy}
                      onChange={async (e) => {
                        const f = e.target.files?.[0]
                        if (!f) return
                        setBackupBusy(true)
                        setBackupErr('')
                        setBackupRes(null)
                        try {
                          const r = await api.importBackupFile(f)
                          setBackupRes(r)
                          void qc.invalidateQueries()
                        } catch (err) {
                          setBackupErr(err instanceof Error ? err.message : '还原失败')
                        } finally {
                          setBackupBusy(false)
                          e.target.value = ''
                        }
                      }}
                    />
                  </label>
                </div>
              </div>
              {backupErr && (
                <div className="px-3 py-2 border border-rose-500/45 bg-rose-500/12 text-rose-400 font-mono">
                  还原校验失败：{backupErr}
                </div>
              )}
              {backupRes && (
                <div className="dcim-subcard p-3 space-y-2 font-mono text-[11px]">
                  <div className="text-emerald-400 font-semibold">
                    增量安全还原完成（{backupRes.schema_version}）：累计处理 {backupRes.total_applied} 条记录，历史冲突已自动跳过/合并
                  </div>
                  <div className="flex flex-wrap gap-2" style={{ color: 'var(--text-2)' }}>
                    {Object.entries(backupRes.imported_rows || {})
                      .filter(([, cnt]) => cnt > 0)
                      .map(([tbl, cnt]) => (
                        <span key={tbl} className="px-2 py-0.5 dcim-card">
                          {tbl}: {cnt}
                        </span>
                      ))}
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="dcim-card p-4 sm:p-6 space-y-3 min-w-0">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-sm font-semibold">最近配置与资产变更审计日志</h2>
              <button onClick={() => void refetchAudit()} className="sw-btn-ghost py-1 px-2.5">
                刷新日志
              </button>
            </div>
            {/* Mobile Audit Cards */}
            <div className="md:hidden space-y-2 font-mono text-[11px]">
              {(auditData?.items ?? []).map((a) => (
                <div key={a.id} className="dcim-subcard p-3 space-y-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold" style={{ color: 'var(--text)' }}>{a.actor} · {a.action}</span>
                    <span style={{ color: 'var(--text-3)' }}>{a.entity_type}</span>
                  </div>
                  <div style={{ color: 'var(--text-3)' }}>{new Date(a.occurred_at).toLocaleString()}</div>
                  <div className="break-all line-clamp-2" style={{ color: 'var(--text-2)' }}>
                    {JSON.stringify(a.diff)}
                  </div>
                </div>
              ))}
              {(auditData?.items ?? []).length === 0 && (
                <div className="py-6 text-center" style={{ color: 'var(--text-3)' }}>
                  暂无变更记录
                </div>
              )}
            </div>

            <div className="hidden md:block overflow-x-auto max-w-full">
              <table className="w-full text-left">
                <thead>
                  <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                    <th className="py-2 pr-3">时间</th>
                    <th className="py-2 pr-3">操作人</th>
                    <th className="py-2 pr-3">动作</th>
                    <th className="py-2 pr-3">对象类型</th>
                    <th className="py-2">变更摘要</th>
                  </tr>
                </thead>
                <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
                  {(auditData?.items ?? []).map((a) => (
                    <tr key={a.id}>
                      <td className="py-2 pr-3 whitespace-nowrap">{new Date(a.occurred_at).toLocaleString()}</td>
                      <td className="py-2 pr-3">{a.actor}</td>
                      <td className="py-2 pr-3">{a.action}</td>
                      <td className="py-2 pr-3">{a.entity_type}</td>
                      <td className="py-2 truncate max-w-md" style={{ color: 'var(--text-3)' }}>
                        {JSON.stringify(a.diff)}
                      </td>
                    </tr>
                  ))}
                  {(auditData?.items ?? []).length === 0 && (
                    <tr>
                      <td colSpan={5} className="py-6 text-center" style={{ color: 'var(--text-3)' }}>
                        暂无变更记录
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
