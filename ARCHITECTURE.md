# SiteWard — 多城市职场基础设施治理与可观测平台架构设计（ARCHITECTURE）

> **核心定位（单工程全内置 · 治理为核心、监控可插拔）**：
> * **主航道（日常治理闭环，最小部署仅需 Go + PostgreSQL 16）**：覆盖「标准（版本化验收细则） → 台账（职场/专线/供应商/机柜设备/UPS 保障工位 + Excel `.xlsx` 双向导入导出） → 飞检与手机端现场验收 → 整改与复验闭环 → 故障复盘与跨职场同类排查 → Wiki 自动版本沉淀与月报归档」。
> * **内置采集与时序底座（免外部 TSDB/NATS/Telegraf/Oxidized，也可按需外接）**：控制面默认内置嵌入式时序库（`tstorage`）、32 并发原生 SNMPv2c/Trap 采集池（`gosnmp`）、只读 SSH 配置对比快照（`x/crypto/ssh`）、进程内 `LocalBus` 以及防风暴 `BatchIngestor` + PG16 月度分区；当规模扩展到多中心时，填上 `VM_URL` / `NATS_URL` 即可平滑外接 VictoriaMetrics 与 NATS。

---

## 1. 系统总体架构

平台支持 **单工程内置一体化**（零额外中间件，仅需 PostgreSQL 16）与 **分布式边缘推流 + 多节点 HA** 两种形态：

```mermaid
flowchart LR
    subgraph Devices["多城市职场 / 机房硬件 (无需强制边缘组件)"]
        NET["网络设备<br/>Huawei / Cisco / H3C / RFC<br/>(SNMPv2c/v3, Trap, 只读 SSH)"]
        PWR["供配电与动环<br/>UPS 主机+电池 / PDU / 温湿度 / 水浸 / 门禁 / AP"]
    end

    subgraph Core["SiteWard 单二进制 Go 核心控制面 (多节点 HA)"]
        POL["内置 Poller 引擎 (16并发 gosnmp + Trap)<br/>+ 内置只读 SSH 配置采集 (x/crypto/ssh)"]
        BATCH["BatchIngestor 微批护盾<br/>(250ms/200条窗内消重 · pgx.Batch)"]
        TSDB["内置 EmbeddedTSDB (tstorage WAL+分区)<br/>*配置 VM_URL 时可无缝切外接 VictoriaMetrics"]
        BUS["内置 LocalBus 事件分发<br/>*配置 NATS_URL 时可无缝切 NATS"]
        PG["PostgreSQL 16<br/>(资产 / 治理 / Wiki 版本 / 租约 / 月度分区归档)"]
        API["REST (BFF + Excel xlsx) / RBAC / WS"]

        NET & PWR <--> POL
        POL --> TSDB & BATCH
        BATCH --> PG & BUS
        API <--> PG & TSDB & BUS
    end

    subgraph Web["现代化前端（React 19 + TS + URL 路由 + 全局抽屉）"]
        UI["风险总览 -> 建筑与供电平面图 -> 2D机柜交互面板<br/>-> 右侧全局 Inspector (端口/流量/只读抓配置) / Excel 导入导出"]
    end

    API <-- "REST + WebSocket + Excel(.xlsx)" --> UI
```

---

## 2. 技术栈选型与组件分工

