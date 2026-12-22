# SiteWard 可选监控、边缘采集与高可用手册（MONITORING）

> **模块定位与维护边界**：监控与仿真子系统定位为**可插拔证据底座**，已进入**功能冻结（Bugfix Only）**状态；职场治理主航道不依赖时序库运行。生产部署建议使用 `-tags nodemo` 编译服务端以剥离所有演示造数代码。

---

## 1. 启用与优雅降级开关

* `ENABLE_TELEMETRY=true`（需配合 `VM_URL` 与 `NATS_URL`）：启用实时流量曲线、机房温湿度/功耗映射、WebSocket 增量推送及边缘 Telegraf 配置推送。
* `ENABLE_TELEMETRY=false`（默认极简模式）：仅需 PostgreSQL 16，自动隐藏仿真演练并降级实时速率查询为安全空集。
* **演示数据隔离**：`backend/cmd/server/seed_demo.go` 与 `backend/internal/store/*seed*.go` 已全部标记 `//go:build !nodemo`；生产容器（`deploy/Dockerfile.backend`）构建时携带 `-tags nodemo`。

---

## 2. 采集规范与 NAT 边缘推送

* **64 位流量计数器**：所有 SNMP 交换机/路由器模板强制使用 `IF-MIB::ifHCInOctets` 与 `ifHCOutOctets`，规避千兆/万兆口 32 位计数器溢出翻转。
* **安全脱敏与边缘认证**：下发给边缘采集器（Telegraf / SNMP Trapd）的配置文件在返回前通过 `MaskConfigSecrets` 自动遮蔽明文密钥，并通过 `X-Collector-Token` 对边缘心跳与拉取配置进行鉴权。

---

## 3. 多节点高可用与主动互检

* **Leader 租约与安全退位**：后台定时同步与告警引擎由 `cluster_leases` 租约保护；租约续期连续失败时触发自动降级（Step Down）回调，消除双主脑裂。
* **10 秒内故障切换**：节点间基于 `PeerHealthProbe` 维持周期性心跳互检，并在 `node_offline` 时主动接管租约与事件推送。
