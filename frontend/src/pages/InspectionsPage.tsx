import { routineTemplateId } from '../features/inspection/acceptanceDrafts'
import { readOfflineAccess } from '../features/inspection/offlineAccess'
import { Suspense, lazy, useCallback, useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  Camera,
  CheckCircle2,
  CloudOff,
  CloudUpload,
  RefreshCw,
  Smartphone,
  Trash2,
  Wifi,
  WifiOff,
  Wrench,
} from 'lucide-react'
import { api } from '../api/client'
import type { Inspection, InspectionItem } from '../api/types'
import {
  deleteOfflineDraft,
  deleteOfflinePhoto,
  enqueueOfflinePhoto,
  formatBytes,
  getCachedInspection,
  getOfflineStorageGeneration,
  isLikelyNetworkError,
  listOfflineDrafts,
  listOfflinePhotos,
  saveCachedInspection,
  syncOfflineInspectionQueue,
  upsertOfflineDraft,
  type OfflineBaseSnapshot,
  type OfflineDraftRecord,
  type OfflineItemPatch,
  type OfflinePhotoRecord,
} from '../features/inspection/offlineInspectStore'
import { StatusBadge } from '../components/ui/StatusBadge'
import { InspectionCardStepper } from '../components/governance/InspectionCardStepper'

const DoorAccessAuditPanel = lazy(() =>
  import('../components/governance/DoorAccessAuditPanel').then((m) => ({ default: m.DoorAccessAuditPanel })),
)

interface Props {
  activeInspectionId: string
  mobileMode: boolean
  offlineOnly?: boolean
  canWrite: boolean
  onSelectInspection: (id: string, mobile?: boolean) => void
  onBackToList: () => void
  onOpenRectifications: () => void
}

const taskTypes = ['acceptance', 'spot_check', 'recheck'] as const
const typeNames: Record<Inspection['inspection_type'], string> = {
  acceptance: '现场验收',
  spot_check: '月度飞检',
  recheck: '整改复验',
}

function TaskState({ inspection }: { inspection: Inspection }) {
  if (inspection.status === 'completed') return <StatusBadge status="offline" label="已归档" />
  if (inspection.status === 'scheduled') return <StatusBadge status="unknown" label="待执行" />
  return <StatusBadge status="warning" label="进行中" />
}

function archiveScore(inspection: Inspection) {
  const total = inspection.total_count ?? inspection.items?.length ?? 0
  const applicable = (inspection.pass_count ?? 0) + (inspection.fail_count ?? 0)
  if (!total) return '口径未知'
  if (!applicable) return '无有效样本'
  return inspection.score_pct == null ? '口径未知' : '得分 ' + inspection.score_pct.toFixed(1) + '%'
}

function toBaseSnapshot(it: InspectionItem): OfflineBaseSnapshot {
  return {
    result: it.result,
    measured_value: it.measured_value || '',
    scanned_code: it.scanned_code || '',
    notes: it.notes || '',
  }
}

