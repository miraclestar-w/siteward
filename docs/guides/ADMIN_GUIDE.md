# SiteWard 管理员运维与部署手册（ADMIN GUIDE）

本手册面向系统管理员，说明 **SiteWard** 的部署形态、数据库迁移、安全配置、外部数据源对接与双节点高可用（HA）验证。

---

## 1. 四种推荐运行模式

| 模式 | 适用场景 | 核心环境变量 | 依赖服务 |
| :--- | :--- | :--- | :--- |
| **极简治理模式** | 日常职场巡检、台账、整改与月报，无自建采集诉求 | `ENABLE_TELEMETRY=false` `ENABLE_SIMULATOR=false` | PostgreSQL 16 + Go 二进制 |
| **单工程全内置模式（推荐）** | 仅靠单进程完成实时监控、SNMP/Trap 采集、SSH 只读抓配置、微批保护与多 Sheet Excel 导出 | `ENABLE_TELEMETRY=true` `ENABLE_POLLER=true`（`VM_URL` / `NATS_URL` 留空） | PostgreSQL 16 + Go 二进制（内置 `tstorage` + `LocalBus` + `gosnmp`） |
| **混合同步模式** | 复用现有 `dcim-v3` / Zabbix / Home Assistant / CSV 与 Excel 同步 | `ENABLE_TELEMETRY=false` + 对接接口 + 钉钉 Webhook | PostgreSQL 16 + Go 二进制 |
| **外接集群 HA 模式** | 超大集群外接 VictoriaMetrics / NATS 与双机热备容灾 | `ENABLE_TELEMETRY=true` `VM_URL` `NATS_URL` `PEER_URLS` | PG16 + VictoriaMetrics + NATS + 2x Go + Nginx |

---

## 2. 数据库结构与幂等迁移

控制面启动时通过 PostgreSQL 全局咨询锁（`pg_advisory_lock(7042001)`）串行执行 `backend/migrations/` 下全部 9 个脚本，确保多节点同时启动零竞争：
1. `001_init.sql`：空间层级树、采集器、机柜、物模型、设备、接口、事件、配置快照、用户与 HA 节点互检/租约/演练状态/审计日志（14 张表）。
2. `002_governance.sql`：供应商、权限范围、专线、UPS 保障工位、版本化检查模板、飞检与明细、整改单、故障复盘与附件（10 张表）。
3. `003_enhancements.sql`：个人通知手机 `users.notify_phone`、钉钉全局配置 `alert_rules_config`、ISP 异常留存 `isp_minute_summaries`、95 峰值 `circuit_peak95_reports`、同步水位线 `sync_job_runs`、事件去重字段与维护窗口 `maintenance_windows`、归档表 `events_archive`、线缆/配线/双路供电（`cables`/`patch_ports`/`power_feeds`）、`locations.path_ltree`（需 `ltree` 扩展）与打印机 `peripheral_printers`。
4. `004_security_devices.sql`：扩展 `device_profiles.category` 约束，支持物理门禁主机 (`access_control`)、PoE 视频监控摄像机 (`camera`) 与智能硬盘录像机 (`nvr`)。
5. `005_infra_ap_ac_odf_ups_bat.sql`：扩展 `device_profiles.category` 约束，支持无线 AP (`ap`)、无线控制器 AC (`ac`)、ODF 光纤配线架 (`odf`) 与 UPS 外置电池扩展柜 (`ups_battery`)。
6. `006_governance_v2.sql`：职场级风险聚合视图、审计型月度飞检计划表 `inspection_plans`、整改多轮状态流转表 `rectification_transitions`、不可变月报快照 `monthly_report_snapshots` 与全局治理策略配置。
7. `007_wiki_knowledge.sql`：内置 Wiki 同步目录、多通道配置（Webhook / 飞书 / 钉钉 / Git）与故障沉淀 QA 知识库 `knowledge_qa`。
8. `008_wiki_page_versions.sql`：Wiki 活台账页面自动版本留痕 `wiki_page_versions`，记录内容哈希、修订摘要与操作人。
9. `009_partition_and_scale.sql`：将 `events_archive` 与 `audit_logs_archive` 升级为 PostgreSQL 16 按 `occurred_at` **月度声明式分区表**（含 `DEFAULT` 兜底分区），并创建 `ensure_monthly_partitions(months_ahead)` 函数自动预建当月及未来 3 个月历史分区。