| 层级 | 组件选型 | 职责 | 选型理由（性能与扩展性） |
| :--- | :--- | :--- | :--- |
| **核心控制面** | **Go 1.25 (`net/http` + `pgx/v5`)** | 资产 CRUD、治理闭环、物模型编排、实时指标查询、WebSocket、RBAC 与运行态状态面 | 单二进制零运行时依赖，高并发协程天然承载多机房采集与 API 网关 |
| **内置采集与只读审计** | **`gosnmp` + `x/crypto/ssh` (`internal/poller`)** | Leader 独占 32 并发 SNMP 64 位计数器/Trap 采集、TCP 探测与只读 SSH 配置 Diff（内置替代 Telegraf/Oxidized） | 免去分支/中心维护独立 Telegraf 与 Oxidized 容器；仍兼容边缘 `POST /api/v1/ingest/prometheus` 上报 |
| **防风暴微批引擎** | **`BatchIngestor` (`internal/store/batch_ingestor.go`)** | 250ms / 200 条微批聚合、同窗 `dedup_key` 消重、满队列过载丢弃计数与 `pgx.Batch` 批量落库 | 将海量突发告警与 ISP 分钟采样压缩为单次数据库往返，保护 PG 连接池（默认 `MaxConns=32`） |
| **业务与分区归档库** | **PostgreSQL 16+** | 资产/治理台账、`JSONB` 扩展字段、Wiki 历史版本、Leader 租约与 `009_partition_and_scale.sql` 按月分区归档 | 强关系事务一致 + `events_archive` / `audit_logs_archive` 原生 Range 分区防历史膨胀 |
| **内置时序指标库** | **`nakabonne/tstorage`（可选外接 VictoriaMetrics）** | 持久化设备流量速率、光功率、UPS 负载、温湿度，内置 Prometheus 文本入库与 PromQL 范围查询 | 单机/中小多职场集群零外部进程；配置 `VM_URL` 后无缝切换 VictoriaMetrics |
| **事件总线与消息分发** | **`LocalBus`（可选外接 NATS）** | 实时告警广播、状态变更增量推送至 WebSocket | 默认免装 NATS 进程；多机扩展配置 `NATS_URL` 后自动切换集群总线 |
| **报表导出与导入** | **`xuri/excelize/v2` (`internal/store/excel_pg.go`)** | 生成 6 工作表（冻结/筛选/样式）盘点工作簿及批量 `.xlsx` 专线导入 | 纯 Go 生成真实 `.xlsx` 无需外部 Office/Python 依赖 |
| **现代化前端** | **React 19 + TypeScript + Vite + Tailwind CSS** | 2D 机房/供电路线图、2D 机柜正反面、SVG 交互端口面板、治理工作台与配置 Diff | 搭配 ECharts 与 SVG/Konva 可缩放拖拽画布；表结构预留 3D 坐标便于后续扩展 |

---

## 3. 多厂商高兼容架构（三层兼容金字塔）

为了做到**“起初聚焦 Huawei / Cisco 与常见动环，但无需改代码即可兼容任意厂商设备”**，平台严格采用 **声明式物模型（Device Profile）+ 三层兼容回退机制**：

```text
Layer 3: 型号级精准 Profile（catalog/profiles/<vendor>-<model>.yaml）
         └─ 精准端口面板布局、专属私有 OID（光模块 DOM、堆叠状态、电源风扇、业务指标）
              ↓ 未命中型号时自动回退
Layer 2: 厂商族级驱动 Overlay（Huawei 1.3.6.1.4.1.2011 / Cisco .9 / H3C .25506 / APC .318 / Vertiv .476）
         └─ 通过 SNMP sysObjectID 前缀自动识别厂商，套用厂商通用 CPU/内存/温度/电源/Trap 映射
              ↓ 未知厂商时自动回退
Layer 1: 国际标准协议兜底（Generic RFC / Standard Profiles）
         └─ 网络设备: RFC 1213/2863 (IF-MIB 64位流量、接口状态、LLDP-MIB)
         └─ UPS 设备: RFC 1628 (UPS-MIB 输入/输出电压、负载、电池电量、供电模式)
         └─ 服务器:   DMTF Redfish REST API / IPMI / HOST-RESOURCES-MIB
         └─ 动环传感器: 标准 Modbus 功能码 02/03/04 寄存器模板 + MQTT JSONPath 模板
```

### 3.1 采集适配与标准化指标规范

无论底层硬件走 SNMP、Modbus、Redfish 还是 MQTT，采集器都会在边缘端映射为**平台统一标准指标名（Canonical Metrics）**写入 VictoriaMetrics，确保前后端与告警规则完全厂商无关：

