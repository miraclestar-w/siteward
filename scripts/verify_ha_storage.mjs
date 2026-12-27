// Synthetic, isolated Compose acceptance. Never reads repository .env files.
// COMPOSE_BIN may name a standalone Compose executable when the CLI plugin is absent.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, writeFileSync, readFileSync, rmSync, mkdirSync, symlinkSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { resolve, dirname } from 'node:path'
import { randomBytes, createHash } from 'node:crypto'

const root = resolve(import.meta.dirname, '..')
const temp = mkdtempSync(resolve(tmpdir(), 'siteward-ha-p1-'))
const project = 'siteward-ha-p1-' + randomBytes(5).toString('hex')
const executable = process.env.COMPOSE_BIN || 'docker'
const prefix = process.env.COMPOSE_BIN ? [] : ['compose']
const envFile = resolve(temp, 'fixture.env')
const password = randomBytes(24).toString('hex')
writeFileSync(envFile, `POSTGRES_PASSWORD=${password}\nJWT_SECRET=${randomBytes(32).toString('hex')}\nCLUSTER_PEER_SECRET=${randomBytes(32).toString('hex')}\n`, {mode:0o600})
const env = {PATH:process.env.PATH, HOME:process.env.HOME, DOCKER_HOST:process.env.DOCKER_HOST,
  DOCKER_CONFIG:process.env.DOCKER_CONFIG, HA_UPLOAD_VOLUME:'fixture-shared-export'}
