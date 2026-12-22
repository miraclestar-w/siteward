#!/usr/bin/env bash
set -euo pipefail

# Two-Node HA Failover & Mutual-Check Verification Script
# Prerequisites: Docker Desktop running & `make up-ha` completed.

LB_URL="${LB_URL:-http://127.0.0.1:8080}"
COOKIE=$(mktemp)
trap "rm -f $COOKIE" EXIT

echo "1. Logging in via LB ($LB_URL)..."
curl -sf -c "$COOKIE" -X POST "$LB_URL/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' >/dev/null

BEFORE_LEADER=$(curl -sf -b "$COOKIE" "$LB_URL/api/v1/cluster/status" | grep -o '"leader_node":"[^"]*"' | cut -d'"' -f4)
echo "2. Current HA Leader: $BEFORE_LEADER"

echo "3. Stopping dcim-node-1 to simulate node failure..."
docker stop dcim-node-1 >/dev/null

echo "4. Polling cluster status for failover (<= 10s SLA)..."
for i in $(seq 1 12); do
  sleep 1
  CUR=$(curl -sf -b "$COOKIE" "$LB_URL/api/v1/cluster/status" 2>/dev/null | grep -o '"leader_node":"[^"]*"' | cut -d'"' -f4 || true)
  if [ -n "$CUR" ] && [ "$CUR" != "dcim-node-1" ]; then
    echo "   FAILOVER OK in ${i}s -> New Leader: $CUR"
    break
  fi
done

echo "5. Restoring dcim-node-1..."
docker start dcim-node-1 >/dev/null
echo "Done."
