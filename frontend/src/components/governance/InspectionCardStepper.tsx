import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import {
  Camera,
  ChevronLeft,
  ChevronRight,
  CloudUpload,
  Trash2,
  Wrench,
} from 'lucide-react'
import type { InspectionItem } from '../../api/types'
import {
  formatBytes,
  type OfflineDraftRecord,
  type OfflineItemPatch,
  type OfflinePhotoRecord,
} from '../../features/inspection/offlineInspectStore'

export interface MergedInspectionItem {
  raw: InspectionItem
  draft?: OfflineDraftRecord
  pendingPhotos: OfflinePhotoRecord[]
  effectiveResult: InspectionItem['result']
  effectiveMeasured: string
  effectiveScanned: string
  effectiveNotes: string
}

interface Props {
  items: MergedInspectionItem[]
  canWrite: boolean
  completed: boolean
  isOnline: boolean
  isSyncing: boolean
  pendingDraftCount: number
  pendingPhotoCount: number
  pendingPhotoBytes: number
  photoPreviewUrls: Record<string, string>
  toRectPending: boolean
  onSaveItem: (it: InspectionItem, patch: OfflineItemPatch) => Promise<void>
  onUploadPhotos: (it: InspectionItem, files: FileList | null) => Promise<void>
  onDiscardPhoto: (photoId: string) => Promise<void>
  onConvertToRect: (it: InspectionItem) => void
  onSyncNow: () => void
}

type StepFilter = 'all' | 'pending' | 'fail'