// Keep plugin discovery isolated; never alter the user's Docker configuration.
if (process.env.COMPOSE_BIN) {
  const buildx=resolve(dirname(process.env.COMPOSE_BIN),'docker-buildx')
  if(existsSync(buildx)) {
    const config=resolve(temp,'docker-config');mkdirSync(resolve(config,'cli-plugins'),{recursive:true})
    symlinkSync(buildx,resolve(config,'cli-plugins/docker-buildx'))
    if(!env.DOCKER_HOST) env.DOCKER_HOST=execFileSync('docker',['context','inspect','--format','{{.Endpoints.docker.Host}}'],{encoding:'utf8'}).trim()
    env.DOCKER_CONFIG=config
  }
}
const base = [...prefix, '--env-file', envFile, '-p', project, '-f', resolve(root,'deploy/docker-compose.yml')]
function compose(args, extra=[]) {
  try { return execFileSync(executable,[...base,...extra,...args],{env,encoding:'utf8',stdio:['ignore','pipe','pipe'],maxBuffer:32<<20}) }
  catch(error) { let detail=String(error.stderr||'');for(const line of readFileSync(envFile,'utf8').trim().split('\n')) detail=detail.replaceAll(line.slice(line.indexOf('=')+1),'[redacted]');detail=detail.replaceAll(password,'[redacted]').replace(/postgres:\/\/\S+/g,'[redacted]').slice(-1800); throw new Error(`Compose failed: ${detail}`) }
}
const render = (profile,extra=[]) => JSON.parse(compose([...(profile ? ['--profile',profile] : []),'config','--format','json'],extra))
const names = c => Object.keys(c.services).sort()
const expectedHA=['postgres','victoriametrics','nats','dcim-node-1','dcim-node-2','lb'].sort()
const hash = b => createHash('sha256').update(b).digest('hex')
let created=false
try {
  assert.deepEqual(names(render('')),['postgres'])
  assert.deepEqual(names(render('single')),['postgres','siteward'])
  const ha=render('ha')
  assert.deepEqual(names(ha),expectedHA)
  const published=[]
  for(const service of Object.values(ha.services)) for(const port of service.ports||[]) published.push(port.published)
  assert.equal(new Set(published).size,published.length,'HA host port conflict')
  assert.equal(published.filter(p=>p==='8081').length,1)
  for(const id of ['dcim-node-1','dcim-node-2']) {
    const service=ha.services[id]
    assert.equal(service.environment.UPLOAD_DIR,'/app/data/uploads')
    assert.deepEqual(service.volumes.map(v=>[v.source,v.target]),[['ha_uploads','/app/data/uploads']])
    assert.equal(service.ports[0].host_ip,'127.0.0.1')
  }
  const external=render('ha',['-f',resolve(root,'deploy/docker-compose.ha-storage.yml')])
  assert.equal(external.volumes.ha_uploads.external,true)
  assert.equal(external.volumes.ha_uploads.name,'fixture-shared-export')
  console.log('PASS: bare/single/HA service selection, unique ports, shared path and external storage rendering')
  if(process.argv.includes('--config-only')) process.exitCode=0
  else {
    // Random host ports prevent touching running developer/production services.
    const overlay=resolve(temp,'fixture.yml')
    writeFileSync(overlay,`services:
  postgres:
    ports: !override ["127.0.0.1::5432"]
  victoriametrics:
    ports: !override []
  nats:
    ports: !override []
  siteward:
    ports: !override ["127.0.0.1::8081"]
    environment:
      SEED_DEMO: "false"
      ENABLE_TELEMETRY: "false"
      ENABLE_POLLER: "false"
      BOOTSTRAP_ADMIN_USER: ha-fixture
      BOOTSTRAP_ADMIN_PASSWORD: ${password}
  dcim-node-1:
    ports: !override ["127.0.0.1::8080"]
    environment: &fixture
      SEED_DEMO: "false"
      ENABLE_SIMULATOR: "false"
      ENABLE_TELEMETRY: "false"
      BOOTSTRAP_ADMIN_USER: ha-fixture
      BOOTSTRAP_ADMIN_PASSWORD: ${password}
  dcim-node-2:
    ports: !override ["127.0.0.1::8080"]
    environment: *fixture
  lb:
    ports: !override ["127.0.0.1::80"]
`,{mode:0o600})
    const extra=['-f',overlay]
    const run=(profile,args)=>compose(['--profile',profile,...args],extra)
    const address=(profile,service,port)=>'http://'+run(profile,['port',service,String(port)]).trim()
    const pause=ms=>new Promise(r=>setTimeout(r,ms))
    async function ready(url) {
      const deadline=Date.now()+90000
      while(Date.now()<deadline) {
        try {for(const path of ['/healthz','/readyz']) assert.equal((await fetch(url+path,{signal:AbortSignal.timeout(2000)})).status,200);return}
        catch {await pause(300)}
      }
      throw new Error('API readiness deadline exceeded')
    }
    created=true
    run('single',['up','-d','--build','postgres','siteward'])
    await ready(address('single','siteward',8081))
    console.log('PASS: current Dockerfile single profile health and readiness')
    run('single',['down']) // Keep named volumes; mirrors documented make down switch.
    run('ha',['up','-d','--build'])
    let a=address('ha','dcim-node-1',8080), b=address('ha','dcim-node-2',8080)
    let lb=address('ha','lb',80)
    await Promise.all([ready(a),ready(b),ready(lb)])
    run('ha',['exec','-T','lb','nginx','-t'])
    const login=await fetch(a+'/api/v1/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:'ha-fixture',password})})
    assert.equal(login.status,200)
    const cookie=login.headers.get('set-cookie')?.match(/dcim_token=[^;]+/)?.[0]
    assert.ok(cookie)
    const headers={Cookie:cookie}
    for(const [url,id] of [[a,'dcim-node-1'],[b,'dcim-node-2']]) {
      const status=await (await fetch(url+'/api/v1/cluster/status',{headers})).json()
      assert.ok(status.nodes.some(n=>n.node_id===id))
    }
    const archived=await fetch(a+'/api/v1/governance/reports/monthly/archive',{method:'POST',headers:{...headers,'Content-Type':'application/json'},body:JSON.stringify({month:'2026-12'})})
    assert.equal(archived.status,201)
    const snapshot=await archived.json()
    async function checkReport(url) {
      const response=await fetch(url+'/api/v1/governance/reports/monthly/snapshots',{headers})
      assert.equal(response.status,200)
      const data=await response.json()
      assert.ok(data.items.some(item=>item.id===snapshot.id && item.markdown===snapshot.markdown))
    }
    await checkReport(b);await checkReport(lb)
    console.log('PASS: report archived on A and read from B/LB')
    const evidence=Buffer.from('89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000b49444154789c636000020000050001a5f645400000000049454e44ae426082','hex')
    const paths=[]
    const user=await fetch(a+'/api/v1/system/users',{method:'POST',headers:{...headers,'Content-Type':'application/json'},body:JSON.stringify({username:'outside-vendor',password,display_name:'Fixture vendor',role:'vendor'})})
    assert.equal(user.status,201)
    const outside=await fetch(b+'/api/v1/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:'outside-vendor',password})})
    assert.equal(outside.status,200)
    const outsideCookie=outside.headers.get('set-cookie')?.match(/dcim_token=[^;]+/)?.[0]
    assert.ok(outsideCookie)
    async function check(url,path) {
      const response=await fetch(url+path,{headers,signal:AbortSignal.timeout(5000)})
      assert.equal(response.status,200)
      assert.equal(response.headers.get('content-type'),'image/png')
      const bytes=Buffer.from(await response.arrayBuffer())
      assert.equal(bytes.length,evidence.length)
      assert.equal(hash(bytes),hash(evidence))
      assert.ok(bytes.equals(evidence))
    }
    for(const [source,dest] of [[a,b],[b,a]]) {
      const form=new FormData();form.append('file',new Blob([evidence],{type:'image/png'}),'fixture.png')
      const upload=await fetch(source+'/api/v1/governance/attachments',{method:'POST',headers,body:form})
      assert.equal(upload.status,201)
      const attachment=await upload.json(); paths.push(attachment.url)
      await check(dest,attachment.url);await check(lb,attachment.url)
      assert.equal((await fetch(dest+attachment.url)).status,401)
      assert.equal((await fetch(dest+attachment.url,{headers:{Cookie:outsideCookie}})).status,403)
      assert.equal((await fetch(lb+attachment.url,{headers:{Cookie:outsideCookie}})).status,403)
    }
    console.log('PASS: A→B, B→A and LB attachment length, MIME, SHA-256, bytes; unauthenticated and outside vendor denied')
    for(const service of ['dcim-node-1','dcim-node-2']) {
      run('ha',['up','-d','--no-deps','--force-recreate',service])
      a=address('ha','dcim-node-1',8080);b=address('ha','dcim-node-2',8080)
      await Promise.all([ready(a),ready(b)])
      // Nginx 1.27 resolves upstream hosts at startup; refresh after container replacement.
      run('ha',['restart','lb']);lb=address('ha','lb',80);await ready(lb)
      for(const path of paths) for(const url of [a,b,lb]) await check(url,path)
      for(const url of [a,b,lb]) await checkReport(url)
      console.log(`PASS: ${service} replaced; both original IDs readable on A/B/LB with identical content`)
    }
    const mounts=JSON.parse(execFileSync('docker',['inspect',...run('ha',['ps','-q','dcim-node-1','dcim-node-2']).trim().split(/\s+/)],{encoding:'utf8'}))
    const volumes=mounts.map(c=>c.Mounts.find(m=>m.Destination==='/app/data/uploads'))
    for(const c of mounts) assert.equal(c.Config.User,'siteward')
    assert.equal(volumes[0].Name,volumes[1].Name)
    assert.ok(volumes[0].Name.startsWith(project+'_'))
    console.log('PASS: actual shared named-volume mount, non-root candidate API, Nginx config')
  }
} catch(error) {
  console.error(error.message.replace(/postgres:\/\/\S+/g,'[redacted]'))
  process.exitCode=1
} finally {
  if(created) {try {compose(['--profile','ha','--profile','single','down','--volumes','--remove-orphans','--rmi','local'],['-f',resolve(temp,'fixture.yml')]);console.log('PASS: only this fixture project cleaned')} catch {console.error('Fixture cleanup failed: '+project);process.exitCode=1}}
  rmSync(temp,{recursive:true,force:true})
}
