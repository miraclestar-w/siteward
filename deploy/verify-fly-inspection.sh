#!/usr/bin/env bash
# Runs the shared API closure/evidence/monthly-report regression in a disposable environment.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
RUN_DIR=$(mktemp -d)
CONTAINER="siteward-fly-$(basename "$RUN_DIR" | tr '[:upper:]' '[:lower:]' | tr -cd 'a-z0-9-')"
API_PID=""
cleanup() {
  local result=$?
  if [ -n "$API_PID" ]; then kill "$API_PID" 2>/dev/null || true; wait "$API_PID" 2>/dev/null || true; fi
  if ! docker rm -fv "$CONTAINER" >/dev/null 2>&1; then result=1; fi
  rm -rf "$RUN_DIR"
  exit "$result"
}
trap cleanup EXIT
command -v docker >/dev/null
command -v node >/dev/null
command -v go >/dev/null
PASS=$(node -e 'process.stdout.write(require("crypto").randomBytes(20).toString("hex"))')
API_PORT=$(node -e 'const s=require("net").createServer();s.listen(0,"127.0.0.1",()=>{process.stdout.write(String(s.address().port));s.close()})')
docker run -d --name "$CONTAINER" -p 127.0.0.1:0:5432 -e POSTGRES_DB=siteward_fly_fixture -e POSTGRES_USER=siteward_test -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16-alpine >/dev/null
PG_PORT=$(docker port "$CONTAINER" 5432/tcp | sed 's/.*://')
for i in $(seq 1 60); do if docker exec "$CONTAINER" pg_isready -h 127.0.0.1 -U siteward_test -d siteward_fly_fixture >/dev/null 2>&1; then break; fi; sleep 0.2; done
docker exec "$CONTAINER" psql -h 127.0.0.1 -U siteward_test -d siteward_fly_fixture -v ON_ERROR_STOP=1 -c "COMMENT ON DATABASE siteward_fly_fixture IS 'siteward:development'" >/dev/null
(cd "$ROOT/backend" && go build -tags 'nodemo notelemetry' -o "$RUN_DIR/api" ./cmd/server)
ENV=development SITEWARD_DATABASE_PURPOSE=development DATABASE_URL="postgres://siteward_test@127.0.0.1:$PG_PORT/siteward_fly_fixture?sslmode=disable" LISTEN_ADDR="127.0.0.1:$API_PORT" NODE_ADVERTISE_URL="http://127.0.0.1:$API_PORT" NODE_ID=fly-fixture MIGRATIONS_DIR="$ROOT/backend/migrations" CATALOG_DIR="$ROOT/catalog" UPLOAD_DIR="$RUN_DIR/uploads" JWT_SECRET="$PASS$PASS" CLUSTER_PEER_SECRET="$PASS" BOOTSTRAP_ADMIN_PASSWORD="$PASS" ENABLE_TELEMETRY=false SEED_DEMO=false DEMO_NO_AUTH=false ALERT_WEBHOOK_URL= VM_URL= NATS_URL= BACKUP_AUTO_DIR= BACKUP_S3_ENDPOINT= BACKUP_S3_BUCKET= DEVICE_SSH_USER= DEVICE_SSH_PASS= ENABLE_CONFIG_AUTO_BACKUP=false "$RUN_DIR/api" > "$RUN_DIR/api.log" 2>&1 &
API_PID=$!
for i in $(seq 1 60); do if curl -fsS "http://127.0.0.1:$API_PORT/readyz" >/dev/null; then break; fi; sleep 0.2; done
curl -fsS "http://127.0.0.1:$API_PORT/readyz" >/dev/null
API_BASE="http://127.0.0.1:$API_PORT" ADMIN_PASS="$PASS" MODE=api FRESH=true node "$ROOT/scripts/e2e_smoke.mjs"
