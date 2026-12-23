<p align="center">
  <img src="docs/showcase/siteward-logo.svg" width="96" height="96" alt="SiteWard Logo">
</p>

<h1 align="center">SiteWard</h1>

<p align="center">多城市职场基础设施治理与可观测工作台。<br><small>Multi-site workplace infrastructure governance, field inspection, and observability platform.</small></p>

<p align="center">
  <a href="https://siteward.miracle.us.ci">在线演示</a> ·
  <a href="#部署与体验">快速上手</a> ·
  <a href="#ghcr-容器快速启动">Docker 部署</a> ·
  <a href="docs/guides/FLY_INSPECTION_GUIDE.md">飞检手册</a> ·
  <a href="https://github.com/miraclestar-w/siteward/issues">反馈问题</a>
</p>

---

SiteWard（Workplace Infrastructure Guard）面向 **企业多城市办公职场、BPO 场地与弱电间运维管理**，把分散在表格、聊天群和个人经验里的现场检查工作，收拢为「标准 → 台账 → 飞检 → 整改 → 复验 → 复盘 → 月报」的一体化治理闭环。

集 **职场风险评分与月度抽检排程**、**手机端现场核验与水印留证**、**供应商权限隔离整改与独立复验**、**机房 2D 空间/机柜端口视图与伪双电核查**、**Wiki 活台账版本沉淀** 与 **可选 64 位 SNMP/Modbus 时序遥测** 于一体，既可仅依赖 PostgreSQL 轻量运行，也可开启内置采集与双节点高可用。

<p align="center">
  <img src="docs/showcase/01_governance_overview.png" width="1200" alt="SiteWard 治理总览：按城市与职场聚合风险分、未关闭整改项与月度飞检抽样计划">
</p>

*截图使用模拟演示数据。支持桌面端与手机端自适应访问。*

## 能做什么

- **看清全局风险**：按城市与职场聚合风险分（结合近期故障、逾期整改、专线单线风险与未检天数），自动排出当月优先必检名单与可追溯的随机抽检清单。
- **现场按标留证**：按网络、供电、门禁、综合布线分类维护带版本评审的检查细则；手机端现场扫码定位机柜与设备，拍照自动叠加时间、职场与单号水印并支持弱网暂存。
- **闭环供应商整改**：整改单强制限定角色与供应商/职场数据隔离边界，推动「派单 → 供应商提交凭证 → 独立复验/驳回」流转，逾期自动提醒与升级。
- **查透物理与供电隐患**：可视化编辑 2D 机房布局与机柜正反面 U 位图，直接在交换机面板查看端口状态与对端互联；自动识别「A/B 路接入同一台 UPS」的伪双电配置。
- **沉淀活台账与月报**：飞检完成、整改闭环或月报存档时自动增量同步至内置 Wiki（保留完整历史修订与运维 QA 手册），一键导出含审计快照的月度报告与整库备份。
- **按需启用遥测监控**：治理核心仅依赖 PostgreSQL 16；开启遥测后内置 tstorage 时序引擎、并发 SNMP/SSH 采集池与 `IF-MIB` 64 位计数器，不强迫额外维护外部监控组件。

控制面与前后端依赖随双架构容器镜像打包发布；支持全量 Excel 导出/导入与全库 JSON 备份恢复，数据完全保存在自有数据库与存储卷中。

<details>
<summary><strong>更多界面：机房空间编辑器、整改审计、Wiki 活台账与移动端飞检</strong></summary>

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

## 部署与体验