---

## 3. 生产环境变量清单

| 变量名 | 说明 | 生产环境要求 |
| :--- | :--- | :--- |
| `ENV` | 运行环境 | 设为 `production` |
| `JWT_SECRET` | 会话签名密钥 | **必填，长度 ≥ 24 字符**（否则拒绝启动） |
| `CLUSTER_PEER_SECRET` | 节点互检共享密钥 (`X-Cluster-Secret`) | **必填，长度 ≥ 16 字符** |
| `DATABASE_URL` | PostgreSQL 连接串 | 建议使用独立非超级用户账号并开启受控访问 |
| `PG_MAX_CONNS` | PostgreSQL 连接池上限 | 默认 `32`（`MinConns=4`，可选范围 `8~200`） |
| `ENABLE_TELEMETRY` | 是否开启实时采控与时序存储 | `true` 时若未填 `VM_URL`/`NATS_URL`，自动使用内置 `tstorage` + `LocalBus`；`false` 降级纯 PG |
| `TSDB_DIR` | 内置 `tstorage` 磁盘数据目录 | 默认 `data/tsdb`（2 小时分区，秒级精度） |
| `TSDB_RETENTION_DAYS` | 内置 `tstorage` 数据保留天数 | 默认 `7` 天（支持配置 `1~365` 天） |
| `ENABLE_POLLER` | 是否启用内置并发 SNMP/Trap 采集池 | 默认与 `ENABLE_TELEMETRY` 同步开启，且仅在 Leader 节点运行 |
| `POLLER_WORKERS` | 内置采集池并发协程数 | 默认 `32`（可选 `4~256`），配死设备指数退避熔断（`30s ~ 300s`） |
| `POLL_INTERVAL_SEC` | 默认全局 SNMP 轮询间隔秒数 | 默认 `15`（可选 `5~300`）；单设备/物模型可设独立 `poll_interval_sec`（`5~3600s`） |
| `ENABLE_MOCK_TARGETS` | 非生产开发模式下是否启动本地 SNMP/SSH 靶机 | 仅非 `-tags nodemo` 且 `ENV!=production` 时生效；默认与 `SEED_DEMO=true` 联动，便于无真机演示 |
| `TRAP_LISTEN_ADDR` | 内置 SNMP Trap UDP 监听地址（如 `:1162`） | 留空不开启 UDP 监听；开启后自动并入 `BatchIngestor` 消重缓冲 |
| `DEVICE_SSH_USER` / `DEVICE_SSH_PASS` | 只读 SSH 抓配置的默认备用凭据 | 可选（优先使用设备属性 `protocol_cfg` 或前端弹窗输入） |
| `VM_URL` / `NATS_URL` | 可选外接 VictoriaMetrics / NATS 地址 | 留空则全内置零外部组件；填写后平滑切换为外部集群 |
| `ENABLE_SIMULATOR` | 是否允许仿真造数与演练按钮 | 生产环境固定设为 `false` |
| `SEED_DEMO` | 是否自动初始化演示账号与样例数据 | **首次测试设为 `true`，生产上线设为 `false`**（配合 `-tags nodemo` 编译） |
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

### 4.4 高并发护盾与历史分区归档
- **事件/ISP 微批攒批（`BatchIngestor`）**：通过 `POST /api/v1/governance/adapters/telemetry-batch`（支持 `X-Collector-Token` 或授权角色）及内置 SNMP Trap 接收的大量告警，先经内存缓冲与 `250ms` / `200` 条时间窗口内 `dedup_key` 消重（仅更新最新摘要与累加 `hit_count`），再由 `pgx.Batch` 单往返落库，防止告警风暴拖垮 PostgreSQL。
- **内置运行状态与报表导入导出**：管理员可查看 `GET /api/v1/system/telemetry-runtime` 实时指标，通过 `GET /api/v1/system/backup/export.xlsx` 导出 6 个标准化工作表的 Excel 盘点工作簿，或在台账页上传 `.xlsx` 批量更新专线信息；通过 `POST /api/v1/devices/{id}/collect-config` 触发设备只读 SSH 配置对比快照。
- **定期分区迁移**：系统启动时自动执行 `RunScaleMaintenance` 预建未来 3 个月 `events_archive` 与 `audit_logs_archive` 分区表并归档超期记录；亦可随时调用 `POST /api/v1/system/events/archive?days=30` 手工归档。

