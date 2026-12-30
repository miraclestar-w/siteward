<p align="center">
  <img src="docs/showcase/siteward-logo.svg" width="96" height="96" alt="SiteWard Logo">
</p>

<h1 align="center">SiteWard</h1>

<p align="center">
  <strong>多城市职场治理 × 轻量机房 DCIM 一体化开源工作台</strong><br>
  <small>Multi-site Workplace Infrastructure Governance & Lightweight Server-Room DCIM Platform</small>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue.svg" alt="License: Apache-2.0"></a>
  <a href="https://github.com/miraclestar-w/siteward/actions"><img src="https://github.com/miraclestar-w/siteward/actions/workflows/ci-build.yml/badge.svg" alt="CI Build"></a>
  <img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white" alt="Go 1.25+">
  <img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black" alt="React 19">
  <img src="https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL 16">
</p>

<p align="center">
  <strong>中文</strong> ·
  <a href="README.en.md">English</a> ·
  <a href="https://siteward.miracle.us.ci">在线演示</a> ·
  <a href="#5-分钟生产快速起步">生产部署</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="CONTRIBUTING.md">参与贡献</a>
</p>

---

**SiteWard** 面向拥有多城市办公职场、分支机构、BPO 场地与弱电间/小型核心机房的企业 IT 运维团队，把分散在表格、聊天群和个人经验中的基础设施巡检与机房台账工作，收敛为两大协同引擎：

1. **职场治理引擎（Workplace Governance）**：覆盖「标准模板 → 风险评分与抽检排程 → 桌面/手机端离线留证飞检 → 供应商隔离整改与四眼复核 → 故障复盘 → 月报 PDF 与 SHA-256 合规证据包 ZIP」完整治理闭环。
2. **轻量机房 DCIM 引擎（Lightweight DCIM）**：内置 2D 机房平面与 42U 机柜正反面视图、智能机柜容量规划与上架推荐、交换机面板端口互联、伪双电风险核查、资产二维码标签打印、批量 CSV 导入/导出与设备全生命周期时间线。

核心模式**仅依赖 PostgreSQL 16**（默认关闭重型遥测与模拟数据），Go 单二进制 + React SPA 即可轻量部署；同时也支持按需开启内置 64 位 SNMP/SSH 采集池与双节点高可用。

<p align="center">
  <img src="docs/showcase/01_governance_overview.png" width="1200" alt="SiteWard 治理总览：按城市与职场聚合风险分、未关闭整改项与月度飞检抽样计划">
</p>

*截图基于演示数据。系统同时适配桌面端宽屏与手机端弱网/离线现场操作。*

## 双引擎核心能力

### 1. 职场治理（Workplace Governance）
- **风险总览与抽检排程**：按城市与职场聚合风险分（综合故障、逾期整改、专线单线风险与未检天数），自动生成月度优先必检与可追溯随机抽检计划；支持免登录、带过期时间的**只读审计汇报快照**。
- **冷启动内置标准包 & 模板版本化**：干净生产空库零脏数据，支持首页 **「3 步快速起步」** 向导、管理员**一键幂等导入 4 套标准验收模板**，以及多条目可视化编排（增删排序/复制/JSON 导入导出）与**草稿 → 发布 → 派生新版本 / 复制 / 归档**全生命周期版本管理。
- **移动单步飞检 & 离线 PWA**：手机端逐项卡片打卡、自动叠加时间/职场/单号水印照片，机房弱网/断网时暂存 IndexedDB，恢复网络自动队列回传。
- **供应商隔离整改 & 四眼复核**：支持多维度数据范围隔离（属地负责人仅见管辖机房，维保供应商仅见指派工单）；严格执行「提交人 ≠ 复核人」四眼原则，支持批量复核与逾期催办升级。
- **合规月报与审计证据包**：一键导出月度治理报告 PDF，或下载带 `MANIFEST.sha256` 完整性校验清单的 **合规审计证据包 ZIP**（含 JSON/Markdown/HTML 报告、整改与专线 CSV 台账）。
- **Wiki 活台账**：飞检完成、整改闭环或月报存档时自动增量同步至内置 Wiki，保留完整修订历史与标准作业手册。