当前默认分支每次推送均由 GitHub Actions 自动完成测试、校验并构建 `linux/amd64` 与 `linux/arm64` 双架构镜像（见 [构建工作流](.github/workflows/ci-build.yml) 与 [Packages](https://github.com/users/miraclestar-w/packages?repo_name=siteward)）。

| 使用方式 | 适用场景 | 启动说明 |
| --- | --- | --- |
| 在线演示 | 直接体验完整流程与移动端视图 | 访问 `https://siteward.miracle.us.ci`（当前启用免登录演示模式） |
| GHCR 容器 | Linux `amd64` / `arm64` 生产或演示部署 | 拉取 `ghcr.io/miraclestar-w/siteward-{api,web}` 镜像 |
| 单机全内置 | 仅配 PostgreSQL 16 的轻量部署 | `make up-pg` 后直接运行 Go 单二进制与 Vite 前端 |
| 高可用遥测 | 双节点防脑裂 + VictoriaMetrics / NATS | 使用 `deploy/docker-compose.yml` `--profile ha` |

### GHCR 容器快速启动

仓库已内置面向容器拉取的 [deploy/docker-compose.demo.yml](deploy/docker-compose.demo.yml)，同目录准备 `.env`（设置 `PG_PASSWORD`、`JWT_SECRET`、`CLUSTER_PEER_SECRET`、`ALLOWED_ORIGINS`，生产环境将 `DEMO_NO_AUTH` 设为 `false`、`SEED_DEMO` 按需设为 `false`）后执行：

```sh
cd deploy
docker compose -f docker-compose.demo.yml pull siteward-api siteward-web
docker compose -f docker-compose.demo.yml up -d
```

服务将自动拉取 GitHub Actions 构建好的多架构镜像并拉起 PostgreSQL 16、Go 后端与 Nginx 前端；更多环境变量与 NAT 后边缘采集模板见 [运维部署指南](docs/guides/ADMIN_GUIDE.md)。

### 源码本地开发

需本机安装 Go 1.25+、Node.js 22+ 与 Docker（用于启动 PostgreSQL 16）：

```sh
# 1. 启动 PostgreSQL 16
make up-pg

# 2. 启动后端（内置 TSDB + 并发 SNMP/SSH 采集池 + 演示数据）
make dev-all

# 3. 启动前端开发服务（http://localhost:5173）
make dev-frontend
```

### 演示账号与角色隔离

当后端以 `SEED_DEMO=true` 且非免登录模式启动时，预置以下五类权限账号（在关闭 `DEMO_NO_AUTH` 时生效）：

| 角色 | 账号 | 密码 | 数据范围与权限 |
| --- | --- | --- | --- |
| 管理员 | `admin` | `admin123` | 全局配置、模板发布、演练与系统审计 |
| 本部评审 | `reviewer` | `reviewer123` | 评审标准模板、独立复验整改单、归档月报 |
| 属地负责人 | `site_owner` | `owner123` | 仅限**北京职场**范围的台账、飞检与整改协作 |
| 维保供应商 | `vendor_ups` | `vendor123` | 仅可查看并提交指派给本司的整改单（屏蔽其余数据与菜单） |
| 只读访客 | `viewer` | `viewer123` | 全局只读浏览 |

## 开始使用

1. **建立标准与台账**：在「检查模板」确认网络、供电、门禁与布线检查细则；在「资产台账」维护专线、UPS、打印机、机柜连线与供应商责任人。
2. **风险排序与飞检**：在「风险总览」查看各职场风险评分与本月抽检计划，点击发起新飞检或专项验收任务。
3. **现场核验与整改复验**：通过桌面端或手机端逐项录入实测值与现场水印照片；对不合格项生成整改单派给对应供应商，由评审人员独立复验后方可关闭。
4. **复盘沉淀与月报导出**：发生故障时结合时间线定位同类设备或同运营商职场隐患；整改与检查结果自动同步至「Wiki 活台账」，月底导出不可变月度报告。

现场检查 SOP 与 Windows / macOS 网络实测脚本见 [飞检操作与测试指南](docs/guides/FLY_INSPECTION_GUIDE.md)。

## 文档与工程说明

| 想了解什么 | 文档 |
| --- | --- |
| 主航道治理设计、风险算法与整改状态机 | [治理设计说明](docs/guides/GOVERNANCE.md) |
| 现场飞检 6 步 SOP 与跨端测速脚本 | [飞检操作与测试指南](docs/guides/FLY_INSPECTION_GUIDE.md) |
| 五类角色日常操作指引 | [用户使用手册](docs/guides/USER_GUIDE.md) |
| 生产部署、镜像拉取、迁移、告警与 HA 验证 | [运维部署指南](docs/guides/ADMIN_GUIDE.md) |
| 总体架构、表结构与三层物模型回退 | [系统架构文档](ARCHITECTURE.md) |
| 51 款标准硬件 YAML 物模型与资产库 | [设备物模型清单](DEVICE_CATALOG.md) |
| 可选时序遥测、降级模式与 64 位采集 | [可观测说明](docs/guides/MONITORING.md) |
| 历史审计、PBT 证明、Brand Kit 与 Pitch 归档 | [`docs/archive/`](docs/archive/) |
| 开发协作规范与架构红线 | [开发者指南](AGENTS.md) |

**项目定位说明：** SiteWard 为面向企业职场基础设施治理的完整功能原型，演示环境中的职场、设备与故障数据均为模拟数据。

欢迎通过 [Issues](https://github.com/miraclestar-w/siteward/issues) 反馈问题或建议；反馈请附运行环境、操作步骤与日志摘要，勿提交真实生产凭证或密钥。
