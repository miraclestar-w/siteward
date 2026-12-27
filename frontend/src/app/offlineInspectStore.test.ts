import 'fake-indexeddb/auto'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Inspection, InspectionItem } from '../api/types'

const mockApi = vi.hoisted(() => ({
  inspectionDetail: vi.fn(),
  uploadAttachment: vi.fn(),
  updateInspectionItem: vi.fn(),
}))

vi.mock('../api/client', () => ({
  api: mockApi,
}))

import {
  deleteOfflineDraft,
  deleteOfflinePhoto,
  enqueueOfflinePhoto,
  formatBytes,
  getCachedInspection,
  getOfflineStorageStats,
  isLikelyNetworkError,
  listOfflineDrafts,
  listOfflinePhotos,
  migrateLegacyLocalStorageQueue,
  saveCachedInspection,
  setOfflineOwner,
  syncOfflineInspectionQueue,
  upsertOfflineDraft,
} from './offlineInspectStore'

function makeItem(overrides: Partial<InspectionItem> = {}): InspectionItem {
  return {
    id: 'item-1',
    inspection_id: 'ins-1',
    item_key: 'PWR-01',
    category: 'power',
    title: 'UPS 电池负载核验',
    target: 'UPS 主机',
    method: '面板读数',
    pass_criteria: '负载 < 70%',
    require_photo: true,
    result: 'pending',
    measured_value: '',
    scanned_code: '',
    notes: '',
    photo_urls: [],
    ...overrides,
  }
}

function makeInspection(
  items: InspectionItem[] = [makeItem()],
  status: Inspection['status'] = 'in_progress',
): Inspection {
  return {
    id: 'ins-1',
    code: 'INSP-2026-001',
    location_id: 'loc-sh-15f',
    location_name: '上海静安 15F 弱电间',
    template_id: 'tpl-1',
    template_name: '标准弱电间飞检',
    inspection_type: 'spot_check',
    schedule_reason: '月度抽检',
    status,
    inspector: '张工',
    scheduled_date: '2026-12-23',
    total_count: items.length,
    pass_count: items.filter((i) => i.result === 'pass').length,
    fail_count: items.filter((i) => i.result === 'fail').length,
    score_pct: 100,
    summary: '',
    items,
  }
}

async function clearQueues() {
  const [drafts, photos] = await Promise.all([listOfflineDrafts(), listOfflinePhotos()])
  await Promise.all([
    ...drafts.map((d) => deleteOfflineDraft(d.key)),
    ...photos.map((p) => deleteOfflinePhoto(p.id)),
  ])
}

