# SiteWard 内置时序存储、主动采控与高可用手册（MONITORING）

> **单工程免外部组件架构**：高并发采集、时序写入、只读配置快照与实时事件推送已全部内嵌至 SiteWard 单一 Go 服务端进程中，**默认仅需 PostgreSQL 16 即可运行**，无需额外部署 VictoriaMetrics、NATS、Telegraf 或 Oxidized。

---

## 1. 内置引擎开关与平滑切换

* **`ENABLE_TELEMETRY=true`（默认关闭，按需开启，内置单机闭环）**：
  * `VM_URL` 留空时，自动启动内置嵌入式 TSDB（`github.com/nakabonne/tstorage`，数据落盘于 `TSDB_DIR` / `data/tsdb`，2 小时分区 + WAL 缓冲），零外部进程消耗。
  * `NATS_URL` 留空时，自动启用进程内 `LocalBus` 通配符事件分发，实时驱动前端 WebSocket。
  * `ENABLE_POLLER=true`（需 Leader 租约）启动 32 并发原生 Go SNMPv2c/Trap 轮询池（`github.com/gosnmp/gosnmp`），并支持设备抽屉内触发基于 `golang.org/x/crypto/ssh` 的只读配置对比采集。
* **`VM_URL` / `NATS_URL` 显式配置**：多机超大集群可通过 `docker compose --profile external-tsdb up` 外接 VictoriaMetrics 与 NATS，业务接口零修改。
* **`ENABLE_TELEMETRY=false`**：纯 PG 治理降级模式。

---

## 2. 高并发写入保护与 PG16 分区归档

* **高并发微批护盾（`BatchIngestor`）**：对 SNMP Trap、批量事件与专线分钟质量采样（`POST /api/v1/governance/adapters/telemetry-batch`）实行 250ms / 200 条微批攒批、窗内 `dedup_key` 消重与满队列丢弃保护，并通过 `pgx.Batch` 单往返落库（连接池默认上限 `PG_MAX_CONNS=32`）。
* **PG16 声明式按月分区（`009_partition_and_scale.sql`）**：`events_archive` 与 `audit_logs_archive` 按 `occurred_at` 月度分区（`ensure_monthly_partitions(3)` 自动预建未来 3 个月分区），启动维护自动将超 30 天已恢复告警与超 90 天审计日志迁入历史分区表。
* **64 位流量计数器与只读配置审计**：SNMP 模板强制优先使用 `IF-MIB::ifHCInOctets` 与 `ifHCOutOctets`；只读 SSH 仅执行 `display current-configuration` / `show running-config`，并在 `MaskConfigSecrets` 脱敏且校验和变化时才保存新版本。

---

## 3. 多节点高可用与主动互检

* **Leader 租约与安全退位**：后台采集器、仿真演练与告警引擎受 `cluster_leases` 租约保护；租约续期连续失败时触发自动降级（Step Down），消除双主脑裂。
* **10 秒内故障切换**：节点间基于 `PeerHealthProbe` 维持周期性心跳互检，并在 `node_offline` 时主动接管租约。