| 设备类别 | 统一标准指标名（仿真器与 Telegraf 严格一致） | 形态与单位 | 稳定标签（Labels） |
| :--- | :--- | :--- | :--- |
| **网络接口** | `dcim_if_in_octets_total` / `dcim_if_out_octets_total` | **64位累加计数器 (Bytes)**，查询侧用 `rate(...[1m])*8` 算 bps | `device_id, if_name` |
| **网络接口** | `dcim_if_oper_status` / `dcim_if_admin_status` | `1=up, 2=down, 3=testing` | `device_id, if_name` |
| **网络接口** | `dcim_if_in_errors_total` / `dcim_if_out_discards_total` | 累加计数器 (packets) | `device_id, if_name` |
| **光模块 DOM** | `dcim_if_optical_rx_dbm` / `dcim_if_optical_tx_dbm` | Gauge (`dBm`) | `device_id, if_name` |
| **设备健康** | `dcim_dev_cpu_pct` / `dcim_dev_mem_pct` / `dcim_dev_temp_c` / `dcim_dev_power_w` | `%` / `°C` / `W` | `device_id` |
| **UPS 供电** | `dcim_ups_load_pct` / `dcim_ups_battery_pct` / `dcim_ups_runtime_min` | `%` / `min` | `device_id` |
| **UPS 电力** | `dcim_ups_input_v` / `dcim_ups_output_v` / `dcim_ups_source_mode` | `V` / `1=市电,2=电池,3=旁路` | `device_id` |
| **智能 PDU** | `dcim_pdu_power_w` / `dcim_pdu_current_a` / `dcim_pdu_voltage_v` | `W` / `A` / `V` | `device_id` |
| **温湿度** | `dcim_env_temp_c` / `dcim_env_humi_pct` | `°C` / `%RH` | `device_id` |
| **水浸/安防** | `dcim_env_water_leak` / `dcim_env_leak_dist_m` / `dcim_env_door_open` | `0=正常, 1=告警, 2=断线` / `m` | `device_id` |

> **标签稳定性原则**：时序指标只打稳定的 `device_id`（与端口的 `if_name`），不在指标中冗余打容易变更的 `room_id`/`location_id` 或易漂移的 `ifIndex`；层级聚合由控制面 BFF 按 PG 资产归属集合查询完成，设备搬迁机柜历史曲线不断裂。

### 3.2 主动采集 + 被动接收双通道设计

1. **主动轮询（Pull）**：Telegraf 按 Profile 周期轮询（接口流量 15~30s、设备健康 60s、UPS/温湿度 15~30s、Modbus 水浸 5s）。
2. **被动接收（Push）**：
   * **SNMP Trap**（UDP 162）：第一时间捕获 `linkDown`/`linkUp`、`entConfigChange`、UPS `upsTrapOnBattery`、电源/风扇故障。
   * **Syslog**（UDP/TCP 514）：捕获 Huawei/Cisco 配置提交日志（触发 Oxidized 立即增量拉取配置）、端口震荡日志。
   * **MQTT / HTTP Webhook**：动环边缘网关在**水浸触发、门磁打开、烟感报警**瞬间毫秒级推送，直接经 NATS 广播到前端 WebSocket 弹窗并落库。

---

## 4. 核心数据库模型（PostgreSQL 16）

精简复刻 NetBox 的核心资产拓扑关系，全表通过 `attrs JSONB` 支持用户在线自由扩展/修改条目，并预留 3D 坐标字段。

