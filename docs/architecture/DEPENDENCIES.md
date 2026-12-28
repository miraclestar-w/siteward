# 项目依赖与分层解耦

本次基于当前工作区梳理，保留已有修复，不升级依赖、不修改数据库结构与公开 HTTP/JSON 契约。这是一次可验证的增量解耦，尚未将全部业务迁移到 service。后续治理主流程迁移见 [治理分层解耦](GOVERNANCE_DECOUPLING.md)，总览、台账与导入迁移见 [总览与台账解耦](OVERVIEW_LEDGER_DECOUPLING.md)，故障与报表迁移见 [故障与月报解耦](INCIDENT_REPORT_DECOUPLING.md)，附件与计划迁移见 [附件与飞检计划解耦](ATTACHMENT_PLAN_DECOUPLING.md)，剩余治理操作见 [门禁设置与 NetBox 解耦](OPERATIONS_NETBOX_DECOUPLING.md)。

## 依赖现状与调整

| 模块 | 重构前 | 重构后 |
| --- | --- | --- |
| 后端 API | 直接引用 cluster、poller、scheduler；容量算法和存储读取都在 handler | 容量走 CapacityService；运行态通过 ClusterRuntime / CollectorRuntime / SchedulerRuntime 接口注入；SSH 抓配置通过 ReadOnlyConfigFetcher 注入 |
| 容量用例 | API 内计算空 U、双面占用、功率/承重风险、推荐评分及汇总 | service 负责读取编排与计算，CapacityRepository 定义存储需求，PGStore 实现接口 |
| 领域契约 | 容量 DTO 在 api，运行态 DTO 在各引擎 | 容量 DTO 与运行态快照统一在 domain；引擎保留类型别名兼容既有引用 |
| 采集/仿真 | 直接依赖具体 cluster.Manager | 各自依赖最小 LeaderChecker 接口，选主与租约实现仍归 cluster |
| 前端组件 | 3 个组件从 app/router 获取类型，飞检步骤组件依赖 app 中的离线用例 | 导航契约放 lib/navigation；离线访问与队列放 features/inspection |
| 前端 app | 路由契约、路由 hook、离线业务混在同层 | app 负责路由集成；旧离线路径与路由类型保留兼容导出，生产调用已使用新位置 |

容量 handler 从本次改动前的 686 行收敛为 94 行；原有两项容量算法测试随算法迁移，断言未放松。新容量服务仅依赖标准库和 domain，不引用 api、pgx、store 或运行引擎。

## 当前后端依赖方向

```mermaid
flowchart TD
  Root[cmd/server 组合与生命周期] --> API[api HTTP / WS / RBAC]
  Root --> Runtime[cluster / poller / scheduler / simulator / notify]
  Root --> Store[store PG / VM / Bus]
  API --> Service[service 容量与治理用例]
  Service --> Repo[容量与治理 Repository 接口]
  Store -. 实现 .-> Repo
  API --> Ports[API 运行态与只读抓配置接口]
  Runtime -. 提供实现 .-> Ports
  Runtime --> Store
  API --> Legacy[既有其他业务适配]
  Legacy --> Store
  Store --> Profile[profile 声明式匹配与编译]
  Runtime --> Profile
  API --> Profile
  Service --> Domain[domain 实体与契约]
  Store --> Domain
  Profile --> Domain
  API --> Obs[obs 日志与指标]
```

图中的接口边表示编译时依赖，虚线表示实现关系。容量及治理主流程服务通过接口调用 PGStore；其源码没有对具体存储包的依赖。Grafana 集成、通知策略与其他系统模块等存量 handler 尚直接调用 store，不能将此图解读为所有业务均已完成迁移。

| Go 包 | 当前项目内直接依赖（不含测试） |
| --- | --- |
| domain | 无 |
| obs | 无 |
| profile | domain |
| service | domain |
| store | domain、profile、report |
| report | domain |
| filestore | domain |
| cluster | domain、store |
| poller | domain、profile、store |
| simulator | domain、profile、store |
| scheduler | domain、poller、store |
| notify | domain、store |
| api | domain、obs、profile、report、filestore、service、store |

`cmd/server` 是组合入口，创建具体组件、注入接口并管理启动/停止。关闭遥测时必须注入真正的 nil CollectorRuntime，避免 typed nil 被误判为已启用。只读配置抓取仍由 poller 的既有实现执行，入口无论是否启用周期采集都注入该能力；新建独立 API 实例未注入时返回 503。

容量服务要求调用者提供职场授权策略；缺省策略返回错误。HTTP 继续在访问指定机房前拒绝越权，服务只汇总授权集合内的机柜、落地设备与推荐。保留正反面 U 位并集、UPS 输出容量不计入 IT 功耗、承重阈值、best-fit 评分、前十条限制与完整匹配数。

## 前端分层

```mermaid
flowchart TD
  App[App / app 路由与集成] --> Pages[pages 页面]
  App --> Features[features/inspection 离线飞检]
  Pages --> Components[components 展示与交互]
  Pages --> Features
  Components --> Features
  Features --> API[api 请求与类型]
  Components --> API
  Components --> Lib[lib 共享契约与工具]
  App --> Lib
  Lib --> API
```

