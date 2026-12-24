import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import type { DeviceTimelineEvent } from '../../api/client'
import type { ConfigSnapshot, EventItem } from '../../api/types'
import { StatusBadge } from '../ui/StatusBadge'

export interface DiffLine {
  sign: '+' | '-' | ' '
  text: string
}

export function DeviceEventsTab({
  events,
  canEdit,
  onAck,
  onResolve,
}: {
  events: EventItem[]
  canEdit: boolean
  onAck: (id: number) => void
  onResolve: (id: number) => void
}) {
  return (
    <div className="space-y-2.5 text-xs">
      {events.length === 0 ? (
        <div className="dcim-subcard p-5 text-center" style={{ color: 'var(--text-3)' }}>
          近期无异常波动或告警事件。
        </div>
      ) : (
        events.map((ev) => (
          <div key={ev.id} className="dcim-subcard p-3 space-y-2">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <StatusBadge
                  status={ev.resolved_at ? 'online' : ev.severity === 'critical' ? 'critical' : 'warning'}
                  label={ev.event_type}
                />
                {ev.if_name && (
                  <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                    {ev.if_name}
                  </span>
                )}
              </div>
              <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                {new Date(ev.occurred_at).toLocaleString()}
              </span>
            </div>
            <div>{ev.summary}</div>
            {canEdit && !ev.resolved_at && (
              <div className="flex items-center justify-end gap-2 pt-1">
                {!ev.acked_by && (
                  <button onClick={() => onAck(ev.id)} className="sw-btn-ghost py-1 px-2">
                    确认告警
                  </button>
                )}
                <button onClick={() => onResolve(ev.id)} className="sw-btn py-1 px-2">
                  标为已恢复
                </button>
              </div>
            )}
          </div>
        ))
      )}
    </div>
  )
}