```sql
-- 1. 空间层级树：城市 -> 楼栋 -> 楼层 -> 机房
CREATE TABLE locations (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id     UUID REFERENCES locations(id) ON DELETE CASCADE,
    type          TEXT NOT NULL CHECK (type IN ('city', 'building', 'floor', 'room')),
    code          TEXT UNIQUE NOT NULL,
    name          TEXT NOT NULL,
    geo_lat       DOUBLE PRECISION,
    geo_lng       DOUBLE PRECISION,
    floorplan_cfg JSONB NOT NULL DEFAULT '{}'::jsonb, -- 机房尺寸(m)、2D网格/背景图、3D层高
    attrs         JSONB NOT NULL DEFAULT '{}'::jsonb, -- 联系人、地址、机房等级等自由扩展字段
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 2. 边缘采集器节点（归属楼栋或机房）
CREATE TABLE collectors (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id    UUID NOT NULL REFERENCES locations(id),
    name           TEXT NOT NULL,
    mode           TEXT NOT NULL CHECK (mode IN ('edge_telegraf', 'simulator', 'central')),
    status         TEXT NOT NULL DEFAULT 'offline',
    version        TEXT,
    last_heartbeat TIMESTAMPTZ,
    config_hash    TEXT,
    attrs          JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- 3. 机柜（同时预留 2D 平面坐标与 3D 空间坐标）
CREATE TABLE racks (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id        UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    code           TEXT NOT NULL,
    name           TEXT NOT NULL,
    u_height       INT NOT NULL DEFAULT 42,
    width_mm       INT NOT NULL DEFAULT 600,
    depth_mm       INT NOT NULL DEFAULT 1000,
    rated_power_w  INT NOT NULL DEFAULT 5000,
    pos_x          DOUBLE PRECISION NOT NULL DEFAULT 0, -- 2D/3D X坐标(米)
    pos_y          DOUBLE PRECISION NOT NULL DEFAULT 0, -- 2D/3D Y坐标(米)
    pos_z          DOUBLE PRECISION NOT NULL DEFAULT 0, -- 预留3D高度
    rotation_deg   DOUBLE PRECISION NOT NULL DEFAULT 0, -- 朝向角度(0/90/180/270)
    attrs          JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (room_id, code)
);

-- 4. 标准设备物模型（高扩展核心，与 catalog/profiles/*.yaml 同步）
CREATE TABLE device_profiles (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             TEXT UNIQUE NOT NULL, -- 如 huawei-s5735-l48t4x-a1
    category         TEXT NOT NULL CHECK (category IN (
        'switch', 'router', 'firewall', 'server', 'ups', 'ups_battery', 'pdu',
        'temp_humi', 'water_leak', 'io_module', 'gateway',
        'access_control', 'camera', 'nvr', 'ap', 'ac', 'odf'
    )),
    vendor           TEXT NOT NULL,
    model            TEXT NOT NULL,
    u_size           NUMERIC(3,1) NOT NULL DEFAULT 1, -- 0表示0U竖装PDU或非机架传感器
    is_full_depth    BOOLEAN NOT NULL DEFAULT false,
    rated_power_w    INT DEFAULT 0,
    specs            JSONB NOT NULL DEFAULT '{}'::jsonb, -- 交换容量、转发率、功率因数、量程精度等
    front_image_url  TEXT,                               -- 本地SVG路径或NetBox devicetype-library图片
    rear_image_url   TEXT,
    port_layout      JSONB NOT NULL DEFAULT '[]'::jsonb, -- 前后面板端口坐标与类型定义
    collect_template JSONB NOT NULL DEFAULT '{}'::jsonb, -- SNMP OID / Modbus寄存器 / Redfish / MQTT映射
    custom_schema    JSONB NOT NULL DEFAULT '{}'::jsonb, -- 前端动态编辑表单JSON Schema
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 5. 设备实例（机柜内设备 & 机房内墙挂/地面传感器统一管理）
CREATE TABLE devices (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id        UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    rack_id        UUID REFERENCES racks(id) ON DELETE SET NULL, -- 温湿度/水浸可挂机柜也可独立放置机房
    u_position     INT,                                          -- 机柜起始U位(从底部1开始)
    mount_face     TEXT DEFAULT 'front' CHECK (mount_face IN ('front', 'rear', 'side', 'room')),
    room_pos_x     DOUBLE PRECISION,                             -- 非机柜传感器在机房平面图的位置
    room_pos_y     DOUBLE PRECISION,
    profile_id     UUID NOT NULL REFERENCES device_profiles(id),
    collector_id   UUID REFERENCES collectors(id),
    name           TEXT NOT NULL,
    asset_tag      TEXT,
    serial_number  TEXT,
    mgmt_ip        INET,
    protocol_cfg   JSONB NOT NULL DEFAULT '{}'::jsonb, -- SNMP community/v3凭证引用、Modbus slave_id/port、MQTT topic
    status         TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('online', 'warning', 'critical', 'offline', 'maintenance', 'unknown')),
    attrs          JSONB NOT NULL DEFAULT '{}'::jsonb, -- 用户可随时修改的自定义条目(维保日期/业务归属/备注等)
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 6. 接口与物理连线（覆盖网口、光口、管理口及 UPS->PDU->设备 供电口）
CREATE TABLE interfaces (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id         UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    name              TEXT NOT NULL, -- 如 GigabitEthernet0/0/1, 10GE1/0/1, Outlet-01
    if_index          INT,           -- SNMP ifIndex
    port_category     TEXT NOT NULL CHECK (port_category IN ('ethernet', 'sfp', 'sfp_plus', 'sfp28', 'qsfp28', 'mgmt', 'console', 'power_in', 'power_out', 'sensor_io')),
    speed_mbps        INT DEFAULT 0,
    admin_status      TEXT DEFAULT 'up',
    oper_status       TEXT DEFAULT 'down',
    mac_address       MACADDR,
    ip_addresses      JSONB DEFAULT '[]'::jsonb,
    vlan_info         JSONB DEFAULT '{}'::jsonb, -- access/trunk, pvid, allowed_vlans
    description       TEXT DEFAULT '',
    peer_interface_id UUID REFERENCES interfaces(id) ON DELETE SET NULL,
    cable_type        TEXT,          -- cat6a / om4_lc / dac / power_c13
    cable_color       TEXT,
    attrs             JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (device_id, name)
);

-- 7. 波动与告警事件表（链路抖动、流量突增、配置变更、水浸、UPS切换）
CREATE TABLE events (
    id           BIGSERIAL PRIMARY KEY,
    occurred_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ,
    location_id  UUID NOT NULL REFERENCES locations(id),
    device_id    UUID REFERENCES devices(id) ON DELETE CASCADE,
    interface_id UUID REFERENCES interfaces(id) ON DELETE CASCADE,
    event_type   TEXT NOT NULL CHECK (event_type IN (
        'link_down', 'link_up', 'link_flap',
        'traffic_spike', 'traffic_drop', 'error_burst', 'optical_degraded',
        'config_diff', 'ups_on_battery', 'ups_overload',
        'temp_high', 'humi_abnormal', 'water_leak', 'device_offline'
    )),
    severity     TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'critical')),
    source       TEXT NOT NULL, -- snmp_trap / polling_diff / vmalert / oxidized / mqtt / simulator
    summary      TEXT NOT NULL,
    detail       JSONB NOT NULL DEFAULT '{}'::jsonb, -- 变更前后的数值、流量峰值、Diff摘要等
    acked_by     UUID,
    acked_at     TIMESTAMPTZ
);
CREATE INDEX idx_events_device_time ON events (device_id, occurred_at DESC);
CREATE INDEX idx_events_interface_time ON events (interface_id, occurred_at DESC);
CREATE INDEX idx_events_location_time ON events (location_id, occurred_at DESC);

-- 8. 设备配置快照（只读审计 + 历史 Diff，对接 Oxidized Git 或本地快照）
CREATE TABLE config_snapshots (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id   UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    version_ref TEXT NOT NULL, -- Git commit SHA 或递增版本号
    captured_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    source      TEXT NOT NULL DEFAULT 'oxidized',
    checksum    TEXT NOT NULL,
    content     TEXT NOT NULL, -- 完整脱敏配置文本
    diff_summary TEXT
);
CREATE INDEX idx_config_device_time ON config_snapshots (device_id, captured_at DESC);

-- 9. 用户与基础 RBAC（单租户内部团队）
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
    is_active     BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## 5. 可视化与图片资产策略

针对硬件面板与设备图片，采用 **“双轨资产方案”**，兼顾颜值、交互精度与版权合规：

1. **首选：高精度参数化 SVG 面板图（已内置于 `catalog/assets/`）**
   * **优势**：无限放大不失真、文件极小（2~8KB）、可与前端直接联动——**每一个交换机端口/UPS 指示灯都能直接绑定实时状态（绿/橙/红闪烁）与鼠标悬停/点击事件**，且无商业照片版权风险。
2. **增强：兼容导入 `netbox-community/devicetype-library` 官方真机正反面图**
   * 开源社区 `https://github.com/netbox-community/devicetype-library` 收录了数千款 Cisco / Huawei / Dell / HPE / APC / Vertiv 的 YAML 规格与正反面机柜立面图（`elevation-images/`）。
   * 我们的 `device_profiles` 表和 YAML 规范原生兼容其字段（`front_image_url` / `rear_image_url` / `u_size` / `interfaces`），后续可一键编写同步脚本批量导入真机立面图，覆盖显示在 2D 机柜 U 位视图中。

