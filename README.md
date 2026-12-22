# SiteWard — 多城市职场基础设施治理与可观测平台

**双核一体架构**：以**多城市职场治理闭环**（验收标准 → 专线/UPS/打印机/线缆台账 → 风险分驱动飞检 & 手机拍照验收 → 供应商隔离整改与复验 → 故障同类排查与月报导出）为主航道，**可插拔挂载** 2D 机房机柜视图、64 位计数器时序监测与多节点防脑裂高可用作为自动化证据底座。

## 品牌与视觉标识

**SiteWard** 采用 `#0a0a0c` 深邃碳黑基底、`#121315` 锐角表面、`#222325` 1px 细线分割与 `Host Grotesk` 字体系统；品牌色 `#c8303a` 仅用于关键监控外框后的柔光辉光，全彩数据仅呈现于控制台面板内部。完整规范见 [BRAND_KIT.md](./BRAND_KIT.md)。

```svg
<svg width="36" height="36" viewBox="0 0 36 36" fill="none" xmlns="http://www.w3.org/2000/svg">
  <rect width="36" height="36" fill="#faf8f9" />
  <rect x="6" y="7" width="14" height="5" fill="#0a0a0c" />
  <rect x="22" y="7" width="8" height="5" fill="#c8303a" />
  <rect x="6" y="15" width="24" height="5" fill="#0a0a0c" />
  <rect x="6" y="23" width="10" height="6" fill="#0a0a0c" />
  <rect x="19" y="23" width="11" height="6" fill="#0a0a0c" />
</svg>
```

## 文档导航

| 文档 | 内容说明 |
| :--- | :--- |
| [GOVERNANCE.md](./GOVERNANCE.md) | **主航道手册**：职场级风险聚合、可审计月度飞检计划、整改状态机、Wiki 知识库同步与不可变月报 |
| [FLY_INSPECTION_GUIDE.md](./FLY_INSPECTION_GUIDE.md) | **飞检 SOP 与测试脚本**：6 步现场飞检操作指引、Windows/macOS 现场网络测试脚本及工程验收脚本 |
| [AUDIT_AND_PROOFS.md](./AUDIT_AND_PROOFS.md) | **代码审计与不变量报告**：性能重构实测、基于属性的测试（PBT）、形式化不变量证明与反例修复 |
| [PORTFOLIO_PITCH.md](./PORTFOLIO_PITCH.md) | **面试展示套件**：面向招聘方的一页核心说明、4 条防走过场设计亮点与 3 分钟演示路线 |
| [docs/showcase/siteward_portfolio.html](./docs/showcase/siteward_portfolio.html) | **可打印 PDF 展示页**：包含 4 张实拍系统截图的单页作品集概览（浏览器 `Cmd+P` 存 PDF） |
| [MONITORING.md](./MONITORING.md) | **可选监控手册**：`ENABLE_TELEMETRY=false` 降级模式、64 位 SNMP 采集、边缘认证与多节点 HA |
| [ARCHITECTURE.md](./ARCHITECTURE.md) | 总体架构、数据表模型、三层物模型回退、HA 容灾与指标规范 |
| [BRAND_KIT.md](./BRAND_KIT.md) | SiteWard 品牌 Logo、颜色体系、字体与几何规范 |
| [USER_GUIDE.md](./USER_GUIDE.md) | 日常使用指南（五类角色操作、手机打卡、95 峰值、伪双电核查、月报） |
| [ADMIN_GUIDE.md](./ADMIN_GUIDE.md) | 部署、三种运行模式、数据库迁移、钉钉推送、NAT 边缘采集与 HA 验证 |
| [DEVICE_CATALOG.md](./DEVICE_CATALOG.md) | **51 款**标准硬件设备型号库（17 大类 + 支持 NetBox devicetype-library YAML 导入） |
| [AGENTS.md](./AGENTS.md) | 工程约束、架构红线与新增硬件型号标准流程 |

## 快速启动

### 模式一：单进程全内置模式（仅需 PostgreSQL 16，免额外 TSDB/NATS/Telegraf/Oxidized）

```bash
# 1. 启动 PostgreSQL 16
make up-pg

# 2. 启动内置 TSDB (tstorage) + 32 并发 SNMP/SSH 采集池 + 本地 Mock 靶机 + PG 微批保护
cd backend && SEED_DEMO=true ENABLE_TELEMETRY=true ENABLE_POLLER=true go run ./cmd/server

# 3. 启动前端开发服务（工作台: http://localhost:5173/ ，系统门户: http://localhost:5173/welcome）
make dev-frontend
```

### 模式二：外接 VictoriaMetrics + NATS + 双节点 HA 互检集群

```bash
# 1. 拉起 PG16 + VictoriaMetrics + NATS + 双节点 Go HA 集群 + Nginx(:8080)
cd deploy && docker compose --profile external-tsdb --profile ha up -d --build

# 2. 启动前端（代理至 http://127.0.0.1:8080）
cd frontend && npm run dev

# 3. 验证双节点 10 秒内自动故障切换
bash deploy/verify-ha.sh
```

## 演示角色账号（`SEED_DEMO=true` 初始化）

| 角色 | 账号 | 密码 | 权限与隔离范围 |
| :--- | :--- | :--- | :--- |
| 管理员 | `admin` | `admin123` | 全局读写、配置告警/维护窗口、演练与全部菜单 |
| 本部评审 | `reviewer` | `reviewer123` | 评审发布检查模板、复验整改单、导出月报 |
| 属地负责人 | `site_owner` | `owner123` | 仅限**北京职场**范围的台账、飞检与整改协作 |
| 维保供应商 | `vendor_ups` | `vendor123` | 仅显示与可提交**指派给本司的整改单**（隐藏无关菜单） |
| 只读访客 | `viewer` | `viewer123` | 只读查看视图 |
