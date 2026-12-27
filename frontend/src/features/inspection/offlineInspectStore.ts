import { authorizeCachedInspection } from './offlineAccess'
import { api } from '../../api/client'
import type { Inspection, InspectionItem } from '../../api/types'

const DB_NAME = 'siteward_offline_v1'
let offlineOwner = ''
let offlineScope = ''
let ownerEpoch = 0
export function setOfflineOwner(owner: string, scopeKey = ''): void {
  if (offlineOwner === owner && offlineScope === scopeKey) return
  const old = dbPromise
  offlineOwner = owner
  offlineScope = scopeKey
  ownerEpoch++
  inflightSync = null
  dbPromise = null
  migratedLegacy = false
  void old?.then((db) => db.close()).catch(() => undefined)
}
export function getOfflineStorageGeneration(): number { return ownerEpoch }
const DB_VERSION = 2
const STORE_DRAFTS = 'drafts'
const STORE_PHOTOS = 'photos'
const STORE_INSPECTIONS = 'inspections_cache'
const LEGACY_LS_KEY = 'siteward_inspect_offline_queue'

export interface OfflineItemPatch {
  result?: InspectionItem['result']
  measured_value?: string
  scanned_code?: string
  notes?: string
}

export interface OfflineBaseSnapshot {
  result: InspectionItem['result']
  measured_value: string
  scanned_code: string
  notes: string
}

export type OfflineRecordStatus = 'pending' | 'syncing' | 'conflict' | 'error'

export interface OfflineDraftRecord {
  key: string // `${inspectionId}::${itemId}`
  inspectionId: string
  itemId: string
  title: string
  patch: OfflineItemPatch
  baseSnapshot?: OfflineBaseSnapshot
  revision?: string
  updatedAt: number
  status: OfflineRecordStatus
  conflictReason?: string
  serverLocked?: boolean
  lastError?: string
}

export interface OfflinePhotoRecord {
  id: string
  inspectionId: string
  itemId: string
  title: string
  locationId?: string
  filename: string
  mimeType: string
  sizeBytes: number
  blob: Blob
  uploadedUrl?: string
  capturedAt: number
  status: OfflineRecordStatus
  serverLocked?: boolean
  lastError?: string
}

export interface CachedInspectionRecord {
  id: string
  data: Inspection
  cachedAt: number
}

export interface OfflineSyncResult {
  syncedDrafts: number
  syncedPhotos: number
  conflicts: number
  failed: number
  skippedOffline: boolean
}

export interface OfflineStorageStats {
  draftCount: number
  photoCount: number
  conflictCount: number
  photoBytes: number
  quotaBytes?: number
  usageBytes?: number
}

export function makeDraftKey(inspectionId: string, itemId: string): string {
  return `${inspectionId}::${itemId}`
}

export function isLikelyNetworkError(err: unknown): boolean {
  if (typeof navigator !== 'undefined' && !navigator.onLine) return true
  const msg = err instanceof Error ? err.message : String(err ?? '')
  if (err instanceof TypeError && /fetch|network|load failed/i.test(msg)) return true
  return /failed to fetch|networkerror|network request failed|load failed|err_internet|aborted|timeout|502|503|504/i.test(
    msg,
  )
}

function isServerLockedError(err: unknown): boolean {
  const msg = err instanceof Error ? err.message : String(err ?? '')
  return /已完成归档|已锁定|forbidden|403|not found|404/i.test(msg)
}

