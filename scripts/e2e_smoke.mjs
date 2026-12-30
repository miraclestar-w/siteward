#!/usr/bin/env node
/**
 * SiteWard Production-Mode Drill & Real-Browser E2E Regression Suite
 * Zero extra npm packages required (uses Node 22 native fetch/http/WebSocket + Chrome DevTools Protocol).
 *
 * Expects:
 *   API_BASE (default http://127.0.0.1:18081)
 *   WEB_BASE (optional, e.g. http://127.0.0.1:18080 for browser E2E)
 *   ADMIN_USER (default admin)
 *   ADMIN_PASS (required)
 *   METRICS_TOKEN (optional, verifies /metrics auth when set)
 *   MOCK_WEBHOOK_URL (optional, e.g. http://127.0.0.1:18099)
 *   MODE = "prod" | "api" | "browser" | "offline" | "integrity" (default "prod")
 */

import { createHash } from 'node:crypto'
import { inflateRawSync } from 'node:zlib'
import { spawn } from 'node:child_process'
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const API_BASE = (process.env.API_BASE || 'http://127.0.0.1:18081').replace(/\/$/, '')
const WEB_BASE = (process.env.WEB_BASE || '').replace(/\/$/, '')
const ADMIN_USER = process.env.ADMIN_USER || 'admin'
const ADMIN_PASS = process.env.ADMIN_PASS || ''
const METRICS_TOKEN = process.env.METRICS_TOKEN || ''
const MOCK_WEBHOOK_URL = (process.env.MOCK_WEBHOOK_URL || '').replace(/\/$/, '')
const MODE = process.env.MODE || 'prod'
const EXPECT_SSRF_BLOCK = process.env.EXPECT_SSRF_BLOCK === 'true'

function assert(cond, msg) {
  if (!cond) {
    throw new Error(`ASSERTION FAILED: ${msg}`)
  }
}

async function apiReq(path, opts = {}, auth = '') {
  const headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) }
  if (auth) {
    if (auth.startsWith('Cookie:')) headers['Cookie'] = auth.slice('Cookie:'.length).trim()
    else headers['Authorization'] = `Bearer ${auth}`
  }
  const res = await fetch(`${API_BASE}${path}`, { ...opts, headers })
  const text = await res.text()
  let json = null
  try {
    json = JSON.parse(text)
  } catch {
    // non-json response (e.g. HTML or Prometheus text)
  }
  return { status: res.status, text, json, headers: res.headers }
}

function verifyEvidenceZIP(buffer) {
  const end=buffer.lastIndexOf(Buffer.from([0x50,0x4b,0x05,0x06]));assert(end>=0,'ZIP central directory is missing')
  let cursor=buffer.readUInt32LE(end+16)
  const count=buffer.readUInt16LE(end+10),files=new Map()
  for(let index=0;index<count;index++) {
    assert(buffer.readUInt32LE(cursor)===0x02014b50,'invalid ZIP directory entry')
    const method=buffer.readUInt16LE(cursor+10),size=buffer.readUInt32LE(cursor+20)
    const names=buffer.readUInt16LE(cursor+28),extra=buffer.readUInt16LE(cursor+30),comment=buffer.readUInt16LE(cursor+32)
    const offset=buffer.readUInt32LE(cursor+42),name=buffer.subarray(cursor+46,cursor+46+names).toString('utf8')
    const dataOffset=offset+30+buffer.readUInt16LE(offset+26)+buffer.readUInt16LE(offset+28)
    const compressed=buffer.subarray(dataOffset,dataOffset+size)
    assert(method===0||method===8,'unsupported ZIP compression')
    files.set(name,method===8?inflateRawSync(compressed):compressed)
    cursor+=46+names+extra+comment
  }
  const manifest=files.get('MANIFEST.sha256')?.toString('utf8');assert(manifest,'missing checksum manifest')
  let checked=0
  for(const line of manifest.split('\n')) {
    const match=line.match(/^([0-9a-f]{64})  (.+?)  \((\d+) bytes\)$/);if(!match)continue
    const data=files.get(match[2]);assert(data&&data.length===Number(match[3]),'manifest file or size mismatch')
    assert(createHash('sha256').update(data).digest('hex')===match[1],'evidence file checksum mismatch');checked++
  }
  assert(checked===files.size-1,'manifest did not cover every evidence file')
  return checked
}

async function runProdDrill() {
  console.log(`\n[E2E] === Part 1: Strict Production API & Security Drill (${API_BASE}) ===`)

  // 1. Healthz & Readyz
  const hz = await apiReq('/healthz')
  assert(hz.status === 200, `/healthz expected 200, got ${hz.status}`)
  const rz = await apiReq('/readyz')
  assert(rz.status === 200 && rz.json?.ready === true && rz.json?.db === 'ok', `/readyz failed: ${rz.status} ${rz.text}`)
  console.log('  [PASS] GET /healthz & GET /readyz (PG ping ready=true) -> 200')

  // 2. Unauthenticated governance overview must be 401 when DEMO_NO_AUTH=false
  const unauth = await apiReq('/api/v1/governance/overview')
  assert(unauth.status === 401, `unauthenticated /api/v1/governance/overview expected 401, got ${unauth.status}`)
  console.log('  [PASS] Unauthenticated API blocked -> 401 (DEMO_NO_AUTH=false enforced)')

  // 3. /metrics token protection
  if (METRICS_TOKEN) {
    const mUnauth = await apiReq('/metrics')
    assert(mUnauth.status === 401 || mUnauth.status === 403, `/metrics without token expected 401/403, got ${mUnauth.status}`)
    const mAuth = await apiReq('/metrics', {}, METRICS_TOKEN)
    assert(mAuth.status === 200, `/metrics with token expected 200, got ${mAuth.status}`)
    assert(mAuth.text.includes('siteward_http_requests_total'), '/metrics missing siteward_http_requests_total')
    console.log('  [PASS] /metrics rejects unauthenticated (401) & serves Prometheus format with Bearer token (200)')
  }

  // 4. Login with bootstrapped admin (issues HttpOnly dcim_token cookie)
  assert(ADMIN_PASS.length > 0, 'ADMIN_PASS must be provided')
  const login = await apiReq('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: ADMIN_USER, password: ADMIN_PASS }),
  })
  const setCookie = login.headers.get('set-cookie') || ''
  const m = setCookie.match(/dcim_token=([^;]+)/)
  assert(login.status === 200 && m && m[1], `login failed or missing dcim_token cookie: HTTP ${login.status} ${login.text}`)
  const authCookie = `Cookie: dcim_token=${m[1]}`
  console.log(`  [PASS] POST /api/v1/auth/login (${ADMIN_USER}) -> 200 HttpOnly dcim_token cookie issued`)

  // 5. Verify auth/me + pure-governance mode
  const me = await apiReq('/api/v1/auth/me', {}, authCookie)
  assert(me.status === 200 && me.json?.user?.username === ADMIN_USER, `auth/me failed: ${me.status}`)
  assert(me.json?.demo_no_auth === false, `expected demo_no_auth=false, got ${me.json?.demo_no_auth}`)
  console.log(`  [PASS] GET /api/v1/auth/me -> demo_no_auth=false, telemetry_enabled=${me.json?.telemetry_enabled}`)

  // 6. Verify multi-channel webhook config persistence + SSRF or live delivery
  if (MOCK_WEBHOOK_URL) {
    const saveRes = await apiReq(
      '/api/v1/system/alert-config',
      {
        method: 'PUT',
        body: JSON.stringify({
          dingtalk_webhook: `${MOCK_WEBHOOK_URL}/dingtalk`,
          dingtalk_enabled: true,
          wecom_webhook: `${MOCK_WEBHOOK_URL}/wecom`,
          wecom_enabled: true,
          feishu_webhook: `${MOCK_WEBHOOK_URL}/feishu`,
          feishu_enabled: true,
          throttle_minutes: 15,
          notify_on_recover: true,
        }),
      },
      authCookie,
    )
    assert(saveRes.status === 200, `save alert-config failed: ${saveRes.status} ${saveRes.text}`)

    const cfgRes = await apiReq('/api/v1/system/alert-config', {}, authCookie)
    assert(
      cfgRes.status === 200 &&
        cfgRes.json?.wecom_enabled === true &&
        cfgRes.json?.feishu_enabled === true &&
        cfgRes.json?.dingtalk_enabled === true,
      `alert-config roundtrip mismatch: ${cfgRes.text}`,
    )
    console.log('  [PASS] Multi-channel alert-config (DingTalk + WeCom + Feishu) persisted cleanly (migration 012)')

    const testPush = await apiReq(
      '/api/v1/system/alert-config/test',
      { method: 'POST', body: JSON.stringify({ channel: 'all' }) },
      authCookie,
    )
    if (EXPECT_SSRF_BLOCK) {
      assert(testPush.status === 400, `SSRF guard expected 400 for 127.0.0.1 webhook, got ${testPush.status}`)
      console.log('  [PASS] SSRF guard blocked private/loopback webhook when ALLOW_PRIVATE_WEBHOOKS=false')
    } else {
      assert(
        testPush.status === 200 && testPush.json?.report?.total_sent === 3,
        `multi-channel test push expected 3 sent, got HTTP ${testPush.status} ${testPush.text}`,
      )
      console.log('  [PASS] Multi-channel webhook test push delivered to all 3 channels (DingTalk/WeCom/Feishu)')
    }
  }

  return authCookie
}

