# AGENTS.md — DCIM 基础设施可视化平台开发指南

本文件为所有在此仓库协作的开发者与 AI Coding Agents 提供统一的工程约束、架构红线与扩展规范。改动代码前请务必先阅读本文件与 [ARCHITECTURE.md](./ARCHITECTURE.md)。

---

## 1. 仓库目标与目录规划

本项目是一个轻量化、高性能、多厂商兼容的分布式机房基础设施可视化平台（DCIM + NMS + 动环监控）。

```text
dcim/
├── ARCHITECTURE.md          # 系统总体架构、数据库 DDL、协议与指标规范
├── DEVICE_CATALOG.md        # 标准设备清单库（Huawei/Cisco/UPS/PDU/服务器/动环）
├── AGENTS.md                # 本文件：开发约束与 Agent 协作规则
├── catalog/                 # 声明式设备物模型库（高兼容核心，非硬编码）
│   ├── profiles/            # YAML 物模型定义（厂商型号 + 标准协议兜底模板）
│   └── assets/              # 高清矢量 SVG 设备正面板图 & 图标资源
├── deploy/                  # Docker Compose、可选边缘 Telegraf/Oxidized 模板配置
├── backend/                 # Go 控制面、API、WebSocket、配置编译器、内置采控池、仿真器
│   ├── cmd/server/          # 服务入口
│   ├── internal/
│   │   ├── domain/          # 领域实体与 DTO
│   │   ├── store/           # PG16 分区与微批护盾 / 内置 tstorage TSDB (或外接 VM) / LocalBus (或外接 NATS) / Excel
│   │   ├── poller/          # 内置 16 并发 gosnmp 采集池、Trap 接收与只读 SSH 配置抓取
│   │   ├── profile/         # YAML Profile 加载、校验、三层兼容匹配与 Telegraf 编译
│   │   ├── simulator/       # 仿真数据与故障演练引擎（走真实写入协议）
│   │   ├── api/             # REST + WebSocket + JWT/RBAC 路由
│   │   └── collector/       # 边缘采集器管理、配置热下发与事件消费
│   └── migrations/          # SQL 迁移脚本
└── frontend/                # React 19 + TypeScript + Vite + Tailwind + shadcn/ui
    └── src/
        ├── pages/           # 城市总览 / 机房平面图 / 机柜与设备 / 告警事件 / 设备库
        ├── components/
        │   ├── floorplan/   # 2D 机房机柜与传感器平面图（SVG/Konva）
        │   ├── rack/        # 2D 机柜正反面 U 位图 & 交互式端口面板
        │   ├── telemetry/   # ECharts 流量曲线 + 波动事件标记 + 动环卡片
        │   └── config/      # Monaco DiffEditor 设备配置审计视图
        └── api/             # 类型安全的 API Client & WebSocket Hook
```

---

## 2. 不可违背的架构红线（Invariants）

1. **严禁在业务代码中硬编码厂商 OID、Modbus 寄存器或型号判断**
   * 所有厂商差异必须通过 `catalog/profiles/*.yaml` 与 `device_profiles` 表声明。
   * 采集映射必须遵循 **三层兼容回退**：`型号级 Profile -> 厂商级 Overlay -> 标准协议兜底（IF-MIB / UPS-MIB / Redfish / 标准 Modbus）`。
2. **时序数据与离散事件严格分流**
   * 高频连续数值（流量 bps、光功率、温度、电压等）**只写 VictoriaMetrics**，绝不写入 PostgreSQL。
   * 离散状态变更与波动记录（链路抖动、流量突增区间、水浸触发、UPS 切电池、配置 Diff）**统一写入 PostgreSQL `events` 表**，并通过 NATS 推送前端 WebSocket。
3. **网络流量必须使用 64 位计数器**
   * 所有 SNMP 流量采集模板必须优先使用 `IF-MIB::ifHCInOctets` (`.1.3.6.1.2.1.31.1.1.1.6`) 与 `ifHCOutOctets` (`.1.3.6.1.2.1.31.1.1.1.10`)，禁止用 32 位 `ifInOctets` 导致高速口计数翻转。
4. **仿真器必须走真实数据协议**
   * `backend/internal/simulator` 不得绕过存储层直接伪造前端 JSON 响应；它必须把指标写入 VictoriaMetrics、把波动事件发往 NATS / PostgreSQL，保证未来切到真实 Telegraf 边缘采集器时前后端零改动。
5. **只读配置边界**
   * 当前平台定位为「只读配置查看 + 历史版本 Diff + 变更审计」。严禁在未获明确需求与审批流设计前添加向网络设备 SSH/NETCONF 下发写配置的功能；严禁在日志或前端明文暴露 SNMPv3 密钥 / SSH 密码。