---

## 6. 多节点部署、节点互检与高可用（HA）架构

为满足多城市关键基础设施监控的高可用诉求，平台在 **控制面（Center）** 与 **边缘采集侧（Edge）** 均原生支持多节点部署与主动互检：

```mermaid
flowchart TB
    LB["Nginx / HAProxy / Keepalived VIP<br/>(HTTP / WebSocket 负载均衡 + 故障摘除)"]
    N1["dcim-node-1 (Leader)<br/>API + WS + 规则/仿真任务"]
    N2["dcim-node-2 (Standby/Active API)<br/>API + WS + 随时接管 Leader"]
    N3["dcim-node-3 (可选 3 节点仲裁)"]

    LB --> N1 & N2 & N3
    N1 <-- "Peer Mutual Probe<br/>/internal/peer/health (每 3s)<br/>RTT + 时钟偏差 + 存储连通性" --> N2
    N2 <-- "Peer Mutual Probe" --> N3
    N1 <-- "Peer Mutual Probe" --> N3

    N1 & N2 & N3 <--> NATS["NATS JetStream Cluster<br/>(Leader 租约锁 + 节点心跳 KV + 告警广播)"]
    N1 & N2 & N3 <--> PG["PostgreSQL (主备流复制 / Patroni)"]
    N1 & N2 & N3 <--> VM["VictoriaMetrics (单机双写或集群版)"]
```