export function InspectionCardStepper({
  items,
  canWrite,
  completed,
  isOnline,
  isSyncing,
  pendingDraftCount,
  pendingPhotoCount,
  pendingPhotoBytes,
  photoPreviewUrls,
  toRectPending,
  onSaveItem,
  onUploadPhotos,
  onDiscardPhoto,
  onConvertToRect,
  onSyncNow,
}: Props) {
  const [filter, setFilter] = useState<StepFilter>('all')
  const [cursor, setCursor] = useState(0)
  const [focusedId, setFocusedId] = useState<string | null>(null)
  const latestItems = useRef(items)
  useLayoutEffect(() => { latestItems.current = items }, [items])
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [autoAdvance, setAutoAdvance] = useState(true)

  const filtered = useMemo(() => {
    if (filter === 'pending') return items.filter((m) => m.effectiveResult === 'pending')
    if (filter === 'fail') return items.filter((m) => m.effectiveResult === 'fail')
    return items
  }, [items, filter])

  const focusedIndex = filtered.findIndex((item) => item.raw.id === focusedId)
  const safeIndex = focusedIndex >= 0 ? focusedIndex : filtered.length === 0 ? 0 : Math.min(cursor, filtered.length - 1)
  const active = items.find((item) => item.raw.id === focusedId) ?? filtered[safeIndex]
  const order = new Map(items.map((item, index) => [item.raw.id, index]))
  const activeOrder = active ? order.get(active.raw.id) ?? -1 : -1
  const previous = [...filtered].reverse().find((item) => (order.get(item.raw.id) ?? -1) < activeOrder)
  const next = filtered.find((item) => (order.get(item.raw.id) ?? -1) > activeOrder)
  const focusOutsideFilter = Boolean(active && focusedId && focusedIndex < 0)

  const doneCount = items.filter((m) => m.effectiveResult !== 'pending').length
  const failCount = items.filter((m) => m.effectiveResult === 'fail').length
  const pct = items.length > 0 ? Math.round((doneCount / items.length) * 100) : 0
  const unsyncedTotal = pendingDraftCount + pendingPhotoCount

  const handleSelectResult = async (val: 'pass' | 'fail' | 'na') => {
    if (!active || saving) return
    setFocusedId(active.raw.id)
    setSaving(true)
    setSaveError('')
    try {
      await onSaveItem(active.raw, { result: val })
      // In filtered modes the saved item leaves this index; the next item takes its place.
      if (autoAdvance && val !== 'fail') {
        const current = latestItems.current
        const position = current.findIndex((item) => item.raw.id === active.raw.id)
        const candidates = current.filter((item) => filter === 'all' || (filter === 'pending' ? item.effectiveResult === 'pending' : item.effectiveResult === 'fail'))
        const following = current.slice(position + 1).find((item) => candidates.some((candidate) => candidate.raw.id === item.raw.id))
        if (following) {
          setFocusedId(following.raw.id)
          setCursor(candidates.findIndex((item) => item.raw.id === following.raw.id))
        }
      }
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : '保存失败，请重试')
    } finally { setSaving(false) }
  }

  return (
    <div className="space-y-3 pb-20">
      {saveError && <p role="alert" className="text-rose-400">{saveError}</p>}
      {/* Progress & Filter Header */}
      <div className="dcim-card p-3.5 space-y-2.5 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="font-mono font-semibold">
            进度 {doneCount}/{items.length} ({pct}%)
            {failCount > 0 && <span className="ml-2 text-rose-400">· 异常 {failCount}</span>}
          </span>
          <label className="inline-flex items-center gap-1.5 text-[11px] cursor-pointer" style={{ color: 'var(--text-2)' }}>
            <input
              type="checkbox"
              checked={autoAdvance}
              onChange={(e) => setAutoAdvance(e.target.checked)}
            />
            <span>通过后自动下一项</span>
          </label>
        </div>

        <div className="h-2 w-full overflow-hidden border" style={{ background: 'var(--surface-2)', borderColor: 'var(--border)' }}>
          <div
            className="h-full transition-all"
            style={{
              width: `${pct}%`,
              background: failCount > 0 ? '#f59e0b' : '#10b981',
            }}
          />
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {(
            [
              ['all', `全部 (${items.length})`],
              ['pending', `仅未检 (${items.length - doneCount})`],
              ['fail', `仅异常 (${failCount})`],
            ] as const
          ).map(([k, lbl]) => (
            <button
              key={k}
              type="button"
              disabled={saving}
              onClick={() => {
                setFilter(k)
                setFocusedId(null)
                setSaveError('')
                setCursor(0)
              }}
              className={`px-2.5 py-1 text-[11px] font-mono border cursor-pointer ${
                filter === k ? 'border-sky-500/60 bg-sky-500/15 text-sky-400' : ''
              }`}
              style={filter === k ? undefined : { borderColor: 'var(--border)', color: 'var(--text-2)' }}
            >
              {lbl}
            </button>
          ))}
        </div>
      </div>

      {/* Focused Single Step Card */}
      {!active ? (
        <div className="dcim-card p-8 text-center text-xs" style={{ color: 'var(--text-3)' }}>
          {filter === 'pending' ? '当前全部检查项均已打卡完成' : '该筛选条件下暂无检查项'}
        </div>
      ) : (
        <div
          className={`dcim-card p-4 sm:p-5 space-y-4 text-xs ${
            active.draft?.status === 'conflict'
              ? 'border-rose-500/55'
              : active.draft || active.pendingPhotos.length > 0
                ? 'border-amber-500/45'
                : ''
          }`}
        >
          <div className="flex items-start justify-between gap-2">
            <div className="space-y-1">
              <div className="flex items-center gap-2 flex-wrap">
                <span className="px-2 py-0.5 font-mono text-[11px] border border-indigo-500/40 bg-indigo-500/12 text-indigo-400">
                  {focusOutsideFilter ? '当前项（已保留）' : `第 ${safeIndex + 1} / ${filtered.length} 项`}
                </span>
                <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  {active.raw.item_key}
                </span>
                {active.draft && (
                  <span className="px-1.5 py-0.5 text-[10px] font-mono border border-amber-500/45 bg-amber-500/12 text-amber-400">
                    {active.draft.status === 'conflict' ? '同步冲突' : '待同步草稿'}
                  </span>
                )}
              </div>
              <h3 className="text-base font-semibold leading-snug">{active.raw.title}</h3>
              <div className="text-xs leading-relaxed" style={{ color: 'var(--text-3)' }}>
                方法：{active.raw.method}
                <br />
                标准：<span className="text-emerald-500">{active.raw.pass_criteria}</span>
              </div>
            </div>
            {active.raw.require_photo && (
              <span className="text-[11px] font-mono text-amber-400 shrink-0">📷 必拍</span>
            )}
          </div>

          {/* Extra-large One-Hand Touch Result Buttons */}
          <div className="grid grid-cols-3 gap-2">
            {(
              [
                ['pass', '✓ 正常', '#10b981'],
                ['fail', '✕ 异常', '#f43f5e'],
                ['na', '— 跳过', '#64748b'],
              ] as const
            ).map(([val, label, col]) => {
              const isAct = active.effectiveResult === val
              return (
                <button
                  key={val}
                  type="button"
                  disabled={!canWrite || completed || saving}
                  onClick={() => void handleSelectResult(val)}
                  className="py-4 px-2 font-semibold border cursor-pointer transition disabled:opacity-50 text-sm"
                  style={{
                    background: isAct ? 'var(--surface)' : 'var(--surface-2)',
                    borderColor: isAct ? col : 'var(--border)',
                    color: isAct ? col : 'var(--text-2)',
                  }}
                >
                  {label}
                </button>
              )
            })}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
            <input
              key={`mv:${active.raw.id}:${active.effectiveMeasured}`}
              defaultValue={active.effectiveMeasured}
              disabled={!canWrite || completed || saving}
              onBlur={(e) => {
                if (e.target.value !== active.effectiveMeasured) {
                  void onSaveItem(active.raw, { measured_value: e.target.value })
                }
              }}
              placeholder="实测数值（如 23.5°C / 负载 42%）"
              className="w-full min-w-0 dcim-subcard px-3 py-2.5 font-mono disabled:opacity-60"
              style={{ color: 'var(--text)' }}
            />
            <input
              key={`sc:${active.raw.id}:${active.effectiveScanned}`}
              defaultValue={active.effectiveScanned}
              disabled={!canWrite || completed || saving}
              onBlur={(e) => {
                if (e.target.value !== active.effectiveScanned) {
                  void onSaveItem(active.raw, { scanned_code: e.target.value })
                }
              }}
              placeholder="扫码/核对机柜或资产编号"
              className="w-full min-w-0 dcim-subcard px-3 py-2.5 font-mono disabled:opacity-60"
              style={{ color: 'var(--text)' }}
            />
          </div>

          <input
            key={`nt:${active.raw.id}:${active.effectiveNotes}`}
            defaultValue={active.effectiveNotes}
            disabled={!canWrite || completed || saving}
            onBlur={(e) => {
              if (e.target.value !== active.effectiveNotes) {
                void onSaveItem(active.raw, { notes: e.target.value })
              }
            }}
            placeholder="现场备注（弱网/离线自动暂存本地）"
            className="w-full min-w-0 dcim-subcard px-3 py-2.5 disabled:opacity-60"
            style={{ color: 'var(--text)' }}
          />

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <div className="flex items-center gap-2 flex-wrap">
              {canWrite && !completed && (
                <label className="sw-btn cursor-pointer py-2.5 px-3.5">
                  <Camera size={15} />
                  <span>{isOnline ? '拍照上传（自动水印压缩）' : '离线拍照暂存'}</span>
                  <input
                    type="file"
                    accept="image/*"
                    multiple
                    capture="environment"
                    className="hidden"
                    onChange={(e) => {
                      void onUploadPhotos(active.raw, e.target.files)
                      e.target.value = ''
                    }}
                  />
                </label>
              )}
              {(active.raw.photo_urls ?? []).map((url, idx) => (
                <a
                  key={idx}
                  href={url}
                  target="_blank"
                  rel="noreferrer"
                  className="px-2 py-1 border border-sky-500/35 bg-sky-500/12 text-sky-400 font-mono text-[11px]"
                >
                  证据照 #{idx + 1}
                </a>
              ))}
            </div>

            {canWrite && active.effectiveResult === 'fail' && isOnline && (
              <button
                type="button"
                disabled={toRectPending}
                onClick={() => onConvertToRect(active.raw)}
                className="sw-btn border-rose-500/45 text-rose-400 py-2"
              >
                <Wrench size={14} />
                <span>一键转整改单</span>
              </button>
            )}
          </div>

          {active.pendingPhotos.length > 0 && (
            <div className="pt-2 border-t flex flex-wrap gap-2" style={{ borderColor: 'var(--border)' }}>
              {active.pendingPhotos.map((p) => (
                <div key={p.id} className="dcim-subcard p-1.5 flex items-center gap-2 border-amber-500/40">
                  {photoPreviewUrls[p.id] && (
                    <img
                      src={photoPreviewUrls[p.id]}
                      alt={p.filename}
                      className="w-10 h-10 object-cover border shrink-0"
                      style={{ borderColor: 'var(--border)' }}
                    />
                  )}
                  <div className="min-w-0 font-mono text-[10px]">
                    <div className="text-amber-400">待同步水印照</div>
                    <div style={{ color: 'var(--text-3)' }}>{formatBytes(p.sizeBytes)}</div>
                  </div>
                  <button
                    type="button"
                    disabled={isSyncing}
                    onClick={() => void onDiscardPhoto(p.id)}
                    aria-label="删除暂存照片"
                    className="p-1 text-rose-400 cursor-pointer"
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* Floating Bottom Action Bar */}
      <div
        className="fixed bottom-3 left-3 right-3 sm:left-1/2 sm:-translate-x-1/2 sm:max-w-3xl z-30 dcim-card px-3 py-2.5 flex items-center justify-between gap-2 shadow-xl"
        style={{ background: 'var(--surface)' }}
      >
        <button
          type="button"
          disabled={saving || !previous}
          onClick={() => { if (previous) { setFocusedId(previous.raw.id); setCursor(filtered.findIndex((item) => item.raw.id === previous.raw.id)); setSaveError('') } }}
          className="sw-btn-ghost py-2 px-3 disabled:opacity-40"
        >
          <ChevronLeft size={15} />
          <span>上一项</span>
        </button>

        <div className="flex items-center gap-2 text-[11px] font-mono">
          {unsyncedTotal > 0 ? (
            <button
              type="button"
              disabled={isSyncing || !isOnline}
              onClick={onSyncNow}
              className="sw-btn py-1.5 px-2.5 border-amber-500/50 text-amber-400 disabled:opacity-50"
            >
              <CloudUpload size={13} />
              <span>
                {isSyncing
                  ? '同步中...'
                  : `待传 ${unsyncedTotal}${pendingPhotoBytes > 0 ? ` (${formatBytes(pendingPhotoBytes)})` : ''}`}
              </span>
            </button>
          ) : (
            <span style={{ color: 'var(--text-3)' }}>
              {focusOutsideFilter ? '当前项' : filtered.length > 0 ? `${safeIndex + 1} / ${filtered.length}` : '0 / 0'}
            </span>
          )}
        </div>

        <button
          type="button"
          disabled={saving || !next}
          onClick={() => { if (next) { setFocusedId(next.raw.id); setCursor(filtered.findIndex((item) => item.raw.id === next.raw.id)); setSaveError('') } }}
          className="sw-btn py-2 px-3 disabled:opacity-40"
        >
          <span>下一项</span>
          <ChevronRight size={15} />
        </button>
      </div>
    </div>
  )
}
