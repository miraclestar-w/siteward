<#
.SYNOPSIS
  SiteWard 现场网络飞检测试脚本（Windows PowerShell 5.1 / PowerShell 7 通用）
.DESCRIPTION
  在职场现场使用 Windows 笔记本实测接入网卡（Wi-Fi/有线）、默认网关、DNS 解析耗时、
  多出口专线 ICMP 丢包/延迟/抖动（Jitter）、TCP 业务端口握手耗时以及“主备切换秒数”，
  并支持一键回传至 SiteWard 平台（POST /api/v1/governance/adapters/telemetry-batch）。
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File .\scripts\fly_network_check_win.ps1
  powershell -ExecutionPolicy Bypass -File .\scripts\fly_network_check_win.ps1 -Targets "223.5.5.5,114.114.114.114" -Count 20 -FailoverWatch "223.5.5.5"
  powershell -ExecutionPolicy Bypass -File .\scripts\fly_network_check_win.ps1 -SiteWardUrl "http://127.0.0.1:8081" -LocationId "<UUID>" -User "admin" -Pass "admin123"
#>

[CmdletBinding()]
param(
  [string]$Targets = "223.5.5.5,114.114.114.114",
  [string]$Domain = "www.baidu.com",
  [int]$TcpPort = 443,
  [int]$Count = 15,
  [string]$FailoverWatch = "",
  [string]$SiteWardUrl = "",
  [string]$LocationId = "",
  [string]$User = "",
  [string]$Pass = ""
)

$ErrorActionPreference = "Stop"

function Invoke-IcmpProbe {
  param([string]$TargetHost, [int]$PingCount)
  $ping = New-Object System.Net.NetworkInformation.Ping
  $rtts = New-Object System.Collections.Generic.List[double]
  $lost = 0
  for ($i = 0; $i -lt $PingCount; $i++) {
    try {
      $reply = $ping.Send($TargetHost, 1500)
      if ($reply.Status -eq [System.Net.NetworkInformation.IPStatus]::Success) {
        $rtts.Add([double]$reply.RoundtripTime)
      } else {
        $lost++
      }
    } catch {
      $lost++
    }
    if ($i -lt $PingCount - 1) { Start-Sleep -Milliseconds 150 }
  }
  $ping.Dispose()

  $lossPct = [math]::Round(($lost / [double]$PingCount) * 100.0, 2)
  if ($rtts.Count -eq 0) {
    return [pscustomobject]@{ AvgMs = 0.0; MaxMs = 0.0; JitterMs = 0.0; LossPct = $lossPct }
  }
  $sum = 0.0; $maxV = 0.0
  foreach ($v in $rtts) { $sum += $v; if ($v -gt $maxV) { $maxV = $v } }
  $avg = $sum / $rtts.Count
  $sqSum = 0.0
  foreach ($v in $rtts) { $sqSum += [math]::Pow(($v - $avg), 2) }
  $jitter = [math]::Sqrt($sqSum / $rtts.Count)

  return [pscustomobject]@{
    AvgMs    = [math]::Round($avg, 2)
    MaxMs    = [math]::Round($maxV, 2)
    JitterMs = [math]::Round($jitter, 2)
    LossPct  = $lossPct
  }
}

$nowStr = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
Write-Host "==================================================================" -ForegroundColor Cyan
Write-Host " SiteWard 职场现场网络飞检测试 (Windows) | 时间: $nowStr" -ForegroundColor Cyan
Write-Host "==================================================================" -ForegroundColor Cyan

# 1. 本机默认网卡、IP、网关与 DNS 信息
$route = Get-NetRoute -DestinationPrefix "0.0.0.0/0" -ErrorAction SilentlyContinue | Sort-Object RouteMetric | Select-Object -First 1
$ifAlias = if ($route) { $route.InterfaceAlias } else { "未知" }
$gwIp = if ($route) { $route.NextHop } else { "" }
$localIp = ""
$dnsServers = ""
if ($route) {
  $ipObj = Get-NetIPAddress -InterfaceIndex $route.InterfaceIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($ipObj) { $localIp = $ipObj.IPAddress }
  $dnsObj = Get-DnsClientServerAddress -InterfaceIndex $route.InterfaceIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue
  if ($dnsObj -and $dnsObj.ServerAddresses) { $dnsServers = ($dnsObj.ServerAddresses -join ",") }
}