### 6.1 核心 HA 机制（防脑裂 + 8 秒内故障切换）
1. **无状态 API 多活 + 单一权威 PostgreSQL 租约选主**：
   * 所有控制面节点均可同时承接 REST API 与 WebSocket 流量；
   * 后台单例任务（仿真写入、Webhook 通知分发、失联节点标记）仅依赖单一权威租约表 `cluster_leases`（**TTL 6 秒、每 2 秒续约**）；
   * **防脑裂机制**：节点本地记录 `leaseDeadline` 与单调递增的 `term`（Fencing Token）。当续约报错或距离 `leaseDeadline` 不足安全余量（1 秒）时，旧 Leader **立即主动退位**，杜绝双主并行写数据或重复发告警；备节点在 **6~8 秒内完成接管**。
2. **节点主动互检（Peer Mutual Health Check）**：
   * 对等节点互检接口 `/api/v1/internal/peer-health` 受集群内部共享密钥 `X-Cluster-Secret` 保护；
   * 每个节点每 2 秒向对等节点发起互检探测，记录双向 `rtt_ms`、`clock_skew_ms` 与连续失败次数 `fail_streak`，连续 3 次失败触发 `peer_probe_failed` 严重告警。
3. **边缘采集器双活与断网磁盘续传**：
   * 边缘侧采用 `Telegraf -> vmagent (-remoteWrite.tmpDataPath 磁盘持久化队列) -> 中心 vmauth (Token+TLS)`，支持数小时断网零丢数；配置备份 `Oxidized` 部署在边缘机房内就近 SSH 抓取并脱敏后推送中心 Git，天然穿透 NAT。

---

## 7. 仿真优先开发与真机无缝切换

在无实体硬件阶段，后端内置 `simulator` 模式（由当前 **Leader 节点** 独占运行，避免多节点重复灌数）：
* **指标链路**：仿真器按照 `device_profiles` 定义，每 15 秒生成真实的接口流量（带昼夜潮汐曲线 + 随机突发峰值）、光功率、UPS 负载、温湿度，通过标准的 **Prometheus Remote Write / Influx Line Protocol** 写入 VictoriaMetrics。
* **事件链路**：通过前端“演练面板”或定时随机引擎，触发接口闪断、流量异常、水浸告警、UPS 切电池、设备配置变更 Diff，经 **NATS** 写入 PostgreSQL `events` 并实时推送至前端 WebSocket。
---

