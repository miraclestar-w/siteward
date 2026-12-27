#!/usr/bin/env bash
set -euo pipefail

LB_URL="${LB_URL:-http://127.0.0.1:8080}"
export ADMIN_USER="${ADMIN_USER:-admin}"
: "${ADMIN_PASS:?Set ADMIN_PASS for the isolated HA verification environment}"
VERIFY_DIR=$(mktemp -d)
STOPPED_SERVICE=""
restore() {
  local exit_code=$?
  if [ -n "$STOPPED_SERVICE" ]; then
    if ! docker compose -f "$(dirname "$0")/docker-compose.yml" --profile ha start "$STOPPED_SERVICE" >/dev/null; then
      echo "Failed to restore the stopped test node" >&2
      exit_code=1
    fi
  fi
  rm -rf "$VERIFY_DIR"
  exit "$exit_code"
}
trap restore EXIT
node -e 'process.stdout.write(JSON.stringify({username:process.env.ADMIN_USER||"admin",password:process.env.ADMIN_PASS}))' > "$VERIFY_DIR/login.json"
curl -fsS --max-time 5 -c "$VERIFY_DIR/cookie" -H 'Content-Type: application/json' --data-binary @"$VERIFY_DIR/login.json" "$LB_URL/api/v1/auth/login" >/dev/null
status() { curl -fsS --max-time 1 -b "$VERIFY_DIR/cookie" "$LB_URL/api/v1/cluster/status"; }
status > "$VERIFY_DIR/before.json"
BEFORE_LEADER=$(node -e 'const s=require(process.argv[1]);if(!s.leader_node)process.exit(1);process.stdout.write(s.leader_node)' "$VERIFY_DIR/before.json")
case "$BEFORE_LEADER" in
  dcim-node-1|dcim-node-2) STOPPED_SERVICE="$BEFORE_LEADER" ;;
  *) echo "Unexpected leader: refuse to stop a service" >&2; exit 1 ;;
esac
node - "$VERIFY_DIR/before.json" "$VERIFY_DIR/cookie" "$LB_URL" "$(dirname "$0")/docker-compose.yml" "$STOPPED_SERVICE" <<'JS'
const fs = require('fs'); const { execFileSync } = require('child_process');
(async () => {
  const [beforeFile,cookie,url,compose,service] = process.argv.slice(2);
  const before = JSON.parse(fs.readFileSync(beforeFile));
  const started = performance.now(); const startedWall = Date.now();
  execFileSync('docker',['compose','-f',compose,'--profile','ha','kill','-s','SIGKILL',service],{stdio:'ignore'});
  while (performance.now()-started <= 10000) {
    try {
      const after = JSON.parse(execFileSync('curl',['-fsS','--max-time','1','-b',cookie,url+'/api/v1/cluster/status'],{encoding:'utf8',stdio:['ignore','pipe','ignore']}));
      const old=before.nodes.find(n=>n.node_id===before.leader_node);
      const current=after.nodes.find(n=>n.node_id===after.leader_node);
      const oldTerm=Number(old?.attrs?.term ?? old?.term),newTerm=Number(current?.attrs?.term ?? current?.term);
      if(after.leader_node && after.leader_node!==before.leader_node && Number.isFinite(oldTerm) && newTerm>oldTerm) {
        const events=JSON.parse(execFileSync('curl',['-fsS','--max-time','1','-b',cookie,url+'/api/v1/events?limit=200'],{encoding:'utf8',stdio:['ignore','pipe','ignore']}));
        if(!(events.items||[]).some(event=>event.dedup_key==='node_offline:'+service && Date.parse(event.occurred_at)>=startedWall-1000)) continue;
        const elapsed=performance.now()-started;
        if(elapsed>10000) break;
        console.log('HA leader changed with a newer term in '+Math.round(elapsed)+' ms'); return;
      }
    } catch {}
    await new Promise(resolve=>setTimeout(resolve,200));
  }
  throw new Error('HA takeover exceeded 10 seconds');
})().catch(error=>{console.error(error.message);process.exitCode=1});
JS