Write-Host "[1/4] 本机接入信息"
Write-Host "  接入网卡 : $ifAlias"
Write-Host "  本机 IP  : $(if ($localIp) { $localIp } else { '未获取' })"
Write-Host "  默认网关 : $(if ($gwIp) { $gwIp } else { '未检测到' })"
Write-Host "  DNS 配置 : $(if ($dnsServers) { $dnsServers } else { '未检测到' })"

# 2. 默认网关测试
Write-Host ""
Write-Host "[2/4] 局域网默认网关实测（$Count 包）"
$gwSummary = "无网关"
if ($gwIp) {
  $gwRes = Invoke-IcmpProbe -TargetHost $gwIp -PingCount $Count
  $gwSummary = "${gwIp} avg=$($gwRes.AvgMs)ms max=$($gwRes.MaxMs)ms jitter=$($gwRes.JitterMs)ms loss=$($gwRes.LossPct)%"
  Write-Host "  网关状态 : $gwSummary"
} else {
  Write-Host "  网关状态 : 未检测到默认网关" -ForegroundColor Yellow
}

# 3. 出口专线、DNS 解析与 TCP 端口握手
Write-Host ""
Write-Host "[3/4] 出口专线与 DNS / TCP 握手实测"
$overallStatus = "PASS"
$ispBatch = New-Object System.Collections.Generic.List[object]

foreach ($rawTgt in $Targets.Split(",")) {
  $tgt = $rawTgt.Trim()
  if (-not $tgt) { continue }
  $r = Invoke-IcmpProbe -TargetHost $tgt -PingCount $Count
  $tag = "正常"
  $color = "Green"
  if ($r.LossPct -gt 0 -or $r.AvgMs -ge 100 -or $r.JitterMs -ge 20) {
    $tag = "异常/波动"
    $color = "Yellow"
    if ($overallStatus -eq "PASS") { $overallStatus = "WARN" }
  }
  Write-Host ("  {0,-18} avg={1,7}ms  max={2,7}ms  jitter={3,6}ms  loss={4,5}%  [{5}]" -f $tgt, $r.AvgMs, $r.MaxMs, $r.JitterMs, $r.LossPct, $tag) -ForegroundColor $color
  if ($LocationId) {
    $ispBatch.Add(@{
      location_id = $LocationId
      target      = $tgt
      avg_ms      = $r.AvgMs
      max_ms      = $r.MaxMs
      jitter_ms   = $r.JitterMs
      loss_pct    = $r.LossPct
    })
  }
}

$swDns = [System.Diagnostics.Stopwatch]::StartNew()
$dnsMs = "FAIL"
try {
  $null = Resolve-DnsName -Name $Domain -Type A -QuickTimeout -ErrorAction Stop
  $swDns.Stop()
  $dnsMs = [math]::Round($swDns.Elapsed.TotalMilliseconds, 1)
} catch {
  $swDns.Stop()
}

$tcpMs = "FAIL"
$swTcp = [System.Diagnostics.Stopwatch]::StartNew()
try {
  $tcp = New-Object System.Net.Sockets.TcpClient
  $ar = $tcp.BeginConnect($Domain, $TcpPort, $null, $null)
  if ($ar.AsyncWaitHandle.WaitOne(3000, $false)) {
    $tcp.EndConnect($ar)
    $swTcp.Stop()
    $tcpMs = [math]::Round($swTcp.Elapsed.TotalMilliseconds, 1)
  }
  $tcp.Close()
} catch {
  $swTcp.Stop()
  $overallStatus = "FAIL"
}
if ($tcpMs -eq "FAIL") { $overallStatus = "FAIL" }
Write-Host "  DNS 解析 ($Domain): ${dnsMs} ms | TCP:${TcpPort} 握手: ${tcpMs} ms"