## 8. 职场基础设施治理业务模型（Phase 1 核心）

在既有 14 张物理资产与集群表（`001_init.sql`）之上，通过 `backend/migrations/002_governance.sql` 增量扩展 10 张治理核心表，均通过 `location_id` / `device_id` / `event_id` 与原有台账和告警证据无缝关联：

1. **`vendors`（供应商与服务商）**：运营商、UPS 维保、门禁/弱电施工商、联系人与 SLA。
2. **`circuits`（专线与网络接入台账）**：归属职场、运营商、主/备角色、专线号、带宽、合同到期日、关联路由设备与端口、最近实测主备切换耗时（秒）。
3. **`workplace_zones`（UPS 保障工位/区域映射）**：记录每台 UPS 或供电回路保障的具体楼层/工位区域、工位数量与目标续航时间。
4. **`checklist_templates`（验收细则与检查表模板）**：按 `network | power | access | cabling` 分类，支持版本号与 `draft -> approved -> archived` 评审流转，JSONB 定义检查对象、验证方法、通过标准与是否强制拍照。
5. **`inspections` & `inspection_items`（飞检/现场验收任务与明细）**：支持手机端执行（`/m/inspect/:id`），记录通过/不通过/实测值/现场拍照证据，失败项可一键生成整改单。
6. **`rectifications`（整改单与复验闭环）**：状态机 `open -> submitted -> verified | rejected`，含风险等级（`low | medium | high | critical`）、责任人/供应商、截止期限、逾期自动标记与重大隐患升级；复验结论独立存档。
7. **`incidents`（故障复盘记录）**：关联机器告警 `events`，记录影响工位数、业务中断与恢复时间、根因分类、同运营商/同设备型号/同供应商标签，支持**跨职场同类问题一键排查**与**月报一键导出**。
8. **`user_location_scopes` & `attachments`**：支持 5 角色（`admin | reviewer | site_owner | vendor | viewer`）+ 职场范围隔离（供应商仅可见指派给自己的整改单），以及现场照片附件存储。

### 8.1 职场风险分（Risk Score 0~100）与飞检智能排程
* **风险分计算**：综合「逾期整改数（×25）+ 未闭环高危/严重整改（×15）+ 近 90 天故障次数（×12）+ 距上次有效检查天数（31–59 天按超出 30 天的天数 ×0.4 取整，60–89 天默认 +10，90 天起默认 +20）+ 登记的启用线路不足两条（+10）+ 近期改造（+18）」，封顶 100 分。
* **智能排程**：首页按风险分降序排列，自动推荐「必检高风险职场」+「长期未检轮巡抽取」，并实时追踪滚动覆盖率。

### 8.2 单工程模式 vs 极简模式 vs 外接集群扩展
* **单工程全内置模式（默认关闭，按需开启，`ENABLE_TELEMETRY=true` 且不配置 `VM_URL`/`NATS_URL`）**：1 个 PostgreSQL 16 + 1 个 Go 进程同时运行治理闭环、嵌入式 `tstorage` 时序库、32 并发 SNMP/SSH 采集池、`LocalBus` 与 `BatchIngestor` 微批保护。
* **极简纯 PG 模式**：设置 `ENABLE_TELEMETRY=false`，完全跳过时序与采集调度，仅依赖 PostgreSQL 16 运行治理主航道。
* **外接扩展 HA 模式**：填入 `VM_URL` + `NATS_URL` 即可将时序与消息总线剥离至外置 VictoriaMetrics 与 NATS 集群，业务接口与前端零修改。

---

## 9. 运营口径深化与全模型扩展（Phase 2/3 · `003` ~ `009` 迁移）