### 2. 轻量机房 DCIM（Lightweight DCIM）
- **2D 机房平面布局 & 双面 42U 机柜视图**：交互式编辑机房平面（支持机柜、动环/安防/AP 传感器与落地/塔式非机架设备独立拖拽定位），以及**前面 / 背面 / 前后双面对照**机柜视图（全深贯通标注、半深背靠背安装、前后一键翻转及实时功耗/U 位/静态承重进度条）。
- **端口互联与多跳链路追踪（ODF 穿透）**：支持交互式交换机面板视图、物理端口直连与**端到端多跳链路追踪**（自动识别并穿透无源 ODF/配线架，闭环环路检测并支持沿路径一键跳转）。
- **设备型号中心（Device Model Hub）**：内置 **99 款多厂商**的标准硬件 YAML 物模型（涵盖标准机架设备、无源理线/盲板/托盘/配线架，以及塔式、独立落地电池柜、吸顶/壁挂与桌面等非机架形态），全量齐备功耗、电源路数、风道与承重（`weight_kg`）规格；支持在线新增/编辑/克隆/归档/端口可视化设计、NetBox & SiteWard YAML 导入导出、零依赖动态 SVG 面板预览、U 位冲突防护、增量补齐缺失端口与在役设备列表一键下钻。
- **机柜容量规划与智能上架推荐**：实时统计 U 位、最大连续空闲块、IT 功率预算（自动排除 UPS/PDU 供电类设备重复计入负载）与机柜静态承重（`max_load_kg`），并单独汇总落地柜/塔式非机架设备承重；按目标高度、功耗、重量与进深一键推荐最优上架机柜与起始 U 位。
- **台账硬件风险视图 & 供电路线图**：集中暴露过保/临保（EOL）、关键 IT 设备单电源（1×PSU）及落地/塔式非机架设备清单；可视化梳理市电 → UPS → PDU → 设备链路，自动识别 A/B 路误接同一 UPS 的伪双电隐患。
- **设备全生命周期时间线**：在设备详情抽屉一站式追溯该设备的变更审计、整改记录、故障复盘、配置快照与运维事件。
- **日常机房工具箱 & 二维码现场盘点**：批量 CSV 设备导入（含预校验）、公式注入安全的台账 CSV 导出，以及零外链依赖的批量机柜/设备二维码标签打印——**手机扫码直达对应机柜/设备并自动展开现场盘点打卡条**，打卡结论实时写入设备生命周期时间线与合规审计日志。

### 3. 安全基线与高级集成（默认折叠，按需启用）
- **生产级安全默认开启**：JWT 服务端吊销与强制下线、账号登录失败锁定、CSRF Origin 校验、Scoped API Token（最小权限）、全量操作审计日志与附件下载 CSP 沙箱隔离。
- **企业运维扩展**：支持 OIDC/OAuth2 SSO 与角色映射、钉钉/企业微信/飞书多通道 Webhook（带投递审计与重试）、AES-256-GCM 加密备份（`SWENC1`）与 S3 异地归档/恢复演练、系统运行诊断与孤儿附件安全清理、OpenAPI 3.1 接口契约。
- **按需遥测模式**：默认纯治理模式（`ENABLE_TELEMETRY=false`）极致省内存；需监控时可按需开启内置 TSDB 与并发 SNMP/SSH 采集池。

<details>
<summary><strong>更多界面截图：设备型号中心、机房空间编辑器、整改审计、Wiki 活台账、固化快照与移动端飞检</strong></summary>

**设备型号中心（99 款多厂商硬件库 · 动态 SVG 面板 · 承重与形态建模）**

![设备型号中心与动态 SVG 面板](docs/showcase/08_device_model_hub.png)

**机房 2D 空间与机柜编辑器**

