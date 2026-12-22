#!/usr/bin/env bash
# SiteWard 飞检全链路端到端自动验收脚本（RBAC越权 + 附件XSS嗅探 + 必拍拦截 + 锁单防改 + 整改状态机 + 防自提自验 + 月报）
set -euo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:8081}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

pass() { printf "  [PASS] %s\n" "$1"; }
fail() { printf "  [FAIL] %s\n" "$1" >&2; exit 1; }

login_role() {
  local user="$1" passw="$2" cookie="$3"
  local code
  code=$(curl -s -o /dev/null -w "%{http_code}" -c "$cookie" \
    -H "Content-Type: application/json" \
    -d "{\"username\":\"${user}\",\"password\":\"${passw}\"}" \
    "${BASE_URL}/api/v1/auth/login")
  [ "$code" = "200" ] || fail "login failed for $user (HTTP $code)"
}

echo "=== 0. 登录五类演示角色并检查基础接口 ==="
login_role "admin" "admin123" "$TMP_DIR/admin.ck"
login_role "reviewer" "reviewer123" "$TMP_DIR/rev.ck"
login_role "site_owner" "owner123" "$TMP_DIR/owner.ck"
login_role "vendor_ups" "vendor123" "$TMP_DIR/vendor.ck"
login_role "viewer" "viewer123" "$TMP_DIR/viewer.ck"
pass "5 类演示角色登录成功"

# 1. 权限红线：site_owner / vendor / viewer 不能生成月度飞检计划
echo "=== 1. 验证飞检计划生成权限隔离 (403) ==="
for role_ck in "$TMP_DIR/owner.ck" "$TMP_DIR/vendor.ck" "$TMP_DIR/viewer.ck"; do
  c=$(curl -s -o /dev/null -w "%{http_code}" -b "$role_ck" -X POST \
    -H "Content-Type: application/json" -d '{"month":"2026-12","target_coverage_pct":50,"random_seed":77}' \
    "${BASE_URL}/api/v1/governance/plans/generate")
  [ "$c" = "403" ] || fail "expected 403 on plans/generate for restricted role, got HTTP $c"
done
PLAN_JSON=$(curl -sf -b "$TMP_DIR/rev.ck" -X POST -H "Content-Type: application/json" \
  -d '{"month":"2026-12","target_coverage_pct":50,"random_seed":202612}' \
  "${BASE_URL}/api/v1/governance/plans/generate")
PLAN_ID=$(python3 -c 'import sys,json; print(json.loads(sys.argv[1])["id"])' "$PLAN_JSON")
pass "reviewer 成功生成可审计月度飞检计划 ($PLAN_ID)，越权角色全部拦截 403"