async function runClosureFlow(token) {
  console.log('\n[E2E] === Part 2: Core Governance Closure Flow (Inspect -> Rectify -> Verify -> Snapshot -> PDF) ===')

  if (process.env.FRESH === 'true') {
    for (const endpoint of ['/api/v1/racks','/api/v1/devices','/api/v1/governance/inspections','/api/v1/governance/rectifications','/api/v1/governance/incidents','/api/v1/governance/vendors','/api/v1/governance/circuits']) {
      const response=await apiReq(endpoint,{},token)
      assert(response.status===200 && (response.json?.items===null || (Array.isArray(response.json?.items) && response.json.items.length===0)), `fresh database contains business data or invalid list response at ${endpoint}`)
    }
  }
  const locs = await apiReq('/api/v1/locations/tree', {}, token)
  assert(locs.status === 200, `locations/tree failed: ${locs.status}`)
  if (process.env.FRESH === 'true') assert((locs.json?.rooms ?? []).length === 0, 'fresh database contains business rooms')
  let roomId = Array.isArray(locs.json?.rooms) && locs.json.rooms.length > 0 ? locs.json.rooms[0].id : ''
  if (!roomId) {
    const createLoc = await apiReq(
      '/api/v1/locations',
      {
        method: 'POST',
        body: JSON.stringify({
          type: 'room',
          name: 'E2E 生产验证机房',
          code: 'E2E-ROOM-01',
          city: '上海',
          address: '张江研发中心 3F',
          tier: 'T3',
          owner_name: '运维负责人',
        }),
      },
      token,
    )
    assert(createLoc.status === 201 && createLoc.json?.id, `bootstrap location failed: ${createLoc.status} ${createLoc.text}`)
    roomId = createLoc.json.id
    console.log(`  [PASS] Bootstrapped room on empty production DB (${roomId})`)
  }

  const templates = await apiReq('/api/v1/governance/checklists', {}, token)
  if (process.env.FRESH === 'true') assert((templates.json?.items ?? []).length === 0, 'fresh database contains checklist templates')
  assert(templates.status === 200, `list checklists failed: ${templates.status}`)
  let tplId = Array.isArray(templates.json?.items) && templates.json.items.length > 0 ? templates.json.items[0].id : ''
  if (!tplId) {
    // Test empty-DB starter pack one-click idempotent import
    const imp1 = await apiReq('/api/v1/governance/checklists/import-builtin', { method: 'POST' }, token)
    assert(
      imp1.status === 200 && imp1.json?.inserted_count === 4 && Array.isArray(imp1.json?.items) && imp1.json.items.length === 4,
      `import-builtin first call failed: ${imp1.status} ${imp1.text}`,
    )
    const imp2 = await apiReq('/api/v1/governance/checklists/import-builtin', { method: 'POST' }, token)
    assert(
      imp2.status === 200 && imp2.json?.inserted_count === 0 && imp2.json?.skipped_count === 4,
      `import-builtin idempotency failed: ${imp2.status} ${imp2.text}`,
    )
    tplId = imp1.json.items[0].id
    console.log(`  [PASS] Empty-DB one-click builtin checklist pack imported (4 templates, idempotent)`)
  }

  if (process.env.FRESH === 'true') {
    const base = '/api/v1/governance'
    const sheet = await apiReq(base + '/inspections', {
      method: 'POST', body: JSON.stringify({ location_id: roomId, template_id: tplId, inspection_type: 'acceptance' }),
    }, token)
    assert(sheet.status === 201 && sheet.json?.id, 'failed to create an all-NA inspection')
    const path = base + '/inspections/' + sheet.json.id
    const detail = await apiReq(path, {}, token)
    assert(detail.json?.items?.length > 0, 'missing checks for the NA inspection')
    for (const item of detail.json.items) {
      const update = await apiReq(path + '/items/' + item.id, {
        method: 'PATCH', body: JSON.stringify({ result: 'na', notes: '测试范围不适用' }),
      }, token)
      assert(update.status === 200, 'could not mark inspection item not applicable')
    }
    const closed = await apiReq(path + '/complete', { method: 'POST', body: '{}' }, token)
    assert(closed.status === 200 && closed.json?.score_pct === null && closed.json?.applicable_count === 0 &&
      closed.json?.score_status === 'no_sample' && closed.json?.auto_rectifications === 0, 'empty sample received a score')
    const archived = await apiReq(path, {}, token)
    assert(archived.json?.status === 'completed' && archived.json?.score_pct == null, 'empty sample score returned on readback')
    const analytics = await apiReq(base + '/analytics?days=7', {}, token)
    assert(analytics.json?.trend?.length > 0 && analytics.json.trend.every((pt) => pt.sample_count === 0 && pt.compliance_pct === null)
      && analytics.json.compliance_spark.every((value) => value === null), 'empty compliance buckets are not gaps')
    const overview = await apiReq(base + '/overview', {}, token)
    assert(overview.json?.rolling_coverage_pct === 0, 'all-NA sheet must not count toward coverage')
    console.log('  [PASS] Empty inspection archived without a score, trend value or coverage credit')
  }

  // 1. Create inspection
  const insCreate = await apiReq(
    '/api/v1/governance/inspections',
    { method: 'POST', body: JSON.stringify({ location_id: roomId, template_id: tplId, inspection_type: 'spot_check' }) },
    token,
  )
  assert(insCreate.status === 201 && insCreate.json?.id, `create inspection failed: ${insCreate.status} ${insCreate.text}`)
  const insId = insCreate.json.id

  // 2. Load inspection detail & mark first item fail (with photo evidence) and pass remaining required items
  const insDetail = await apiReq(`/api/v1/governance/inspections/${insId}`, {}, token)
  assert(insDetail.status === 200 && Array.isArray(insDetail.json?.items) && insDetail.json.items.length > 0, 'inspection has no items')
  const uploadEvidence = async (entityId, entityType) => {
    const photo = Buffer.from('89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000b49444154789c636000020000050001a5f645400000000049454e44ae426082', 'hex')
    const form = new FormData()
    form.append('file', new Blob([photo], { type: 'image/png' }), 'fixture.png')
    form.append('location_id', roomId); form.append('entity_type', entityType); form.append('entity_id', entityId)
    const headers = token.startsWith('Cookie:') ? { Cookie: token.slice(7).trim() } : { Authorization: `Bearer ${token}` }
    const response = await fetch(`${API_BASE}/api/v1/governance/attachments`, { method: 'POST', headers, body: form })
    const body = await response.json()
    assert(response.status === 201 && body.url, `evidence upload failed: ${response.status}`)
    const downloaded = await fetch(`${API_BASE}${body.url}`, { headers })
    assert(downloaded.status === 200 && Buffer.from(await downloaded.arrayBuffer()).equals(photo), 'evidence readback differs')
    return body.url
  }
  const samplePhoto = [await uploadEvidence(insId, 'inspection')]
  for (let idx = 0; idx < insDetail.json.items.length; idx++) {
    const it = insDetail.json.items[idx]
    const isFirst = idx === 0
    const itemPatch = await apiReq(
      `/api/v1/governance/inspections/${insId}/items/${it.id}`,
      {
        method: 'PATCH',
        body: JSON.stringify({
          result: isFirst ? 'fail' : 'pass',
          notes: isFirst ? 'E2E 回归模拟缺陷：弱电间门禁告警异常' : 'E2E 正常核验',
          photo_urls: isFirst || it.require_photo ? samplePhoto : [],
        }),
      },
      token,
    )
    assert(itemPatch.status === 200, `patch inspection item ${idx} failed: ${itemPatch.status} ${itemPatch.text}`)
  }

  // 3. Complete inspection -> should auto-spawn >= 1 rectification
  const insComplete = await apiReq(
    `/api/v1/governance/inspections/${insId}/complete`,
    { method: 'POST', body: JSON.stringify({ summary: 'E2E 自动闭环回归巡检完成' }) },
    token,
  )
  assert(
    insComplete.status === 200 && Number(insComplete.json?.auto_rectifications) >= 1,
    `complete inspection failed: ${insComplete.status} ${insComplete.text}`,
  )
  console.log(`  [PASS] Inspection created, defect recorded & completed (auto_rectifications=${insComplete.json.auto_rectifications})`)

  // 4. Find spawned rectification & execute Start -> Submit -> Verify Close
  const rects = await apiReq(`/api/v1/governance/rectifications?location_id=${encodeURIComponent(roomId)}`, {}, token)
  const spawned = (rects.json?.items || []).find((r) => r.inspection_id === insId)
  assert(spawned, 'spawned rectification not found')

  const startRes = await apiReq(
    `/api/v1/governance/rectifications/${spawned.id}/start`,
    { method: 'POST', body: JSON.stringify({ notes: 'E2E 接单整改' }) },
    token,
  )
  assert(startRes.status === 200, `start rectification failed: ${startRes.status} ${startRes.text}`)

  const submitRes = await apiReq(
    `/api/v1/governance/rectifications/${spawned.id}/submit`,
    { method: 'POST', body: JSON.stringify({ fix_notes: 'E2E 已完成门禁整改', fix_evidence_urls: [await uploadEvidence(spawned.id, 'rectification')] }) },
    token,
  )
  assert(submitRes.status === 200, `submit rectification failed: ${submitRes.status} ${submitRes.text}`)

  const submittedDetail = await apiReq('/api/v1/governance/rectifications', {}, token)
  const submittedRecord = submittedDetail.json?.items?.find((item) => item.id === spawned.id)
  assert(submittedRecord?.fix_notes === 'E2E 已完成门禁整改' && submittedRecord?.fix_evidence_urls?.length === 1, 'rectification evidence or notes were not persisted')

  // Verify segregation-of-duties compliance: same submitter must be blocked (400)
  const selfVerify = await apiReq(
    `/api/v1/governance/rectifications/${spawned.id}/verify`,
    { method: 'POST', body: JSON.stringify({ decision: 'verified', verify_notes: 'self-verify should fail' }) },
    token,
  )
  assert(selfVerify.status === 400, `four-eyes segregation expected 400 for self-verify, got ${selfVerify.status}`)

  // Create/login second reviewer to verify close (four-eyes compliance)
  await apiReq(
    '/api/v1/system/users',
    {
      method: 'POST',
      body: JSON.stringify({
        username: 'e2e_reviewer',
        password: 'Reviewer#Password2026',
        display_name: 'E2E 复核官',
        role: 'admin',
      }),
    },
    token,
  )
  const revLogin = await apiReq('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: 'e2e_reviewer', password: 'Reviewer#Password2026' }),
  })
  const revMatch = (revLogin.headers.get('set-cookie') || '').match(/dcim_token=([^;]+)/)
  assert(revLogin.status === 200 && revMatch && revMatch[1], 'reviewer login failed')
  const revCookie = `Cookie: dcim_token=${revMatch[1]}`

  const verifyRes = await apiReq(
    `/api/v1/governance/rectifications/${spawned.id}/verify`,
    { method: 'POST', body: JSON.stringify({ decision: 'verified', verify_notes: 'E2E 复核通过关闭' }) },
    revCookie,
  )
  assert(verifyRes.status === 200, `verify rectification failed: ${verifyRes.status} ${verifyRes.text}`)
  console.log(`  [PASS] Rectification ${spawned.code}: four-eyes blocked self-verify & reviewer closed ticket`)

  // 5. Create read-only snapshot & fetch publicly WITHOUT auth
  const snapCreate = await apiReq(
    '/api/v1/governance/snapshots',
    { method: 'POST', body: JSON.stringify({ title: 'E2E 只读审计快照', window_days: 30, expires_hours: 24 }) },
    token,
  )
  assert(snapCreate.status === 201 && snapCreate.json?.share_token, `create snapshot failed: ${snapCreate.status} ${snapCreate.text}`)
  const shareToken = snapCreate.json.share_token

  const pubSnap = await apiReq(`/api/v1/public/snapshots/${encodeURIComponent(shareToken)}`)
  assert(pubSnap.status === 200 && pubSnap.json?.title === 'E2E 只读审计快照', `public snapshot fetch failed: ${pubSnap.status}`)
  console.log(`  [PASS] Public read-only snapshot accessible without auth (token=${shareToken.slice(0, 8)}...)`)

  // 6. Export monthly report print/PDF HTML
  const pdfRes = await apiReq('/api/v1/governance/reports/monthly?format=pdf&autoprint=0', {}, token)
  assert(
    pdfRes.status === 200 && pdfRes.text.toLowerCase().includes('<!doctype html>') && pdfRes.text.includes('@page'),
    `monthly report PDF HTML export failed (status=${pdfRes.status}, len=${pdfRes.text.length})`,
  )
  console.log('  [PASS] Monthly report A4 PDF print HTML exported')

  // 7. Enterprise Governance Checks: Notification Deliveries, SSO secret masking, Backup Health & Export
  const deliveries = await apiReq('/api/v1/system/notification-deliveries', {}, token)
  assert(deliveries.status === 200 && Array.isArray(deliveries.json?.items), `notification-deliveries failed: ${deliveries.status}`)
  console.log(`  [PASS] Notification delivery audit log operational (count=${deliveries.json.items.length})`)

  const pubSSO = await apiReq('/api/v1/auth/sso/providers')
  assert(pubSSO.status === 200 && Array.isArray(pubSSO.json?.items), `public SSO providers failed: ${pubSSO.status}`)
  const saveSSO = await apiReq(
    '/api/v1/system/sso-providers/oidc',
    {
      method: 'PUT',
      body: JSON.stringify({
        label: 'E2E OIDC SSO',
        enabled: false,
        issuer_url: 'https://idp.example.com',
        authorize_url: 'https://idp.example.com/oauth/authorize',
        token_url: 'https://idp.example.com/oauth/token',
        userinfo_url: 'https://idp.example.com/oauth/userinfo',
        client_id: 'siteward-e2e',
        client_secret: 'super-secret-value-never-leak',
        redirect_uri: 'https://siteward.example.com/api/v1/auth/sso/callback?provider=oidc',
        scopes: 'openid profile email',
        default_role: 'viewer',
        auto_provision: false,
      }),
    },
    token,
  )
  assert(saveSSO.status === 200, `save SSO provider failed: ${saveSSO.status}`)
  const adminSSO = await apiReq('/api/v1/system/sso-providers', {}, token)
  const oidcRow = (adminSSO.json?.items || []).find((p) => p.provider === 'oidc')
  assert(oidcRow && oidcRow.client_secret === '***', `expected masked SSO client_secret '***', got ${oidcRow?.client_secret}`)
  console.log('  [PASS] Enterprise SSO CRUD works & client_secret strictly masked on read')

  const bkZip = await fetch(`${API_BASE}/api/v1/system/backup/export.zip`, {
    headers: token.startsWith('Cookie:') ? { Cookie: token.slice('Cookie:'.length).trim() } : { Authorization: `Bearer ${token}` },
  })
  assert(bkZip.status === 200, `backup export.zip failed: ${bkZip.status}`)
  const bkZipBuf = Buffer.from(await bkZip.arrayBuffer())
  const bkHealth = await apiReq('/api/v1/system/backup/health', {}, token)
  assert(bkHealth.status === 200 && bkHealth.json?.status === 'healthy', `backup health expected healthy after export, got ${bkHealth.text}`)

  // Non-destructive backup restore drill verification
  const drillRes = await fetch(`${API_BASE}/api/v1/system/backup/verify`, {
    method: 'POST',
    headers: {
      ...(token.startsWith('Cookie:') ? { Cookie: token.slice('Cookie:'.length).trim() } : { Authorization: `Bearer ${token}` }),
      'Content-Type': 'application/octet-stream',
    },
    body: bkZipBuf,
  })
  const drillJson = await drillRes.json()
  assert(drillRes.status === 200 && drillJson?.verified === true, `backup restore drill failed: ${drillRes.status} ${JSON.stringify(drillJson)}`)
  console.log(`  [PASS] Backup export ZIP, restore drill (verified=${drillJson.verified}) & freshness health (${bkHealth.json.status})`)

  // 7b. OpenAPI 3.1 spec, security headers, conditional ETag 304, & Audit Log filter/CSV export
  const openapiRes = await apiReq('/api/v1/openapi.json', {}, token)
  assert(openapiRes.status === 200 && openapiRes.json?.openapi === '3.1.0', `openapi.json failed: ${openapiRes.status}`)
  assert(openapiRes.headers.get('x-content-type-options') === 'nosniff', 'missing X-Content-Type-Options: nosniff')
  assert(openapiRes.headers.get('x-frame-options') === 'SAMEORIGIN', 'missing X-Frame-Options: SAMEORIGIN')

  const prof1 = await apiReq('/api/v1/profiles', {}, token)
  const profETag = prof1.headers.get('etag')
  assert(prof1.status === 200 && profETag, `expected ETag on /api/v1/profiles, got status=${prof1.status} etag=${profETag}`)
  const prof2 = await apiReq('/api/v1/profiles', { headers: { 'If-None-Match': profETag } }, token)
  assert(prof2.status === 304, `expected 304 Not Modified on conditional /api/v1/profiles, got ${prof2.status}`)

  const auditList = await apiReq('/api/v1/system/audit-logs?limit=20', {}, token)
  assert(auditList.status === 200 && Array.isArray(auditList.json?.items), `audit-logs filter failed: ${auditList.status}`)
  const auditCsv = await fetch(`${API_BASE}/api/v1/system/audit-logs/export.csv?limit=50`, {
    headers: token.startsWith('Cookie:') ? { Cookie: token.slice('Cookie:'.length).trim() } : { Authorization: `Bearer ${token}` },
  })
  const auditCsvText = await auditCsv.text()
  assert(auditCsv.status === 200 && auditCsvText.includes('occurred_at,actor,action'), `audit-logs CSV export failed: ${auditCsv.status}`)

  // 7b2. Rectifications, Circuits & Devices formula-safe CSV exports
  const cookieHeader = token.startsWith('Cookie:') ? { Cookie: token.slice('Cookie:'.length).trim() } : { Authorization: `Bearer ${token}` }
  for (const [ep, expectCol] of [
    ['/api/v1/governance/rectifications/export.csv', '工单编号'],
    ['/api/v1/governance/circuits/export.csv', '电路编号'],
    ['/api/v1/devices/export.csv', '设备名称'],
  ]) {
    const csvRes = await fetch(`${API_BASE}${ep}`, { headers: cookieHeader })
    const csvBody = await csvRes.text()
    assert(csvRes.status === 200 && csvBody.includes(expectCol), `${ep} failed: HTTP ${csvRes.status}`)
  }
  console.log('  [PASS] Rectifications / Circuits / Devices formula-safe UTF-8 CSV exports -> 200')

  // 7b3. Server-side JWT logout revocation & immediate re-login within same second
  const revLogin1 = await apiReq('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: ADMIN_USER, password: ADMIN_PASS }),
  })
  const revM1 = (revLogin1.headers.get('set-cookie') || '').match(/dcim_token=([^;]+)/)
  assert(revLogin1.status === 200 && revM1 && revM1[1], 'revocation test login1 failed')
  const revCookie1 = `Cookie: dcim_token=${revM1[1]}`
  const revLogout = await apiReq('/api/v1/auth/logout', { method: 'POST' }, revCookie1)
  assert(revLogout.status === 200, `logout failed: ${revLogout.status}`)
  const revAfter = await apiReq('/api/v1/auth/me', {}, revCookie1)
  assert(revAfter.status === 401, `expected 401 replaying logged-out JWT, got ${revAfter.status}`)
  // Re-login immediately within the same second to verify millisecond IssuedAtMs succeeds & refresh token for step 9
  await new Promise((r) => setTimeout(r, 15))
  const revLogin2 = await apiReq('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: ADMIN_USER, password: ADMIN_PASS }),
  })
  const revM2 = (revLogin2.headers.get('set-cookie') || '').match(/dcim_token=([^;]+)/)
  assert(revLogin2.status === 200 && revM2 && revM2[1], 'immediate re-login after logout failed')
  token = `Cookie: dcim_token=${revM2[1]}`
  const revMe2 = await apiReq('/api/v1/auth/me', {}, token)
  assert(revMe2.status === 200, `expected 200 with fresh JWT right after logout, got ${revMe2.status}`)
  console.log('  [PASS] Server-side JWT revocation: logged-out cookie -> 401 & immediate re-login -> 200')

  // 7b4. CSRF Origin guard: cross-origin state-changing request with ambient cookie -> 403
  const csrfRes = await apiReq(
    '/api/v1/system/api-tokens',
    {
      method: 'POST',
      headers: { Origin: 'https://evil.example.com' },
      body: JSON.stringify({ name: 'Should Block', role: 'viewer' }),
    },
    token,
  )
  assert(csrfRes.status === 403, `expected 403 for cross-origin cookie POST, got ${csrfRes.status}`)
  console.log('  [PASS] CSRF Origin guard blocked cross-origin cookie POST -> 403')

  // 7b5. Admin force-revoke sessions on e2e_reviewer -> reviewer session immediately returns 401
  const usersList = await apiReq('/api/v1/system/users', {}, token)
  const reviewerUser = (usersList.json?.items || []).find((u) => u.username === 'e2e_reviewer')
  assert(reviewerUser && reviewerUser.id, 'e2e_reviewer not found in /api/v1/system/users')
  const revSessionBefore = await apiReq('/api/v1/auth/me', {}, revCookie)
  assert(revSessionBefore.status === 200, `expected reviewer session active before revoke, got ${revSessionBefore.status}`)
  const forceRevoke = await apiReq(`/api/v1/system/users/${reviewerUser.id}/revoke-sessions`, { method: 'POST' }, token)
  assert(forceRevoke.status === 200 && forceRevoke.json?.status === 'revoked', `force revoke failed: ${forceRevoke.status} ${forceRevoke.text}`)
  const revSessionAfter = await apiReq('/api/v1/auth/me', {}, revCookie)
  assert(revSessionAfter.status === 401, `expected 401 for force-revoked reviewer session, got ${revSessionAfter.status}`)
  console.log('  [PASS] Admin force-revoke sessions invalidated e2e_reviewer JWT immediately -> 401')

  // 7b6. Device CSV import template + dry-run U-slot conflict check + batch apply
  const refreshedCookieHeader = token.startsWith('Cookie:')
    ? { Cookie: token.slice('Cookie:'.length).trim() }
    : { Authorization: `Bearer ${token}` }
  const tplCsvRes = await fetch(`${API_BASE}/api/v1/devices/import-template.csv`, { headers: refreshedCookieHeader })
  const tplCsvText = await tplCsvRes.text()
  assert(tplCsvRes.status === 200 && tplCsvText.includes('name,room_code,rack_code'), `import template failed: ${tplCsvRes.status}`)

  // Ensure a rack exists in roomId for batch CSV import test
  const existingRacks = await apiReq(`/api/v1/racks?room_id=${encodeURIComponent(roomId)}`, {}, token)
  let importRackCode = existingRacks.json?.items?.[0]?.code
  if (!importRackCode) {
    const newRk = await apiReq(
      '/api/v1/racks',
      { method: 'POST', body: JSON.stringify({ room_id: roomId, code: 'E2E-R01', name: 'E2E 机柜 01', u_height: 42, rated_power_w: 6000 }) },
      token,
    )
    assert(newRk.status === 201 && newRk.json?.code, `create rack for CSV import failed: ${newRk.status} ${newRk.text}`)
    importRackCode = newRk.json.code
  }
  const importCsvBody = [
    'name,rack_code,u_position,mgmt_ip,asset_tag,status,mount_face',
    `E2E-CSV-SW-01,${importRackCode},35,10.99.0.11,E2E-AST-11,online,front`,
    `E2E-CSV-SW-DUP,${importRackCode},35,10.99.0.12,E2E-AST-12,online,front`,
  ].join('\n')
  const dryRes = await apiReq(
    '/api/v1/devices/import-csv',
    { method: 'POST', body: JSON.stringify({ csv_text: importCsvBody, default_room_id: roomId, dry_run: true }) },
    token,
  )
  assert(
    dryRes.status === 200 && dryRes.json?.dry_run === true && dryRes.json?.valid === 1 && dryRes.json?.failed === 1,
    `dry-run CSV import expected 1 valid + 1 U-overlap error, got ${dryRes.status} ${dryRes.text}`,
  )
  const applyCsvBody = [
    'name,rack_code,u_position,mgmt_ip,asset_tag,status,mount_face',
    `E2E-CSV-SW-OK,${importRackCode},36,10.99.0.16,E2E-AST-16,online,front`,
  ].join('\n')
  const applyRes = await apiReq(
    '/api/v1/devices/import-csv',
    { method: 'POST', body: JSON.stringify({ csv_text: applyCsvBody, default_room_id: roomId, dry_run: false }) },
    token,
  )
  assert(
    applyRes.status === 200 && applyRes.json?.created === 1 && applyRes.json?.failed === 0,
    `apply CSV import failed: ${applyRes.status} ${applyRes.text}`,
  )
  console.log('  [PASS] Device CSV import template, dry-run U-slot overlap detection & real batch import verified')

  // 7b7. Global RBAC search, batch rectification remind/verify, and system diagnostics + orphan attachment cleanup
  const searchRes = await apiReq('/api/v1/search?q=E2E-CSV-SW-OK&limit=5', {}, token)
  assert(
    searchRes.status === 200 && Array.isArray(searchRes.json?.devices) && searchRes.json.devices.some((d) => d.title === 'E2E-CSV-SW-OK'),
    `global search failed to find imported device: ${searchRes.status} ${searchRes.text}`,
  )
  // Create a fresh open rectification and exercise batch remind + verify_approve (expect open ticket skipped for verify_approve)
  const batchRectCreate = await apiReq(
    '/api/v1/governance/rectifications',
    {
      method: 'POST',
      body: JSON.stringify({
        location_id: roomId,
        title: 'E2E 批量催办与复核验证单',
        description: '用于验证 batch remind 与 verify_approve 状态约束',
        risk_level: 'medium',
        owner_name: '值班运维',
        due_date: '2027-01-15',
      }),
    },
    token,
  )
  assert(batchRectCreate.status === 201 && batchRectCreate.json?.id, `create batch test rect failed: ${batchRectCreate.status} ${batchRectCreate.text}`)
  const batchRectId = batchRectCreate.json.id
  const batchRemindRes = await apiReq(
    '/api/v1/governance/rectifications/batch',
    { method: 'POST', body: JSON.stringify({ ids: [batchRectId], action: 'remind', notes: 'E2E 批量催办' }) },
    token,
  )
  assert(
    batchRemindRes.status === 200 && batchRemindRes.json?.succeeded === 1 && batchRemindRes.json?.skipped === 0,
    `batch remind failed: ${batchRemindRes.status} ${batchRemindRes.text}`,
  )
  const batchVerifyOpenRes = await apiReq(
    '/api/v1/governance/rectifications/batch',
    { method: 'POST', body: JSON.stringify({ ids: [batchRectId], action: 'verify_approve', notes: 'E2E 越态复验应跳过' }) },
    token,
  )
  assert(
    batchVerifyOpenRes.status === 200 && batchVerifyOpenRes.json?.succeeded === 0 && batchVerifyOpenRes.json?.skipped === 1,
    `batch verify_approve on open ticket should skip: ${batchVerifyOpenRes.status} ${batchVerifyOpenRes.text}`,
  )
  const diagRes = await apiReq('/api/v1/system/diagnostics', {}, token)
  assert(
    diagRes.status === 200 &&
      diagRes.json?.runtime?.go_version &&
      diagRes.json?.database?.table_counts &&
      Array.isArray(diagRes.json?.security_checks) &&
      diagRes.json.security_checks.length >= 4,
    `system diagnostics failed: ${diagRes.status} ${diagRes.text}`,
  )
  const cleanupDryRes = await apiReq(
    '/api/v1/system/diagnostics/cleanup-attachments',
    { method: 'POST', body: JSON.stringify({ dry_run: true, min_age_hours: 24 }) },
    token,
  )
  assert(
    cleanupDryRes.status === 200 && cleanupDryRes.json?.dry_run === true && typeof cleanupDryRes.json?.scanned_files === 'number',
    `cleanup orphan attachments dry-run failed: ${cleanupDryRes.status} ${cleanupDryRes.text}`,
  )
  console.log('  [PASS] Global RBAC search, batch rectification remind/verify, system diagnostics & orphan dry-run verified')

  // 7b8. Capacity summary, smart placement recommendation, monthly compliance evidence bundle ZIP, and device lifecycle timeline
  const capSummaryRes = await apiReq(`/api/v1/capacity/summary?room_id=${encodeURIComponent(roomId)}`, {}, token)
  assert(
    capSummaryRes.status === 200 && capSummaryRes.json?.totals?.rack_count >= 1 && Array.isArray(capSummaryRes.json?.racks),
    `capacity summary failed: ${capSummaryRes.status} ${capSummaryRes.text}`,
  )
  const capRecRes = await apiReq(
    `/api/v1/capacity/recommend?u_height=2&power_w=500&mount_face=front&full_depth=true&room_id=${encodeURIComponent(roomId)}`,
    {},
    token,
  )
  assert(
    capRecRes.status === 200 && capRecRes.json?.matched_count >= 1 && capRecRes.json?.recommendations?.[0]?.suggested_start_u >= 1,
    `capacity recommend failed: ${capRecRes.status} ${capRecRes.text}`,
  )
  const bundleRes = await fetch(`${API_BASE}/api/v1/governance/reports/monthly/evidence-bundle.zip`, {
    headers: refreshedCookieHeader,
  })
  const bundleBuf = Buffer.from(await bundleRes.arrayBuffer())
  assert(
    bundleRes.status === 200 &&
      bundleBuf.length > 200 &&
      bundleBuf[0] === 0x50 &&
      bundleBuf[1] === 0x4b &&
      bundleBuf.includes(Buffer.from('MANIFEST.sha256')),
    `evidence bundle ZIP invalid: status=${bundleRes.status} len=${bundleBuf.length}`,
  )
  verifyEvidenceZIP(bundleBuf)
  const importedDevHit = searchRes.json.devices.find((d) => d.title === 'E2E-CSV-SW-OK')
  assert(importedDevHit && importedDevHit.id, 'imported device id missing for timeline check')
  const timelineRes = await apiReq(`/api/v1/devices/${encodeURIComponent(importedDevHit.id)}/timeline?limit=20`, {}, token)
  assert(
    timelineRes.status === 200 && timelineRes.json?.device_id === importedDevHit.id && Array.isArray(timelineRes.json?.items),
    `device timeline failed: ${timelineRes.status} ${timelineRes.text}`,
  )
  console.log('  [PASS] Capacity summary/recommend, compliance evidence-bundle ZIP (SHA-256 manifest) & device timeline verified')
  console.log('  [PASS] Global RBAC search, batch rectification remind/verify, and system diagnostics/cleanup verified')

  console.log('  [PASS] OpenAPI 3.1, security headers, conditional ETag 304, and audit log filter/CSV export verified')

  // 8. Auth brute-force account lockout verification (isolated disposable username so admin stays clean)
  let got429 = false
  let lockoutAttempt = 0
  for (let i = 1; i <= 10; i++) {
    const r = await apiReq('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username: 'ratelimit_probe_user', password: 'wrong' }),
    })
    if (r.status === 429) {
      const ra = Number(r.headers.get('retry-after') || '0')
      assert(ra >= 1 && ra <= 60, `429 invalid Retry-After header: ${r.headers.get('retry-after')}`)
      got429 = true
      lockoutAttempt = i
      break
    }
  }
  assert(got429 && lockoutAttempt <= 6, `expected account lockout HTTP 429 within 6 attempts, got got429=${got429} attempt=${lockoutAttempt}`)
  console.log(`  [PASS] Auth account lockout enforced HTTP 429 + Retry-After on attempt #${lockoutAttempt}`)

  // 9. Scoped API Token (sw_pat_) lifecycle, X-Request-ID echo & 413 body limit protection
  const reqIdProbe = await apiReq('/api/v1/profiles', { headers: { 'X-Request-ID': 'e2e-trace-001' } }, token)
  assert(
    reqIdProbe.status === 200 && reqIdProbe.headers.get('x-request-id') === 'e2e-trace-001',
    `expected X-Request-ID echo, got ${reqIdProbe.headers.get('x-request-id')}`,
  )

  const tokCreate = await apiReq(
    '/api/v1/system/api-tokens',
    { method: 'POST', body: JSON.stringify({ name: 'E2E Viewer Token', role: 'viewer', expires_in_days: 7 }) },
    token,
  )
  assert(
    tokCreate.status === 201 && tokCreate.json?.plain_token?.startsWith('sw_pat_') && tokCreate.json?.token?.id,
    `create API token failed: ${tokCreate.status} ${tokCreate.text}`,
  )
  const pat = tokCreate.json.plain_token
  const tokId = tokCreate.json.token.id

  const patRead = await apiReq('/api/v1/profiles', { headers: { 'X-API-Key': pat } })
  assert(patRead.status === 200, `X-API-Key viewer read failed: ${patRead.status}`)

  const patForbidden = await apiReq('/api/v1/system/api-tokens', { headers: { 'X-API-Key': pat } })
  assert(patForbidden.status === 403, `viewer X-API-Key should get 403 on admin endpoint, got ${patForbidden.status}`)

  const tokRevoke = await apiReq(`/api/v1/system/api-tokens/${encodeURIComponent(tokId)}`, { method: 'DELETE' }, token)
  assert(tokRevoke.status === 200, `revoke API token failed: ${tokRevoke.status}`)

  const patAfterRevoke = await apiReq('/api/v1/profiles', { headers: { 'X-API-Key': pat } })
  assert(patAfterRevoke.status === 401, `revoked X-API-Key should get 401, got ${patAfterRevoke.status}`)
  console.log('  [PASS] Scoped API Token (sw_pat_) lifecycle: create -> X-API-Key auth -> RBAC 403 -> revoke -> 401')

  const oversized = JSON.stringify({ name: 'x'.repeat(4 * 1024 * 1024 + 4096) })
  const bodyLimitRes = await apiReq('/api/v1/system/api-tokens', { method: 'POST', body: oversized }, token)
  assert(
    bodyLimitRes.status === 413 || bodyLimitRes.status === 400,
    `oversized >4MB JSON should be rejected (413/400), got ${bodyLimitRes.status}`,
  )
  console.log(`  [PASS] Oversized JSON body limit enforced (HTTP ${bodyLimitRes.status}) & X-Request-ID echo verified`)

  // 10. Device Model Hub (Wave 1/2): CRUD, clone, NetBox YAML import, export YAML & archive/delete lifecycle
  const customSlug = 'e2e-custom-edge-sw-24p'
  const createProf = await apiReq(
    '/api/v1/profiles',
    {
      method: 'POST',
      body: JSON.stringify({
        slug: customSlug,
        vendor: 'E2E-Vendor',
        model: 'Edge-SW-24P',
        category: 'switch',
        form_factor: 'rack',
        u_size: 1,
        weight_kg: 4.6,
        is_full_depth: false,
        rated_power_w: 65,
        power_inputs: 2,
        airflow: 'front_to_rear',
        port_layout: [
          { group: 'Access GE', type: 'rj45', count: 24, speed_mbps: 1000, prefix: 'GE0/0/', start: 1, rows: 2 },
          { group: 'Uplink SFP+', type: 'sfp+', count: 4, speed_mbps: 10000, prefix: 'XGE0/0/', start: 1, rows: 1 },
        ],
      }),
    },
    token,
  )
  assert(
    createProf.status === 201 && createProf.json?.id && createProf.json?.slug === customSlug,
    `create profile failed: ${createProf.status} ${createProf.text}`,
  )
  const customProfileId = createProf.json.id

  const exportProf = await fetch(`${API_BASE}/api/v1/profiles/${encodeURIComponent(customProfileId)}/export-yaml`, {
    headers: refreshedCookieHeader,
  })
  const exportYamlText = await exportProf.text()
  assert(exportProf.status === 200 && exportYamlText.includes('Edge-SW-24P'), `export profile YAML failed: ${exportProf.status}`)

  const cloneProf = await apiReq(
    `/api/v1/profiles/${encodeURIComponent(customProfileId)}/clone`,
    { method: 'POST', body: JSON.stringify({ slug: `${customSlug}-clone`, vendor: 'E2E-Vendor', model: 'Edge-SW-24P-Clone' }) },
    token,
  )
  assert(
    cloneProf.status === 201 && cloneProf.json?.id && cloneProf.json?.slug === `${customSlug}-clone`,
    `clone profile failed: ${cloneProf.status} ${cloneProf.text}`,
  )
  const cloneProfileId = cloneProf.json.id

  const netboxYaml = [
    'manufacturer: E2E-NetBox',
    'model: NB-Tower-UPS-3K',
    'slug: e2e-nb-tower-ups-3k',
    'u_height: 0',
    'weight: 32.5',
    'weight_unit: kg',
    'interfaces:',
    '  - name: mgmt0',
    '    type: 1000base-t',
    'power-ports:',
    '  - name: AC-IN',
  ].join('\n')
  const nbImport = await apiReq(
    '/api/v1/catalog/import-netbox',
    { method: 'POST', body: JSON.stringify({ yaml_text: netboxYaml, category: 'ups' }) },
    token,
  )
  assert(
    nbImport.status === 201 && nbImport.json?.profile?.id && nbImport.json?.profile?.u_size === 0,
    `netbox import failed: ${nbImport.status} ${nbImport.text}`,
  )
  const nbId = nbImport.json.profile.id

  const profDevices = await apiReq(`/api/v1/profiles/${encodeURIComponent(customProfileId)}/devices`, {}, token)
  assert(profDevices.status === 200 && Array.isArray(profDevices.json?.items), `profile devices drilldown failed: ${profDevices.status}`)

  for (const pid of [customProfileId, cloneProfileId, nbId]) {
    const del = await apiReq(`/api/v1/profiles/${encodeURIComponent(pid)}`, { method: 'DELETE' }, token)
    assert(del.status === 200, `cleanup delete profile ${pid} failed: ${del.status} ${del.text}`)
  }
  console.log('  [PASS] Device Model Hub lifecycle verified (CRUD, YAML export, clone, NetBox import, drilldown, delete)')

  // 11. Checklist multi-item draft CRUD + v1 -> v2 clone + archive + delete draft
  const customTpl = await apiReq(
    '/api/v1/governance/checklists',
    {
      method: 'POST',
      body: JSON.stringify({
        code: 'STD-E2E-MULTI',
        name: 'E2E 弱电间多条目验收模板',
        category: 'comprehensive',
        description: 'E2E automated checklist draft',
        items: [
          { key: '01', category: 'comprehensive', title: '机柜接地检测', target: '主配线柜', method: '万用表测阻', pass_criteria: '【待填 约定阻值】', require_photo: true, require_criteria: true },
          { key: '02', category: 'comprehensive', title: '理线槽标签核验', target: '桥架', method: '目视核对', pass_criteria: '清晰完整', require_photo: false },
        ],
      }),
    },
    token,
  )
  assert(customTpl.status === 201 && customTpl.json?.id && customTpl.json?.items?.length === 2, `create checklist draft failed: ${customTpl.status} ${customTpl.text}`)

  const blocked = await apiReq(`/api/v1/governance/checklists/${customTpl.json.id}/approve`, { method: 'POST' }, token)
  assert(blocked.status === 409 && customTpl.json.items[0].require_criteria, 'unfinished draft must not be published')
  console.log('  [PASS] Publication blocked while test criteria are unresolved (HTTP 409)')

  const updTpl = await apiReq(
    `/api/v1/governance/checklists/${customTpl.json.id}`,
    {
      method: 'PATCH',
      body: JSON.stringify({
        code: 'STD-E2E-MULTI',
        name: 'E2E 弱电间多条目验收模板（修订）',
        category: 'comprehensive',
        description: 'Updated draft',
        items: [
          { key: '01', category: 'comprehensive', title: '机柜接地检测', target: '主配线柜', method: '万用表测阻', pass_criteria: '<1Ω', require_photo: true, require_criteria: true },
          { key: '02', category: 'comprehensive', title: '理线槽标签核验', target: '桥架', method: '目视核对', pass_criteria: '清晰完整', require_photo: false },
          { key: '03', category: 'comprehensive', title: '空调回风温度', target: '精密空调', method: '温湿度计', pass_criteria: '20-25℃', require_photo: true, metric_unit: '℃' },
        ],
      }),
    },
    token,
  )
  assert(updTpl.status === 200 && updTpl.json?.items?.length === 3, `update checklist draft failed: ${updTpl.status} ${updTpl.text}`)

  const appTpl = await apiReq(`/api/v1/governance/checklists/${customTpl.json.id}/approve`, { method: 'POST' }, token)
  assert(appTpl.status === 200, `approve checklist failed: ${appTpl.status}`)

  const clonedV2 = await apiReq(
    `/api/v1/governance/checklists/${customTpl.json.id}/clone`,
    { method: 'POST', body: JSON.stringify({ mode: 'new_version' }) },
    token,
  )
  assert(clonedV2.status === 201 && clonedV2.json?.version === 2 && clonedV2.json?.status === 'draft', `clone checklist v2 failed: ${clonedV2.status} ${clonedV2.text}`)

  const delV2 = await apiReq(`/api/v1/governance/checklists/${clonedV2.json.id}`, { method: 'DELETE' }, token)
  assert(delV2.status === 200, `delete checklist v2 draft failed: ${delV2.status}`)

  const archV1 = await apiReq(
    `/api/v1/governance/checklists/${customTpl.json.id}/archive`,
    { method: 'POST', body: JSON.stringify({ archived: true }) },
    token,
  )
  assert(archV1.status === 200 && archV1.json?.status === 'archived', `archive checklist v1 failed: ${archV1.status}`)
  console.log('  [PASS] Checklist multi-item draft CRUD, v1->v2 clone, archive & delete draft verified')

  // 12. Field QR Check-in (Rack + Device) & Multi-hop Link Trace
  const roomView = await apiReq(`/api/v1/views/room/${encodeURIComponent(roomId)}`, {}, token)
  assert(roomView.status === 200, `room view failed: ${roomView.status}`)
  const firstRack = (roomView.json?.racks || [])[0]
  let sampleDevice = firstRack?.devices?.[0] || (roomView.json?.unracked || [])[0]
  if (firstRack?.id) {
    const rCi = await apiReq(
      `/api/v1/racks/${encodeURIComponent(firstRack.id)}/check-in`,
      { method: 'POST', body: JSON.stringify({ condition: 'ok', note: 'E2E 机柜扫码盘点核验', source: 'qr_scan' }) },
      token,
    )
    assert(rCi.status === 201 && rCi.json?.condition === 'ok', `rack check-in failed: ${rCi.status} ${rCi.text}`)
    const rCis = await apiReq(`/api/v1/racks/${encodeURIComponent(firstRack.id)}/check-ins?limit=5`, {}, token)
    assert(rCis.status === 200 && Array.isArray(rCis.json?.items) && rCis.json.items.length >= 1, `list rack check-ins failed: ${rCis.status}`)
  }
  if (sampleDevice?.id) {
    const dCi = await apiReq(
      `/api/v1/devices/${encodeURIComponent(sampleDevice.id)}/check-in`,
      { method: 'POST', body: JSON.stringify({ condition: 'ok', note: 'E2E 设备扫码盘点在位', source: 'qr_scan' }) },
      token,
    )
    assert(dCi.status === 201 && dCi.json?.kind === 'checkin', `device check-in failed: ${dCi.status} ${dCi.text}`)
    const dTl = await apiReq(`/api/v1/devices/${encodeURIComponent(sampleDevice.id)}/timeline?limit=15`, {}, token)
    assert(
      dTl.status === 200 && (dTl.json?.items || []).some((e) => e.kind === 'checkin'),
      `device timeline missing checkin event: ${dTl.status}`,
    )

    const devView = await apiReq(`/api/v1/views/device/${encodeURIComponent(sampleDevice.id)}`, {}, token)
    const sampleIf = (devView.json?.interfaces || [])[0]
    if (sampleIf?.id) {
      const traceRes = await apiReq(`/api/v1/interfaces/${encodeURIComponent(sampleIf.id)}/trace`, {}, token)
      assert(
        traceRes.status === 200 && traceRes.json?.origin_interface_id === sampleIf.id && Array.isArray(traceRes.json?.hops) && traceRes.json.hops.length >= 1,
        `interface trace failed: ${traceRes.status} ${traceRes.text}`,
      )
    }
  }
  console.log('  [PASS] QR field check-in (rack & device timeline) & multi-hop interface link trace verified')

  return { shareToken }
}