导航的运行行为仍由 `app/router.ts` 负责；`lib/navigation.ts` 只提供类型，不依赖 React 或页面。离线数据库名、版本、账号/范围隔离、队列同步与授权存储行为均保留。兼容导出与新路径指向同一模块实例，避免产生两套离线状态。

对 84 个生产 TS/TSX 模块的相对静态/字面量动态引用扫描得到 243 条边、0 个循环。该扫描不覆盖运行时计算路径与未来新增别名；TypeScript、构建与 ESLint 是持续检查入口。

## 外部依赖与可选能力

| 范围 | 依赖 | 用途 |
| --- | --- | --- |
| 核心持久化 | PostgreSQL 16、pgx/v5 | 台账、治理、审计、租约、事件与事务 |
| API | jwt/v5、gorilla/websocket、x/crypto | 认证、实时连接、密码与只读 SSH |
| 声明式设备 | yaml.v3、gosnmp | Profile 解析、原生 SNMP 与 Trap |
| 可选遥测 | tstorage / VictoriaMetrics、nats.go / LocalBus | 时序指标和事件总线；未配置外部服务时保留既有降级 |
| 报表 | excelize/v2 | Excel 导入导出 |
| 前端 | React 19、TanStack Query、ECharts、lucide-react、react-zoom-pan-pinch | 页面、缓存、图表、图标与画布 |
| 工具链 | Go 1.25、Vite、TypeScript、Tailwind、Vitest、ESLint | 编译、样式与质量检查 |

本次没有新增第三方依赖；不把编译依赖与部署时强依赖混为一谈。治理最小运行仍只要求 PostgreSQL，遥测与演示裁剪继续由现有配置和构建标签控制。

## 可执行边界规则

- `backend/internal/architecture/dependencies_test.go` 扫描所有生产 Go 文件（含不同构建标签的源文件）：domain/obs 不依赖项目内模块，service/profile 仅依赖 domain，store 不依赖 API/服务/引擎，API 不依赖具体运行引擎，采集/仿真不依赖 cluster 实现。
- `frontend/eslint.config.js` 禁止 api/lib/components/features 通过相对导入反向引用 app/pages，并禁止 api/lib 引用 components/features。规则仅匹配相对路径，允许 `echarts/components` 等第三方子路径。
- 运行 `cd backend && go test ./internal/architecture ./internal/service` 与 `cd frontend && npm run lint` 可执行边界与用例检查。完整验收仍遵守 AGENTS.md。

## 下一轮可独立迁移的边界

1. 进行全项目边界复核，优先检查 Grafana 集成、通知策略与系统模块的存量直接依赖；核心治理 handlers 已按各轮用例接入服务，避免把单纯拆文件计作解耦。
2. 备份与报表：store 当前同时承载 PG、附件、S3、Excel、PDF 与恢复编排，适合按 BackupRepository、AttachmentStorage、ReportRenderer 分离；避免只迁文件而保留反向依赖。
3. 遥测接入：BatchIngestor、VMClient、Bus 仍集中在 store，scheduler 仍复用 poller 的 SSH 实现。下一步可提取独立只读配置适配器与遥测端口，保持 Leader 单例和指标/事件分流。
4. 前端 API Client 仍是统一大入口。后续可按业务域拆请求模块并保留统一传输、认证与缓存策略；当前无循环依赖，不需要为拆文件引入新的状态容器。

## 依赖检查引入时的验证结果

- 后端：新建一次性 PostgreSQL 16 容器和带身份标记的 `siteward_layers_test` 数据库，执行 `go vet ./...`、`go test -race -count=1 ./...`、`go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server`、`go build -o /tmp/siteward-full ./cmd/server`，全部通过，包含需要实库的 store/API 回归。结束已清理本次测试容器。
- 前端：`npm run lint`、`npx tsc --noEmit`、`npm test`、`npm run build` 全部通过；27 个测试文件、61 项测试。既有 `act(...)` 环境提示仍存在。
- 分层：后端源码依赖检查通过；前端 4 项临时正反例探针验证规则能阻止越层引用，同时允许 API 类型与 ECharts 子路径。未向仓库写入探针文件。
- 迁移一致性：与本次开始时保存的工作区快照比对，容量核心辅助算法、路由运行逻辑及两份离线模块逻辑保持一致，离线模块仅调整导入路径。
- 新空库 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs` 已通过，含容量汇总/推荐、整改闭环、证据包、命令面板导航、系统设置和公开快照；浏览器无未捕获异常与控制台错误。

验证只使用新建的临时数据库、合成数据与测试认证信息；未连接业务库、真实设备或发布服务。

补充离线浏览器回归：同一新建 PG16 验证环境完成 `MODE=browser FRESH=true` 后，再执行 `MODE=offline FRESH=false node scripts/e2e_smoke.mjs`，照片解码、水印 JPEG、附件读取、断网冷重载、草稿持久化与认证重连回传均通过。首次临时环境缺少随机预览源的 `ALLOWED_ORIGINS` 配置，出现 `cross-origin state-changing request blocked`；修正环境配置后复验通过，未放宽项目 CSRF 防护。测试 API、预览进程和容器均已清理。

## 审查发现修复

R1–R6 的权限、一致性与风险评分变更见 [六项审查发现修复](SIX_FINDINGS_FIXES.md)。存量依赖与架构检查覆盖欠账仍按前述后续范围处理。