export function DeviceConfigTab({
  canEdit,
  hasMgmtIp,
  cfgSubTab,
  collectBusy,
  collectMsg,
  copiedKey,
  latestCfg,
  prevCfg,
  diffLines,
  telegrafToml,
  onChangeSubTab,
  onCollectConfig,
  onCopyText,
}: {
  canEdit: boolean
  hasMgmtIp: boolean
  cfgSubTab: 'diff' | 'telegraf'
  collectBusy: boolean
  collectMsg: string
  copiedKey: string
  latestCfg?: ConfigSnapshot
  prevCfg?: ConfigSnapshot
  diffLines: DiffLine[]
  telegrafToml?: string
  onChangeSubTab: (tab: 'diff' | 'telegraf') => void
  onCollectConfig: () => void
  onCopyText: (key: string, text: string) => void
}) {
  return (
    <div className="space-y-3 text-xs">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1">
          <button
            onClick={() => onChangeSubTab('diff')}
            className={`sw-tab py-1 px-2.5 ${cfgSubTab === 'diff' ? 'sw-tab-active' : ''}`}
          >
            配置版本对比
          </button>
          {canEdit && (
            <button
              onClick={() => onChangeSubTab('telegraf')}
              className={`sw-tab py-1 px-2.5 ${cfgSubTab === 'telegraf' ? 'sw-tab-active' : ''}`}
            >
              采集模板
            </button>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          {canEdit && hasMgmtIp && (
            <button disabled={collectBusy} onClick={onCollectConfig} className="sw-btn-ghost py-1 px-2">
              {collectBusy ? '采集中...' : 'SSH 只读抓配置'}
            </button>
          )}
          {cfgSubTab === 'telegraf' && telegrafToml && (
            <button
              onClick={() => onCopyText('toml', telegrafToml)}
              className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1"
            >
              {copiedKey === 'toml' ? <Check size={11} className="text-emerald-400" /> : <Copy size={11} />}
              <span>复制配置</span>
            </button>
          )}
        </div>
      </div>
      {collectMsg && (
        <div className="dcim-subcard px-3 py-1.5 font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
          {collectMsg}
        </div>
      )}

      {cfgSubTab === 'diff' &&
        (latestCfg ? (
          <>
            <div className="flex items-center justify-between font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
              <span>
                {prevCfg ? `${prevCfg.version_ref} → ` : ''}
                {latestCfg.version_ref}
              </span>
              <span className="text-amber-500">只读审计快照</span>
            </div>
            <pre className="dcim-subcard p-3.5 text-[11px] font-mono leading-relaxed overflow-x-auto m-0">
              {diffLines.map((l, idx) => (
                <div
                  key={idx}
                  className={
                    l.sign === '+'
                      ? 'bg-emerald-500/12 text-emerald-400 px-1'
                      : l.sign === '-'
                        ? 'bg-rose-500/12 text-rose-400 px-1'
                        : ''
                  }
                >
                  {l.sign} {l.text}
                </div>
              ))}
            </pre>
          </>
        ) : (
          <div className="dcim-subcard p-5 text-center" style={{ color: 'var(--text-3)' }}>
            暂无配置备份快照（选择核心/汇聚交换机可查看真实配置变更 Diff）。
          </div>
        ))}

      {cfgSubTab === 'telegraf' && (
        <pre className="dcim-subcard p-3.5 text-[11px] font-mono leading-relaxed overflow-x-auto m-0">
          {telegrafToml ?? '# 编译采集模板中...'}
        </pre>
      )}
    </div>
  )
}

const TIMELINE_KIND_LABEL: Record<DeviceTimelineEvent['kind'], string> = {
  audit: '资产变更',
  checkin: '现场盘点',
  rectification: '整改工单',
  incident: '故障复盘',
  config: '配置快照',
  event: '告警事件',
}

function timelineBadgeStatus(sev: DeviceTimelineEvent['severity']): 'online' | 'warning' | 'critical' | 'maintenance' {
  if (sev === 'critical') return 'critical'
  if (sev === 'warning') return 'warning'
  if (sev === 'success') return 'online'
  return 'maintenance'
}

export function DeviceTimelineTab({
  items,
  isLoading,
  onRefresh,
}: {
  items: DeviceTimelineEvent[]
  isLoading: boolean
  onRefresh: () => void
}) {
  const [kindFilter, setKindFilter] = useState<'all' | DeviceTimelineEvent['kind']>('all')
  const filtered = kindFilter === 'all' ? items : items.filter((it) => it.kind === kindFilter)

  return (
    <div className="space-y-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1">
          {(
            [
              ['all', `全部 (${items.length})`],
              ['checkin', '现场盘点'],
              ['audit', '资产变更'],
              ['rectification', '整改工单'],
              ['incident', '故障复盘'],
              ['config', '配置快照'],
              ['event', '告警事件'],
            ] as const
          ).map(([k, label]) => (
            <button
              key={k}
              type="button"
              onClick={() => setKindFilter(k)}
              className={`sw-tab py-1 px-2 text-[11px] ${kindFilter === k ? 'sw-tab-active' : ''}`}
            >
              {label}
            </button>
          ))}
        </div>
        <button type="button" onClick={onRefresh} className="sw-btn-ghost py-1 px-2 text-[11px]">
          刷新轨迹
        </button>
      </div>

      {isLoading ? (
        <div className="dcim-subcard p-5 text-center" style={{ color: 'var(--text-3)' }}>
          加载设备全生命周期轨迹中...
        </div>
      ) : filtered.length === 0 ? (
        <div className="dcim-subcard p-5 text-center" style={{ color: 'var(--text-3)' }}>
          当前筛选条件下暂无关联变更、整改、故障或配置记录。
        </div>
      ) : (
        <div className="space-y-2">
          {filtered.map((item) => (
            <div key={item.id} className="dcim-subcard p-3 space-y-1.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <StatusBadge status={timelineBadgeStatus(item.severity)} label={TIMELINE_KIND_LABEL[item.kind]} />
                  {item.ref_code && (
                    <span className="font-mono text-[11px] px-1.5 py-0.5 bg-slate-800/80 text-slate-200">
                      {item.ref_code}
                    </span>
                  )}
                  {item.status && (
                    <span className="font-mono text-[10px]" style={{ color: 'var(--text-3)' }}>
                      [{item.status}]
                    </span>
                  )}
                </div>
                <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  {new Date(item.occurred_at).toLocaleString()}
                </span>
              </div>
              <div className="font-medium">{item.title}</div>
              {item.detail && (
                <div className="text-[11px]" style={{ color: 'var(--text-2)' }}>
                  {item.detail}
                </div>
              )}
              {item.actor && (
                <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                  经办/来源：{item.actor}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
