# SiteWard 管理员运维与部署手册（ADMIN GUIDE）

本手册面向系统管理员，说明 **SiteWard** 的部署形态、数据库迁移、安全配置、外部数据源对接与双节点高可用（HA）验证。

---

## 1. 三种推荐运行模式

| 模式 | 适用场景 | 核心环境变量 | 依赖服务 |
| :--- | :--- | :--- | :--- |
| **极简治理模式** | 日常职场巡检、台账、整改与月报，无自建采集诉求 | `ENABLE_TELEMETRY=false` `ENABLE_SIMULATOR=false` | PostgreSQL 16 + Go 二进制 |
| **混合同步模式（推荐）** | 复用现有 `dcim-v3` / Zabbix / Home Assistant / CSV 与钉钉通知 | `ENABLE_TELEMETRY=false` + 对接接口 + 钉钉 Webhook | PostgreSQL 16 + Go 二进制 |
| **全量监控与 HA 模式** | 实时 64 位流量曲线、WebSocket 推送、NAT 边缘采集、双机容灾 | `ENABLE_TELEMETRY=true` `VM_URL` `NATS_URL` `PEER_URLS` | PG16 + VictoriaMetrics + NATS + 2x Go + Nginx |

---

## 2. 数据库结构与幂等迁移

控制面启动时通过 PostgreSQL 全局咨询锁（`pg_advisory_lock(7042001)`）串行执行 `backend/migrations/` 下全部脚本，确保多节点同时启动零竞争：
1. `001_init.sql`：空间层级树、采集器、机柜、物模型、设备、接口、事件、配置快照、用户与 HA 节点互检/租约/演练状态/审计日志（14 张表）。
2. `002_governance.sql`：供应商、权限范围、专线、UPS 保障工位、版本化检查模板、飞检与明细、整改单、故障复盘与附件（10 张表）。
3. `003_enhancements.sql`：个人通知手机 `users.notify_phone`、钉钉全局配置 `alert_rules_config`、ISP 异常留存 `isp_minute_summaries`、95 峰值 `circuit_peak95_reports`、同步水位线 `sync_job_runs`、事件去重字段与维护窗口 `maintenance_windows`、归档表 `events_archive`、线缆/配线/双路供电（`cables`/`patch_ports`/`power_feeds`）、`locations.path_ltree`（需 `ltree` 扩展）与打印机 `peripheral_printers`。
4. `004_security_devices.sql`：扩展 `device_profiles.category` 约束，支持物理门禁主机 (`access_control`)、PoE 视频监控摄像机 (`camera`) 与智能硬盘录像机 (`nvr`)。
5. `005_infra_ap_ac_odf_ups_bat.sql`：扩展 `device_profiles.category` 约束，支持无线 AP (`ap`)、无线控制器 AC (`ac`)、ODF 光纤配线架 (`odf`) 与 UPS 外置电池扩展柜 (`ups_battery`)。

---

## 3. 生产环境变量清单

| 变量名 | 说明 | 生产环境要求 |
| :--- | :--- | :--- |
| `ENV` | 运行环境 | 设为 `production` |
| `JWT_SECRET` | 会话签名密钥 | **必填，长度 ≥ 24 字符**（否则拒绝启动） |
| `CLUSTER_PEER_SECRET` | 节点互检共享密钥 (`X-Cluster-Secret`) | **必填，长度 ≥ 16 字符** |
| `DATABASE_URL` | PostgreSQL 连接串 | 建议使用独立非超级用户账号并开启受控访问 |
| `ENABLE_TELEMETRY` | 是否连接 VictoriaMetrics 与 NATS | `false` 时自动跳过 VM/NATS 降级为纯 PG |
| `ENABLE_SIMULATOR` | 是否允许仿真造数与演练按钮 | 生产环境固定设为 `false` |
| `SEED_DEMO` | 是否自动初始化演示账号与样例数据 | **首次测试设为 `true`，生产上线设为 `false`** |
| `ALLOWED_ORIGINS` | WebSocket Origin 白名单 | 填写实际访问域名，逗号分隔 |
| `LISTEN_ADDR` | HTTP 监听端口 | 默认 `:8081`（Docker 内为 `:8080`） |
| `NODE_ID` / `NODE_ADVERTISE_URL` / `PEER_URLS` | 集群节点 ID 与互检地址 | 双节点互相填写对端 URL |

---

## 4. 关键运维机制与接口

### 4.1 业务时区与统计口径
- 逾期判断与日/月聚合统一使用 `Asia/Shanghai` 自然日及半开区间 `[T00:00:00+08:00, 次日T00:00:00+08:00)`，避免服务器或数据库系统时区差异造成统计偏移。
- 95 消峰核算严格按「降序剔除前 `floor(n * 0.05)` 最高采样点」计算，与 `dcim-v3` 口径保持一致。

### 4.2 外部同步水位线保护
- 接口 `POST /api/v1/governance/adapters/external-sync` 与 `sync_job_runs` 严格区分 `success`、`partial`、`failed`。
- 只有 `status = success` 时才推进 `last_success_watermark`；`partial` 或 `failed` 时保留上一次成功水位线，防止局部超时导致后续同步漏数。

### 4.3 钉钉推送与维护窗口
- 管理员在「节点与采集 → 通知与历史数据维护」配置钉钉机器人 Webhook、节流间隔与恢复通知，可一键发送测试消息验证连通性。
- 计划割接前在「告警 → 维护窗口」添加静默时间段，期间产生的设备告警将标记 `suppressed = true` 且不触发冗余噪音。

### 4.4 历史事件归档
- 定期点击「节点与采集 → 归档 30 天前历史事件」（调用 `POST /api/v1/system/events/archive?days=30`），将已解决历史事件在单事务内原子迁移至 `events_archive`，保持 `events` 主表轻量高速。

---

## 5. 分支机构 NAT 边缘部署与 HA 验证

1. **边缘指标磁盘断点续传**：参考 [deploy/telegraf.edge.example.conf](./deploy/telegraf.edge.example.conf) 与 [deploy/vmagent-edge.yml](./deploy/vmagent-edge.yml)，边缘 Telegraf 先推送本地 `vmagent`，断网期间写入 `/var/lib/vmagent-queue` 磁盘队列，链路恢复后自动续传。
2. **边缘只读配置推模式**：参考 [deploy/oxidized.edge.example.yaml](./deploy/oxidized.edge.example.yaml)，分支机房内就近 SSH 只读采集配置，通过 `POST /api/v1/edge/config-push` 主动推送至中心控制面。
3. **双节点 HA 故障切换演练**：启动 Docker Compose `--profile ha` 后运行 [deploy/verify-ha.sh](./deploy/verify-ha.sh)，验证停止 `dcim-node-1` 后 `dcim-node-2` 在 10 秒内自动接管 Leader。