# 4. 可选：主备切换秒表计时模式
$failoverSummary = ""
if ($FailoverWatch) {
  Write-Host ""
  Write-Host "[4/4] 主备切换连续探测模式已启动（目标 $FailoverWatch，请拔掉主用专线，按 Ctrl+C 结束）" -ForegroundColor Yellow
  $pWatch = New-Object System.Net.NetworkInformation.Ping
  $downWatch = $null
  while ($true) {
    $ok = $false
    try {
      $rep = $pWatch.Send($FailoverWatch, 900)
      $ok = ($rep.Status -eq [System.Net.NetworkInformation.IPStatus]::Success)
    } catch { $ok = $false }

    $tLabel = Get-Date -Format "HH:mm:ss"
    if ($ok) {
      if ($null -ne $downWatch) {
        $downWatch.Stop()
        $outageSec = [math]::Round($downWatch.Elapsed.TotalSeconds, 2)
        Write-Host "`n  [$tLabel] 链路已恢复！本次主备切换中断耗时: $outageSec 秒" -ForegroundColor Green
        $failoverSummary = " | 主备切换实测=${outageSec}s"
        break
      } else {
        Write-Host -NoNewline "`r  [$tLabel] 链路正常等待切换..."
      }
    } else {
      if ($null -eq $downWatch) {
        $downWatch = [System.Diagnostics.Stopwatch]::StartNew()
        Write-Host "`n  [$tLabel] 检测到中断，开始秒表计时..." -ForegroundColor Red
      } else {
        $elSec = [math]::Round($downWatch.Elapsed.TotalSeconds, 1)
        Write-Host -NoNewline "`r  [$tLabel] 中断持续中: ${elSec}s..."
      }
    }
    Start-Sleep -Seconds 1
  }
  $pWatch.Dispose()
} else {
  Write-Host ""
  Write-Host "[4/4] 提示：如需现场测“专线主备切换秒数”，可追加 -FailoverWatch <目标IP>"
}

Write-Host ""
Write-Host "------------------------------------------------------------------"
Write-Host " 飞检实测填报摘要（可直接复制到 SiteWard 手机端“实测数值”栏）："
Write-Host " [$overallStatus] 网卡:$ifAlias | 网关:$gwSummary | DNS:${dnsMs}ms | TCP${TcpPort}:${tcpMs}ms$failoverSummary"
Write-Host "------------------------------------------------------------------"

if ($SiteWardUrl -and $LocationId -and $ispBatch.Count -gt 0) {
  if ($User -and $Pass) {
    $sess = New-Object Microsoft.PowerShell.Commands.WebRequestSession
    $loginBody = @{ username = $User; password = $Pass } | ConvertTo-Json
    $null = Invoke-RestMethod -Uri "$($SiteWardUrl.TrimEnd('/'))/api/v1/auth/login" -Method Post -ContentType "application/json" -Body $loginBody -WebSession $sess
    $batchBody = @{ isp_summaries = $ispBatch } | ConvertTo-Json -Depth 5
    $resp = Invoke-RestMethod -Uri "$($SiteWardUrl.TrimEnd('/'))/api/v1/governance/adapters/telemetry-batch" -Method Post -ContentType "application/json" -Body $batchBody -WebSession $sess
    if ($null -eq $resp.queued_isp -or $resp.queued_isp -ne $ispBatch.Count) {
      throw "SiteWard 回传未完成：发送=$($ispBatch.Count)，已入队=$($resp.queued_isp)，请保留现场记录后重试"
    }
    Write-Host " [SiteWard 已入队，尚未确认落库] queued_isp=$($resp.queued_isp)" -ForegroundColor Green
  } else {
    Write-Host " [跳过回传] 已指定 -SiteWardUrl 但未传入 -User / -Pass" -ForegroundColor Yellow
  }
}
