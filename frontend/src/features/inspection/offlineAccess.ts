const KEY = 'siteward_offline_access_v1'
const MAX_AGE = 12 * 60 * 60 * 1000

export interface OfflineAccess {
  owner: string
  scopeKey: string
  canWrite: boolean
  expiresAt: number
  inspections: string[]
}

export function readOfflineAccess(now = Date.now()): OfflineAccess | null {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(KEY) ?? 'null')
    if (!value || typeof value !== 'object') return null
    const grant = value as Partial<OfflineAccess>
    if (typeof grant.scopeKey !== 'string' || typeof grant.owner !== 'string' || !grant.owner || typeof grant.canWrite !== 'boolean' ||
        typeof grant.expiresAt !== 'number' || grant.expiresAt <= now || grant.expiresAt > now + MAX_AGE ||
        !Array.isArray(grant.inspections) || !grant.inspections.every((id) => typeof id === 'string')) return null
    return grant as OfflineAccess
  } catch { return null }
}

export function saveOfflineAccess(owner: string, canWrite: boolean, scopeKey = 'default'): void {
  const old = readOfflineAccess()
  const grant: OfflineAccess = { owner, scopeKey, canWrite, expiresAt: Date.now() + MAX_AGE,
    inspections: old?.owner === owner && old.canWrite === canWrite && old.scopeKey === scopeKey ? old.inspections : [] }
  try { localStorage.setItem(KEY, JSON.stringify(grant)) } catch { /* Offline access remains unavailable. */ }
}

export function authorizeCachedInspection(owner: string, inspection: string): void {
  const grant = readOfflineAccess()
  if (!grant || grant.owner !== owner) return
  if (!grant.inspections.includes(inspection)) grant.inspections.push(inspection)
  try { localStorage.setItem(KEY, JSON.stringify(grant)) } catch { /* Keep local storage failure isolated. */ }
}

export function clearOfflineAccess(): void {
  localStorage.removeItem(KEY)
}