export function InspectionsPage({
  activeInspectionId,
  mobileMode,
  offlineOnly = false,
  canWrite,
  onSelectInspection,
  onBackToList,
  onOpenRectifications,
}: Props) {
  const qc = useQueryClient()
  const [inspErr, setInspErr] = useState('')
  const [syncNotice, setSyncNotice] = useState('')
  const [isOnline, setIsOnline] = useState(() => !offlineOnly && (typeof navigator !== 'undefined' ? navigator.onLine : true))
  const [isSyncing, setIsSyncing] = useState(false)
  const [photosPreparing, setPhotosPreparing] = useState(0)
  const [offlineDrafts, setOfflineDrafts] = useState<OfflineDraftRecord[]>([])
  const [offlinePhotos, setOfflinePhotos] = useState<OfflinePhotoRecord[]>([])
  const [cachedDetail, setCachedDetail] = useState<{ data: Inspection; cachedAt: number } | null>(null)
  const [photoPreviewUrls, setPhotoPreviewUrls] = useState<Record<string, string>>({})
  const [stepMode, setStepMode] = useState<boolean>(
    () => mobileMode || (typeof window !== 'undefined' && window.innerWidth < 640),
  )

  const reloadOfflineQueue = useCallback(async () => {
    try {
      const [drafts, photos] = await Promise.all([listOfflineDrafts(), listOfflinePhotos()])
      setOfflineDrafts(drafts)
      setOfflinePhotos(photos)
    } catch {
      // IndexedDB unavailable
    }
  }, [])

  // Manage Blob preview ObjectURLs cleanly without leaking memory
  useEffect(() => {
    const nextUrls: Record<string, string> = {}
    for (const p of offlinePhotos) {
      try {
        nextUrls[p.id] = URL.createObjectURL(p.blob)
      } catch {
        // Ignore broken blob
      }
    }
    setPhotoPreviewUrls(nextUrls)
    return () => {
      for (const u of Object.values(nextUrls)) {
        URL.revokeObjectURL(u)
      }
    }
  }, [offlinePhotos])

  const runSync = useCallback(
    async (opts?: { inspectionId?: string; forceOverwriteDraftKey?: string; includeErrors?: boolean; silent?: boolean }) => {
      if (!canWrite) { if (!opts?.silent) setSyncNotice('当前账号只读，本地草稿已保留'); return }
      if (typeof navigator !== 'undefined' && !navigator.onLine) {
        if (!opts?.silent) setSyncNotice('当前处于离线状态，已安全暂存在本地 IndexedDB，恢复联网后将自动同步')
        return
      }
      setIsSyncing(true)
      try {
        const res = await syncOfflineInspectionQueue({
          inspectionId: opts?.inspectionId,
          forceOverwriteDraftKey: opts?.forceOverwriteDraftKey,
          includeErrors: opts?.includeErrors ?? true,
        })
        await reloadOfflineQueue()
        if (res.syncedDrafts > 0 || res.syncedPhotos > 0) {
          void qc.invalidateQueries({ queryKey: ['gov-inspection-detail'] })
          void qc.invalidateQueries({ queryKey: ['gov-inspections'] })
          const parts: string[] = []
          if (res.syncedDrafts > 0) parts.push(`${res.syncedDrafts} 项草稿`)
          if (res.syncedPhotos > 0) parts.push(`${res.syncedPhotos} 张现场照片`)
          setSyncNotice(`已同步 ${parts.join('、')}${res.conflicts > 0 ? `（另有 ${res.conflicts} 项冲突待确认）` : ''}`)
          setInspErr('')
        } else if (res.conflicts > 0) {
          setSyncNotice(`检测到 ${res.conflicts} 项同步冲突，请在下方确认处理`)
        } else if (res.failed > 0 && !opts?.silent) {
          setSyncNotice(`仍有 ${res.failed} 项同步失败，可稍后重试`)
        }
        return res
      } finally {
        setIsSyncing(false)
      }
    },
    [qc, reloadOfflineQueue, canWrite],
  )

  useEffect(() => {
    void reloadOfflineQueue().then(async () => {
      if (!offlineOnly && typeof navigator !== 'undefined' && navigator.onLine) {
        const [d, p] = await Promise.all([listOfflineDrafts(), listOfflinePhotos()])
        const hasPending =
          d.some((x) => x.status !== 'conflict') || p.some((x) => x.status !== 'conflict')
        if (hasPending) {
          void runSync({ includeErrors: true, silent: true })
        }
      }
    })
  }, [reloadOfflineQueue, runSync, offlineOnly])

  useEffect(() => {
    const onOnline = () => {
      if (offlineOnly) return
      setIsOnline(true)
      setSyncNotice('网络已恢复，正在自动同步本地离线草稿与照片...')
      void runSync({ includeErrors: true, silent: false })
    }
    const onOffline = () => {
      setIsOnline(false)
      setSyncNotice('已切换为弱网/离线模式：检查项与水印现场照将存入本地 IndexedDB')
    }
    window.addEventListener('online', onOnline)
    window.addEventListener('offline', onOffline)
    return () => {
      window.removeEventListener('online', onOnline)
      window.removeEventListener('offline', onOffline)
    }
  }, [runSync, offlineOnly])

  useEffect(() => {
    if (offlineOnly) return
    const retry = window.setInterval(() => { if (navigator.onLine) void runSync({ includeErrors: true, silent: true }) }, 30000)
    return () => window.clearInterval(retry)
  }, [runSync, offlineOnly])

  const { data: listData, isError: listError } = useQuery({ queryKey: ['gov-inspections'], queryFn: () => api.inspections(), enabled: !offlineOnly })
  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree, enabled: !offlineOnly })
  const { data: tplData } = useQuery({ queryKey: ['gov-checklists'], queryFn: api.checklists, enabled: !offlineOnly })

  const { data: detail } = useQuery({
    queryKey: ['gov-inspection-detail', activeInspectionId],
    queryFn: () => api.inspectionDetail(activeInspectionId),
    enabled: Boolean(activeInspectionId) && !offlineOnly,
    retry: (failureCount, err) => !isLikelyNetworkError(err) && failureCount < 1,
  })

  // Cache server inspection detail in IndexedDB for complete offline viewing/editing
  useEffect(() => {
    if (detail && detail.id === activeInspectionId) {
      void saveCachedInspection(detail)
      setCachedDetail({ data: detail, cachedAt: Date.now() })
    }
  }, [detail, activeInspectionId])

  useEffect(() => {
    setCachedDetail(null)
    if (!activeInspectionId) {
      return
    }
    let cancelled = false
    void getCachedInspection(activeInspectionId).then((rec) => {
      if (!cancelled && rec) setCachedDetail({ data: rec.data, cachedAt: rec.cachedAt })
    })
    return () => {
      cancelled = true
    }
  }, [activeInspectionId])

  const cachedAllowed = offlineOnly || Boolean(readOfflineAccess()?.inspections.includes(activeInspectionId))
  const effectiveDetail: Inspection | undefined = detail?.id === activeInspectionId ? detail : cachedAllowed && cachedDetail?.data.id === activeInspectionId ? cachedDetail.data : undefined
  const usingOfflineSnapshot = Boolean(!detail && effectiveDetail)

  const currentDrafts = useMemo(
    () => offlineDrafts.filter((d) => d.inspectionId === activeInspectionId),
    [offlineDrafts, activeInspectionId],
  )
  const currentPhotos = useMemo(
    () => offlinePhotos.filter((p) => p.inspectionId === activeInspectionId),
    [offlinePhotos, activeInspectionId],
  )
  const draftByItem = useMemo(() => new Map(currentDrafts.map((d) => [d.itemId, d])), [currentDrafts])
  const photosByItem = useMemo(() => {
    const map = new Map<string, OfflinePhotoRecord[]>()
    for (const p of currentPhotos) {
      const arr = map.get(p.itemId) ?? []
      arr.push(p)
      map.set(p.itemId, arr)
    }
    return map
  }, [currentPhotos])

  const currentPhotoBytes = useMemo(
    () => currentPhotos.reduce((sum, p) => sum + (p.sizeBytes || p.blob.size || 0), 0),
    [currentPhotos],
  )
  const totalPhotoBytes = useMemo(
    () => offlinePhotos.reduce((sum, p) => sum + (p.sizeBytes || p.blob.size || 0), 0),
    [offlinePhotos],
  )
  const currentConflicts = useMemo(
    () => [
      ...currentDrafts.filter((d) => d.status === 'conflict'),
      ...currentPhotos.filter((p) => p.status === 'conflict'),
    ],
    [currentDrafts, currentPhotos],
  )

  // Create new task form
  const [newLoc, setNewLoc] = useState('')
  const [newTpl, setNewTpl] = useState('')
  const [newType, setNewType] = useState<Inspection['inspection_type']>('spot_check')
  const [typeFilter, setTypeFilter] = useState<Inspection['inspection_type'] | 'all'>('all')
  const approvedTemplates = (tplData?.items ?? []).filter((template) => template.status === 'approved')
  const selectedTemplateId = approvedTemplates.find((template) => template.id === newTpl)?.id
    ?? (newType === 'spot_check' && !newTpl ? routineTemplateId(approvedTemplates) : '')
  const selectedLocationId = newLoc || locData?.rooms[0]?.id || ''

  // Built-in Access Control Badge vs Departed Staff Audit Tool
  const [showAccessTool, setShowAccessTool] = useState(false)

  const createMut = useMutation({
    mutationFn: () =>
      api.createInspection({
        location_id: selectedLocationId,
        template_id: selectedTemplateId,
        inspection_type: newType,
        schedule_reason: newType === 'acceptance' ? 'acceptance' : newType === 'recheck' ? 'recheck' : 'routine',
      }),
    onSuccess: (created) => {
      void qc.invalidateQueries({ queryKey: ['gov-inspections'] })
      onSelectInspection(created.id, true)
    },
  })

  const saveItemChange = async (it: InspectionItem, patch: OfflineItemPatch) => {
    if (it.inspection_id !== activeInspectionId) throw new Error('检查单已切换，请重新加载后保存')
    const inspectionId = it.inspection_id
    const generation = getOfflineStorageGeneration()
    await upsertOfflineDraft({ inspectionId, itemId: it.id, title: it.title, patch,
      baseSnapshot: toBaseSnapshot(it), lastError: isOnline ? undefined : '离线暂存，等待联网自动同步' })
    if (generation !== getOfflineStorageGeneration()) return
    await reloadOfflineQueue()
    if (generation !== getOfflineStorageGeneration()) return
    setInspErr('')
    if (!isOnline || offlineOnly) {
      setSyncNotice(`离线暂存：「${it.title}」已保存到本地 IndexedDB`)
      return
    }
    const result = await runSync({ inspectionId, includeErrors: true, silent: false })
    if (result && (result.failed > 0 || result.conflicts > 0)) throw new Error('本地草稿已保存，同步失败或冲突，请重试确认')
  }

  const saveItemInputChange = (it: InspectionItem, patch: OfflineItemPatch) => {
    void saveItemChange(it, patch).catch((error: unknown) => setInspErr(error instanceof Error ? error.message : '保存失败'))
  }

  const completeMut = useMutation({
    mutationFn: () => api.completeInspection(activeInspectionId, effectiveDetail?.summary || '现场检查完成'),
    onSuccess: () => {
      setInspErr('')
      void qc.invalidateQueries({ queryKey: ['gov-inspection-detail', activeInspectionId] })
      void qc.invalidateQueries({ queryKey: ['gov-inspections'] })
      void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
      void qc.invalidateQueries({ queryKey: ['gov-analytics'] })
    },
    onError: (err: Error) => setInspErr(err.message),
  })

  const toRectMut = useMutation({
    mutationFn: (it: InspectionItem) =>
      api.createRectification({
        location_id: effectiveDetail!.location_id,
        inspection_id: effectiveDetail!.id,
        title: `[检查不合格] ${it.title}`,
        description: `实测结果: ${it.measured_value || '不合格'}；备注: ${it.notes || '现场核验未通过'}`,
        impact_scope: it.target,
        risk_level: 'high',
        owner_name: '属地负责人',
        due_date: new Date(Date.now() + 7 * 86400_000).toISOString().slice(0, 10),
        verify_criteria: it.pass_criteria,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
      onOpenRectifications()
    },
  })

  const compressAndWatermarkPhoto = async (file: File, watermarkText: string): Promise<File> => {
    if (!file.type.startsWith('image/')) return file
    try {
      const bitmap = await createImageBitmap(file)
      const maxEdge = 1600
      const ratio = Math.min(1, maxEdge / Math.max(bitmap.width, bitmap.height))
      const w = Math.max(1, Math.round(bitmap.width * ratio))
      const h = Math.max(1, Math.round(bitmap.height * ratio))
      const canvas = document.createElement('canvas')
      canvas.width = w
      canvas.height = h
      const ctx = canvas.getContext('2d')
      if (!ctx) throw new Error('无法生成水印，请重新选择照片')
      ctx.drawImage(bitmap, 0, 0, w, h)
      // Stamp the capture time and inspection context.
      const barH = Math.max(28, Math.round(h * 0.045))
      ctx.fillStyle = 'rgba(9, 11, 15, 0.72)'
      ctx.fillRect(0, h - barH, w, barH)
      ctx.fillStyle = '#38bdf8'
      ctx.font = `600 ${Math.max(12, Math.round(barH * 0.5))}px ui-monospace, monospace`
      ctx.fillText(watermarkText, 12, h - Math.round(barH * 0.32), Math.max(1, w - 24))
      const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.76))
      if (!blob) throw new Error('无法编码水印照片，请重试')
      return new File([blob], file.name.replace(/\.[^.]+$/, '') + '.jpg', { type: 'image/jpeg' })
    } catch {
      throw new Error('照片水印生成失败，原图未上传，请重试')
    }
  }

  const enqueuePhotoBatch = async (it: InspectionItem, fileList: FileList | null) => {
    if (!fileList?.length || !effectiveDetail || effectiveDetail.id !== it.inspection_id) return
    const generation = getOfflineStorageGeneration()
    const inspection = effectiveDetail
    const failures: string[] = []
    let saved = 0
    const files = Array.from(fileList)
    for (const file of files) {
      if (generation !== getOfflineStorageGeneration()) return
      try {
        const watermark = `SiteWard · ${new Date().toLocaleString('zh-CN', { hour12: false })} · ${inspection.location_name || ''} · ${inspection.code}`
        const processed = await compressAndWatermarkPhoto(file, watermark)
        if (generation !== getOfflineStorageGeneration()) return
        await enqueueOfflinePhoto({ inspectionId: inspection.id, itemId: it.id, title: it.title,
          locationId: inspection.location_id, file: processed, lastError: isOnline ? undefined : '离线暂存，等待联网自动上传' })
        saved++
      } catch { failures.push(file.name) }
    }
    if (generation !== getOfflineStorageGeneration()) return
    try {
      await reloadOfflineQueue()
      if (generation !== getOfflineStorageGeneration()) return
    if (saved > 0) {
      setSyncNotice(`已将 ${saved} 张水印现场照保存到本地，等待同步`)
      if (isOnline && !offlineOnly) {
        const result = await runSync({ inspectionId: inspection.id, includeErrors: true })
        if (generation !== getOfflineStorageGeneration()) return
        if (result && (result.failed || result.conflicts)) setInspErr('现场照已暂存，部分同步失败或冲突，请确认重试')
      }
    }
    } catch (error) { setInspErr(error instanceof Error ? error.message : '照片保存或同步失败') }
    if (failures.length) setInspErr(`本批 ${files.length} 张照片中 ${failures.length} 张失败：${failures.join('、')}，请重试失败项`)
  }

  const handlePhotosUpload = async (item: InspectionItem, files: FileList | null) => {
    setPhotosPreparing((count) => count + 1)
    try { await enqueuePhotoBatch(item, files) }
    finally { setPhotosPreparing((count) => Math.max(0, count - 1)) }
  }

  const handleDiscardDraft = async (key: string) => {
    await deleteOfflineDraft(key)
    await reloadOfflineQueue()
    void qc.invalidateQueries({ queryKey: ['gov-inspection-detail', activeInspectionId] })
  }

  const handleDiscardPhoto = async (photoId: string) => {
    await deleteOfflinePhoto(photoId)
    await reloadOfflineQueue()
  }

  // Mobile-optimized field execution view
  if (activeInspectionId && effectiveDetail) {
    const mergedItems = (effectiveDetail.items ?? []).map((it) => {
      const draft = draftByItem.get(it.id)
      const pendingPhotos = photosByItem.get(it.id) ?? []
      return {
        raw: it,
        draft,
        pendingPhotos,
        effectiveResult: draft?.patch.result ?? it.result,
        effectiveMeasured: draft?.patch.measured_value ?? it.measured_value,
        effectiveScanned: draft?.patch.scanned_code ?? it.scanned_code,
        effectiveNotes: draft?.patch.notes ?? it.notes,
      }
    })

    const hasUnsyncedCurrent = currentDrafts.length > 0 || currentPhotos.length > 0
    const passCount = mergedItems.filter((x) => x.effectiveResult === 'pass').length
    const failCount = mergedItems.filter((x) => x.effectiveResult === 'fail').length

    return (
      <div className={`space-y-4 ${mobileMode ? 'max-w-xl mx-auto' : ''}`}>
        {/* Online/Offline + IndexedDB Sync Status Strip */}
        <div
          className={`dcim-card p-3 flex flex-wrap items-center justify-between gap-2 text-xs ${
            !isOnline || hasUnsyncedCurrent ? 'border-amber-500/60' : ''
          }`}
        >
          <div className="flex items-center gap-2 flex-wrap min-w-0">
            {isOnline ? (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 border border-emerald-500/35 bg-emerald-500/12 text-emerald-400 font-mono text-[11px]">
                <Wifi size={12} />
                在线
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 border border-amber-500/45 bg-amber-500/15 text-amber-400 font-mono text-[11px]">
                <WifiOff size={12} />
                离线模式（IndexedDB）
              </span>
            )}
            {usingOfflineSnapshot && (
              <span className="text-[11px] font-mono text-amber-400">使用本地缓存快照</span>
            )}
            {hasUnsyncedCurrent ? (
              <span className="text-amber-400 font-mono">
                待同步：{currentDrafts.length} 项草稿 · {currentPhotos.length} 张照片
                {currentPhotoBytes > 0 ? ` (${formatBytes(currentPhotoBytes)})` : ''}
              </span>
            ) : (
              <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                本地离线队列已清空 · 支持断网连拍水印照
              </span>
            )}
          </div>
          {hasUnsyncedCurrent && (
            <button
              type="button"
              disabled={isSyncing || !isOnline}
              onClick={() => void runSync({ inspectionId: activeInspectionId, includeErrors: true })}
              className="sw-btn py-1 px-2.5 inline-flex items-center gap-1.5 disabled:opacity-50"
            >
              <CloudUpload size={13} />
              <span>{isSyncing ? '同步中...' : '立即同步'}</span>
            </button>
          )}
        </div>

        {/* Conflict Resolution Panel */}
        {currentConflicts.length > 0 && (
          <div className="dcim-card p-3.5 border-rose-500/60 space-y-2.5 text-xs">
            <div className="flex items-center gap-1.5 font-semibold text-rose-400">
              <AlertTriangle size={14} />
              <span>检测到 {currentConflicts.length} 项离线同步冲突，请确认处理</span>
            </div>
            <div className="space-y-2">
              {currentDrafts
                .filter((d) => d.status === 'conflict')
                .map((d) => (
                  <div key={d.key} className="dcim-subcard p-2.5 space-y-1.5">
                    <div className="font-medium">{d.title}（检查项草稿）</div>
                    <div className="text-[11px] font-mono text-rose-400">{d.conflictReason || d.lastError}</div>
                    <div className="flex flex-wrap items-center gap-2 pt-0.5">
                      {!d.serverLocked && (
                        <button
                          type="button"
                          disabled={isSyncing || !isOnline}
                          onClick={() =>
                            void runSync({
                              inspectionId: activeInspectionId,
                              forceOverwriteDraftKey: d.key,
                              includeErrors: true,
                            })
                          }
                          className="sw-btn py-1 px-2.5 border-amber-500/45 text-amber-400"
                        >
                          用本地草稿覆盖
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => void handleDiscardDraft(d.key)}
                        className="sw-btn-ghost py-1 px-2.5 text-rose-400"
                      >
                        放弃本地草稿（保留服务器）
                      </button>
                    </div>
                  </div>
                ))}
              {currentPhotos
                .filter((p) => p.status === 'conflict')
                .map((p) => (
                  <div key={p.id} className="dcim-subcard p-2.5 flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <div className="font-medium">{p.title} · {p.filename}</div>
                      <div className="text-[11px] font-mono text-rose-400">{p.lastError}</div>
                    </div>
                    <button
                      type="button"
                      onClick={() => void handleDiscardPhoto(p.id)}
                      className="sw-btn-ghost py-1 px-2.5 text-rose-400"
                    >
                      移除离线照片
                    </button>
                  </div>
                ))}
            </div>
          </div>
        )}

        {syncNotice && (
          <div className="dcim-card p-3 border-sky-500/45 text-xs text-sky-400 font-mono flex items-center justify-between gap-2">
            <span>{syncNotice}</span>
            <button type="button" onClick={() => setSyncNotice('')} className="text-[11px] underline cursor-pointer shrink-0">
              关闭
            </button>
          </div>
        )}

        {inspErr && (
          <div className="dcim-card p-3 border-rose-500/60 text-xs text-rose-400 font-mono">
            {inspErr}
          </div>
        )}

        <div className="dcim-card p-3.5 sm:p-4 flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <button onClick={onBackToList} className="sw-btn-ghost py-1 px-2">
                ← 返回列表
              </button>
              <span className="font-mono text-xs" style={{ color: 'var(--text-2)' }}>{effectiveDetail.code}</span>
              <span className="text-xs">{typeNames[effectiveDetail.inspection_type]}</span>
              <TaskState inspection={effectiveDetail} />
            </div>
            <h2 className="text-sm font-semibold mt-1.5">
              {effectiveDetail.location_name} · {effectiveDetail.template_name}
            </h2>
            <p className="text-xs font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
              通过 {passCount} / 不通过 {failCount} / 共 {mergedItems.length} 项
              {effectiveDetail.status === 'completed' && ' · ' + archiveScore(effectiveDetail)}
            </p>
            {effectiveDetail.status === 'completed' && effectiveDetail.inspection_type === 'acceptance' && (
              <p className="mt-1 text-xs text-amber-500">本单仅记录检查结果。投产需另行审批。</p>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2 w-full sm:w-auto">
            <div className="inline-flex border p-0.5 text-xs" style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}>
              <button
                type="button"
                onClick={() => setStepMode(true)}
                className={`px-2.5 py-1 cursor-pointer transition ${
                  stepMode ? 'bg-[#1f2430] text-slate-100 font-semibold' : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                单步卡片
              </button>
              <button
                type="button"
                onClick={() => setStepMode(false)}
                className={`px-2.5 py-1 cursor-pointer transition ${
                  !stepMode ? 'bg-[#1f2430] text-slate-100 font-semibold' : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                全部展开
              </button>
            </div>
            {canWrite && effectiveDetail.status !== 'completed' && (
              <button
                disabled={completeMut.isPending || photosPreparing > 0 || hasUnsyncedCurrent || !isOnline}
                title={
                  hasUnsyncedCurrent
                    ? '请先联网同步本单离线草稿与照片后再归档'
                    : !isOnline
                      ? '离线状态下无法归档检查单'
                      : undefined
                }
                onClick={() => completeMut.mutate()}
                className="sw-btn border-emerald-500/45 text-emerald-400 flex-1 sm:flex-none disabled:opacity-45"
              >
                <CheckCircle2 size={15} />
                <span>{hasUnsyncedCurrent ? '请先同步离线记录再归档' : '完成并归档'}</span>
              </button>
            )}
          </div>
        </div>

        {/* Checklist Items Execution: Mobile Card Stepper vs Full List */}
        {stepMode ? (
          <InspectionCardStepper
          key={effectiveDetail.id}
            items={mergedItems}
            canWrite={canWrite}
            completed={effectiveDetail.status === 'completed'}
            isOnline={isOnline}
            isSyncing={isSyncing || photosPreparing > 0}
            pendingDraftCount={currentDrafts.length}
            pendingPhotoCount={currentPhotos.length}
            pendingPhotoBytes={currentPhotoBytes}
            photoPreviewUrls={photoPreviewUrls}
            toRectPending={toRectMut.isPending}
            onSaveItem={saveItemChange}
            onUploadPhotos={handlePhotosUpload}
            onDiscardPhoto={handleDiscardPhoto}
            onConvertToRect={(it) => toRectMut.mutate(it)}
            onSyncNow={() => void runSync({ inspectionId: activeInspectionId, includeErrors: true })}
          />
        ) : (
        <div className="space-y-3">
          {mergedItems.map(({ raw: it, draft, pendingPhotos, effectiveResult, effectiveMeasured, effectiveScanned, effectiveNotes }) => (
            <div
              key={it.id}
              className={`dcim-card p-4 space-y-3 text-xs ${
                draft?.status === 'conflict'
                  ? 'border-rose-500/55'
                  : draft || pendingPhotos.length > 0
                    ? 'border-amber-500/45'
                    : ''
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <div>
                  <span className="font-mono text-[11px] text-indigo-400 mr-1.5">{it.item_key}</span>
                  <span className="font-semibold text-sm">{it.title}</span>
                  {draft && (
                    <span
                      className={`ml-2 px-1.5 py-0.5 text-[10px] font-mono border ${
                        draft.status === 'conflict'
                          ? 'border-rose-500/45 bg-rose-500/15 text-rose-400'
                          : 'border-amber-500/45 bg-amber-500/12 text-amber-400'
                      }`}
                    >
                      {draft.status === 'conflict' ? '同步冲突' : '本地草稿待同步'}
                    </span>
                  )}
                  <div className="mt-1" style={{ color: 'var(--text-3)' }}>
                    方法：{it.method} | 标准：<span className="text-emerald-500">{it.pass_criteria}</span>
                  </div>
                </div>
                {it.require_photo && <span className="text-[11px] font-mono text-amber-400 shrink-0">📷 必拍</span>}
              </div>

              {/* Large Touch Result Toggle Buttons */}
              <div className="grid grid-cols-3 gap-1.5 sm:gap-2">
                {(
                  [
                    ['pass', '✓ 通过', '#10b981'],
                    ['fail', '✕ 不通过', '#f43f5e'],
                    ['na', '— 不适用', '#64748b'],
                  ] as const
                ).map(([val, label, col]) => {
                  const active = effectiveResult === val
                  return (
                    <button
                      key={val}
                      disabled={!canWrite || effectiveDetail.status === 'completed'}
                      onClick={() => saveItemInputChange(it, { result: val })}
                      className="py-2.5 px-1 font-medium border cursor-pointer transition disabled:opacity-50 text-xs sm:text-[13px] truncate"
                      style={{
                        background: active ? 'var(--surface)' : 'var(--surface-2)',
                        borderColor: active ? col : 'var(--border)',
                        color: active ? col : 'var(--text-2)',
                      }}
                    >
                      {label}
                    </button>
                  )
                })}
              </div>

              {/* Measured Value + Asset/Cable Barcode + Notes */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                <input
                  key={`mv:${it.id}:${effectiveMeasured}`}
                  defaultValue={effectiveMeasured}
                  disabled={!canWrite || effectiveDetail.status === 'completed'}
                  onBlur={(e) => {
                    if (e.target.value !== effectiveMeasured) {
                      saveItemInputChange(it, { measured_value: e.target.value })
                    }
                  }}
                  placeholder="实测数值（如 1.8 秒 / 负载 42% / 0 人）"
                  className="w-full min-w-0 dcim-subcard px-3 py-2 font-mono disabled:opacity-60"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  key={`sc:${it.id}:${effectiveScanned}`}
                  defaultValue={effectiveScanned}
                  disabled={!canWrite || effectiveDetail.status === 'completed'}
                  onBlur={(e) => {
                    if (e.target.value !== effectiveScanned) {
                      saveItemInputChange(it, { scanned_code: e.target.value })
                    }
                  }}
                  placeholder="扫码/核对资产码或线缆标签码"
                  className="w-full min-w-0 dcim-subcard px-3 py-2 font-mono disabled:opacity-60"
                  style={{ color: 'var(--text)' }}
                />
              </div>

              <input
                key={`nt:${it.id}:${effectiveNotes}`}
                defaultValue={effectiveNotes}
                disabled={!canWrite || effectiveDetail.status === 'completed'}
                onBlur={(e) => {
                  if (e.target.value !== effectiveNotes) {
                    saveItemInputChange(it, { notes: e.target.value })
                  }
                }}
                placeholder="现场备注（选填，弱网/离线时自动暂存本地）"
                className="w-full min-w-0 dcim-subcard px-3 py-1.5 disabled:opacity-60"
                style={{ color: 'var(--text)' }}
              />

              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <div className="flex items-center gap-2 flex-wrap">
                  {canWrite && effectiveDetail.status !== 'completed' && (
                    <label className="sw-btn-ghost cursor-pointer">
                      <Camera size={14} />
                      <span>{isOnline ? '现场拍照 / 上传证据' : '离线拍照暂存'}</span>
                      <input
                        type="file"
                        accept="image/*"
                        multiple
                        capture="environment"
                        className="hidden"
                        onChange={(e) => {
                          void handlePhotosUpload(it, e.target.files).catch((error: unknown) => setInspErr(error instanceof Error ? error.message : '照片保存失败'))
                          e.target.value = ''
                        }}
                      />
                    </label>
                  )}
                  {(it.photo_urls ?? []).map((url, idx) => (
                    <a
                      key={idx}
                      href={url}
                      target="_blank"
                      rel="noreferrer"
                      className="px-2 py-1 border border-sky-500/35 bg-sky-500/12 text-sky-400 font-mono text-[11px]"
                    >
                      证据照片 #{idx + 1}
                    </a>
                  ))}
                </div>

                {canWrite && effectiveResult === 'fail' && isOnline && (
                  <button
                    disabled={toRectMut.isPending}
                    onClick={() => toRectMut.mutate(it)}
                    className="sw-btn border-rose-500/45 text-rose-400"
                  >
                    <Wrench size={13} />
                    <span>一键转整改单</span>
                  </button>
                )}
              </div>

              {/* Local IndexedDB Pending Photo Thumbnails */}
              {pendingPhotos.length > 0 && (
                <div className="pt-2 border-t flex flex-wrap gap-2" style={{ borderColor: 'var(--border)' }}>
                  {pendingPhotos.map((p) => (
                    <div
                      key={p.id}
                      className="dcim-subcard p-1.5 flex items-center gap-2 max-w-full border-amber-500/40"
                    >
                      {photoPreviewUrls[p.id] && (
                        <img
                          src={photoPreviewUrls[p.id]}
                          alt={p.filename}
                          className="w-10 h-10 object-cover border shrink-0"
                          style={{ borderColor: 'var(--border)' }}
                        />
                      )}
                      <div className="min-w-0">
                        <div className="font-mono text-[11px] text-amber-400 truncate max-w-[140px]">
                          {p.status === 'syncing'
                            ? '上传中...'
                            : p.status === 'conflict'
                              ? '同步冲突'
                              : p.status === 'error'
                                ? '上传失败'
                                : '待同步水印照'}
                        </div>
                        <div className="font-mono text-[10px]" style={{ color: 'var(--text-3)' }}>
                          {formatBytes(p.sizeBytes)}
                        </div>
                      </div>
                      <button
                        type="button"
                        onClick={() => void handleDiscardPhoto(p.id)}
                        aria-label="删除暂存照片"
                        className="p-1 text-rose-400 hover:opacity-80 cursor-pointer shrink-0"
                      >
                        <Trash2 size={13} />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          ))}
        </div>
        )}
      </div>
    )
  }

  const totalPendingCount = offlineDrafts.length + offlinePhotos.length

  const tasks = listData?.items ?? []
  const filteredTasks = typeFilter === 'all' ? tasks : tasks.filter(task => task.inspection_type === typeFilter)

  return (
    <div className="space-y-5">
      {/* Global IndexedDB Offline Queue Summary Banner on List View */}
      {(totalPendingCount > 0 || !isOnline) && (
        <div className="dcim-card p-3.5 border-amber-500/55 flex flex-wrap items-center justify-between gap-2.5 text-xs">
          <div className="flex items-center gap-2 flex-wrap">
            {isOnline ? <CloudOff size={15} className="text-amber-400 shrink-0" /> : <WifiOff size={15} className="text-amber-400 shrink-0" />}
            <span className="font-mono text-amber-400">
              {!isOnline ? '当前处于离线状态 · ' : ''}
              本地 IndexedDB 待同步：{offlineDrafts.length} 项检查草稿，{offlinePhotos.length} 张水印现场照
              {totalPhotoBytes > 0 ? `（共 ${formatBytes(totalPhotoBytes)}）` : ''}
            </span>
          </div>
          {totalPendingCount > 0 && (
            <button
              type="button"
              disabled={isSyncing || !isOnline}
              onClick={() => void runSync({ includeErrors: true })}
              className="sw-btn py-1 px-2.5 inline-flex items-center gap-1.5 disabled:opacity-50"
            >
              <RefreshCw size={12} className={isSyncing ? 'animate-spin' : ''} />
              <span>{isSyncing ? '同步中...' : '立即全部同步'}</span>
            </button>
          )}
        </div>
      )}

      {syncNotice && (
        <div className="dcim-card p-3 border-sky-500/45 text-xs text-sky-400 font-mono flex items-center justify-between gap-2">
          <span>{syncNotice}</span>
          <button type="button" onClick={() => setSyncNotice('')} className="text-[11px] underline cursor-pointer shrink-0">
            关闭
          </button>
        </div>
      )}

      {/* Create Inspection Bar + Access Audit Helper Toggle */}
      <div className="dcim-card p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-sm font-semibold">验收与飞检</h2>
          <button onClick={() => setShowAccessTool(!showAccessTool)} className="sw-btn-ghost">
            {showAccessTool ? '收起门禁核对' : '门禁离职核对'}
          </button>
        </div>

        {canWrite && (
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 text-xs pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
            <select
              aria-label="检查地点"
              value={selectedLocationId}
              onChange={(e) => setNewLoc(e.target.value)}
              className="w-full min-w-0 dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              {(locData?.rooms ?? []).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code} · {r.name}
                </option>
              ))}
            </select>
            <select
              aria-label="新建任务类型"
              value={newType}
              onChange={(e) => {
                setNewType(e.target.value as Inspection['inspection_type'])
                setNewTpl('')
              }}
              className="w-full min-w-0 dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              <option value="spot_check">月度飞检</option>
              <option value="acceptance">新职场现场验收</option>
              <option value="recheck">整改复验</option>
            </select>
            <select
              aria-label="检查模板"
              value={selectedTemplateId}
              onChange={(e) => setNewTpl(e.target.value)}
              disabled={!approvedTemplates.length}
              className="w-full min-w-0 dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              {!selectedTemplateId && <option value="">{approvedTemplates.length ? '请选择检查模板' : '暂无已批准的模板'}</option>}
              {approvedTemplates.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name} · v{t.version}
                </option>
              ))}
            </select>
            <button disabled={createMut.isPending || !isOnline || !selectedTemplateId || !selectedLocationId} onClick={() => createMut.mutate()} className="sw-btn py-2 disabled:opacity-50">
              + 发起任务并进入现场打卡
            </button>
            {createMut.isError && <p role="alert" className="sm:col-span-4">{createMut.error.message}</p>}
          </div>
        )}
      </div>

      {/* Door Access Audit Utility */}
      {showAccessTool && (
        <Suspense fallback={<div className="dcim-card p-5 text-xs font-mono" style={{ color: 'var(--text-3)' }}>加载门禁核对工具...</div>}>
          <DoorAccessAuditPanel
            canWrite={canWrite}
            targetRoomId={newLoc || locData?.rooms[0]?.id || ""}
            onOpenRectifications={onOpenRectifications}
          />
        </Suspense>
      )}

      {/* Inspection Tasks List */}
      <div className="dcim-card p-5 divide-y text-xs" style={{ borderColor: 'var(--border)' }}>
        <div className="flex flex-wrap items-center justify-between gap-3 pb-3">
          <div className="flex flex-wrap gap-1" role="group" aria-label="筛选任务类型">
            {(['all', ...taskTypes] as const).map((type) => (
              <button
                key={type}
                type="button"
                aria-pressed={typeFilter === type}
                onClick={() => setTypeFilter(type)}
                className={`sw-tab px-2.5 py-1.5 ${typeFilter === type ? 'sw-tab-active' : ''}`}
              >
                {type === 'all' ? '全部任务' : typeNames[type]}
                <span className="ml-1.5 tabular-nums">{type === 'all' ? tasks.length : tasks.filter(task => task.inspection_type === type).length}</span>
              </button>
            ))}
          </div>
          <span style={{ color: 'var(--text-3)' }}>归档保留检查结果，投产需另行审批。</span>
        </div>
        {listError && <p role="alert" className="pt-4 text-rose-500">检查单加载失败，请检查连接后重试。</p>}
        {listData && !filteredTasks.length && <p className="pt-4 text-slate-500">当前范围暂无{typeFilter === 'all' ? '检查' : typeNames[typeFilter]}任务。</p>}
        {filteredTasks.map((ins) => {
          const insDraftCnt = offlineDrafts.filter((d) => d.inspectionId === ins.id).length
          const insPhotoCnt = offlinePhotos.filter((p) => p.inspectionId === ins.id).length
          return (
            <div key={ins.id} className="py-3.5 flex flex-wrap items-center justify-between gap-3" style={{ borderColor: 'var(--border)' }}>
              <div className="space-y-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-mono" style={{ color: 'var(--text-2)' }}>{ins.code}</span>
                  <span className="font-semibold text-sm">{ins.location_name}</span>
                  <span className="text-xs" style={{ color: 'var(--text-2)' }}>{typeNames[ins.inspection_type]}</span>
                  <TaskState inspection={ins} />
                  {ins.status === 'completed' && (
                    <span className="font-mono text-xs" style={{ color: 'var(--text-2)' }}>
                      {archiveScore(ins)}
                    </span>
                  )}
                  {(insDraftCnt > 0 || insPhotoCnt > 0) && (
                    <span className="px-1.5 py-0.5 border border-amber-500/40 bg-amber-500/12 text-amber-400 font-mono text-[10px]">
                      待同步 {insDraftCnt} 草稿 / {insPhotoCnt} 照
                    </span>
                  )}
                </div>
                <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  模板: {ins.template_name} · 日期: {ins.scheduled_date} · 通过 {ins.pass_count ?? 0} / 不通过 {ins.fail_count ?? 0} / 共 {ins.total_count ?? 0}
                </div>
              </div>
              <button onClick={() => onSelectInspection(ins.id, true)} className="sw-btn">
                <Smartphone size={14} />
                <span>{ins.status === 'completed' ? '查看明细' : '现场打卡'}</span>
              </button>
            </div>
          )
        })}
      </div>
    </div>
  )
}