1. **统一业务时区与半开区间**：所有逾期统计与月度汇聚显式采用 `Asia/Shanghai` 自然日边界及 `[start, end)` 半开时间窗（见 `store/enhancements.go`）。
2. **钉钉通知与个人手机自助维护**：`users.notify_phone` + `alert_rules_config` 支持个人手机号维护与钉钉 `@` 责任人推送（带节流窗口与恢复通知）。
3. **ISP 秒级异常留存（`on_anomaly`）与 95 消峰核算**：`isp_minute_summaries` 默认仅存分钟健康摘要，触发丢包/高延迟（≥100ms）/高抖动（≥20ms）时留存 `raw_samples` 秒级现场；`circuit_peak95_reports` 按去顶 5% 核算原始峰值与计费利用率。
4. **外部同步三态水位线保护**：`sync_job_runs` 严格记录 `success | partial | failed`，`partial` / `failed` 时不覆盖最近成功水位线 `last_success_watermark`。
5. **事件引擎、微批护盾与 PG16 声明式分区**：支持按 `dedup_key` 聚合开放告警（`hit_count`）、`BatchIngestor` `250ms/200` 条窗内消重攒批、`maintenance_windows` 维护静默窗口，并通过 `009_partition_and_scale.sql` 将 `events_archive` 与 `audit_logs_archive` 转为 PostgreSQL 16 按月分区表。
6. **物理链路、伪双电源审计、层级索引与外设**：新增 `cables`、`patch_ports`、`power_feeds`（自动检测 A/B 双路接同一 UPS 的 `pseudo_redundant` 单点隐患）、`locations.path_ltree`（PG `ltree` GIST 索引）及 `peripheral_printers` 办公打印机可用率台账。
7. **多楼层架构、堆叠集群与全基础设施扩展（`004` / `005` 迁移）**：支持 4 级空间树（`city -> building -> floor -> room`）与跨层祖先城市溯源；通过 `attrs.stack_group` / `is_stack_port` 声明式承载华为 CSS/iStack、Cisco vPC/StackWise 与 H3C IRF 堆叠拓扑；补充门禁主机、PoE 摄像机、NVR、无线 AP/AC、防火墙、ODF 配线架、UPS 电池扩展柜模型及 `ListRoomPowerFeeds` 供电链路路由 API。
8. **Wiki 自动版本留痕与多 Sheet Excel 导入导出（`007` / `008` + `excelize/v2`）**：活台账与 QA 自动同步生成历史版本快照，系统设置与专线台账直接支持 6 表 `.xlsx` 下载与专线 Excel 批量导入。

## 10. 代码依赖与分层边界

当前代码的模块依赖、容量服务与运行态接口、前端业务模块位置、可执行边界检查及后续迁移范围见 [项目依赖与分层解耦](docs/architecture/DEPENDENCIES.md)。容量业务采用 `api → service → repository 接口 → store`，启动入口注入具体运行组件；存量其他业务按独立用例继续迁移。

治理模板、飞检与整改的 19 个核心接口已接入独立服务，持久化状态机与事务保持在存储层，详见 [治理主流程分层解耦](docs/architecture/GOVERNANCE_DECOUPLING.md)。

治理总览、供应商/专线/工位区台账与 CSV/Excel 导入已分离服务编排、领域投影与 SQL 持久化，详见 [治理总览与台账分层解耦](docs/architecture/OVERVIEW_LEDGER_DECOUPLING.md)。

故障复盘、外部故障导入、月报与证据包已接入独立服务和渲染接口，详见 [故障与月报分层解耦](docs/architecture/INCIDENT_REPORT_DECOUPLING.md)。

附件上传/下载与飞检计划已接入独立服务、本地文件存储接口和领域抽样策略，详见 [附件与飞检计划分层解耦](docs/architecture/ATTACHMENT_PLAN_DECOUPLING.md)。

门禁比对、治理设置与 NetBox 导入已接入服务及转换接口，详见 [剩余治理操作分层解耦](docs/architecture/OPERATIONS_NETBOX_DECOUPLING.md)。

全项目审查确认的六项权限/一致性问题已按 [六项修复说明](docs/architecture/SIX_FINDINGS_FIXES.md) 修复，快照读取和聚合必须在当前授权范围内完成。