![机房空间布局与机柜设备编辑](docs/showcase/02_room_spatial_editor.png)

**供应商隔离整改与独立复验**

![供应商整改提交与独立复验流程](docs/showcase/03_rectification_audit.png)

**Wiki 活台账与历史版本追溯**

![Wiki 知识库活台账与修订记录](docs/showcase/04_wiki_versioned_ledger.png)

**固化只读汇报快照（免登录审计视图 & A4 打印/PDF）**

![治理大屏只读固化快照](docs/showcase/07_readonly_snapshot.png)

**全库备份恢复与桌面/移动端现场核验**

![数据备份恢复与跨端视图](docs/showcase/05_backup_restore.png)

![手机端现场检查与拍照留证](docs/showcase/06_mobile_inspection.png)

</details>

---

## 快速上手

GitHub Actions 每次推送均会自动构建 `linux/amd64` 与 `linux/arm64` 双架构镜像并发布至 GHCR（`ghcr.io/miraclestar-w/siteward-api`、`ghcr.io/miraclestar-w/siteward-web`）。

### 方式一：5 分钟生产快速起步（干净空库，推荐）

使用零外部网络依赖的独立生产编排文件 [deploy/docker-compose.prod.yml](deploy/docker-compose.prod.yml)。生产与演示使用不同项目名和环境文件，禁止为两者覆盖成同一个项目名。

**旧部署升级前**：先核对原项目、数据库及附件卷的归属。暂停写入，分别备份数据库和应用数据卷，在隔离环境验证恢复。新项目名不会自动接管旧卷；确认旧数据属于生产后，将备份恢复到新生产项目的独立卷，核对用户、设备和附件后再切换流量。保留原卷和配置用于回退，不能确定归属时禁止切换，勿执行删除卷操作。

生产与 Demo 的新卷在 PostgreSQL 初始化时分别标记为 `siteward:production` 和 `siteward:demo`；API 在迁移前拒绝无标记、错标记及测试库。对于外置库或从旧卷恢复的库，先离线确认目标归属，再由库所有者在正确的数据库执行 `COMMENT ON DATABASE dcim IS 'siteward:production';`（Demo 改为 `siteward:demo`；数据库非 `dcim` 时使用实际名称）。不要为了通过检查改写另一套环境的标记。生产用途不播种。回退时停新栈、从已验证的迁移前备份恢复并使用原镜像、配置和卷；不要直接用旧镜像连接已升级的库。

如果从 `001_init.sql` 升级且有 `operator`，迁移默认停止，不改账号。确认允许旧运维账号先停用后，由库所有者执行 `ALTER DATABASE dcim SET siteward.legacy_operator_policy = 'disable';` 并重启 API。迁移保留账号 ID，将旧运维账号设为停用的 `viewer`，在 `legacy_operator_migration` 留存原启停状态；管理员核准新角色及职场/供应商归属后再逐个启用。成功后可执行 `ALTER DATABASE dcim RESET siteward.legacy_operator_policy;`。失败事务可安全重试；已提交的升级用迁移前快照回退，不批量启用旧账号。

```sh
git clone https://github.com/miraclestar-w/siteward.git
cd siteward/deploy

# 1. 复制并填写必要安全配置（PG_PASSWORD / JWT_SECRET / CLUSTER_PEER_SECRET / ALLOWED_ORIGINS / BOOTSTRAP_ADMIN_PASSWORD）
cp ../.env.example .env.prod
# 首次部署：编辑 .env.prod 后启动，已有配置不要覆盖
docker compose --env-file .env.prod -f docker-compose.prod.yml up -d
```

启动完成后打开 `http://127.0.0.1:8080`，使用 `.env` 中配置的管理员账号登录，按照首页 **「3 步快速起步」** 引导卡片：
1. 创建首个职场与机房；
2. 点击 **「一键导入 4 套标准模板」** 载入网络/供电/门禁/布线验收标准；
3. 前往 **「现场飞检」** 发起首次巡检，即可完整跑通治理闭环。

