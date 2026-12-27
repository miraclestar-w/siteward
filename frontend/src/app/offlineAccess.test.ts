import { afterEach, describe, expect, it } from 'vitest'
import { authorizeCachedInspection, clearOfflineAccess, readOfflineAccess, saveOfflineAccess } from './offlineAccess'

afterEach(() => clearOfflineAccess())

describe('Offline access limits', () => {
  it('retains only previously authorized inspections for the same owner', () => {
    saveOfflineAccess('owner-a', true)
    authorizeCachedInspection('owner-b', 'inspection-b')
    authorizeCachedInspection('owner-a', 'inspection-a')
    expect(readOfflineAccess()?.inspections).toEqual(['inspection-a'])
    saveOfflineAccess('owner-b', false)
    expect(readOfflineAccess()?.inspections).toEqual([])
    expect(readOfflineAccess()?.canWrite).toBe(false)
  })

  it('expires and rejects malformed local grants', () => {
    saveOfflineAccess('owner-a', true)
    expect(readOfflineAccess(Date.now() + 13 * 60 * 60 * 1000)).toBeNull()
    localStorage.setItem('siteward_offline_access_v1', '{broken')
    expect(readOfflineAccess()).toBeNull()
  })
})

it('drops previous inspection grants when the same owner changes scope', () => {
  saveOfflineAccess('owner-a', true, 'site-a')
  authorizeCachedInspection('owner-a', 'inspection-a')
  saveOfflineAccess('owner-a', true, 'site-b')
  expect(readOfflineAccess()?.inspections).toEqual([])
})
