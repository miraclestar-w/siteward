import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import type { Location } from '../../api/types'

interface Props {
  isAdmin: boolean
  canAudit: boolean
  rooms: Location[]
  onNotify: (msg: string, isErr?: boolean) => void
}

export function SettingsAlertsTab({ isAdmin, canAudit, rooms, onNotify }: Props) {
  const qc = useQueryClient()
  const { data: alertCfg } = useQuery({ queryKey: ['alert-config'], queryFn: api.alertConfig, enabled: isAdmin })
  const { data: mwData } = useQuery({ queryKey: ['maintenance-windows'], queryFn: api.maintenanceWindows })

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
      onNotify('多通道告警与督办推送规则已保存')
    },
    onError: (e: Error) => onNotify(e.message, true),
  })

  const mwMut = useMutation({
    mutationFn: () =>
      api.createMaintenanceWindow({
        title: mwTitle.trim() || '计划维护窗口',
        location_id: mwLocId || rooms[0]?.id,
        hours: mwHours,
      }),
    onSuccess: () => {
      setMwTitle('')
      void qc.invalidateQueries({ queryKey: ['maintenance-windows'] })
      onNotify('维护窗口已创建')
    },
    onError: (e: Error) => onNotify(e.message, true),
  })

  const delMwMut = useMutation({
    mutationFn: (id: string) => api.deleteMaintenanceWindow(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['maintenance-windows'] })
      onNotify('维护窗口已结束')
    },
  })

  return (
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
                      onNotify('钉钉测试通知已发送')
                    } catch (e) {
                      onNotify(e instanceof Error ? e.message : '钉钉发送失败', true)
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
                      onNotify('企业微信测试通知已发送')
                    } catch (e) {
                      onNotify(e instanceof Error ? e.message : '企微发送失败', true)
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
                      onNotify('飞书测试卡片已发送')
                    } catch (e) {
                      onNotify(e instanceof Error ? e.message : '飞书发送失败', true)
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
                    onNotify(`已向 ${res.report?.total_sent ?? 1} 个已启用通道发送测试通知`)
                  } catch (e) {
                    onNotify(e instanceof Error ? e.message : '发送失败', true)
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
                onNotify(`已归档 ${res.archived_count} 条 30 天前历史事件`)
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
              value={mwLocId || rooms[0]?.id || ''}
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
  )
}