### 方式二：1 分钟演示体验（预置模拟数据）

如果想先用模拟数据体验多城市大屏、整改流程与机房拓扑，可直接访问 [在线演示](https://siteward.miracle.us.ci)，或使用演示编排：

```sh
cd siteward/deploy
# 准备 .env（含 PG_PASSWORD / JWT_SECRET / CLUSTER_PEER_SECRET / ALLOWED_ORIGINS）
cp ../.env.example .env.demo
# 仅用演示环境的独立配置；已有配置不要覆盖
docker compose --env-file .env.demo -f docker-compose.demo.yml pull siteward-api siteward-web
docker compose --env-file .env.demo -f docker-compose.demo.yml up -d
```

仅在已有 1Panel 外部网络时追加 `-f docker-compose.demo.1panel.yml`。单机开发用 `make up-single`，双节点用 `make up-ha`，两者切换前先 `make down`。双节点 Compose 的附件卷仅在同一 Docker 主机共享；跨主机部署须提供所有节点可见的持久存储。裸 `docker compose up` 只启动 PostgreSQL；API 直连端口默认仅绑定回环地址。详见 [HA 启动与附件存储](docs/guides/HA_STORAGE.md)。

> 当 `SEED_DEMO=true` 且关闭免登录（`DEMO_NO_AUTH=false`）时，预置 5 类演示账号体验权限隔离：
> `admin/admin123`（管理员）、`reviewer/reviewer123`（复核人）、`site_owner/owner123`（属地负责人，仅见北京职场）、`vendor_ups/vendor123`（维保供应商，仅见指派整改单）、`viewer/viewer123`（只读）。

### 方式三：源码本地开发

前置依赖：Go 1.25+、Node.js 22+、PostgreSQL 16（或 Docker）。

```sh
# 1. 启动 PostgreSQL 16
make up-pg

# 2. 启动后端（端口 8081）
make dev-all

# 3. 启动前端开发服务（http://localhost:5173）
make dev-frontend
```

---

完整文档导航见 [docs/README.md](docs/README.md)。

## 文档索引

| 主题 | 文档 |
| --- | --- |
| English Overview & Quick Start | [README.en.md](README.en.md) |
| 版本变更日志 | [CHANGELOG.md](CHANGELOG.md) |
| 开源贡献、测试与代码规范 | [CONTRIBUTING.md](CONTRIBUTING.md) |
| 治理设计说明（风险算法与四眼状态机） | [docs/guides/GOVERNANCE.md](docs/guides/GOVERNANCE.md) |
| 现场飞检 6 步 SOP 与跨端测速脚本 | [docs/guides/FLY_INSPECTION_GUIDE.md](docs/guides/FLY_INSPECTION_GUIDE.md) |
| 五类角色日常操作手册 | [docs/guides/USER_GUIDE.md](docs/guides/USER_GUIDE.md) |
| 生产部署、加密备份、告警与高可用运维 | [docs/guides/ADMIN_GUIDE.md](docs/guides/ADMIN_GUIDE.md) |
| 系统总体架构与数据表设计 | [ARCHITECTURE.md](ARCHITECTURE.md) |
| 99 款标准硬件 YAML 物模型清单 | [DEVICE_CATALOG.md](DEVICE_CATALOG.md) |
| 可选时序遥测与 64 位 SNMP 采集说明 | [docs/guides/MONITORING.md](docs/guides/MONITORING.md) |
| 开发者协作与架构红线 | [AGENTS.md](AGENTS.md) |

---

## 社区与开源协议

- 欢迎通过 [GitHub Issues](https://github.com/miraclestar-w/siteward/issues) 提交缺陷报告或功能建议（请勿在公开 Issue 中附带生产密钥或真实内网凭证）。
- 参与代码贡献前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 本项目基于 [Apache License 2.0](LICENSE) 开源发布，Copyright © 2026 miraclestar-w。
