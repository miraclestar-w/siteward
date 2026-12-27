#!/usr/bin/env bash
# SiteWard 现场网络飞检测试脚本（macOS 版）
# 用途：在职场现场用 Mac 笔记本实测本机网络接入、默认网关、DNS 解析、专线/公网丢包抖动、TCP 业务可达性及主备切换耗时。
# 用法示例：
#   bash scripts/fly_network_check_mac.sh
#   bash scripts/fly_network_check_mac.sh --targets "223.5.5.5,114.114.114.114" --domain "www.baidu.com" --count 20
#   bash scripts/fly_network_check_mac.sh --failover-watch 223.5.5.5
#   bash scripts/fly_network_check_mac.sh --siteward-url http://127.0.0.1:8081 --location-id <UUID> --user admin --pass admin123
set -euo pipefail

TARGETS="223.5.5.5,114.114.114.114"
TEST_DOMAIN="www.baidu.com"
TCP_PORT=443
PING_COUNT=15
FAILOVER_TARGET=""
SITEWARD_URL=""
LOCATION_ID=""
SW_USER=""
SW_PASS=""

while [ $# -gt 0 ]; do
  case "$1" in
    --targets) TARGETS="$2"; shift 2 ;;
    --domain) TEST_DOMAIN="$2"; shift 2 ;;
    --port) TCP_PORT="$2"; shift 2 ;;
    --count) PING_COUNT="$2"; shift 2 ;;
    --failover-watch) FAILOVER_TARGET="$2"; shift 2 ;;
    --siteward-url) SITEWARD_URL="$2"; shift 2 ;;
    --location-id) LOCATION_ID="$2"; shift 2 ;;
    --user) SW_USER="$2"; shift 2 ;;
    --pass) SW_PASS="$2"; shift 2 ;;
    -h|--help)
      sed -n '2,8p' "$0"
      exit 0
      ;;
    *) echo "未知参数: $1" >&2; exit 1 ;;
  esac
done

TS_NOW="$(date '+%Y-%m-%d %H:%M:%S')"
echo "=================================================================="
echo " SiteWard 职场现场网络飞检测试 (macOS) | 时间: ${TS_NOW}"
echo "=================================================================="

# 1. 本机物理接口、IP 与默认网关识别
DEF_IF="$(route -n get default 2>/dev/null | awk '/interface:/{print $2}' || true)"
GW_IP="$(route -n get default 2>/dev/null | awk '/gateway:/{print $2}' || true)"
LOCAL_IP=""
if [ -n "$DEF_IF" ]; then
  LOCAL_IP="$(ipconfig getifaddr "$DEF_IF" 2>/dev/null || true)"
fi
IF_TYPE="未知"
if [ -n "$DEF_IF" ]; then
  HW_PORT="$(networksetup -listallhardwareports 2>/dev/null | awk -v dev="$DEF_IF" 'BEGIN{p=""} /Hardware Port:/{p=$0} /Device:/ && $2==dev{print p; exit}')"
  if echo "$HW_PORT" | grep -qi "Wi-Fi"; then
    SSID="$(/System/Library/PrivateFrameworks/Apple80211.framework/Versions/Current/Resources/airport -I 2>/dev/null | awk -F': ' '/ SSID/{print $2}' || true)"
    IF_TYPE="Wi-Fi (${DEF_IF}${SSID:+, SSID=${SSID}})"
  else
    IF_TYPE="有线/其他 (${DEF_IF}${HW_PORT:+, ${HW_PORT#Hardware Port: }})"
  fi
fi
DNS_LIST="$(scutil --dns 2>/dev/null | awk '/nameserver\[[0-9]+\]/{print $3}' | awk '!seen[$0]++' | paste -sd ',' - || true)"

echo "[1/4] 本机接入信息"
echo "  接入方式 : ${IF_TYPE}"
echo "  本机 IP  : ${LOCAL_IP:-未获取}"
echo "  默认网关 : ${GW_IP:-未检测到}"
echo "  DNS 配置 : ${DNS_LIST:-未检测到}"