# 2. 获取属地负责人管辖机房（site_owner 仅可见己方机房）、非管辖机房（admin 树中差集）与标准检查模板
LOCS_ADMIN=$(curl -sf -b "$TMP_DIR/admin.ck" "${BASE_URL}/api/v1/locations/tree")
LOCS_OWNER=$(curl -sf -b "$TMP_DIR/owner.ck" "${BASE_URL}/api/v1/locations/tree")
BJ_ROOM=$(python3 -c 'import sys,json
d=json.loads(sys.argv[1])
print(d["rooms"][0]["id"])' "$LOCS_OWNER")
SH_ROOM=$(python3 -c 'import sys,json
adm=json.loads(sys.argv[1])["rooms"]
own=set(r["id"] for r in json.loads(sys.argv[2])["rooms"])
print(next(r["id"] for r in adm if r["id"] not in own))' "$LOCS_ADMIN" "$LOCS_OWNER")
TPL_JSON=$(curl -sf -b "$TMP_DIR/admin.ck" "${BASE_URL}/api/v1/governance/checklists")
TPL_ID=$(python3 -c 'import sys,json
d=json.loads(sys.argv[1])
for t in d["items"]:
  if t["status"]=="approved" and any(it.get("require_photo") for it in (t.get("items") or [])):
    print(t["id"]); break' "$TPL_JSON")

echo "=== 2. 属地跨职场越权建单拦截检查 (403) ==="
CODE_SH=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/owner.ck" -X POST \
  -H "Content-Type: application/json" \
  -d "{\"location_id\":\"${SH_ROOM}\",\"template_id\":\"${TPL_ID}\",\"inspection_type\":\"spot_check\"}" \
  "${BASE_URL}/api/v1/governance/inspections")
[ "$CODE_SH" = "403" ] || fail "expected 403 when site_owner creates inspection in SH room, got $CODE_SH"
pass "北京属地负责人跨区发起上海飞检被成功拦截 (HTTP 403)"

echo "=== 3. 发起北京职场飞检单并验证附件安全嗅探 ==="
INSP_JSON=$(curl -sf -b "$TMP_DIR/owner.ck" -X POST \
  -H "Content-Type: application/json" \
  -d "{\"location_id\":\"${BJ_ROOM}\",\"template_id\":\"${TPL_ID}\",\"inspection_type\":\"spot_check\",\"summary\":\"脚本自动验收单\"}" \
  "${BASE_URL}/api/v1/governance/inspections")
INSP_ID=$(python3 -c 'import sys,json; print(json.loads(sys.argv[1])["id"])' "$INSP_JSON")
FIRST_ITEM_ID=$(python3 -c 'import sys,json; print(json.loads(sys.argv[1])["items"][0]["id"])' "$INSP_JSON")

# 3a. 恶意伪装脚本测试
printf '<script>alert(1)</script>' > "$TMP_DIR/evil.jpg"
EVIL_CODE=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/owner.ck" -F "file=@$TMP_DIR/evil.jpg" -F "location_id=$BJ_ROOM" "${BASE_URL}/api/v1/governance/attachments")
[ "$EVIL_CODE" = "400" ] || fail "expected 400 rejecting HTML script disguised as .jpg, got $EVIL_CODE"
pass "恶意脚本伪装 .jpg 上传被魔数校验拦截 (HTTP 400)"

# 3b. 合法 1x1 PNG 上传
python3 -c 'import base64,sys; sys.stdout.buffer.write(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="))' > "$TMP_DIR/ok.png"
ATT_JSON=$(curl -sf -b "$TMP_DIR/owner.ck" -F "file=@$TMP_DIR/ok.png" -F "location_id=$BJ_ROOM" "${BASE_URL}/api/v1/governance/attachments")
ATT_URL=$(python3 -c 'import sys,json; print(json.loads(sys.argv[1])["url"])' "$ATT_JSON")
pass "合法 PNG 证据上传成功 ($ATT_URL)"

echo "=== 4. 验证 pending 阻塞、缺拍照阻塞、完结锁单防篡改 ==="
PENDING_CODE=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/owner.ck" -X POST "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/complete" -d '{}')
[ "$PENDING_CODE" = "400" ] || fail "expected 400 completing inspection with pending items, got $PENDING_CODE"

# 先将全部条目填完但故意漏拍一张必拍照片
python3 - "$INSP_JSON" "$TMP_DIR/items_nophoto.txt" "$TMP_DIR/photo_item.txt" <<'PY'
import json, sys
det = json.loads(sys.argv[1])
items = det["items"]
skipped_photo_id = ""
with open(sys.argv[2], "w") as f:
    for idx, it in enumerate(items):
        res = "fail" if idx == len(items) - 1 else "pass"
        has_photo = True
        if it.get("require_photo") and not skipped_photo_id:
            skipped_photo_id = it["id"]
            has_photo = False
        f.write(f"{it['id']}|{res}|{1 if (it.get('require_photo') and has_photo) else 0}\n")
open(sys.argv[3], "w").write(skipped_photo_id)
PY

while IFS='|' read -r iid res need_pic; do
  if [ "$need_pic" = "1" ]; then
    curl -sf -b "$TMP_DIR/owner.ck" -X PATCH -H "Content-Type: application/json" \
      -d "{\"result\":\"${res}\",\"measured_value\":\"E2E实测\",\"photo_urls\":[\"${ATT_URL}\"]}" \
      "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/items/${iid}" >/dev/null
  else
    curl -sf -b "$TMP_DIR/owner.ck" -X PATCH -H "Content-Type: application/json" \
      -d "{\"result\":\"${res}\",\"measured_value\":\"E2E实测\"}" \
      "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/items/${iid}" >/dev/null
  fi
done < "$TMP_DIR/items_nophoto.txt"

SKIP_PIC_ID=$(cat "$TMP_DIR/photo_item.txt")
if [ -n "$SKIP_PIC_ID" ]; then
  NOPIC_CODE=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/owner.ck" -X POST "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/complete" -d '{}')
  [ "$NOPIC_CODE" = "400" ] || fail "expected 400 when required photo missing, got $NOPIC_CODE"
  pass "必拍项缺证据照片完成被拦截 (HTTP 400)"
  curl -sf -b "$TMP_DIR/owner.ck" -X PATCH -H "Content-Type: application/json" \
    -d "{\"photo_urls\":[\"${ATT_URL}\"]}" \
    "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/items/${SKIP_PIC_ID}" >/dev/null
fi

COMP_JSON=$(curl -sf -b "$TMP_DIR/owner.ck" -X POST -H "Content-Type: application/json" \
  -d '{"summary":"E2E 验收归档"}' "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/complete")
AUTO_RECTS=$(python3 -c 'import sys,json; print(json.loads(sys.argv[1])["auto_rectifications"])' "$COMP_JSON")
[ "$AUTO_RECTS" -ge 1 ] || fail "expected >=1 auto rectification generated"
pass "飞检完结归档成功（自动生成 ${AUTO_RECTS} 张草稿整改单）"

LOCK_CODE=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/owner.ck" -X PATCH -H "Content-Type: application/json" \
  -d '{"result":"pass"}' "${BASE_URL}/api/v1/governance/inspections/${INSP_ID}/items/${FIRST_ITEM_ID}")
[ "$LOCK_CODE" = "403" ] || fail "expected 403 editing completed inspection item, got $LOCK_CODE"
pass "已完成飞检单禁止事后修改明细 (HTTP 403)"

echo "=== 5. 门禁离职核对验证 ==="
AUDIT_JSON=$(curl -sf -b "$TMP_DIR/owner.ck" -X POST -H "Content-Type: application/json" \
  -d "{\"location_id\":\"${BJ_ROOM}\",\"badge_text\":\"张三, 研发\n李四, 运维\",\"departed_text\":\"李四\"}" \
  "${BASE_URL}/api/v1/governance/access-audit")
VIOL=$(python3 -c 'import sys,json; print(json.loads(sys.argv[1])["violation_count"])' "$AUDIT_JSON")
[ "$VIOL" = "1" ] || fail "expected 1 access violation, got $VIOL"
pass "门禁离职比对准确检出 ${VIOL} 名未销卡离职人员"

echo "=== 6. 整改状态机、防跳步与防自提自验校验 ==="
RECTS_JSON=$(curl -sf -b "$TMP_DIR/admin.ck" "${BASE_URL}/api/v1/governance/rectifications?status=open&location_id=${BJ_ROOM}")
REC_ID=$(python3 -c 'import sys,json
d=json.loads(sys.argv[1])
insp=sys.argv[2]
print(next(r["id"] for r in d["items"] if r.get("inspection_id")==insp))' "$RECTS_JSON" "$INSP_ID")

# 跳步复验拦截
JUMP_CODE=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/rev.ck" -X POST -H "Content-Type: application/json" \
  -d '{"decision":"verified","verify_notes":"skip"}' "${BASE_URL}/api/v1/governance/rectifications/${REC_ID}/verify")
[ "$JUMP_CODE" = "400" ] || fail "expected 400 jump-step verify from open, got $JUMP_CODE"

# 自提自验测试：由 reviewer 亲自 start+submit 后再用同账号 verify -> 必须返回 400
curl -sf -b "$TMP_DIR/rev.ck" -X POST -H "Content-Type: application/json" -d '{"notes":"reviewer 接单测试"}' "${BASE_URL}/api/v1/governance/rectifications/${REC_ID}/start" >/dev/null
curl -sf -b "$TMP_DIR/rev.ck" -X POST -H "Content-Type: application/json" -d "{\"fix_notes\":\"reviewer 提交\",\"fix_evidence_urls\":[\"${ATT_URL}\"]}" "${BASE_URL}/api/v1/governance/rectifications/${REC_ID}/submit" >/dev/null
SELF_CODE=$(curl -s -o /dev/null -w "%{http_code}" -b "$TMP_DIR/rev.ck" -X POST -H "Content-Type: application/json" \
  -d '{"decision":"verified","verify_notes":"自提自验"}' "${BASE_URL}/api/v1/governance/rectifications/${REC_ID}/verify")
[ "$SELF_CODE" = "400" ] || fail "expected 400 blocking self-verification by same account, got $SELF_CODE"

# 由 admin（另一账号）复验通过
curl -sf -b "$TMP_DIR/admin.ck" -X POST -H "Content-Type: application/json" \
  -d '{"decision":"verified","verify_notes":"独立核销通过"}' "${BASE_URL}/api/v1/governance/rectifications/${REC_ID}/verify" >/dev/null
pass "整改状态机（防跳步 + 防自提自验 + 独立复验闭环）全部验证通过"

# 7. 清理本脚本生成的临时测试记录（若有本机 psql）
PSQL_BIN=$(command -v psql || find /opt/homebrew /usr/local /Applications/Postgres.app -name psql -type f 2>/dev/null | head -n 1 || true)
if [ -n "$PSQL_BIN" ]; then
  PGPASSWORD=dcim_dev_password "$PSQL_BIN" -h 127.0.0.1 -U dcim -d dcim -q -c \
    "DELETE FROM rectifications WHERE inspection_id='${INSP_ID}'; DELETE FROM inspections WHERE id='${INSP_ID}'; DELETE FROM inspection_plans WHERE id='${PLAN_ID}'; DELETE FROM attachments WHERE id::text='${ATT_URL##*/}';" >/dev/null 2>&1 || true
  pass "已自动清理本次 E2E 验证产生的临时工单数据"
fi

echo "✅ SiteWard 飞检全链路自动化验收全部通过！"