function findChromeBinary() {
  const candidates = [
    process.env.CHROME_BIN,
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
  ].filter(Boolean)
  return candidates.find((p) => existsSync(p)) || candidates[0]
}

async function runBrowserE2E(shareToken, offlineInspectionId) {
  console.log(`\n[E2E] === Part 3: Real Headless Chrome UI E2E Regression (${WEB_BASE}) ===`)
  const chromeBin = findChromeBinary()
  const userDataDir = mkdtempSync(join(tmpdir(), 'siteward-chrome-e2e-'))
  let debugOrigin = ''
  let browserSocket

  const chrome = spawn(
    chromeBin,
    [
      '--headless=new',
      '--no-sandbox',
      '--disable-gpu',
      '--window-size=1440,900',
      // Avoid macOS keychain prompts in an isolated test HOME.
      ...(process.platform === 'darwin' ? ['--password-store=basic', '--use-mock-keychain'] : []),
      '--remote-debugging-port=0',
      `--user-data-dir=${userDataDir}`,
      'about:blank',
    ],
    { stdio: ['ignore', 'ignore', 'pipe'] },
  )
  // Discover this process's endpoint, never another session's fixed port.
  let startupOutput = ''
  let startupError
  chrome.on('error', (error) => { startupError = error })
  chrome.stderr.on('data', (chunk) => {
    startupOutput = (startupOutput + String(chunk)).slice(-8192)
    const endpoint = startupOutput.match(/DevTools listening on (ws:\/\/[^\s]+)/)?.[1]
    if (endpoint) debugOrigin = new URL(endpoint).origin.replace('ws:', 'http:')
  })

  const cleanup = () => {
    browserSocket?.close()
    try {
      chrome.kill('SIGTERM')
    } catch {
      // ignore
    }
    try {
      rmSync(userDataDir, { recursive: true, force: true })
    } catch {
      // ignore
    }
  }

  try {
    // Wait for CDP endpoint
    let wsUrl = ''
    for (let i = 0; i < 40; i++) {
      if (startupError) throw startupError
      assert(chrome.exitCode === null, 'Headless Chrome exited before its CDP endpoint became ready')
      try {
        if (!debugOrigin) throw new Error('Waiting for owned Chrome endpoint')
        const res = await fetch(`${debugOrigin}/json`, { signal: AbortSignal.timeout(2000) })
        const tabs = await res.json()
        const pageTab = tabs.find((t) => t.type === 'page' && t.webSocketDebuggerUrl)
        if (pageTab) {
          wsUrl = pageTab.webSocketDebuggerUrl
          break
        }
      } catch {
        // retry
      }
      await new Promise((r) => setTimeout(r, 200))
    }
    assert(wsUrl, 'Failed to connect to headless Chrome CDP')

    const ws = new WebSocket(wsUrl)
    browserSocket = ws
    await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error('CDP connection timeout')), 10000)
      ws.addEventListener('open', () => { clearTimeout(timer); resolve() }, { once: true })
      ws.addEventListener('error', () => { clearTimeout(timer); reject(new Error('CDP connection failed')) }, { once: true })
    })

    let seq = 1
    const pending = new Map()
    const consoleErrors = []
    const pageErrors = []

    ws.addEventListener('message', (evt) => {
      const msg = JSON.parse(String(evt.data))
      if (msg.id && pending.has(msg.id)) {
        const { resolve, reject } = pending.get(msg.id)
        pending.delete(msg.id)
        if (msg.error) reject(new Error(msg.error.message || JSON.stringify(msg.error)))
        else resolve(msg.result)
      } else if (msg.method === 'Runtime.exceptionThrown') {
        pageErrors.push(msg.params?.exceptionDetails?.text || 'Uncaught exception')
      } else if (msg.method === 'Console.messageAdded' && msg.params?.message?.level === 'error') {
        const txt = msg.params.message.text || ''
        if (!txt.includes('401')) consoleErrors.push(txt)
      }
    })

    const rejectPending = () => {
      for (const { reject } of pending.values()) reject(new Error('CDP connection closed'))
      pending.clear()
    }
    ws.addEventListener('close', rejectPending)
    ws.addEventListener('error', rejectPending)

    const send = (method, params = {}) =>
      new Promise((resolve, reject) => {
        const id = seq++
        const timer = setTimeout(() => {
          pending.delete(id)
          reject(new Error(`CDP command timeout: ${method}`))
        }, 15000)
        pending.set(id, {
          resolve: (result) => { clearTimeout(timer); resolve(result) },
          reject: (error) => { clearTimeout(timer); reject(error) },
        })
        try { ws.send(JSON.stringify({ id, method, params })) }
        catch (error) { pending.get(id).reject(error); pending.delete(id) }
      })

    const evalJS = async (expression) => {
      const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
      if (r.exceptionDetails) throw new Error(`JS eval error: ${JSON.stringify(r.exceptionDetails)}`)
      return r.result?.value
    }

    const waitForText = async (needle, timeoutMs = 12000) => {
      const start = Date.now()
      while (Date.now() - start < timeoutMs) {
        const bodyText = await evalJS('document.body?.innerText || ""')
        if (String(bodyText).includes(needle)) return true
        await new Promise((r) => setTimeout(r, 250))
      }
      const sample = String(await evalJS('document.body?.innerText || ""')).slice(0, 400)
      throw new Error(`Timed out waiting for text "${needle}". Page text: ${sample}`)
    }

    await send('Page.enable')
    await send('Runtime.enable')
    await send('Console.enable')

    // 1. Navigate to app root (unauthenticated -> must show Login screen)
    await send('Page.navigate', { url: `${WEB_BASE}/` })
    await waitForText('登录')
    console.log('  [PASS] Unauthenticated browser session renders LoginView')

    // 2. Fill credentials and submit via real UI
    await evalJS(`(() => {
      const setVal = (el, val) => {
        const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
        setter.call(el, val);
        el.dispatchEvent(new Event('input', { bubbles: true }));
      };
      const userEl = document.querySelector('input[autocomplete="username"]');
      const passEl = document.querySelector('input[autocomplete="current-password"]');
      setVal(userEl, ${JSON.stringify(ADMIN_USER)});
      setVal(passEl, ${JSON.stringify(ADMIN_PASS)});
      document.querySelector('button[type="submit"]').click();
    })()`)

    await waitForText('风险总览')
    await waitForText('纯治理模式')
    const waitForCanvases = async (minCount = 2, timeoutMs = 8000) => {
      const start = Date.now()
      while (Date.now() - start < timeoutMs) {
        const cnt = await evalJS('document.querySelectorAll("canvas").length')
        if (cnt >= minCount) return cnt
        await new Promise((r) => setTimeout(r, 200))
      }
      return await evalJS('document.querySelectorAll("canvas").length')
    }
    await waitForText('启用线路登记')
    await waitForText('验收与飞检')
    const canvasCount = await waitForCanvases(2)
    assert(canvasCount >= 2, `expected ECharts canvases on GovernanceOverview, got ${canvasCount}`)
    console.log(`  [PASS] Login succeeded -> GovernanceOverview rendered (${canvasCount} ECharts canvases, pure-governance mode verified)`)

    if (process.env.FRESH === 'true') {
      const clickButton = async (label) => {
        const clicked = await evalJS(`(() => {
          const button = Array.from(document.querySelectorAll('button')).find((b) =>
            b.offsetWidth && !b.disabled && b.textContent.trim().startsWith(${JSON.stringify(label)}))
          if (!button) return false
          button.click()
          return true
        })()`)
        assert(clicked, 'missing active button: ' + label)
      }
      const checklistIds = () => evalJS(`fetch('/api/v1/governance/checklists').then(r => r.json()).then(data => data.items.map(item => item.id).sort().join(','))`)
      const before = await checklistIds()
      await clickButton('验收标准')
      await waitForText('从专项样表新建')
      await waitForText('STD-E2E-MULTI')
      await clickButton('双专线切换')
      await waitForText('可先保存草稿')
      assert(await evalJS(`document.querySelectorAll('textarea[aria-label*="通过条件"]').length === 5`), 'missing network criteria')
      await clickButton('取消')
      assert(before && before === await checklistIds(), 'cancelled specialist draft created a record')
      await clickButton('验收与飞检')
      await waitForText('投产需另行审批')
      await waitForText('无有效样本')
      await clickButton('现场验收')
      await waitForText('无有效样本')
      await clickButton('整改复验')
      await waitForText('当前范围暂无整改复验任务')
      assert(!await evalJS('document.body.innerText.includes("无有效样本")'), 'acceptance row remained after type filter')
      console.log('  [PASS] Specialist preview cancelled without writes, archive status and task type filters verified')
    }

    // 3. Open Cmd+K Command Palette & jump to Settings via keyboard
    await evalJS(`(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', metaKey: true, bubbles: true }));
    })()`)
    await waitForText('快速跳转')
    await evalJS(`(() => {
      const input = document.querySelector('input[placeholder*="全站检索"]');
      const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
      setter.call(input, 'openapi');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`)
    await new Promise((r) => setTimeout(r, 200))
    await evalJS(`(() => {
      const input = document.querySelector('input[placeholder*="全站检索"]');
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    })()`)
    await waitForText('高级运维与集成')
    console.log('  [PASS] Cmd+K Command Palette fuzzy jump -> SettingsPage via keyboard Enter')

    // 3b. Switch to Advanced Operations & Integrations tab -> expand accordions for OpenAPI 3.1, Scoped API Token & Diagnostics
    await evalJS(`(() => {
      const btns = Array.from(document.querySelectorAll('button'));
      const tab = btns.find((b) => b.textContent && b.textContent.includes('高级运维与集成'));
      if (tab) tab.click();
    })()`)
    await waitForText('开放 API（OpenAPI 3.1）与 Scoped API 令牌')
    await evalJS(`(() => {
      const btns = Array.from(document.querySelectorAll('button'));
      for (const label of ['开放 API（OpenAPI 3.1）与 Scoped API 令牌', '系统运行诊断、安全基线与孤儿附件回收']) {
        const b = btns.find((x) => x.textContent && x.textContent.includes(label));
        if (b) b.click();
      }
    })()`)
    await waitForText('API 访问令牌（Scoped PAT）')
    await waitForText('查看 OpenAPI 3.1 JSON')
    await waitForText('系统运行诊断、安全基线与附件存储体检')
    console.log('  [PASS] Settings -> Advanced accordions render Scoped API Token, OpenAPI 3.1 & System Diagnostics on demand')

    // 3c. Switch to Notifications & Maintenance tab & confirm WeCom + Feishu + DingTalk inputs render
    await evalJS(`(() => {
      const btns = Array.from(document.querySelectorAll('button'));
      const tab = btns.find((b) => b.textContent && b.textContent.includes('通知与维护'));
      if (tab) tab.click();
    })()`)
    await waitForText('企业微信机器人 Webhook')
    await waitForText('飞书自定义机器人 Webhook')
    console.log('  [PASS] Settings -> Notifications renders DingTalk, WeCom & Feishu multi-channel webhook controls')

    if (offlineInspectionId) {
      await send('Network.enable')
      await send('Page.navigate', { url: `${WEB_BASE}/m/inspect/${offlineInspectionId}` })
      const prepared = async () => await evalJS(`(() => {const grant=JSON.parse(localStorage.getItem('siteward_offline_access_v1')||'null');return Boolean(grant?.inspections?.includes(${JSON.stringify(offlineInspectionId)})&&navigator.serviceWorker.controller)})()`)
      const deadline=Date.now()+15000
      while (!await prepared() && Date.now()<deadline) await new Promise((resolve)=>setTimeout(resolve,100))
      assert(await prepared(),'offline inspection or service worker was not prepared')
      const inputBytes=await evalJS(`new Promise((resolve,reject)=>{const canvas=document.createElement('canvas');canvas.width=800;canvas.height=450;const context=canvas.getContext('2d');context.fillStyle='#0f172a';context.fillRect(0,0,800,450);context.fillStyle='#38bdf8';context.fillText('Synthetic SiteWard evidence',24,40);canvas.toBlob(async(blob)=>{if(!blob)return reject(new Error('synthetic image failed'));resolve([...new Uint8Array(await blob.arrayBuffer())])},'image/png')})`)
      const photoFile=join(userDataDir,'synthetic.png');writeFileSync(photoFile,Buffer.from(inputBytes))
      const documentNode=await send('DOM.getDocument')
      const fileNode=await send('DOM.querySelector',{nodeId:documentNode.root.nodeId,selector:'input[type="file"]'})
      assert(fileNode.nodeId,'photo file input is unavailable')
      await send('DOM.setFileInputFiles',{nodeId:fileNode.nodeId,files:[photoFile]})
      await waitForText('已同步')
      const photoSaved=await evalJS(`fetch('/api/v1/governance/inspections/${offlineInspectionId}').then((response)=>response.json()).then(async(data)=>{const url=data.items?.[0]?.photo_urls?.[0];if(!url?.startsWith('/api/v1/governance/attachments/'))return false;const response=await fetch(url);const bytes=new Uint8Array(await response.arrayBuffer());return response.ok&&response.headers.get('content-type')?.startsWith('image/jpeg')&&bytes[0]===255&&bytes[1]===216})`)
      assert(photoSaved,'watermarked JPEG was not associated with its inspection item')
      console.log('  [PASS] Real browser PNG decoding, JPEG watermark, persistent photo queue, and attachment readback')

      await send('Network.emulateNetworkConditions', { offline:true,latency:0,downloadThroughput:0,uploadThroughput:0 })
      await send('Page.reload', { ignoreCache:true })
      await waitForText('离线工作区：')
      await waitForText('正常')
      await evalJS(`(() => { const button=[...document.querySelectorAll('button')].find((el)=>el.textContent?.includes('✓ 正常'));if(!button||button.disabled)throw new Error('offline result action unavailable');button.click()})()`)
      await waitForText('离线暂存')
      const countDrafts = async () => await evalJS(`new Promise((resolve,reject)=>{const grant=JSON.parse(localStorage.getItem('siteward_offline_access_v1'));const request=indexedDB.open('siteward_offline_v1_'+grant.owner,2);request.onerror=()=>reject(request.error);request.onsuccess=()=>{const db=request.result;const query=db.transaction('drafts','readonly').objectStore('drafts').getAll();query.onsuccess=()=>{resolve(query.result.filter((item)=>item.inspectionId===${JSON.stringify(offlineInspectionId)}).length);db.close()};query.onerror=()=>reject(query.error)}})`)
      assert(await countDrafts()>0,'offline draft was not persisted')
      await send('Page.reload', { ignoreCache:true })
      await waitForText('离线工作区：')
      assert(await countDrafts()>0,'offline reload lost its draft')
      await send('Network.emulateNetworkConditions', { offline:false,latency:0,downloadThroughput:10000000,uploadThroughput:10000000 })
      await send('Page.reload', { ignoreCache:true })
      await waitForText('返回列表')
      const syncDeadline=Date.now()+15000
      while (await countDrafts()>0 && Date.now()<syncDeadline) await new Promise((resolve)=>setTimeout(resolve,100))
      assert(await countDrafts()===0,'authenticated reconnect did not acknowledge the draft')
      const result=await evalJS(`fetch('/api/v1/governance/inspections/${offlineInspectionId}').then((res)=>res.json()).then((data)=>data.items?.[0]?.result)`)
      assert(result==='pass','server did not persist the offline result')
      console.log('  [PASS] Offline cold reload, persistent draft, and authenticated reconnect synchronization')
    }

    // 4. Logout / clear cookie & open public read-only snapshot URL
    await send('Network.clearBrowserCookies')
    await send('Page.navigate', { url: `${WEB_BASE}/snapshot/${encodeURIComponent(shareToken)}` })
    await waitForText('E2E 只读审计快照')
    console.log('  [PASS] Unauthenticated browser renders public read-only snapshot view')

    assert(pageErrors.length === 0, `Uncaught page errors: ${pageErrors.join(' | ')}`)
    assert(consoleErrors.length === 0, `Console errors: ${consoleErrors.join(' | ')}`)
    console.log('  [PASS] Zero uncaught exceptions and zero console errors across all E2E views')

    ws.close()
  } finally {
    cleanup()
  }
}

