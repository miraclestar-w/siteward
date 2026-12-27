import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { resolve } from 'node:path'

const database = new URL(process.env.HA_PG_DSN || '')
if (database.pathname !== '/siteward_ha_fixture' || !['127.0.0.1', 'localhost'].includes(database.hostname)) {
  throw new Error('Requires the dedicated loopback siteward_ha_fixture database')
}
const binary = process.env.HA_BINARY || '/tmp/siteward-full'
const secret = randomBytes(32).toString('hex')
const password = 'Fixture-HA-Password-2026'
const processes = new Map()
const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms))
const request = async (port, path, options = {}) => {
  const response = await fetch(`http://127.0.0.1:${port}${path}`, { ...options, signal: AbortSignal.timeout(1000) })
  if (!response.ok) throw new Error(`HTTP ${response.status}`)
  return response
}
try {
  for (const [id, port, peer] of [['dcim-node-1',18581,18582], ['dcim-node-2',18582,18581]]) {
    let startupLog = ''
    const child = spawn(binary, [], { cwd: resolve('backend'), stdio: ['ignore','pipe','pipe'], env: {
      ...process.env, ENV:'development', SITEWARD_DATABASE_PURPOSE:'development', DATABASE_URL:database.href,
      NODE_ID:id, LISTEN_ADDR:`127.0.0.1:${port}`, NODE_ADVERTISE_URL:`http://127.0.0.1:${port}`,
      PEER_URLS:`http://127.0.0.1:${peer}`, JWT_SECRET:secret, CLUSTER_PEER_SECRET:secret,
      BOOTSTRAP_ADMIN_USER:'ha-fixture', BOOTSTRAP_ADMIN_PASSWORD:password, ENABLE_TELEMETRY:'false',
      ENABLE_SIMULATOR:'false', SEED_DEMO:'false', DEMO_NO_AUTH:'false', ALERT_WEBHOOK_URL:'', VM_URL:'', NATS_URL:'', BACKUP_AUTO_DIR:'', BACKUP_S3_ENDPOINT:'', BACKUP_S3_BUCKET:'', DEVICE_SSH_USER:'', DEVICE_SSH_PASS:'', ENABLE_CONFIG_AUTO_BACKUP:'false', UPLOAD_DIR:'/tmp/siteward-ha-uploads',
    } })
    child.stdout.on('data',(data)=>{startupLog=(startupLog+data).slice(-6000)})
    child.stderr.on('data',(data)=>{startupLog=(startupLog+data).slice(-6000)})
    processes.set(id, { child, port, log:()=>startupLog })
  }
  for (const { port, child, log } of processes.values()) {
    const deadline = performance.now()+90000
    while (true) {
      try { await request(port,'/readyz'); break } catch {
        if (child.exitCode!==null || performance.now()>deadline) throw new Error('HA fixture startup failed: '+log().replace(/postgres[^\s]+|sw_pat_[A-Za-z0-9]+/g,'[redacted]'))
        await pause(100)
      }
    }
  }
  const login = await request(18581,'/api/v1/auth/login', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({username:'ha-fixture', password}) })
  const cookie = login.headers.get('set-cookie')?.match(/dcim_token=[^;]+/)?.[0]
  if (!cookie) throw new Error('HA fixture login failed')
  const headers = { Cookie:cookie }
  const evidence=Buffer.from('89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000b49444154789c636000020000050001a5f645400000000049454e44ae426082','hex')
  const form=new FormData();form.append('file',new Blob([evidence],{type:'image/png'}),'ha-fixture.png')
  const attachment=await (await request(18581,'/api/v1/governance/attachments',{method:'POST',headers,body:form})).json()
  const downloaded=Buffer.from(await (await request(18582,attachment.url,{headers})).arrayBuffer())
  if(!downloaded.equals(evidence)) throw new Error('cross-node attachment bytes differ')
  console.log('PASS: attachment uploaded on node 1 and downloaded on node 2')
  const ticket=await (await request(18581,'/api/v1/auth/ws-ticket',{method:'POST',headers})).json()
  const socket=new WebSocket(`ws://127.0.0.1:18582/api/v1/ws?ticket=${encodeURIComponent(ticket.ticket)}`)
  await new Promise((resolve,reject)=>{const timer=setTimeout(()=>reject(new Error('cross-node WS upgrade timed out')),3000);socket.addEventListener('open',()=>{clearTimeout(timer);resolve()},{once:true});socket.addEventListener('error',()=>{clearTimeout(timer);reject(new Error('cross-node WS upgrade failed'))},{once:true})})
  socket.close();console.log('PASS: WS ticket issued on node 1 and consumed on node 2')
  await pause(2200)
  const before = await (await request(18581,'/api/v1/cluster/status',{headers})).json()
  const old = before.nodes.find((node) => node.node_id===before.leader_node)
  const victim = processes.get(before.leader_node)
  const survivor = [...processes.entries()].find(([id])=>id!==before.leader_node)?.[1]
  if (!old || !victim || !survivor) throw new Error('HA fixture has no elected leader')
  const started=performance.now();const startedWall=Date.now()
  victim.child.kill('SIGKILL')
  while (performance.now()-started<=10000) {
    const after=await (await request(survivor.port,'/api/v1/cluster/status',{headers})).json()
    const leader=after.nodes.find((node)=>node.node_id===after.leader_node)
    const events=await (await request(survivor.port,'/api/v1/events?limit=200',{headers})).json()
    if (after.leader_node!==before.leader_node && Number(leader?.attrs?.term)>Number(old.attrs?.term) &&
        events.items.some((event)=>event.dedup_key===`node_offline:${before.leader_node}`&&Date.parse(event.occurred_at)>=startedWall-1000)) {
      const elapsed=performance.now()-started
      if (elapsed>10000) break
      console.log(`PASS: independent node_offline event and newer leader term in ${Math.round(elapsed)} ms`)
      process.exitCode=0
      break
    }
    await pause(100)
  }
  if (process.exitCode!==0) throw new Error('HA takeover or independent offline event exceeded 10 seconds')
} catch (error) {
  console.error(error.message)
  process.exitCode=1
} finally {
  for (const { child } of processes.values()) { if (child.exitCode===null && child.signalCode===null) child.kill('SIGTERM') }
}