describe('offlineInspectStore (IndexedDB)', () => {
  beforeEach(() => {
    vi.stubGlobal('navigator', { onLine: true })
    localStorage.clear()
    vi.clearAllMocks()
  })

  it('migrates legacy localStorage queue entries and clears legacy key', async () => {
    localStorage.setItem(
      'siteward_inspect_offline_queue',
      JSON.stringify([
        {
          inspectionId: 'ins-legacy',
          itemId: 'item-legacy',
          title: '旧版接地检查',
          body: { result: 'fail', notes: '地线松动' },
        },
      ]),
    )

    await migrateLegacyLocalStorageQueue()
    expect(localStorage.getItem('siteward_inspect_offline_queue')).toBeNull()

    const drafts = await listOfflineDrafts('ins-legacy')
    expect(drafts).toHaveLength(1)
    expect(drafts[0].patch.result).toBe('fail')
    expect(drafts[0].patch.notes).toBe('地线松动')
    await clearQueues()
  })

  it('skips sync gracefully when navigator.onLine is false', async () => {
    await clearQueues()
    vi.stubGlobal('navigator', { onLine: false })
    const res = await syncOfflineInspectionQueue()
    expect(res.skippedOffline).toBe(true)
    expect(mockApi.inspectionDetail).not.toHaveBeenCalled()
  })

  it('formats byte sizes and classifies network vs HTTP errors accurately', () => {
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(2048)).toBe('2.0 KB')
    expect(formatBytes(2.5 * 1024 * 1024)).toBe('2.50 MB')

    expect(isLikelyNetworkError(new TypeError('Failed to fetch'))).toBe(true)
    expect(isLikelyNetworkError(new TypeError('cannot read property of undefined'))).toBe(false)
    expect(isLikelyNetworkError(new Error('HTTP 503 Service Unavailable'))).toBe(true)
    expect(isLikelyNetworkError(new Error('HTTP 400 Bad Request'))).toBe(false)
    expect(isLikelyNetworkError(new Error('HTTP 403 Forbidden'))).toBe(false)
  })

  it('caches and restores full inspection snapshots', async () => {
    await saveCachedInspection(makeInspection())

    const cached = await getCachedInspection('ins-1')
    expect(cached).not.toBeNull()
    expect(cached?.data.code).toBe('INSP-2026-001')
    expect(cached?.data.items).toHaveLength(1)
  })

  it('merges repeated draft edits while preserving initial baseSnapshot', async () => {
    await upsertOfflineDraft({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      patch: { result: 'pass' },
      baseSnapshot: { result: 'pending', measured_value: '', scanned_code: '', notes: '' },
    })

    await upsertOfflineDraft({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      patch: { notes: '负载 42% 正常', measured_value: '42%' },
      baseSnapshot: { result: 'pass', measured_value: '', scanned_code: '', notes: '' },
    })

    const drafts = await listOfflineDrafts('ins-1')
    expect(drafts).toHaveLength(1)
    expect(drafts[0].patch).toEqual({
      result: 'pass',
      notes: '负载 42% 正常',
      measured_value: '42%',
    })
    expect(drafts[0].baseSnapshot?.result).toBe('pending')
  })

  it('uploads offline photo Blobs, patches items, and empties IndexedDB queue on sync', async () => {
    await clearQueues()
    const serverIns = makeInspection()
    await upsertOfflineDraft({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      patch: { result: 'pass', notes: '已拍照留证' },
      baseSnapshot: { result: 'pending', measured_value: '', scanned_code: '', notes: '' },
    })
    const file = new File([new Uint8Array([0xff, 0xd8, 0xff, 0xe0])], 'ups-1.jpg', {
      type: 'image/jpeg',
    })
    await enqueueOfflinePhoto({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      locationId: 'loc-sh-15f',
      file,
    })

    const statsBefore = await getOfflineStorageStats('ins-1')
    expect(statsBefore.draftCount).toBe(1)
    expect(statsBefore.photoCount).toBe(1)
    expect(statsBefore.photoBytes).toBe(4)

    mockApi.inspectionDetail.mockResolvedValue(serverIns)
    mockApi.uploadAttachment.mockResolvedValue({ url: '/uploads/ups-1.jpg' })
    mockApi.updateInspectionItem.mockResolvedValue({ ok: true })

    const summary = await syncOfflineInspectionQueue()
    expect(summary).toEqual({
      syncedDrafts: 1,
      syncedPhotos: 1,
      conflicts: 0,
      failed: 0,
      skippedOffline: false,
    })
    expect(mockApi.uploadAttachment).toHaveBeenCalledTimes(1)
    expect(mockApi.updateInspectionItem).toHaveBeenCalledWith('ins-1', 'item-1', {
      result: 'pass',
      notes: '已拍照留证',
      photo_urls: ['/uploads/ups-1.jpg'],
    })
    expect(await listOfflineDrafts()).toHaveLength(0)
    expect(await listOfflinePhotos()).toHaveLength(0)
  })

  it('merges concurrent edits for one item without overwriting fields', async () => {
    await clearQueues()
    const item = { inspectionId: 'ins-1', itemId: 'item-1', title: '检查项' }
    await Promise.all([
      upsertOfflineDraft({ ...item, patch: { result: 'pass' } }),
      upsertOfflineDraft({ ...item, patch: { notes: '保留备注' } }),
    ])
    const drafts = await listOfflineDrafts('ins-1')
    expect(drafts).toHaveLength(1)
    expect(drafts[0].patch).toEqual({ result: 'pass', notes: '保留备注' })
  })

  it('sends only new photos so an old snapshot cannot restore remotely removed evidence', async () => {
    await clearQueues()
    mockApi.inspectionDetail.mockResolvedValue(makeInspection([makeItem({ photo_urls: ['/uploads/removed.jpg'] })]))
    await enqueueOfflinePhoto({
      inspectionId: 'ins-1', itemId: 'item-1', title: 'Photo addition',
      file: new File(['fixture'], 'new.jpg', { type: 'image/jpeg' }),
    })
    mockApi.uploadAttachment.mockResolvedValue({ url: '/uploads/new.jpg' })
    mockApi.updateInspectionItem.mockResolvedValue({ ok: true })

    expect((await syncOfflineInspectionQueue()).syncedPhotos).toBe(1)
    expect(mockApi.updateInspectionItem).toHaveBeenCalledWith('ins-1', 'item-1', {
      photo_urls: ['/uploads/new.jpg'],
    })
    expect(await listOfflinePhotos('ins-1')).toHaveLength(0)
  })

  it.each([true, false])('keeps new edits when an in-flight PATCH completes (success=%s)', async (success) => {
    await clearQueues()
    const item = { inspectionId: 'ins-1', itemId: 'item-1', title: '检查项' }
    await upsertOfflineDraft({
      ...item,
      patch: { result: 'pass', notes: '发送中的备注' },
      baseSnapshot: { result: 'pending', measured_value: '', scanned_code: '', notes: '' },
    })
    mockApi.inspectionDetail.mockResolvedValue(makeInspection())
    mockApi.updateInspectionItem.mockImplementationOnce(async () => {
      await upsertOfflineDraft({ ...item, patch: { notes: '更新后的备注' } })
      if (!success) throw new Error('HTTP 400 temporary validation failure')
      return { ok: true }
    })

    await syncOfflineInspectionQueue()
    const drafts = await listOfflineDrafts('ins-1')
    expect(drafts).toHaveLength(1)
    expect(drafts[0].status).toBe('pending')
    expect(drafts[0].patch).toEqual(success ? { notes: '更新后的备注' } : { result: 'pass', notes: '更新后的备注' })

    if (success) mockApi.inspectionDetail.mockResolvedValue(makeInspection([makeItem({ result: 'pass', notes: '发送中的备注' })]))
    mockApi.updateInspectionItem.mockResolvedValueOnce({ ok: true })
    expect((await syncOfflineInspectionQueue()).syncedDrafts).toBe(1)
    expect(await listOfflineDrafts('ins-1')).toHaveLength(0)
  })

  it('caches uploadedUrl so retries never duplicate-upload already uploaded photos', async () => {
    await clearQueues()
    const serverIns = makeInspection()
    const file = new File(['jpeg-data'], 'retry-photo.jpg', { type: 'image/jpeg' })
    await enqueueOfflinePhoto({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      file,
    })

    mockApi.inspectionDetail.mockResolvedValue(serverIns)
    mockApi.uploadAttachment.mockResolvedValue({ url: '/uploads/retry-photo.jpg' })
    mockApi.updateInspectionItem
      .mockRejectedValueOnce(new Error('HTTP 400 temporary validation failure'))
      .mockResolvedValueOnce({ ok: true })

    // Attempt 1: upload succeeds, PATCH fails -> uploadedUrl persisted in IndexedDB
    const r1 = await syncOfflineInspectionQueue()
    expect(r1.failed).toBe(1)
    expect(mockApi.uploadAttachment).toHaveBeenCalledTimes(1)
    const pendingPhotos = await listOfflinePhotos('ins-1')
    expect(pendingPhotos).toHaveLength(1)
    expect(pendingPhotos[0].uploadedUrl).toBe('/uploads/retry-photo.jpg')

    // Attempt 2: reuses uploadedUrl without calling uploadAttachment again
    const r2 = await syncOfflineInspectionQueue()
    expect(r2.syncedPhotos).toBe(1)
    expect(r2.failed).toBe(0)
    expect(mockApi.uploadAttachment).toHaveBeenCalledTimes(1)
    expect(await listOfflinePhotos('ins-1')).toHaveLength(0)
  })

  it('detects concurrent server edits as conflicts and supports explicit force overwrite', async () => {
    await clearQueues()
    await upsertOfflineDraft({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      patch: { result: 'na', notes: '本地离线标记不适用' },
      baseSnapshot: { result: 'pending', measured_value: '', scanned_code: '', notes: '' },
    })

    const mutatedServer = makeInspection([
      makeItem({ result: 'fail', notes: '同事已在线标记不通过' }),
    ])
    mockApi.inspectionDetail.mockResolvedValue(mutatedServer)
    mockApi.updateInspectionItem.mockResolvedValue({ ok: true })

    const r1 = await syncOfflineInspectionQueue()
    expect(r1.conflicts).toBe(1)
    expect(r1.syncedDrafts).toBe(0)
    expect(mockApi.updateInspectionItem).not.toHaveBeenCalled()

    const [conflictDraft] = await listOfflineDrafts('ins-1')
    expect(conflictDraft.status).toBe('conflict')
    expect(conflictDraft.conflictReason).toContain('服务器已有他人更新')

    // Explicit user resolution: force overwrite
    const r2 = await syncOfflineInspectionQueue({
      inspectionId: 'ins-1',
      forceOverwriteDraftKey: conflictDraft.key,
    })
    expect(r2.syncedDrafts).toBe(1)
    expect(r2.conflicts).toBe(0)
    expect(mockApi.updateInspectionItem).toHaveBeenCalledTimes(1)
    expect(await listOfflineDrafts('ins-1')).toHaveLength(0)
  })

  it('marks drafts serverLocked when the server inspection is already archived/completed', async () => {
    await clearQueues()
    await upsertOfflineDraft({
      inspectionId: 'ins-1',
      itemId: 'item-1',
      title: 'UPS 电池负载核验',
      patch: { result: 'pass' },
      baseSnapshot: { result: 'pending', measured_value: '', scanned_code: '', notes: '' },
    })

    const completedServer = makeInspection([makeItem({ result: 'pass' })], 'completed')
    mockApi.inspectionDetail.mockResolvedValue(completedServer)

    const r = await syncOfflineInspectionQueue()
    expect(r.conflicts).toBe(1)
    expect(mockApi.updateInspectionItem).not.toHaveBeenCalled()

    const [lockedDraft] = await listOfflineDrafts('ins-1')
    expect(lockedDraft.status).toBe('conflict')
    expect(lockedDraft.serverLocked).toBe(true)
    expect(lockedDraft.conflictReason).toContain('归档')
  })
  it('keeps an old in-flight reply out of a new identity workspace', async () => {
    setOfflineOwner('')
    await clearQueues()
    await upsertOfflineDraft({ inspectionId: 'ins-owner', itemId: 'item-1', title: 'Owner fixture', patch: { notes: 'original owner' } })
    const item = makeItem({ inspection_id: 'ins-owner' })
    mockApi.inspectionDetail.mockResolvedValue({ ...makeInspection([item]), id: 'ins-owner' })
    let release!: () => void
    const blocked = new Promise<{ status: string }>((resolve) => { release = () => resolve({ status: 'updated' }) })
    mockApi.updateInspectionItem.mockImplementationOnce(() => blocked)
    const syncing = syncOfflineInspectionQueue({ inspectionId: 'ins-owner' })
    try {
      await vi.waitFor(() => expect(mockApi.updateInspectionItem).toHaveBeenCalled())
      setOfflineOwner('owner-b')
      release()
      await syncing
      expect(await listOfflineDrafts('ins-owner')).toHaveLength(0)
      setOfflineOwner('')
      const records = await listOfflineDrafts('ins-owner')
      expect(records).toHaveLength(1)
      expect(records[0].patch.notes).toBe('original owner')
    } finally {
      release()
      await syncing
      setOfflineOwner('')
      await clearQueues()
    }
  })

  it('does not resurrect or attach a photo discarded while upload is pending', async () => {
    setOfflineOwner('')
    await clearQueues()
    const photo = await enqueueOfflinePhoto({ inspectionId: 'ins-cancel', itemId: 'item-1', title: 'Cancelled photo', file: new File(['fixture'], 'fixture.png', { type: 'image/png' }) })
    mockApi.inspectionDetail.mockResolvedValue({ ...makeInspection([makeItem({ inspection_id: 'ins-cancel' })]), id: 'ins-cancel' })
    let release!: () => void
    const blocked = new Promise<{ url: string }>((resolve) => { release = () => resolve({ url: '/api/v1/governance/attachments/cancelled-fixture' }) })
    mockApi.uploadAttachment.mockImplementationOnce(() => blocked)
    const syncing = syncOfflineInspectionQueue({ inspectionId: 'ins-cancel' })
    try {
      await vi.waitFor(() => expect(mockApi.uploadAttachment).toHaveBeenCalled())
      await deleteOfflinePhoto(photo.id)
      release()
      await syncing
      expect(await listOfflinePhotos('ins-cancel')).toHaveLength(0)
      expect(mockApi.updateInspectionItem).not.toHaveBeenCalled()
    } finally { release(); await syncing; await clearQueues() }
  })

})