---

## 5. 可选外部边缘增强与 HA 验证

1. **边缘指标磁盘断点续传（可选）**：当分支机房无法直连中心或规模巨大时，可参考 [deploy/telegraf.edge.example.conf](../../deploy/telegraf.edge.example.conf) 与 [deploy/vmagent-edge.yml](../../deploy/vmagent-edge.yml)，通过 `POST /api/v1/ingest/prometheus` 或外接 `victoriametrics` 上报（需 `--profile external-tsdb`）。
2. **边缘只读配置推模式（可选）**：参考 [deploy/oxidized.edge.example.yaml](../../deploy/oxidized.edge.example.yaml)，通过 `POST /api/v1/edge/config-push` 主动推送；中心可控网络内可直接使用内置 `POST /api/v1/devices/{id}/collect-config` 免部署 Oxidized。
3. **双节点 HA 故障切换演练**：启动 Docker Compose `--profile ha` 后运行 [deploy/verify-ha.sh](../../deploy/verify-ha.sh)，验证停止 `dcim-node-1` 后 `dcim-node-2` 在 10 秒内自动接管 Leader。

## 旧角色升级

从 001 升级前先备份，清点旧 operator 所属职场。002 将该旧角色转为停用的 viewer，不自动授予全局权限。管理员按实际职责重新分配角色和范围、确认无误后再启用；已有其他角色不变。生产与演示环境禁止共用项目名、环境文件或卷。


### 只读 SSH 采集的容器配置

需要自动只读配置抓取时，在受控运行配置中设置 `DEVICE_SSH_USER`、`DEVICE_SSH_PASS`，并使用 `deploy/docker-compose.ssh.yml` 覆盖文件只读挂载已核验的 known_hosts。设置 `SSH_KNOWN_HOSTS_FILE_HOST` 为宿主文件路径；该覆盖将容器内路径设为 `/run/siteward/known_hosts`，启用严格主机密钥验证和自动备份。未提供 known_hosts 时自动抓取启动会明确失败。不要把凭据或真实主机清单提交到仓库。

```sh
docker compose -f deploy/docker-compose.prod.yml -f deploy/docker-compose.ssh.yml up -d
```


### 备份 v3 与恢复范围

v3 同时保留型号、采集器、事件、机柜承重、手工 Wiki 标记、飞检计划及附件内容。恢复时先写依赖记录；同 slug 型号保留目标库 ID 并重新映射设备及事故引用；缺文件、缺外键或文件冲突会拒绝提交。附件内容总计上限 32 MiB，manifest 与导入载荷上限 64 MiB，超限导出明确失败。v2 仍可导入，但旧包未包含的数据无法凭空恢复。自动 S3 备份按目的地分别检查成功时间；本地成功不会推迟失败的 S3 重试。

目录的标准兜底型号不猜测具体厂商、功率或 U 高。没有标准采集协议时使用 asset-only 的 `none` 协议并明确展示能力边界；原生采集当前支持 SNMP，边缘编译支持 SNMP/Modbus，其他协议返回明确未支持结果，需使用相应外部适配器。


### 构建能力与运行开关

生产 Compose 默认本地构建不加标签，与标准预构建 full 镜像能力一致，遥测和演示在运行时默认关闭。`GO_BUILD_TAGS="nodemo notelemetry"` 是明确的本地精简构建选择；该构建不包含模拟器依赖或时序实现，不能用运行开关重新打开。给精简产物单独使用镜像标签，避免与 full 镜像混淆。开启被裁剪能力会明确拒绝启动。Demo 使用 full 能力和独立数据库/卷；禁止复用生产数据。