async function main() {
  const token = await runProdDrill()
  if (MODE === 'integrity') {
    const response=await fetch(`${API_BASE}/api/v1/governance/reports/monthly/evidence-bundle.zip`,{headers:{Cookie:token.slice(7).trim()}})
    assert(response.status===200,'evidence export failed')
    console.log(`  [PASS] Verified every evidence file: ${verifyEvidenceZIP(Buffer.from(await response.arrayBuffer()))} SHA-256 checksums`)
  }
  if (MODE === 'offline') {
    const rooms=await apiReq('/api/v1/locations/tree',{},token)
    const templates=await apiReq('/api/v1/governance/checklists',{},token)
    const snapshots=await apiReq('/api/v1/governance/snapshots',{},token)
    const room=rooms.json?.rooms?.[0], template=templates.json?.items?.find((item)=>item.status==='approved')
    assert(room&&template,'offline browser fixtures require a room and approved template')
    const inspection=await apiReq('/api/v1/governance/inspections',{method:'POST',body:JSON.stringify({location_id:room.id,template_id:template.id,inspection_type:'spot_check'})},token)
    assert(inspection.status===201,'could not prepare the offline inspection')
    await runBrowserE2E(snapshots.json?.items?.[0]?.share_token,inspection.json.id)
  }
  if (MODE === 'api' || MODE === 'browser') {
    const { shareToken } = await runClosureFlow(token)
    if (MODE === 'browser') {
      assert(WEB_BASE, 'WEB_BASE required when MODE=browser')
      await runBrowserE2E(shareToken)
    }
  }
  console.log('\n[E2E] ALL CHECKS PASSED!\n')
}

main().catch((err) => {
  console.error('\n[E2E] FAILED:', err.message)
  process.exit(1)
})