6. **2D 优先、3D 坐标预留**
   * 机房与机柜交互以极致流畅的 2D（SVG / Konva）为主力；所有空间/机柜接口必须保留 `pos_x, pos_y, pos_z, rotation_deg` 字段以保证未来 3D 升级无破坏性迁移。
7. **所有实体条目可灵活编辑**
   * `locations`、`racks`、`devices`、`interfaces` 均保留 `attrs JSONB`，前端详情页必须支持基于 `custom_schema` 或键值编辑器的在线修改，修改即时持久化。
8. **多节点高可用与主动互检**
   * 后端控制面必须保持无状态可水平扩展；后台单例任务（仿真器、基线波动检测、Webhook 告警发送）必须受 Leader 租约保护，严禁多节点同时重复触发。
   * 节点间必须维持周期性双向互检（Peer Health Probe）与心跳续约，任意节点失联须自动触发 `node_offline` 事件并在 10 秒内完成 Leader 故障切换。
9. **治理为核心、监控可插拔（零维护拖累）**
   * 职场治理核心功能（台账、专线、检查表、飞检、整改、复盘、月报）仅强依赖 PostgreSQL；当 `VM_URL` / `NATS_URL` 未配置或 `ENABLE_TELEMETRY=false` 时，服务必须优雅降级并正常启动。
   * 权限控制必须同时校验「角色（`admin/reviewer/site_owner/vendor/viewer`）」与「职场/供应商归属范围」，严禁供应商越权查看非己方整改单。

---

## 3. 如何新增一个设备型号 / 厂商（标准操作流程）

新增任何硬件（如新品牌交换机、新 UPS、新水浸传感器）只需 4 步，**不需要修改 Go 核心业务代码**：

1. **编写物模型 YAML**：在 `catalog/profiles/` 下新增 `<vendor>-<model>.yaml`（命名全部小写连字符，如 `h3c-s5130s-52s-ei.yaml`），包含：
   * `slug`, `category`, `vendor`, `model`, `u_size`, `rated_power_w`, `specs`
   * `front_image_url`（指向 `catalog/assets/*.svg` 或导入的立面图）
   * `port_layout`（面板端口分组、数量、名称模板、端口类型）
   * `collect_template`（协议类型 `snmp`/`modbus`/`redfish`/`mqtt`，以及映射到标准指标 `dcim_*` 的 OID/寄存器/JSONPath）
   * `custom_schema`（可在前端编辑的扩展属性定义）
2. **提供视觉面板图**：若现有矢量模板不匹配，在 `catalog/assets/` 添加对应的清晰 SVG 正面板图（遵循 `viewBox="0 0 800 <44*U>"` 比例规范）。
3. **导入与校验**：运行 Profile 校验/同步命令（导入到 `device_profiles` 表并验证 YAML Schema）。
4. **验证仿真或真实采集**：在平台中基于该 Profile 新建一台设备，验证：
   * 机柜 U 位视图与端口面板正常渲染；
   * 编译生成的 Telegraf 配置语法正确；
   * 仿真器或真实采集能产出符合规范的 `dcim_*` 指标与事件。

---

## 4. 编码与质量规范

### 后端（Go）
* 采用清晰分层：`api (HTTP/WS) -> service -> store (PG/VM/NATS)`，禁止 handler 直接拼复杂 SQL。
* 数据库访问优先使用 `pgx/v5`（参数化查询防 SQL 注入）；所有列表接口必须支持分页与条件过滤。
* 敏感字段（SNMP Community / AuthPass / PrivPass）入库前加密或仅存密钥引用，API 返回必须脱敏（`******`）。
* 关键逻辑（Profile 匹配回退、Telegraf 配置编译、波动事件聚合、RBAC 中间件）必须编写单元测试。

### 前端（React + TypeScript）
* 严格 TypeScript（禁止随意使用 `any`），API 类型统一维护在 `frontend/src/api/types.ts`。
* 数据请求使用 TanStack Query 管理缓存与失效，实时告警与状态灯通过单一全局 WebSocket 连接增量更新，禁止高频全量轮询刷新整棵机柜树。
* 视觉规范：面向现代化 NOC / 运维控制台风格，信息密度高但层次清晰；状态颜色全局统一：
  * 正常/在线：`emerald` (`#10b981`)
  * 警告/高负载/温湿度偏高：`amber` (`#f59e0b`)
  * 严重/断链/水浸/市电中断：`rose` (`#f43f5e`)
  * 离线/未接线：`slate` (`#64748b`)

### 变更验证要求
* 每次修改后端代码后必须执行：`cd backend && go test ./... && go vet ./...`
* 每次修改前端代码后必须执行：`cd frontend && npm run typecheck && npm run build`
* 每次修改 `catalog/profiles/*.yaml` 后必须校验 YAML 合法性与必填字段完整性。