# 封装单目标 ICMP 实测（返回 avg|max|jitter|loss）
probe_icmp() {
  local host="$1" cnt="$2"
  local raw loss stats avg maxd stddev
  raw="$(ping -c "$cnt" -i 0.2 -t 5 "$host" 2>/dev/null || true)"
  loss="$(echo "$raw" | awk -F', ' '/packet loss/{for(i=1;i<=NF;i++) if($i ~ /packet loss/) print $i}' | grep -oE '[0-9]+(\.[0-9]+)?' | head -n 1 || echo "100")"
  stats="$(echo "$raw" | awk -F'= ' '/round-trip/{print $2}' | awk '{print $1}')"
  if [ -n "$stats" ]; then
    avg="$(echo "$stats" | cut -d'/' -f2)"
    maxd="$(echo "$stats" | cut -d'/' -f3)"
    stddev="$(echo "$stats" | cut -d'/' -f4)"
  else
    avg="0"; maxd="0"; stddev="0"
  fi
  echo "${avg:-0}|${maxd:-0}|${stddev:-0}|${loss:-100}"
}

echo ""
echo "[2/4] 局域网默认网关实测（${PING_COUNT} 包）"
GW_SUMMARY="无网关"
if [ -n "$GW_IP" ]; then
  res_gw="$(probe_icmp "$GW_IP" "$PING_COUNT")"
  IFS='|' read -r gw_avg gw_max gw_jit gw_loss <<< "$res_gw"
  GW_SUMMARY="${GW_IP} avg=${gw_avg}ms max=${gw_max}ms jitter=${gw_jit}ms loss=${gw_loss}%"
  echo "  网关状态 : ${GW_SUMMARY}"
else
  echo "  网关状态 : 未获取到默认网关（请检查 DHCP / 网线）"
fi

echo ""
echo "[3/4] 出口专线与 DNS / TCP 握手实测"
OVERALL_STATUS="PASS"
ISP_JSON_ITEMS=""
IFS=',' read -ra TARGET_ARR <<< "$TARGETS"
for tgt in "${TARGET_ARR[@]}"; do
  tgt="$(echo "$tgt" | xargs)"
  [ -z "$tgt" ] && continue
  res="$(probe_icmp "$tgt" "$PING_COUNT")"
  IFS='|' read -r t_avg t_max t_jit t_loss <<< "$res"
  status_tag="正常"
  is_bad="$(awk -v l="$t_loss" -v a="$t_avg" -v j="$t_jit" 'BEGIN{print (l>0 || a>=100 || j>=20) ? 1 : 0}')"
  if [ "$is_bad" = "1" ]; then
    status_tag="异常/波动"
    OVERALL_STATUS="WARN"
  fi
  printf "  %-18s avg=%7sms  max=%7sms  jitter=%6sms  loss=%5s%%  [%s]\n" \
    "$tgt" "$t_avg" "$t_max" "$t_jit" "$t_loss" "$status_tag"
  if [ -n "$LOCATION_ID" ]; then
    item=$(printf '{"location_id":"%s","target":"%s","avg_ms":%s,"max_ms":%s,"jitter_ms":%s,"loss_pct":%s}' \
      "$LOCATION_ID" "$tgt" "$t_avg" "$t_max" "$t_jit" "$t_loss")
    ISP_JSON_ITEMS="${ISP_JSON_ITEMS:+${ISP_JSON_ITEMS},}${item}"
  fi
done

# DNS 解析耗时 + TCP 端口握手耗时
DNS_MS="N/A"
if command -v dig >/dev/null 2>&1; then
  DNS_MS="$(dig +stats +time=2 "$TEST_DOMAIN" 2>/dev/null | awk '/Query time:/{print $4}' | head -n 1 || echo "超时")"
fi
TCP_MS="$(python3 - "$TEST_DOMAIN" "$TCP_PORT" <<'PY'
import socket, sys, time
host, port = sys.argv[1], int(sys.argv[2])
t0 = time.perf_counter()
try:
    with socket.create_connection((host, port), timeout=3):
        print(f"{(time.perf_counter()-t0)*1000:.1f}")
except Exception:
    print("FAIL")