function generateId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `photo-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

let dbPromise: Promise<IDBDatabase> | null = null
let migratedLegacy = false
let inflightSync: Promise<OfflineSyncResult> | null = null

export function isIndexedDBAvailable(): boolean {
  return typeof indexedDB !== 'undefined'
}

function openDB(): Promise<IDBDatabase> {
  if (!isIndexedDBAvailable()) {
    return Promise.reject(new Error('当前浏览器不支持 IndexedDB 离线存储'))
  }
  if (dbPromise) return dbPromise
  dbPromise = new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(offlineOwner ? `${DB_NAME}_${offlineOwner}` : DB_NAME, DB_VERSION)
    req.onupgradeneeded = () => {
      const db = req.result
      if (!db.objectStoreNames.contains(STORE_DRAFTS)) {
        const s = db.createObjectStore(STORE_DRAFTS, { keyPath: 'key' })
        s.createIndex('by_inspection', 'inspectionId', { unique: false })
      }
      if (!db.objectStoreNames.contains(STORE_PHOTOS)) {
        const s = db.createObjectStore(STORE_PHOTOS, { keyPath: 'id' })
        s.createIndex('by_inspection', 'inspectionId', { unique: false })
      }
      if (!db.objectStoreNames.contains(STORE_INSPECTIONS)) {
        db.createObjectStore(STORE_INSPECTIONS, { keyPath: 'id' })
      }
    }
    req.onsuccess = () => {
      const db = req.result
      db.onversionchange = () => {
        db.close()
        dbPromise = null
      }
      resolve(db)
    }
    req.onerror = () => {
      dbPromise = null
      reject(req.error ?? new Error('打开离线数据库失败'))
    }
  })
  return dbPromise
}

function txPromise<T>(
  storeName: string,
  mode: IDBTransactionMode,
  fn: (store: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  return openDB().then(
    (db) =>
      new Promise<T>((resolve, reject) => {
        const tx = db.transaction(storeName, mode)
        const store = tx.objectStore(storeName)
        const req = fn(store)
        tx.oncomplete = () => resolve(req.result)
        req.onerror = () => reject(req.error ?? new Error('IndexedDB 请求失败'))
        tx.onabort = () => reject(tx.error ?? new Error('IndexedDB 事务中止'))
      }),
  )
}

async function updateDraft<T>(
  key: string,
  update: (existing: OfflineDraftRecord | undefined, store: IDBObjectStore) => T,
): Promise<T> {
  const db = await openDB()
  return new Promise<T>((resolve, reject) => {
    const tx = db.transaction(STORE_DRAFTS, 'readwrite')
    const store = tx.objectStore(STORE_DRAFTS)
    const req = store.get(key) as IDBRequest<OfflineDraftRecord | undefined>
    let result: T
    tx.oncomplete = () => resolve(result)
    tx.onabort = () => reject(tx.error ?? new Error('IndexedDB 事务中止'))
    req.onsuccess = () => {
      try {
        result = update(req.result, store)
      } catch (error) {
        tx.abort()
        reject(error)
      }
    }
  })
}

export async function migrateLegacyLocalStorageQueue(): Promise<void> {
  if (offlineOwner) return
  if (migratedLegacy || !isIndexedDBAvailable()) return
  migratedLegacy = true
  try {
    const raw = localStorage.getItem(LEGACY_LS_KEY)
    if (!raw) return
    const parsed = JSON.parse(raw) as Array<{
      inspectionId?: string
      itemId?: string
      body?: OfflineItemPatch
      title?: string
    }>
    if (Array.isArray(parsed)) {
      for (const entry of parsed) {
        if (!entry?.inspectionId || !entry?.itemId || !entry?.body) continue
        await upsertOfflineDraft({
          inspectionId: entry.inspectionId,
          itemId: entry.itemId,
          title: entry.title || '历史离线草稿',
          patch: {
            result: entry.body.result,
            measured_value: entry.body.measured_value,
            scanned_code: entry.body.scanned_code,
            notes: entry.body.notes,
          },
        })
      }
    }
    localStorage.removeItem(LEGACY_LS_KEY)
  } catch {
    // Ignore malformed legacy localStorage data
  }
}

export async function listOfflineDrafts(inspectionId?: string): Promise<OfflineDraftRecord[]> {
  if (!isIndexedDBAvailable()) return []
  await migrateLegacyLocalStorageQueue()
  const all = await txPromise<OfflineDraftRecord[]>(STORE_DRAFTS, 'readonly', (store) =>
    inspectionId ? store.index('by_inspection').getAll(inspectionId) : store.getAll(),
  )
  return all.sort((a, b) => a.updatedAt - b.updatedAt)
}

export async function upsertOfflineDraft(input: {
  inspectionId: string
  itemId: string
  title: string
  patch: OfflineItemPatch
  baseSnapshot?: OfflineBaseSnapshot
  lastError?: string
}): Promise<OfflineDraftRecord> {
  const epoch = ownerEpoch
  await migrateLegacyLocalStorageQueue()
  if (epoch !== ownerEpoch) throw new Error('离线工作区身份已变化，请重新保存')
  const key = makeDraftKey(input.inspectionId, input.itemId)
  return updateDraft(key, (existing, store) => {
    const patch = { ...existing?.patch }
    if (input.patch.result !== undefined) patch.result = input.patch.result
    if (input.patch.measured_value !== undefined) patch.measured_value = input.patch.measured_value
    if (input.patch.scanned_code !== undefined) patch.scanned_code = input.patch.scanned_code
    if (input.patch.notes !== undefined) patch.notes = input.patch.notes

    const draft: OfflineDraftRecord = {
      key,
      inspectionId: input.inspectionId,
      itemId: input.itemId,
      title: input.title || existing?.title || '检查项草稿',
      patch,
      baseSnapshot: existing?.baseSnapshot ?? input.baseSnapshot,
      revision: generateId(),
      updatedAt: Date.now(),
      status: 'pending',
      serverLocked: false,
      lastError: input.lastError,
    }
    store.put(draft)
    return draft
  })
}

function saveDraftRecord(draft: OfflineDraftRecord): Promise<boolean> {
  return updateDraft(draft.key, (current, store) => {
    if (!current || current.revision !== draft.revision) return false
    store.put(draft)
    return true
  })
}

function confirmSyncedDraft(draft: OfflineDraftRecord): Promise<void> {
  return updateDraft(draft.key, (current, store) => {
    if (!current) return
    if (current.revision === draft.revision) {
      store.delete(draft.key)
      return
    }

    const patch = { ...current.patch }
    const baseSnapshot = current.baseSnapshot && { ...current.baseSnapshot }
    const fields = ['result', 'measured_value', 'scanned_code', 'notes'] as const
    for (const field of fields) {
      const acknowledged = draft.patch[field]
      if (acknowledged === undefined) continue
      if (patch[field] === acknowledged) delete patch[field]
      if (baseSnapshot) {
        Object.assign(baseSnapshot, { [field]: acknowledged })
      }
    }
    if (Object.keys(patch).length) store.put({ ...current, patch, baseSnapshot })
    else store.delete(draft.key)
  })
}

export async function deleteOfflineDraft(key: string): Promise<void> {
  if (!isIndexedDBAvailable()) return
  await txPromise(STORE_DRAFTS, 'readwrite', (s) => s.delete(key))
}

export async function listOfflinePhotos(inspectionId?: string): Promise<OfflinePhotoRecord[]> {
  if (!isIndexedDBAvailable()) return []
  const all = await txPromise<OfflinePhotoRecord[]>(STORE_PHOTOS, 'readonly', (store) =>
    inspectionId ? store.index('by_inspection').getAll(inspectionId) : store.getAll(),
  )
  return all.sort((a, b) => a.capturedAt - b.capturedAt)
}

export async function enqueueOfflinePhoto(input: {
  inspectionId: string
  itemId: string
  title: string
  locationId?: string
  file: File
  uploadedUrl?: string
  lastError?: string
}): Promise<OfflinePhotoRecord> {
  const rec: OfflinePhotoRecord = {
    id: generateId(),
    inspectionId: input.inspectionId,
    itemId: input.itemId,
    title: input.title || '现场照片',
    locationId: input.locationId,
    filename: input.file.name || `evidence-${Date.now()}.jpg`,
    mimeType: input.file.type || 'image/jpeg',
    sizeBytes: input.file.size,
    blob: input.file,
    uploadedUrl: input.uploadedUrl,
    capturedAt: Date.now(),
    status: 'pending',
    lastError: input.lastError,
  }
  await txPromise(STORE_PHOTOS, 'readwrite', (s) => s.put(rec))
  return rec
}

async function savePhotoRecord(rec: OfflinePhotoRecord): Promise<boolean> {
  const db = await openDB()
  return new Promise<boolean>((resolve, reject) => {
    const transaction = db.transaction(STORE_PHOTOS, 'readwrite')
    const store = transaction.objectStore(STORE_PHOTOS)
    const request = store.get(rec.id)
    let exists = false
    request.onsuccess = () => { if (request.result) { exists = true; store.put(rec) } }
    transaction.oncomplete = () => resolve(exists)
    transaction.onabort = () => reject(transaction.error ?? new Error('照片事务中止'))
    transaction.onerror = () => reject(transaction.error ?? new Error('照片保存失败'))
  })
}

export async function deleteOfflinePhoto(id: string): Promise<void> {
  if (!isIndexedDBAvailable()) return
  await txPromise(STORE_PHOTOS, 'readwrite', (s) => s.delete(id))
}

export async function saveCachedInspection(inspection: Inspection): Promise<void> {
  const owner = offlineOwner
  const epoch = ownerEpoch
  if (!isIndexedDBAvailable()) return
  const rec: CachedInspectionRecord = {
    id: inspection.id,
    data: inspection,
    cachedAt: Date.now(),
  }
  await txPromise(STORE_INSPECTIONS, 'readwrite', (s) => s.put(rec))
  if (epoch === ownerEpoch) authorizeCachedInspection(owner, inspection.id)
}

export async function getCachedInspection(inspectionId: string): Promise<CachedInspectionRecord | null> {
  if (!isIndexedDBAvailable() || !inspectionId) return null
  const rec = await txPromise<CachedInspectionRecord | undefined>(STORE_INSPECTIONS, 'readonly', (s) =>
    s.get(inspectionId),
  )
  return rec ?? null
}

export async function getOfflineStorageStats(inspectionId?: string): Promise<OfflineStorageStats> {
  const [drafts, photos] = await Promise.all([listOfflineDrafts(inspectionId), listOfflinePhotos(inspectionId)])
  const photoBytes = photos.reduce((sum, p) => sum + (p.sizeBytes || p.blob.size || 0), 0)
  const conflictCount =
    drafts.filter((d) => d.status === 'conflict').length + photos.filter((p) => p.status === 'conflict').length
  let quotaBytes: number | undefined
  let usageBytes: number | undefined
  try {
    if (typeof navigator !== 'undefined' && navigator.storage?.estimate) {
      const est = await navigator.storage.estimate()
      quotaBytes = est.quota
      usageBytes = est.usage
    }
  } catch {
    // Storage estimate is optional
  }
  return {
    draftCount: drafts.length,
    photoCount: photos.length,
    conflictCount,
    photoBytes,
    quotaBytes,
    usageBytes,
  }
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function detectDraftConflict(draft: OfflineDraftRecord, serverItem: InspectionItem): string | null {
  const base = draft.baseSnapshot
  if (!base) return null
  const diffs: string[] = []
  if (draft.patch.result !== undefined && serverItem.result !== base.result && serverItem.result !== draft.patch.result) {
    diffs.push(`判定结果（服务器已改为 ${serverItem.result}，本地草稿为 ${draft.patch.result}）`)
  }
  if (
    draft.patch.measured_value !== undefined &&
    serverItem.measured_value !== base.measured_value &&
    serverItem.measured_value !== draft.patch.measured_value
  ) {
    diffs.push(`实测值（服务器为「${serverItem.measured_value || '空'}」，本地为「${draft.patch.measured_value || '空'}」）`)
  }
  if (
    draft.patch.scanned_code !== undefined &&
    serverItem.scanned_code !== base.scanned_code &&
    serverItem.scanned_code !== draft.patch.scanned_code
  ) {
    diffs.push(`资产/标签码（服务器为「${serverItem.scanned_code || '空'}」，本地为「${draft.patch.scanned_code || '空'}」）`)
  }
  if (draft.patch.notes !== undefined && serverItem.notes !== base.notes && serverItem.notes !== draft.patch.notes) {
    diffs.push('备注内容存在差异')
  }
  if (diffs.length === 0) return null
  return `服务器已有他人更新：${diffs.join('；')}`
}

export function syncOfflineInspectionQueue(options?: {
  inspectionId?: string
  forceOverwriteDraftKey?: string
  includeErrors?: boolean
}): Promise<OfflineSyncResult> {
  if (inflightSync) return inflightSync
  const tracked: Promise<OfflineSyncResult> = runSync(options).finally(() => {
    if (inflightSync === tracked) inflightSync = null
  })
  inflightSync = tracked
  return tracked
}

async function runSync(options?: {
  inspectionId?: string
  forceOverwriteDraftKey?: string
  includeErrors?: boolean
}): Promise<OfflineSyncResult> {
  const epoch = ownerEpoch
  const ensureOwner = () => { if (epoch !== ownerEpoch) throw new Error('同步所属身份已经改变') }
  const ownedAPI = {
    me: async () => { ensureOwner(); const value = await api.me(); ensureOwner(); return value },
    inspectionDetail: async (...args: Parameters<typeof api.inspectionDetail>) => { ensureOwner(); const value = await api.inspectionDetail(...args); ensureOwner(); return value },
    uploadAttachment: async (...args: Parameters<typeof api.uploadAttachment>) => { ensureOwner(); const value = await api.uploadAttachment(...args); ensureOwner(); return value },
    updateInspectionItem: async (...args: Parameters<typeof api.updateInspectionItem>) => { ensureOwner(); const value = await api.updateInspectionItem(...args); ensureOwner(); return value },
  }
  const result: OfflineSyncResult = {
    syncedDrafts: 0,
    syncedPhotos: 0,
    conflicts: 0,
    failed: 0,
    skippedOffline: false,
  }
  if (!isIndexedDBAvailable()) return result
  if (typeof navigator !== 'undefined' && !navigator.onLine) {
    result.skippedOffline = true
    return result
  }

  if (offlineOwner) {
    try { const session = await ownedAPI.me(); if (session.user.id !== offlineOwner) { result.conflicts++; return result } }
    catch { result.failed++; return result }
  }

  const includeErrors = options?.includeErrors ?? true
  const forceKey = options?.forceOverwriteDraftKey

  const [allDrafts, allPhotos] = await Promise.all([
    listOfflineDrafts(options?.inspectionId),
    listOfflinePhotos(options?.inspectionId),
  ])

  const eligibleDrafts = allDrafts.filter((d) => {
    if (forceKey && d.key === forceKey && !d.serverLocked) return true
    if (d.status === 'conflict') return false
    if (d.status === 'error' && !includeErrors) return false
    return true
  })

  const eligiblePhotos = allPhotos.filter((p) => {
    if (p.status === 'conflict') return false
    if (p.status === 'error' && !includeErrors) return false
    return true
  })

  const inspectionIds = Array.from(
    new Set([...eligibleDrafts.map((d) => d.inspectionId), ...eligiblePhotos.map((p) => p.inspectionId)]),
  )

  for (const insId of inspectionIds) {
    const insDrafts = eligibleDrafts.filter((d) => d.inspectionId === insId)
    const insPhotos = eligiblePhotos.filter((p) => p.inspectionId === insId)

    let serverDetail: Inspection
    try {
      serverDetail = await ownedAPI.inspectionDetail(insId)
      if (epoch !== ownerEpoch) return result
      await saveCachedInspection(serverDetail)
    } catch (err) {
      if (isLikelyNetworkError(err)) {
        result.skippedOffline = true
        return result
      }
      const msg = err instanceof Error ? err.message : '拉取飞检单失败'
      const locked = isServerLockedError(err)
      for (const d of insDrafts) {
        if (epoch !== ownerEpoch) return result
        await saveDraftRecord({
          ...d,
          status: locked ? 'conflict' : 'error',
          serverLocked: locked,
          conflictReason: locked ? msg : d.conflictReason,
          lastError: msg,
        })
        if (locked) result.conflicts++
        else result.failed++
      }
      for (const p of insPhotos) {
        if (epoch !== ownerEpoch) return result
        await savePhotoRecord({
          ...p,
          status: locked ? 'conflict' : 'error',
          serverLocked: locked,
          lastError: msg,
        })
        if (locked) result.conflicts++
        else result.failed++
      }
      continue
    }

    if (serverDetail.status === 'completed') {
      const lockMsg = '飞检单已在服务器端完成归档并锁定，无法再写入离线草稿或照片'
      for (const d of insDrafts) {
        if (epoch !== ownerEpoch) return result
        await saveDraftRecord({
          ...d,
          status: 'conflict',
          serverLocked: true,
          conflictReason: lockMsg,
          lastError: lockMsg,
        })
        result.conflicts++
      }
      for (const p of insPhotos) {
        if (epoch !== ownerEpoch) return result
        await savePhotoRecord({
          ...p,
          status: 'conflict',
          serverLocked: true,
          lastError: lockMsg,
        })
        result.conflicts++
      }
      continue
    }

    const serverItemsMap = new Map((serverDetail.items ?? []).map((it) => [it.id, it]))
    const itemIds = Array.from(new Set([...insDrafts.map((d) => d.itemId), ...insPhotos.map((p) => p.itemId)]))

    for (const itemId of itemIds) {
      const draft = insDrafts.find((d) => d.itemId === itemId)
      const photos = insPhotos.filter((p) => p.itemId === itemId)
      const serverItem = serverItemsMap.get(itemId)

      if (!serverItem) {
        const missingMsg = '对应检查项在服务器端已不存在'
        if (draft) {
          if (epoch !== ownerEpoch) return result
          await saveDraftRecord({
            ...draft,
            status: 'conflict',
            serverLocked: true,
            conflictReason: missingMsg,
            lastError: missingMsg,
          })
          result.conflicts++
        }
        for (const p of photos) {
          if (epoch !== ownerEpoch) return result
          await savePhotoRecord({ ...p, status: 'conflict', serverLocked: true, lastError: missingMsg })
          result.conflicts++
        }
        continue
      }

      // 1. Check conflict on draft fields (unless explicitly force-overwriting)
      let applyDraft = Boolean(draft)
      if (draft && forceKey !== draft.key) {
        const conflictReason = detectDraftConflict(draft, serverItem)
        if (conflictReason) {
          if (epoch !== ownerEpoch) return result
          await saveDraftRecord({
            ...draft,
            status: 'conflict',
            serverLocked: false,
            conflictReason,
            lastError: conflictReason,
          })
          result.conflicts++
          applyDraft = false
        }
      }

      // 2. Upload pending photo blobs (caching uploadedUrl to prevent duplicate uploads on retry)
      const uploadedPhotos: OfflinePhotoRecord[] = []
      let networkStopped = false
      for (const p of photos) {
        if (p.uploadedUrl) {
          uploadedPhotos.push(p)
          continue
        }
        try {
          if (epoch !== ownerEpoch) return result
          if (!await savePhotoRecord({ ...p, status: 'syncing', lastError: undefined })) continue
          const file = new File([p.blob], p.filename, { type: p.mimeType || 'image/jpeg' })
          const res = await ownedAPI.uploadAttachment(file, {
            location_id: p.locationId || serverDetail.location_id,
            entity_type: 'inspection',
            entity_id: insId,
          })
          const updatedPhoto: OfflinePhotoRecord = {
            ...p,
            uploadedUrl: res.url,
            status: 'pending',
            lastError: undefined,
          }
          if (epoch !== ownerEpoch) return result
          if (await savePhotoRecord(updatedPhoto)) uploadedPhotos.push(updatedPhoto)
        } catch (err) {
          const msg = err instanceof Error ? err.message : '照片上传失败'
          if (isLikelyNetworkError(err)) {
            if (epoch !== ownerEpoch) return result
            await savePhotoRecord({ ...p, status: 'pending', lastError: '等待网络恢复后自动续传' })
            networkStopped = true
            result.skippedOffline = true
            break
          }
          const locked = isServerLockedError(err)
          if (epoch !== ownerEpoch) return result
          await savePhotoRecord({
            ...p,
            status: locked ? 'conflict' : 'error',
            serverLocked: locked,
            lastError: msg,
          })
          if (locked) result.conflicts++
          else result.failed++
        }
      }

      if (networkStopped) return result
      const liveIDs = new Set((await listOfflinePhotos(insId)).map((photo) => photo.id))
      if (epoch !== ownerEpoch) return result
      const retained = uploadedPhotos.filter((photo) => liveIDs.has(photo.id))
      uploadedPhotos.length = 0
      uploadedPhotos.push(...retained)

      // 3. Commit merged item PATCH (draft fields + deduplicated server/new photo_urls)
      if (!applyDraft && uploadedPhotos.length === 0) {
        continue
      }

      const body: {
        result?: string
        measured_value?: string
        scanned_code?: string
        notes?: string
        photo_urls?: string[]
      } = {}

      if (applyDraft && draft) {
        if (draft.patch.result !== undefined) body.result = draft.patch.result
        if (draft.patch.measured_value !== undefined) body.measured_value = draft.patch.measured_value
        if (draft.patch.scanned_code !== undefined) body.scanned_code = draft.patch.scanned_code
        if (draft.patch.notes !== undefined) body.notes = draft.patch.notes
      }

      if (uploadedPhotos.length > 0) {
        const merged = new Set<string>(serverItem.photo_urls ?? [])
        for (const p of uploadedPhotos) {
          if (p.uploadedUrl) merged.add(p.uploadedUrl)
        }
        body.photo_urls = Array.from(merged)
      }

      try {
        if (applyDraft && draft) {
          if (epoch !== ownerEpoch) return result
          if (!await saveDraftRecord({ ...draft, status: 'syncing', lastError: undefined })) {
            applyDraft = false
            delete body.result
            delete body.measured_value
            delete body.scanned_code
            delete body.notes
            if (!body.photo_urls) continue
          }
        }
        await ownedAPI.updateInspectionItem(insId, itemId, body)
        if (applyDraft && draft) {
          if (epoch !== ownerEpoch) return result
          await confirmSyncedDraft(draft)
          result.syncedDrafts++
        }
        for (const p of uploadedPhotos) {
          if (epoch !== ownerEpoch) return result
          await deleteOfflinePhoto(p.id)
          result.syncedPhotos++
        }
      } catch (err) {
        const msg = err instanceof Error ? err.message : '同步检查项失败'
        if (isLikelyNetworkError(err)) {
          if (applyDraft && draft) {
            if (epoch !== ownerEpoch) return result
            await saveDraftRecord({ ...draft, status: 'pending', lastError: '等待网络恢复后自动同步' })
          }
          result.skippedOffline = true
          return result
        }
        const locked = isServerLockedError(err)
        if (applyDraft && draft) {
          if (epoch !== ownerEpoch) return result
          await saveDraftRecord({
            ...draft,
            status: locked ? 'conflict' : 'error',
            serverLocked: locked,
            conflictReason: locked ? msg : draft.conflictReason,
            lastError: msg,
          })
          if (locked) result.conflicts++
          else result.failed++
        }
        for (const p of uploadedPhotos) {
          if (epoch !== ownerEpoch) return result
          await savePhotoRecord({
            ...p,
            status: locked ? 'conflict' : 'error',
            serverLocked: locked,
            lastError: msg,
          })
          if (locked) result.conflicts++
          else result.failed++
        }
      }
    }
  }

  return result
}