PY
)"
echo "  DNS 解析 (${TEST_DOMAIN}): ${DNS_MS} ms | TCP:${TCP_PORT} 握手: ${TCP_MS} ms"
if [ "$TCP_MS" = "FAIL" ]; then
  OVERALL_STATUS="FAIL"
fi

# 4. 可选：主备切换中断实测模式（用于现场拔主线测主备切换秒数）
FAILOVER_SUMMARY=""
if [ -n "$FAILOVER_TARGET" ]; then
  echo ""
  echo "[4/4] 主备切换连续探测模式已启动（目标 ${FAILOVER_TARGET}，请拔掉主用专线，按 Ctrl+C 结束）"
  down_start=""
  max_outage="0"
  while true; do
    now_s="$(python3 -c 'import time; print(f"{time.time():.3f}")')"
    if ping -c 1 -W 900 "$FAILOVER_TARGET" >/dev/null 2>&1; then
      if [ -n "$down_start" ]; then
        outage="$(python3 -c "print(f'{${now_s}-${down_start}:.2f}')")"
        max_outage="$outage"
        echo "  [$(date '+%H:%M:%S')] 链路已恢复！本次主备切换中断耗时: ${outage} 秒"
        FAILOVER_SUMMARY=" | 主备切换实测=${outage}s"
        break
      else
        printf "\r  [%s] 链路正常等待切换..." "$(date '+%H:%M:%S')"
      fi
    else
      if [ -z "$down_start" ]; then
        down_start="$now_s"
        echo ""
        echo "  [$(date '+%H:%M:%S')] 检测到中断，开始秒表计时..."
      else
        elapsed="$(python3 -c "print(f'{${now_s}-${down_start}:.1f}')")"
        printf "\r  [%s] 中断持续中: %ss..." "$(date '+%H:%M:%S')" "$elapsed"
      fi
    fi
    sleep 1
  done
else
  echo ""
  echo "[4/4] 提示：如需现场测“专线主备切换秒数”，可追加 --failover-watch <目标IP>"
fi

echo ""
echo "------------------------------------------------------------------"
echo " 飞检实测填报摘要（可直接复制到 SiteWard 手机端“实测数值”栏）："
echo " [${OVERALL_STATUS}] ${IF_TYPE} | 网关:${GW_SUMMARY} | DNS:${DNS_MS}ms | TCP${TCP_PORT}:${TCP_MS}ms${FAILOVER_SUMMARY}"
echo "------------------------------------------------------------------"

# 可选自动回传 SiteWard 平台
if [ -n "$SITEWARD_URL" ] && [ -n "$LOCATION_ID" ] && [ -n "$ISP_JSON_ITEMS" ]; then
  CK_FILE="$(mktemp)"
  trap 'rm -f "$CK_FILE"' EXIT
  if [ -n "$SW_USER" ] && [ -n "$SW_PASS" ]; then
    curl -sf -c "$CK_FILE" -H "Content-Type: application/json" \
      -d "{\"username\":\"${SW_USER}\",\"password\":\"${SW_PASS}\"}" \
      "${SITEWARD_URL%/}/api/v1/auth/login" >/dev/null
    RESP=$(curl -sf -b "$CK_FILE" -X POST -H "Content-Type: application/json" \
      -d "{\"isp_summaries\":[${ISP_JSON_ITEMS}]}" \
      "${SITEWARD_URL%/}/api/v1/governance/adapters/telemetry-batch")
    EXPECTED=$(printf '%s' "$ISP_JSON_ITEMS" | awk -F '"location_id"' '{print NF-1}')
    QUEUED=$(printf '%s' "$RESP" | sed -nE 's/.*"queued_isp"[[:space:]]*:[[:space:]]*([0-9]+).*/\1/p')
    if [ "$QUEUED" != "$EXPECTED" ]; then
      echo " [回传未完成] 发送=$EXPECTED，已入队=${QUEUED:-未知}；请保留现场记录后重试"
      exit 1
    fi
    echo " [SiteWard 已入队，尚未确认落库] queued_isp=$QUEUED"
  else
    echo " [跳过回传] 已指定 --siteward-url 但未传入 --user/--pass"
  fi
fi
