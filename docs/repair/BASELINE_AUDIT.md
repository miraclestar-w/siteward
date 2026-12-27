# SiteWard 全量代码审查报告

**审查日期**：2026-12-27　·　**基线**：`master` / `18b92ca36c52158610504cfea3d90eedf5b556ae`　·　**范围**：`dcim` 当前 HEAD 全树，不是增量 diff。

## 1. 执行摘要

**暂不建议将此 HEAD 直接用于生产升级、HA 上线或作为可恢复备份的验收版本。** 最先要阻断的是测试或 Demo 接触业务数据、旧库升级中断、跨库恢复失败。其次要保证告警真正持久化、飞检证据不串单不丢失，以及供电图不把未知状态画成绿色双路。前端既有测试全部通过，但这些结果不能替代数据库、断网重启和多节点验证。

|优先级|后端主责|前端主责|目录、交付与集成主责|合计|判断标准|
|---|---:|---:|---:|---:|---|
|P0|0|0|0|0|没有证据表明当前基线发生无条件全局停摆或不可逆大范围数据毁损|
|P1|11|8|5|24|特定常用流程可能丢数据、误报成功、错误决策或无法部署，相关场景发布前解决|
|P2|13|17|13|43|条件性功能错误、口径不一致、交付或验收缺陷，优先纳入下一修复批次|
|P3|4|5|4|13|契约、可用性、文档或质量门禁差异|
|合计|28|30|22|80|按主责计数，不按涉及的文件数累加|

**计数与证据。** 后端 28、前端 30、目录及交付 23 条原始主发现中的物模型回退合为 P2-08。客户端回传确认和异常阈值是两个不同失效点，分别见 P2-14、P2-13；CI 跳过只计 P3-10。其余需隔离环境才能定性的风险和改进建议单列，不计入 80 项。优先级描述的是潜在业务影响，不是事故发生次数或复现概率。

- **静态**为默认：同一 SHA 的代码、配置、约束或可演绎的条件分支，未声称现场发生。**合成**指前序阶段以模拟数据、内存组件、局部函数或脚本片段复现；**复核**表示本步重新检查了对应结构或运行结果。均不等同真实浏览器、数据库或生产集群实测。
- 路径均相对仓库根，行号为该提交的 1 基行号，逗号后的数字沿用同一文件。每项按“证据 → 触发与影响 → 修复”阅读。触发条件仅供隔离验收设计，不应在业务环境操作。
- 审查覆盖功能正确性、可靠性、配置契约与防护回归范围，不含主动安全探测、凭据验证或安全性背书。未读取实际环境文件、输出连接串、个人资料或敏感值。

### 范围与基线

五阶段始末 SHA 一致。`git ls-tree -r --name-only HEAD` 计 **414** 个跟踪文件；开始、验证结束时 `git --no-optional-locks -c core.fsmonitor=false status --porcelain=v2 --branch --untracked-files=all` 均为 **0** 项变更，`git diff --check HEAD` 无输出。与本地记录的上游无分歧，未 fetch。清点覆盖不代表每个文件均做了动态验证。

|目录|文件|核对内容|
|---|---:|---|
|`backend/`|145|123 个 Go 文件，含 40 个测试文件；19 个 SQL；模块与 lint 配置。入口、API/WS、领域、PG、时序、HA、调度、采集、模拟器等|
|`frontend/`|110|`src/` 100 个文件含 23 个测试文件；PWA、静态资源、锁文件、构建与测试配置|
|`catalog/`|107|89 份 YAML、18 份 SVG；型号、回退、端口、引用、采集模板与消费端|
|`deploy/`、`scripts/`、`.github/`|13 + 3 + 4|三套 Compose、镜像、代理、可观测配置、边缘样例、验收脚本、CI 与协作模板|
|根目录、`docs/`|14 + 18|架构红线、构建入口、示例配置、规范、指南、历史与展示材料；历史描述不直接当作现行行为|

## 2. 验证矩阵

本步使用本机 Go 1.27.1（darwin/amd64，模块语言 Go 1.25）、Node 22.23.2。CI 指向 Go 1.25、Node 22、PG16，见 `.github/workflows/ci-build.yml:21,43,56,69`。未安装依赖、未创建临时目录或构建产物。前端直接调用已安装的项目二进制，避免包管理器写日志或缓存。Go 以离线模块、只读依赖清单、禁用工作区和 VCS 写入的方式检查；仅使用现有依赖缓存。

|项目|真实结果|验证范围与限制|
|---|---|---|
|Go 格式|**通过**|`git ls-files -z '*.go'` 交给 `xargs -0 gofmt -l`，123 个文件，0 差异；前序 `gofmt -l cmd internal` 同样为空|
|Go 包、测试源码编译|**部分通过**|从 `go build -n`、`go test -n` 取得已缓存依赖路径，`go list` 选择源文件，`go tool compile -lang=go1.25 -complete -pack -importcfg /dev/stdin -o /dev/null` 独立编译。默认 11 个包、8 组测试编译单元共 40 个测试文件均退出 0；无链接，无测试执行|
|Go vet|**仅预演**|`go vet -n ./...`、`go vet -a -n ./...` 均退出 0。后者列出 334 个含依赖的 vet 动作，未运行分析器；不能记为 vet 通过|
|Go 测试、竞态、Profile|**仅预演**|`go test -n -count=1 ./...`、`go test -n -race -count=1 ./...`、`go test -n -count=1 ./internal/profile` 均退出 0。99 个 Test、4 个 Benchmark 是声明数；**本次执行 Go 用例 0**，无 race 结论|
|Go 变体|**选源及局部编译通过，整包未构建**|`CGO_ENABLED=0 go list -deps` 与 `go build -n` 检查默认、`nodemo`、`notelemetry`、`nodemo notelemetry`，四者均可规划。另三种标签各独立编译 `cmd/server` 与 `internal/store` 成功，使用默认缓存依赖而非逐标签重建依赖链；不能证明跨包链接或运行成功|
|Go 受限项|**受阻 / 未执行**|额外的 `go list -test -deps` 访问 Go 构建缓存报 `operation not permitted`，退出 1。非预演 vet/test/build 会建工作目录并写缓存，即便最终输出丢弃也一样。测试还可能回落到本地业务库，见 P1-02。`golangci-lint` 不在 PATH。未请求放宽本步骤只读范围|
|前端依赖、lint|**通过**|22/22 直接依赖的安装版本匹配锁文件；ESLint 10.17.0 `eslint . --no-cache` 退出 0、无诊断，不等于重装验证|
|TypeScript|**通过**|TS 5.9.3 `tsc --noEmit --pretty false` 退出 0；另以 `--strict --skipLibCheck --target ES2022 --module ESNext --moduleResolution bundler` 对两份 Vite/Vitest 配置检查，退出 0|
|Vitest|**通过，有警告**|5.1.2 `vitest run --no-cache --no-fsModuleCache --configLoader runner --pool threads --maxWorkers 2`：23/23 文件、46/46 测试，32.26 秒，退出 0；30 行 React `act` 环境警告，不是 30 项失败。前序独立运行也是 46/46，39.90 秒|
|前端生产打包|**内存通过**|Vite 6.4.6 `build()` 使用仓库配置、`configLoader: runner`，关闭 `envFile`、`envDir`、`write`、`emptyOutDir`、`copyPublicDir`；38 项输出含 36 个 JS 块、HTML 与 CSS，退出 0。未运行写盘版 `npm run build`，未验证 public 复制、dist、部署路径或 SW 安装|
|迁移及 SQL|**静态通过，未执行 SQL**|本步按 `var DefaultMigrationFiles` 复核 001–019 顺序和名称，19/19、0 差异。前序去注释后约 150 处可提取 INSERT 列清单无未匹配列；归档事件列 19/19、审计列 7/7 顺序对齐。不验证动态 SQL、已有数据、约束、事务或迁移幂等性|
|目录及资源|**结构检查通过，有语义偏差**|Psych 安全解析 89 份，slug 唯一且与文件名均一致；28 厂商、23 类、5 种形态；9 个基础键齐全，另有 38 份图片及扩展约束例外。46 条回退引用目标均存在、无环。前序 145 组 1061 端口，同型号无重名，类别、风道、形态和端口类别对照 DDL 未越界。全仓 20 SVG XML 可解析，含目录 18 份；非空目录图引用存在|
|部署及脚本|**静态通过，有行为缺陷**|另 8 份 YAML AST 通过，前序查重键；Oxidized 专用正则标签未实例化，只验 AST。边缘 TOML、Grafana/Manifest/包清单/锁文件 4 份 JSON 可解析。`bash -n` 三份 shell、`node --check` 冒烟、SW、ESLint 配置通过。前序另查 CI 5 个 run 段语法；`make -n` 遇工具链缓存限制，非执行通过|
|接口与文档|**存在差异**|前序 161 个客户端方法首路径和动词均匹配所提取的 179 条静态 v1 路由；OpenAPI 的 72 操作仅匹配 69，抽取口径不同。不能证明载荷、范围、状态码符合。复查 17 份 Markdown、65 个相对链接，4 处失效|
|PG16 / 容器 / 浏览器|**未运行**|无 `psql`、`postgres`、`initdb`、`pg_isready` 或可丢弃库；Docker CLI 在，但 `docker compose` 返回未知命令，独立 Compose 不在 PATH。未探测守护进程、拉镜像或启动服务。虽有 Chrome，缺独立 PG、API、Web，脚本会写业务数据，未跑 `MODE=api`、`MODE=browser`、重启断网或节点切换|
|外部联调和发布|**未运行**|无 Nginx、Telegraf、PowerShell、ShellCheck、actionlint、yamllint、yq 对应可执行环境。未操作真实设备、VM/NATS、SSO、S3、Webhook、外部测速、Grafana、远程 CI、镜像推送或 Release。飞检脚本写库，HA 脚本会停节点，仅审查或模拟片段|

**方法边界。** `-n` 只生成命令计划，缓存可复用不等于本次验证通过。前端合成证据来自 TS 内存转译、fake-indexeddb、happy-dom、模拟接口/WS 和局部函数；首轮探针图标桩不匹配，改用装饰组件桩后复现，不计产品失败。目录和 Compose 内存检查不是服务端解析器实测。

## 3. P0｜无足够证据

未确认 P0。下列 P1 大多需要特定部署方式、数据状态、失败或并发时序；不能把“当前未证实全局事故”理解为“可直接发布”。

## 4. P1｜发布前处理（24 项）

### 环境、升级与恢复

**P1-01　生产和 Demo 可复用同一数据卷〔配置复核〕**

`README.md:111,116,129,132`；`deploy/docker-compose.prod.yml:11,19,33,91,98,108`；`deploy/docker-compose.demo.yml:4,12,26,44,55,62,88`；`backend/internal/store/asset_crud.go:350,353`。同目录未隔离项目名，两份定义有 3 个同名服务、3 个相同固定容器名和 2 个同名卷。同一主机按文档切换且未覆盖项目名时可能复用库和文件；库中已有用户还会跳过首管初始化。**修复**：分开项目名、配置和卷，移除固定容器名，启动核对库身份并提供旧卷迁移、回退步骤。仅改项目名不能消除固定容器名冲突。

**P1-02　本地全包测试可修改非测试库**

`Makefile:39,40`、`CONTRIBUTING.md:44`；`backend/internal/store/live_test_helper_test.go:25,27,30,48,52,58,70`、`backend/internal/store/backup_test.go:63,67,82`、`backend/internal/scheduler/scheduler_test.go:74`。测试连接可回退到应用或本机库；可达时会迁移、归档、在空设备集播种，备份测试还向源库回灌。**修复**：只接受显式隔离测试库，验证可丢弃标记；缺失则禁止写入，CI 要求实库时直接失败。测试库与业务库不得共用。

**P1-03　存量角色阻断 001 → 002 升级**

`backend/migrations/001_init.sql:163`、`backend/migrations/002_governance.sql:18,19`、`backend/cmd/server/main.go:115,116`、`backend/internal/store/seed.go:30,35,37`。001 允许 `operator`，002 直接换成排除它的 CHECK，未迁移旧行。存在旧角色时约束校验会中止启动；新库种子仍尝试插入旧角色并忽略错误。**修复**：先确认每个旧角色的目标角色及归属，再做数据转换和约束收窄；同步更新种子并检查写入结果，补含旧角色的升级夹具。

**P1-04　同库恢复通过也不能证明异库可恢复**

`backend/internal/store/backup_pg.go:41,45,54,307,331,332,379,435`、`backend/internal/store/backup_health.go:219`、`backend/internal/store/backup_test.go:63,82`；`backend/migrations/001_init.sql:80,81`、`backend/migrations/002_governance.sql:157`、`backend/migrations/006_governance_v2.sql:89`。20 表清单缺型号、采集器和事件。自定义型号 slug 未匹配时回用旧 UUID，采集器及事故引用也沿用旧 ID。向独立新库恢复带引用数据可触发外键失败、整笔回滚；验包检查和源库回灌不能发现。**修复**：纳入依赖记录或明确重映射规则；写前检查缺失引用，以两个不同数据库验证全量还原。

### 高可用与实时链路

**P1-05　文档化 HA 启动路径端口冲突〔配置复核〕**

`Makefile:23,24`、`deploy/docker-compose.yml:57,82,85,86,113`。启用 `ha` 且未指定服务时，未设置 profile 的单机服务仍参与。内存展开 7 个服务，`siteward` 和 `dcim-node-1` 同时发布宿主 8081，整套无法按原命令启动。**修复**：单机服务独立 profile，或明确指定 HA 服务列表；CI 校验渲染结果和真实启动。

**P1-06　HA 附件仅在上传节点可用**

`deploy/docker-compose.yml:85,115,145,152`、`deploy/nginx.conf:6,74`、`backend/cmd/server/main.go:77`、`backend/internal/api/governance_report_handlers.go:284,286,363,380`、`backend/internal/store/governance_workflow_pg.go:1026`。两节点无共享上传卷，PG 只记元数据。解决端口冲突后，若 A 上传、B 取件，会找不到原件；重建 A 也可能永久丢失。**修复**：采用共享持久卷或对象存储及稳定对象标识，测跨节点下载、重建后读取及内容校验。

**P1-07　续租与慢探测串行，不能保证 10 秒内接管**

`backend/internal/cluster/ha.go:21,74,104,123,142,179,222,261`、`backend/internal/store/vm.go:31,96`。租期 6 秒、安全量 1 秒、周期 2 秒；同一个 tick 串行执行外部 VM 健康检查和各 peer 探测。若 VM 耗满 8 秒、两个 peer 各耗 2 秒，一轮就可用掉 12 秒，挤占续租和接管机会。这是阻塞预算，不是实测切换时间。**修复**：续租独立运行，探测限时并发，记录任期与最长间隔；隔离环境注入慢依赖验收。

**P1-08　不同节点的故障可被归为同一事件**

`backend/internal/cluster/ha.go:165,208,279`、`backend/internal/store/pg_events_cluster.go:50`、`backend/internal/store/enhancements.go:310,341`。节点、探测对象或任期只放在详情；默认键依赖类型、设备和接口。两节点先后离线且首条未关闭时共用 `node_offline::`，摘要更新而原详情、通知状态可保留，导致漏报独立故障。**修复**：按故障节点、探测节点对或任期构造专用键，并同步更新详情和恢复状态。

**P1-09　WS 广播存在递归读锁死锁路径**

`backend/internal/api/ws.go:94,160,184,224,287,299,305`、`backend/internal/store/nats.go:111`。广播持有 Hub 读锁，对受限房间进行判断时再次获取同一读锁。若两次读锁之间有增删连接的写锁排队，内层读等写、写等外层读，广播和上下线均可能停滞，同步本地总线也会受阻。**修复**：锁内只复制客户端和回调，释放后校验与发送；补带超时断言的并发上下线测试，不能只依赖 race 检测。

**P1-10　合法 WS 连接在跨实例分流时失败**

`backend/internal/api/auth.go:62,235,242,254`、`backend/internal/api/ws.go:197,198,208`、`frontend/src/api/useLiveWS.ts:100`、`deploy/nginx.conf:6,62,74`。连接票据只保存在签发进程。取票、升级分到不同实例时后者不能确认票据，合法客户端会断续重连。**修复**：共享短时票据状态，原子消费并过期回收；以不同节点签发和升级作为上线验收。

### 数据写入与通知

**P1-11　批写失败仍计成功、发布未持久化告警**

`backend/internal/store/batch_ingestor.go:143,230,253,254,259,293,294`、`backend/internal/api/ingest_handlers.go:150,195`。事件与 ISP 批结果关闭错误被丢弃，随后清缓冲、累加 flushed，事件还会推送；新事件未回填数据库 ID，成功时也可能推送 ID 0。遇数据库错误可丢数、出现查不到或无法确认的告警。**修复**：逐项检查结果和提交，回取真实行，成功后计数并发布；失败隔离重试并给出失败计数。

**P1-12　批量和单条告警的恢复、静默、升级含义不同**

`backend/internal/api/ingest_handlers.go:159,173`、`backend/internal/store/batch_ingestor.go:186,193,230,233`、`backend/internal/store/enhancements.go:309,320,323,326,341`。批写不执行同样的默认键、恢复配对和维护窗计算；同键只更新摘要等，warning 升为 critical 可仍保留原级别。单写恢复又只按设备和故障类型，可能把另一端口一起关闭。**修复**：复用按设备、接口或对象标识归并的事务逻辑，成对验证多端口恢复、维护窗、重复命中及级别升级。

**P1-13　通用告警投递依赖模拟器，并在交付前确认**

`backend/cmd/server/main.go:83,222,229`、`backend/internal/simulator/sim.go:72,78,466,482`、`backend/internal/store/pg_events_cluster.go:145,148,152`。关闭模拟器的普通生产模式没有这条周期消费者。开启后领取即写 `notified_at`，不排除已恢复和静默项，网络或 HTTP 失败不能按未发送重试，可能漏发、误发。区别于 `backend/internal/scheduler/scheduler.go:215` 的整改通知。**修复**：独立 Leader 投递任务，限时领取、成功确认、有界重试，发送前复核有效状态。

**P1-14　Modbus 编译结果将寄存器挂到 tags 下〔合成〕**

`backend/internal/profile/loader.go:258,260,264,279`、`catalog/profiles/generic-modbus-temp-humi.yaml:28`、`deploy/telegraf.edge.example.conf:47,52`、`backend/internal/profile/loader_test.go:77`。先打开 `[inputs.modbus.tags]` 再写 `holding_registers`。用源码格式串生成合成 TOML，插件根未找到寄存器，tags 内找到；换序对照结果相反。含寄存器的模板可能无法采集，子串测试发现不了。**修复**：先输出插件字段再输出 tags；断言解析树并用 Telegraf 实载。未运行插件。

### 治理与飞检证据

**P1-15　超限附件可被截断后返回创建成功**

`backend/internal/api/governance_report_handlers.go:231,235,297,298,314,322,326`。12 MiB 是整体请求上限，multipart 的 10 MiB 是内存阈值，实际复制只到 10 MiB，未探测多余内容且忽略关闭错误。单文件大于 10 MiB、请求仍小于 12 MiB 时，可能返回 201 却保存残缺照片或 PDF。**修复**：按单文件上限多读一个字节判溢出，核实关闭结果，失败删除残件且不写元数据；测边界及读回一致性。

**P1-16　驳回的逾期整改会从月末报告消失**

`backend/internal/store/governance_workflow_pg.go:852,875,881,886,887`、`backend/internal/store/governance_report_pg.go:24,33,40,47,59,90`。驳回也写 `verified_at`，月报排除了该时间早于月末的记录。月内驳回、到期仍未成功核销时，逾期项可从不可变快照中漏掉；部分查询和扫描错误也被略过。**修复**：仅成功核销记录关闭时间，或按状态流水重建月末状态；子查询失败时禁止归档。

**P1-17　离线新草稿可被并发写或旧回执删除〔合成〕**

`frontend/src/app/offlineInspectStore.ts:162,222,244,254,413,618,622`、`frontend/src/pages/InspectionsPage.tsx:278,324`。读、合并、写分事务，成功按整键删除。并发写备注与判定只留下判定；旧 PATCH 阻塞期间保存新备注，放行后新值未发送而队列已空。**修复**：同一读写事务完成合并并等事务提交；版本化在途数据，只清除已确认版本或字段，旧失败回执也不能覆盖新值。

**P1-18　整改说明和照片可串到其他工单〔合成〕**

`frontend/src/pages/RectificationsPage.tsx:17,18,19,51,414,425,462,473`、`backend/internal/store/governance_workflow_pg.go:853,859`。页面共享说明和附件，切换只改活动 ID。在 A 填写、上传后切 B，B 的提交载荷含 A 的说明及照片，可能连同流转记录一起污染。**修复**：按单号隔离草稿、请求和上传回执，提交前复核附件归属；覆盖切换及慢回执测试。

**P1-19　正式飞检能选中未批准或归档的模板**

`frontend/src/pages/InspectionsPage.tsx:177,258,973,978`、`backend/internal/store/governance_workflow_pg.go:20,532`、`docs/guides/FLY_INSPECTION_GUIDE.md:25,27`。同编码版本倒序，前端默认第一条且显示所有状态，后端仅按 ID 取内容。新草稿排在已发布版前时可直接进入正式检查，破坏验收基线。**修复**：创建时事务内校验 `approved`，界面仅列可用版本并展示版本号；存量检查保留原快照。

**P1-20　离线冷启动无法保证继续飞检〔合成，真机待验〕**

`frontend/public/sw.js:5,55,88`、`frontend/src/main.tsx:19`、`frontend/src/App.tsx:187,193,350,515`。安装未预缓存全部哈希资源，重开依赖内存会话查询。离线冷启的 QueryObserver 模拟停在 paused、无用户，应用转登录页；即使有草稿也可能无法操作。**修复**：预缓存必要资源；建立身份绑定、限时且范围受控的本地工作区，联网重新校验再同步。不可简单跳过身份检查。

### 现场判断与台账

**P1-21　供电图把无馈线、仅 B 路画为独立双路〔合成〕**

`frontend/src/components/rack/PowerRoutingMap.tsx:56,57,70,71,290,292,293,313`。逻辑仅识别 A 单路与同源双路。备用负载无馈线或仅 B 时均为绿色双路，两路均缺 UPS ID 又被判同源；图还截取部分 UPS、PDU 和负载。检修决策可能高估冗余。**修复**：显式区分未知、任一单路、同源、独立双路，证据齐全才标绿；导出标明覆盖范围。

**P1-22　修改馈线会抹去既有 PDU 关系**

`frontend/src/components/ledger/LedgerAuxTabs.tsx:63,66,127`、`frontend/src/api/client.ts:788`、`backend/internal/api/asset_handlers.go:206,220`、`backend/internal/store/asset_crud.go:268,272`。编辑不提交 PDU，服务按完整对象解码，冲突更新用空值覆盖旧上游。对已绑定 PDU 的槽位只修改开关信息也可能断开链路。**修复**：回填完整关系；区分未传、更新及显式解绑，保存后读回验证。

**P1-23　缺测和离线可显示为正常、实时值**

`frontend/src/pages/RacksPage.tsx:266,272,917,1031,1047,1049,1053,1061,1094`、`frontend/src/components/rack/ArchitecturalFloorplan.tsx:148,307`、`frontend/src/components/inspector/DeviceOverviewTab.tsx:74,79,94,114`。无温度仍返回 23.6°C，缺摄像或电池数据时可显示录制中、98%；未命中严重或警告的离线传感器也可用在线样式，估算被标实时。**修复**：统一缺测、离线、过期、估算和实测的数据模型，显示来源与时间，禁止用演示常量填生产读数。

**P1-24　手动同步写入固定的成功水位**

`frontend/src/pages/IncidentsPage.tsx:42,46,47,48,410`、`backend/internal/api/enhancements_handlers.go:362`、`backend/internal/store/enhancements.go:236,242`。点击同步直接提交成功 8、失败 0 的结果，未先拉取外部数据，后端据此推进成功水位。界面和审计记录会把未同步当作成功。**修复**：按钮只创建任务，由真实作业汇报计数、错误和水位；未配置适配器时明确禁用。

## 5. P2｜功能、交付与验收偏差（43 项）

### 存储、时序与备份

**P2-01　迁移和维护可能静默缺步。** `backend/internal/store/pg.go:56,64,67,135,140,147,150`。版本查询错误被忽略，文件 Stat 出错就跳过，脚本与登记分两次提交，归档失败可返回 nil。漏打包、查询故障或执行中断后，服务可能沿用旧结构或重跑部分脚本。**修复**：开跑前检查全清单，每步迁移和登记保持一致提交，维护按子任务报告错误。

**P2-02　归档事件后事故引用丢失。** `backend/migrations/002_governance.sql:157`、`backend/internal/store/pg.go:56`、`backend/internal/store/enhancements.go:374,377,378,381`、`backend/internal/store/governance_workflow_pg.go:937`。发生超过 30 天且已恢复的事件移出热表，删除触发 `ON DELETE SET NULL`。归档仍有记录，事故却无法沿原引用追溯。**修复**：稳定事件索引独立于冷热表，查阅支持归档，做归档前后关联断言。

**P2-03　月分区边界受会话时区影响。** `backend/migrations/009_partition_and_scale.sql:64,70,71,77,85`。上海无时区月初赋给 `timestamptz` 后，又生成无偏移上海时间字面量。按 PG16 语义推算，UTC 会话下 2026 年 12 月下界可为 `2026-12-01 08:00 UTC`，业务边界应为 `2026-11-30 16:00 UTC`，相差 16 小时。这是物理分区错位，非必然丢行。**修复**：只转换一次并保留偏移；核对旧分区，分别在 UTC、上海会话测试边界。

**P2-04　恢复成功仍可能缺字段和关联数据。** `backend/internal/store/backup_pg.go:44,57,322,394`、`backend/migrations/019_profile_form_factor_and_rack_weight.sql:23`、`backend/migrations/010_wiki_manual_edit.sql:2`、`backend/internal/store/wiki_pg.go:280`。新库恢复自定义承重和手工 Wiki 时可能回到 1000 kg 和未覆盖状态，附件元数据、计划及明细不在清单，旧链接失去支撑。**修复**：扩充双向映射及文件恢复清单，校验承重、覆盖标记、计划项数和附件可读性。区别于 P1-04 的整笔失败。

**P2-05　本地成功掩盖异地备份失败。** `backend/internal/store/backup_health.go:148,315,321,331,350`、`backend/internal/scheduler/scheduler.go:409`。本地已成功时，S3 失败虽有失败记录，调用仍可成功，最近任一成功时间推迟下一轮。**修复**：按目标统计成功时间、呈现部分失败，异地独立重试并告警。

**P2-06　只读 SSH 抓取可能把半份配置当新基线。** `backend/internal/poller/ssh_backup.go:208,213,281,288,291,312`。exec 成功但输出分页、后续 PTY 失败时旧错误可能仍为空；PTY 有部分输出而 Wait 失败也可能报成功。**修复**：检查最终执行、分页和尾部完整性；残缺结果只记失败，不进入版本基线，保持只读命令边界。

**P2-07　嵌入式时序库可见数据与写入结果不一致。** `backend/internal/store/tsdb_embedded.go:308,316,324,336,354,627`。热数据先于持久化发布，落盘失败仍可查；扫描超长行终止后未检查 Scanner 错误，后续样本可能无声丢失。**修复**：成功写入后发布或回滚热层，检查扫描终态并返回已接收与失败数量。

### 目录、采集、指标与事件

**P2-08　三层回退没有贯通两条生产链路〔跨阶段合并、配置复核〕。** `backend/internal/profile/loader.go:80,113,124,125,136,160,181,190,213`、`backend/internal/poller/poller.go:226,267,430,478`、`backend/internal/api/room_device_handlers.go:310`、`backend/internal/profile/loader_test.go:23`。生产采集、边缘编译按精确 slug 取模板，未见调用 Match 完成继承；兜底仍含具体厂商型号。Match 按字符串前缀、未限定类别，等长首项胜出。`catalog/profiles/huawei-s5735-l48t4x-a1.yaml:21` 与 `catalog/profiles/huawei-s6730-h48x6c.yaml:18` 前缀相同。23 类中 gateway 无第三级。

46 个回退引用全部存在且无环，但 51 个主 SNMP 中有 32 个声明回退却缺自身 SNMP 段，例如 `catalog/profiles/eaton-9px-11k-ups.yaml:19,21` 指向 `catalog/profiles/generic-rfc1628-ups.yaml:24`，不继承就缺专用指标；8 个 `modbus_tcp` 仅 2 个有 Modbus 段；14 个主 Redfish 没有相应编译分支，如 `catalog/profiles/h3c-uniserver-r4900-g5.yaml:21`。**修复**：统一声明式型号 → 厂商 → 标准解析器，按 OID 段及类别匹配，显式报告冲突和未支持协议；逐型号测试最终有效配置，而非只查引用存在。

**P2-09　64 位计数器高位失真，采集成功指标偏高。** `backend/internal/poller/poller.go:273,284,449,455,461,596,597`。使用 HC OID 正确，但 Counter64 经有符号 Int64 再转浮点；超过有符号上界可能变负，高值还有精度损失。另在导入前累加写入数且忽略失败。**修复**：保留无符号值至序列化，测高位边界、回绕和断点；分列采集、写入、失败计数。

**P2-10　UPS 实例地址及供电枚举未标准化。** `catalog/profiles/generic-rfc1628-ups.yaml:25,26,27,30`、`catalog/profiles/huawei-ups2000-g-10krtl.yaml:46,47,48,51`、`backend/internal/poller/poller.go:483,484,489,515,517,528,529`、`ARCHITECTURE.md:88`、`backend/internal/simulator/sim.go:291,296,304`。非 `.0` 地址一律补 `.0`，已含行索引的实例会错址；27 项中 13 项会被改写，不代表 13 项全错。RFC 1628 市电、旁路、电池为 3、4、5，项目为 1、3、2；直出市电 3 会被按旁路解释。**修复**：声明标量基址或完整实例及枚举转换，补 UPS-MIB 合成夹具。

**P2-11　边缘样例与查询指标不一致。** `deploy/telegraf.edge.example.conf:25,29,33,36`、`catalog/profiles/generic-rfc-switch.yaml:30,31` 等三份映射、`ARCHITECTURE.md:82,93`、`backend/internal/profile/loader.go:16,17,220,240,241`、`backend/internal/api/room_device_handlers.go:130,417`。样例命名 `_octets_64` 且缺设备标签，查询依赖 `_octets_total` 和设备、接口标签。按样例直连且未重标时无法匹配。**修复**：统一序列名与标签，用样本做序列化到查询的合同测试。

**P2-12　Grafana 面板引用服务未导出的指标。** `deploy/grafana-dashboard-siteward.json:217,218,219,230,231`、`backend/internal/obs/metrics.go:265,269,368,376,380,391`。前序逐项对照 17 个表达式、12 个唯一指标，两个面板有 5 个引用不匹配；运行时、批写、采集计数名称或含义不一致。只抓取本服务时相应曲线为空。**修复**：对齐真实指标和统计语义，缺失的错误计数单独补齐，CI 对照导出样本。

**P2-13　ISP 异常阈值不统一，原始现场可能被丢弃。** `backend/internal/store/batch_ingestor.go:273`、`backend/internal/store/enhancements.go:128,129,133`、`scripts/fly_network_check_mac.sh:110`、`scripts/fly_network_check_win.ps1:116`、`ARCHITECTURE.md:355`。批写为最大延迟大于 120 或抖动大于 20，单写为平均延迟至少 100 或抖动至少 20；客户端边界也有差异。无丢包、平均与最大均 110 ms、低抖动时批写不保留现场。**修复**：复用一份定义和跨端边界样例，明确平均值与最大值的不同用途。

**P2-14　双端测速只认 HTTP 成功，不核验接收量。** `scripts/fly_network_check_mac.sh:117,195,198`、`scripts/fly_network_check_win.ps1:122,215,217`、`backend/internal/store/batch_ingestor.go:98,106`、`backend/internal/api/ingest_handlers.go:191,195`。队列满也可能返回 202 且 `queued_isp` 为 0，客户端仍称已回传。**修复**：核对发送数与入队数，区分已入队和已落库，部分失败明确显示并支持幂等补发。

**P2-15　局部告警数量从全局最新 20 条推算。** `backend/internal/store/pg_events_cluster.go:16,30,97`、`backend/internal/api/telemetry_cluster_handlers.go:33,38`、`backend/internal/api/dashboard_handlers.go:54,82,93,117`。其他房间事件密集时目标房间未恢复告警可能显示 0，未恢复 info 又可能被计入。**修复**：在 SQL 中先限制范围，再单独聚合 warning/critical；分页明细不能代替总数。

### 台账、治理与证据包

**P2-16　上架校验和推荐容量不共用占用模型。** `backend/internal/api/asset_handlers.go:159`、`backend/internal/store/asset_crud.go:199,206`、`backend/internal/store/pg.go:468`、`backend/internal/api/device_import_handlers.go:377,431`、`backend/internal/store/profiles_pg.go:296`、`backend/internal/api/capacity_handlers.go:252,618`。新增、移动与 CSV 校验不同，全深设备和背面同 U 可冲突；推荐直接加高度，未按实占双面并集计算，可能高估。**修复**：按柜加事务锁，复用机房、面、深度、U 位校验；推荐模拟摆放再重算并集。

**P2-17　整改提前升级，3/7 天策略失效。** `backend/internal/scheduler/scheduler.go:143,150,207`、`backend/internal/store/governance_report_pg.go:333,350`、`backend/internal/store/governance_grafana.go:25,105,112`。刚逾期即设置总部升级标志，再评估会进入 L2；无标志且未达 L1 仍可能返回 L1。**修复**：先评估阈值再持久化层级，区分人工升级，联测第 1、3、7 天和静默期。

**P2-18　计划主记录与明细非原子。** `backend/internal/store/governance_report_pg.go:222,230,235,247,255`。明细失败被忽略，主记录独立提交却返回完整内存结果；读取时持外层连接逐项查询并忽略失败。故障后计划可缺项。**修复**：主从同事务逐项检查，释放外层结果后批取明细，回读核对数量。

**P2-19　证据包与月报选取的对象不同。** `backend/internal/api/evidence_bundle_handlers.go:98,133,192`、`backend/internal/store/governance_report_pg.go:18,27,62`。前月建单并计划、本月完成的飞检可进报告却不进 CSV；事故凭原时区格式化也可能跨月。**修复**：复用报告数据及上海 `[月初,下月初)` 边界，另标仅反映当前状态的台账。

### 部署、CI 与验收脚本

**P2-20　HA 验收会在未切换时返回成功〔合成〕。** `deploy/verify-ha.sh:9,16,20,23,26,33`、`AGENTS.md:66`。忽略初始 Leader、固定停节点 1，非 1 即判成功；循环结束没有失败分支，异常退出也不保证恢复。仅抽取轮询片段，模拟原为 2、12 轮全失败、第 11 轮才切换及正常切换，四种均退出 0；未停真实节点。**修复**：选择实际 Leader，用单调时钟断言 10 秒内角色、任期与离线事件变化；超时非零，退出恢复原状态。

**P2-21　HA 和外部时序模式未传齐启用条件。** `deploy/docker-compose.yml:57,69,97,98,100,127,128,130`、`Makefile:31,34`、`backend/cmd/server/main.go:54,71,83,148,159`、`docs/guides/MONITORING.md:13`。定义外部服务或模拟器不等于启用遥测；单机 external-tsdb 也缺外部端点注入。按文档运行可能只验证到 PG 租约。**修复**：按模式显式传开关和端点，启动报告实际采用的后端并断言样本可见。

**P2-22　同一生产配置拉取和本地构建的能力不同。** `README.md:116`、`deploy/docker-compose.prod.yml:27,32,51,52`、`deploy/docker-compose.demo.yml:20,25`、`.github/workflows/ci-build.yml:122,153,158`、`deploy/Dockerfile.backend:4,9`、`backend/cmd/server/telemetry_stub.go:5`、`backend/cmd/server/main.go:54`、`.env.example:22,23`。生产和 Demo 共用 latest；仓库镜像按无标签配方构建，本地生产默认 `nodemo notelemetry`。选择拉取或本地构建会改变能力，后者不能用运行开关重新打开遥测。**不表示默认会播种。** 本步 `go list -deps` 还显示两种 nodemo 变体仍引用 simulator，见 `backend/cmd/server/main.go:22,222`、`backend/internal/api/server.go:32,54`，不应把禁播种等同于完整裁剪。**修复**：锁定版本并区分 lite/full/demo，清楚声明禁用与裁剪的差别，开关冲突报错并逐变体验收。

**P2-23　Demo 要求预先存在外部网络。** `deploy/docker-compose.demo.yml:69,71,91,94,95`、`README.md:129,132`。Web 无条件挂载标为可选的外部网络，干净主机缺该网络时无法启动。**修复**：默认使用项目网络，外部接入改成可选覆盖配置，补无预置网络的冷启动测试。

**P2-24　生产 SSH 备份样例未贯通。** `.env.example:52,53,56,57,65`、`deploy/docker-compose.prod.yml:67,71,90`、`backend/internal/scheduler/scheduler.go:67,71,279,297,324`。样例全局身份配置未传给容器，缺受控已知主机文件挂载；仅设置全局项且无单设备覆盖时任务可能跳过。**修复**：使用受控引用和只读挂载，启动预检，统计跳过原因；不得把真实值写入仓库或日志。

**P2-25　飞检验收脚本未保证清理，且未覆盖宣称的月报。** `deploy/verify-fly-inspection.sh:5,7,38,70,85,144,176,178,179,180,183`、`backend/internal/api/governance_report_handlers.go:73,284`、`docs/guides/FLY_INSPECTION_GUIDE.md:129,134`。API 目标可变而清理指向固定本机库，忽略清理错误；缺客户端或中途失败可能留业务数据、文件与门禁记录。无月报请求。**修复**：仅允许运行在一次性同源环境，按运行标识做退出清理，失败返回非零，补月报断言。

**P2-26　CI 冒烟能过状态流转却未证明留证。** `scripts/e2e_smoke.mjs:206,217,251,254,259,288,291,583,588`、`backend/internal/api/governance_workflow_handlers.go:428,429,439,465,471`、`backend/internal/store/governance_workflow_pg.go:644,850,853,887`。脚本传 `notes/evidence_urls`、使用未上传的样本路径，服务读取 `fix_notes/fix_evidence_urls/verify_notes`。说明为空也可能流转，ZIP 仅检查头和清单名。**修复**：上传真实合成附件，核对请求字段、回读工单和流水，逐个校验包内文件及内容。

### 前端交互、离线与报表

**P2-27　同柜同 U 翻面被判为未移动〔合成〕。** `frontend/src/components/rack/RackElevationView.tsx:850`、`frontend/src/pages/RacksPage.tsx:421`。仅变安装面时提前返回，实测更新 0 次，换 U 对照 1 次。**修复**：判等纳入安装面并调用相同占用校验。

**P2-28　仅未检模式连续判定会跳项〔合成〕。** `frontend/src/components/governance/InspectionCardStepper.tsx:70,85,87`、`frontend/src/pages/InspectionsPage.tsx:324`。判定后当前项移出过滤结果又递增下标，实测从第 1 跳到第 3；在线未等保存成功。**修复**：保存成功后按稳定 ID 重定位，失败留在原项。

**P2-29　弱网草稿可能长期不重试。** `frontend/src/pages/InspectionsPage.tsx:144,149,157,285`、`frontend/src/app/offlineInspectStore.ts:385,551,618`。连接标志一直在线但请求失败时，入队后无新的上线事件；重开只剩 syncing 项也可能不触发。**修复**：启动回收超时在途记录，按错误类型退避重试并提供手动恢复。

**P2-30　切单期间显示和归档目标不一致。** `frontend/src/pages/InspectionsPage.tsx:194,201,208,333`。同一页面从 A 到 B，B 加载慢或缓存未命中时仍显示 A，归档却指向 B。**修复**：按检查 ID 隔离显示和提交状态，目标不一致时禁写、清理旧详情。

**P2-31　水印失败降级与部分上传失败不透明。** `frontend/src/pages/InspectionsPage.tsx:376,386,389,436,445,470`。解码失败可直接上传无水印原图，部分失败提示又可能被成功流程清掉。**修复**：明确无水印策略和提示，逐张记录成功、失败、重试，结束后给出汇总。

**P2-32　批审可能包含筛选后不可见的旧单。** `frontend/src/pages/RectificationsPage.tsx:79,194,209,241`。先勾选后切换筛选，旧选择未清，提交集合可包含隐藏对象。**修复**：取当前可见可办理集合的交集，或明确展示跨筛选清单并再次确认。

**P2-33　上海月初可能显示上月，最近计划被当成本月〔合成〕。** `frontend/src/pages/GovernanceOverviewPage.tsx:228,292,512`、`frontend/src/pages/IncidentsPage.tsx:91`、`backend/internal/store/governance_report_pg.go:18,241`。上海 `2026-12-01 00:15` 截 UTC 字符串得到 11 月；最近计划未核对目标月。**修复**：统一上海年月键，取计划时按月筛选，不存在时显示未生成。

**P2-34　历史快照标题、下载与正文错配。** `frontend/src/pages/IncidentsPage.tsx:115,153,270,303,313`。切到其他月份的快照只换正文，标题和下载仍引用实时月份，可能归档错版。**修复**：以月份、范围、快照 ID、版本组成统一选中对象并驱动显示和导出。

**P2-35　按钮可见性与后端角色契约不一致。** `frontend/src/App.tsx:366`、`frontend/src/pages/GovernanceOverviewPage.tsx:504,870`、`frontend/src/components/governance/GovernanceOverviewModals.tsx:151,186`、`frontend/src/pages/LedgerPage.tsx:184,281`；`backend/internal/api/governance_handlers.go:16,28,68`、`backend/internal/api/governance_grafana_handlers.go:31`。属地负责人可见生成计划、删除快照或新建供应商动作，服务仅接受管理员或评审。**修复**：按动作统一能力表，明确反馈拒绝原因。此项是功能契约不符，不是越权结论。

**P2-36　默认房间漏订阅，旧连接回调可清除新引用〔合成〕。** `frontend/src/App.tsx:211`、`frontend/src/pages/RacksPage.tsx:110`、`frontend/src/api/useLiveWS.ts:19,106,116,147`。视图回退首房间时全局订阅拿到空 ID；模拟旧 close 晚于新 open 可清掉新引用，后续换房不订阅、卸载不关新连接。**修复**：共享有效房间 ID，用实例或代次保护回调和清理。

**P2-37　WS 增量遗漏，整房刷新仍频繁。** `frontend/src/api/useLiveWS.ts:62,64,82,91,128`、`frontend/src/pages/EventsPage.tsx:18,20`、`frontend/src/pages/RacksPage.tsx:115,118`、`backend/internal/api/room_device_handlers.go:25,54`。只更新未筛选项、同 ID 跳过，严重度变化可能滞后；整房 15 秒轮询，事件密集时约 180 ms 一批仍可触发整房失效。**修复**：按 ID 合并到相关筛选缓存，局部增量刷新，断线限速补拉并测请求量。

**P2-38　扫码失效时会回退错误盘点对象。** `frontend/src/pages/RacksPage.tsx:225,242,257,973`、`frontend/src/App.tsx:598,650`。扫码目标不存在时选中首柜，手动换对象还可能沿用扫码标志，产生错误盘点记录。**修复**：扫码目标失效应显式失败，手动切换清上下文，记录前核对目标。

**P2-39　后台刷新会重置未保存表单。** `frontend/src/components/inspector/DeviceInspectorDrawer.tsx:60,141,162`、`frontend/src/components/rack/RackElevationView.tsx:199,208`。编辑时同 ID 实体对象被重拉替换，初始化逻辑重置输入。**修复**：按 ID 初始化，保留脏字段和基线版本，提示冲突而非整表覆盖。

**P2-40　按行集合比较漏掉配置差异〔合成〕。** `frontend/src/components/inspector/DeviceInspectorDrawer.tsx:273,275,281,285`。交换两行及删除一行重复项均得到 0 标记，顺序或重复次数有意义的审计漏报。**修复**：用保序且保留重复项的差异算法，显示行号，补重排和重复行测试。

**P2-41　四实体 attrs 编辑及删除不完整。** `frontend/src/pages/RacksPage.tsx:308`、`frontend/src/components/rack/RackElevationView.tsx:8`、`frontend/src/components/inspector/DeviceInspectorDrawer.tsx:195,218`、`frontend/src/components/inspector/DeviceOverviewTab.tsx:317,410`、`backend/internal/store/pg.go:469`。房间、柜和接口缺统一在线编辑入口，堆叠键省略后经合并仍可能保留。**修复**：通用 schema 或键值编辑器，约定显式删除操作，四类实体均做写后回读。

**P2-42　平面图坐标可部分保存。** `frontend/src/components/rack/RoomFloorplanEditor.tsx:269,283,295,303`。先启用布局再逐项更新，中间请求失败会留下混合坐标。**修复**：批量事务或逐项返回状态，失败刷新并保留未成功内容供续存。

**P2-43　Wiki 表单在缓存命中时可能以默认值覆盖配置〔合成〕。** `frontend/src/pages/WikiPage.tsx:59,73,75,152`、`frontend/src/main.tsx:33`。只在 queryFn 内回填，缓存新鲜时重挂不请求，表单停留默认值，直接保存可覆盖旧配置。**修复**：由查询数据初始化，保护脏状态，未加载完整时禁保存。

## 6. P3｜契约与质量门禁（13 项）

**P3-01　OpenAPI 与实现不一致。** `backend/internal/api/openapi.go:89,134,211,217` 对照 `backend/internal/api/profile_handlers.go:39`、`backend/internal/api/governance_handlers.go:35,63`、`backend/internal/api/governance_report_handlers.go:93`、`backend/internal/api/room_device_handlers.go:203`。按共同 `/api/v1` 前缀，`/catalog/import-yaml` 应为 `/profiles/import-yaml`，`/governance/adapters/incident-ingest` 实为 `/governance/adapters/external-incident`，`/governance/reports/monthly.pdf` 实为 `/governance/reports/monthly?format=pdf` 且响应是打印 HTML。61 路径、72 操作中 3 个错配；22 个模板路径缺参数声明，设备检索参数也有差异。生成客户端会误调。**修复**：自动对照方法、路径、参数与媒体类型；规范自称核心子集，另有 112 个未列操作含条件路由，不逐条判错。

**P3-02　Wiki 内容未变也会升版。** `backend/internal/store/wiki_pg.go:256,267,306,506,521`。生成时间进入正文及版本比较，跨秒重复同步制造无意义版本。**修复**：时间移到元数据，正文规范化比较，验证幂等。

**P3-03　仿真回填速率及事件路径失真。** `backend/internal/simulator/sim.go:127,150,170,178,193,203,269,455`。30 秒回填步长按 10 秒加字节，稳定流量约为目标三分之一；额外演练又多增量。缺目标类别时回用首设备，可给非交换机造链路事件，部分直写 PG 未发布总线。**修复**：按真实时间差积分，无适合设备跳过，并走统一事件管道。

**P3-04　设备时间线允许 200 条，单源仅取 60 条。** `backend/internal/store/device_timeline_pg.go:55,59,224,254`。若最新 100 条全部来自事件源，结果可能不足或混入旧项。**修复**：每源按请求上限取数，再按时间及稳定 ID 合并分页。

**P3-05　设备导入后总台账不失效〔合成〕。** `frontend/src/pages/RacksPage.tsx:1285`、`frontend/src/pages/CatalogPage.tsx:158`、`frontend/src/pages/LedgerPage.tsx:24`。失效 `devices` 不命中 `devices-all`，导入成功仍看到旧列表。**修复**：共享键工厂，统一刷新相关列表和详情。

**P3-06　首次加载失败可能被当作空态或持续加载。** `frontend/src/pages/GovernanceOverviewPage.tsx:258`、`frontend/src/pages/DashboardPage.tsx:71`、`frontend/src/pages/RacksPage.tsx:1237`、`frontend/src/pages/EventsPage.tsx:55`。首请求失败时缺可识别错误和恢复入口。**修复**：区分加载、失败、空数据和旧数据，提供重试。

**P3-07　损坏路由可在错误边界之前抛错〔合成〕。** `frontend/src/app/router.ts:61,64,81`、`frontend/src/App.tsx:115,476`。含截断百分号编码的历史链接触发 URIError，页面无法正常打开。**修复**：容错解码、显示无效链接并提供安全返回路径。

**P3-08　未知和维护状态被显示成离线〔合成〕。** `frontend/src/components/ui/StatusBadge.tsx:34`、`frontend/src/components/inspector/DeviceInspectorDrawer.tsx:315`。unknown 或 maintenance 落入离线分支，运维人员无法区分状态。**修复**：穷尽映射文字、颜色、图标并共享状态字典。

**P3-09　弹层和 SVG 键盘操作不完整。** `frontend/src/components/ui/ModalShell.tsx:23,35,44`、`frontend/src/components/rack/ArchitecturalFloorplan.tsx:265,304`。键盘打开弹层缺标题关联和焦点管理，图上部分对象只响应点击。**修复**：补命名、焦点约束与恢复、等效键盘动作及键盘回归。

**P3-10　CI 可跳过重点实库及浏览器用例。** `.github/workflows/ci-build.yml:52,53,57,78,97,101`、`backend/internal/store/profiles_pg_test.go:17,19,34`、`backend/internal/scheduler/scheduler_test.go:92,93`、`scripts/e2e_smoke.mjs:1065,1067,1069`、`CONTRIBUTING.md:60,61`。未设置专项库变量时型号生命周期跳过，无房间时调度测试也可跳过；启动实测仅 nodemo API，不是浏览器或 lite。**修复**：独立夹具，必跑项 Skip 即失败，增加浏览器和精简版启动作业并更新文档。

**P3-11　空库验收会复用意外存在的数据。** `.github/workflows/ci-build.yml:85,86,99,100`、`scripts/e2e_smoke.mjs:152,153,177,178,182,187`。若空库误播种，发现已有房间或模板后跳过相应初始化断言，CI 仍可能通过。**修复**：fresh 模式先断言业务表为空，再验证两次导入新增数依次为 4、0，和复用模式分开。

**P3-12　38 个型号不满足文档约定的资源及 schema 形式〔复核〕。** `AGENTS.md:84,87,88`、`catalog/profiles/arista-dcs-7050sx3-48yc8.yaml:15,39`、`backend/internal/profile/loader.go:62,84`、`README.en.md:33`。同 38 份图片地址为空且缺 `custom_schema`，空 map 不能提供字段定义。动态 SVG 能兜底，不代表界面必坏。**修复**：规定动态面板例外及最小字段定义，对加载后的有效模型做校验。

**P3-13　指南与当前规模、默认值和路径漂移〔复核〕。** `AGENTS.md:18,32,35`、`DEVICE_CATALOG.md:97,99`、`docs/guides/ADMIN_GUIDE.md:20,83,84,85` 仍有 51/30 型号及 017/9 迁移口径，实际 89/019；该指南 4 个部署链接应从 `./deploy` 改为 `../../deploy`。`README.md:146` 与 `Makefile:16` 的 8080/8081 不一致。`ARCHITECTURE.md:5,345`、`docs/guides/MONITORING.md:9,12` 对照 `backend/cmd/server/main.go:54,209`，遥测实际默认关闭，启用后采集默认 32 而非 16。`docs/guides/FLY_INSPECTION_GUIDE.md:48` 仍写 localStorage，而 `frontend/src/app/offlineInspectStore.ts:155,159` 使用 IndexedDB。照旧指南可能误判部署、排障和离线数据位置。**修复**：按模式维护自动生成的默认值及能力表，CI 检查链接、数量和启动说明。

## 7. 待验证风险与改进建议（不计入 80 项）

以下按建议验证顺序排列。尚无真实压力、故障切换或跨环境结果，不把推测写成已发生故障。

|建议级别|证据与触发、潜在影响|下一步验证和处理|
|---|---|---|
|P1　跨任期长任务|`backend/internal/scheduler/scheduler.go:136,215,306,309,346`、`backend/internal/poller/poller.go:122,266,284`、`backend/internal/simulator/sim.go:73,110`。入口判主，长批次可达 5 分钟；任务中途失租可能继续外发或写入，与新主重叠|用两节点慢任务切换，断言单次副作用；把取消信号绑定任期，写入前复核、幂等。`backend/internal/cluster/ha_test.go:27` 仅覆盖本地到期|
|P2　Wiki 连接池等待|`backend/internal/store/wiki_pg.go:257,294,483,488,492`。并发同步各持事务连接等待全局锁，持锁者又从池取连接，满池时可能互等到超时|小池并发压测，复用事务连接，合并重复同步触发|
|P2　月报并发版本|`backend/internal/store/governance_report_pg.go:96,114`、`backend/migrations/006_governance_v2.sql:53`。同月同范围并发 `MAX+1` 可能撞唯一键|双事务并发归档；按月和范围串行，或冲突后重新分配版本|
|P2　飞检照片并发|`frontend/src/pages/InspectionsPage.tsx:442,444,673`、`backend/internal/store/governance_workflow_pg.go:597,610`。整数组替换或保存中归档可能遗漏晚到的照片|慢网并行两张和中途归档，按项排队、原子追加，提交前等待在途写入|
|P2　跨房间撤销|`frontend/src/pages/RacksPage.tsx:134,389,460`。移动后切房，原撤销项可能作用到上一房间|按房间分栈，执行前校验所属房间及版本，测前进后退导航|
|P2　内置型号升级|`backend/internal/store/pg.go:157,168,180,182,196`、`backend/internal/store/profiles_pg.go:350,507`。启动逐行更新未定制型号尺寸，未复用装机冲突校验，变更 U 高或全深度可能冲突或部分生效|已装机数据集上预检后事务同步，测冲突拒绝和中断回滚|
|P2　Release 缺配套资源|`.github/workflows/ci-build.yml:182,190,195,205`、`backend/cmd/server/main.go:76,78,115,123,126`、`backend/internal/profile/loader.go:32,34`。仅下载二进制和校验和、无另备迁移与目录时，无法按完整项目方式冷启|提供同版本资源包和显式路径，干净目录解压启动验收；未下载发布物|
|P3　入口就绪语义|`deploy/nginx.demo.conf:71,91,98`、`deploy/docker-compose.prod.yml:86`、`deploy/docker-compose.demo.yml:51,65`、`deploy/docker-compose.yml:153`。入口转发 healthz 但 readyz 可回 SPA，入口探针会误读；生产 API 直连探针不受此项影响|显式代理或拒绝，补 Demo/HA 等待 API 就绪，断言媒体类型和状态|
|P3　列表与空间契约|`backend/internal/store/pg.go:207,266,320`、`backend/internal/store/governance_workflow_pg.go:447,718`、`backend/internal/domain/models.go:15,49,283,295`。部分读取无完整外部分页；机柜有四坐标，空间主要使用配置对象，不能由此推断所有接口都保留四字段|梳理对外分页、过滤及空间读写往返；月报内部读取必须保持完整，勿简单截断|
|P3　前端导航与类型|`frontend/src/App.tsx:369`、`frontend/src/components/command/CommandPalette.tsx:24,78`、`frontend/src/api/client.ts:87,207,398`。命令面板另列导航、DTO 与响应断言分散，改角色或载荷时易漂移|复用可见菜单和分域类型，对关键回包做运行时校验|
|P3　防护与交付回归|`frontend/src/components/wiki/MarkdownPreview.tsx:10,21`、`frontend/src/components/ui/QrLabelModal.tsx:67` 有链接筛选及打印转义；`.gitignore:25,26`、`.dockerignore:1`、`deploy/Dockerfile.backend:8,21`、`deploy/Dockerfile.frontend:5`、`.github/workflows/ci-build.yml:46` 涉及构建输入和版本可重复性|补已有防护的回归断言，统一排除本地配置、收窄构建上下文和可写目录、固定镜像及 lint 版本；未推断已有泄露|

## 8. 架构红线覆盖

以 `AGENTS.md:46,97,114` 为基准。下表把设计符合、实现偏差和仍需动态证明的部分分开。正向证据不等于所有路径通过。

|约束|覆盖结果及证据|
|---|---|
|1. 仅声明厂商差异、三层回退|**不完整**。`AGENTS.md:48,50`；生产继承和标准兜底见 P2-08，编译与供电语义见 P1-14、P2-10|
|2. 时序与事件分流|**部分符合，规范需统一**。`AGENTS.md:51,52,53` 强调 VM/NATS；`ARCHITECTURE.md:5,51` 和 `backend/internal/store/vm.go:93,111` 允许嵌入式时序与本地总线。未把可选模式本身当作生产事故；需明确单机和 HA 允许的实现、跨节点可见性。事件一致性见 P1-11、P1-12、P2-07|
|3. 64 位流量|**选型正确、值域未保真**。`AGENTS.md:54,55`；`backend/internal/poller/poller.go:449,461,597`，见 P2-09、P2-11|
|4. 仿真走真实链路|**部分符合**。`AGENTS.md:56,57`；`backend/internal/simulator/sim.go:127,150,193,203`，指标经 VMClient，部分事件未广播，见 P3-03。前端缺测常量另见 P1-23|
|5. 配置只读、敏感字段保护|**已查读取方向，未实机验证**。`AGENTS.md:58,59,102`；`backend/internal/poller/ssh_backup.go:47,61`、`backend/internal/poller/poller.go:444,515` 的所查链路是查询或抓取。未操作真机、未检查真实凭据，不能给全路径加密、脱敏或日志合规保证；完整性见 P2-06|
|6. 2D 与预留坐标|**机柜字段可追踪**。`backend/migrations/001_init.sql:44,47`、`backend/internal/domain/models.go:49,52,295,298`、`frontend/src/api/types/infra.ts:172,175`、`frontend/src/api/client.ts:443,446` 包含 `pos_x/pos_y/pos_z/rotation_deg`。空间配置对象往返待验；编辑一致性见 P2-27、P2-42|
|7. 四实体扩展属性|**不完整**。`AGENTS.md:62,63`；库支持扩展不等于四类页面都可编辑、删除和回读，见 P2-41、P3-12|
|8. 无状态、租约、互检、10 秒接管|**不能通过**。`AGENTS.md:64,65,66`、`ARCHITECTURE.md:307`；已有租约、单调时钟和互检，但 P1-05 至 P1-10、P1-13、P2-20 及跨任期风险阻断验收。工程门槛为不超过 10 秒，另跟踪架构 6–8 秒目标|
|9. PG16 核心、遥测可关、角色和归属|**静态存在降级与范围判断，实库未验**。`backend/cmd/server/main.go:54,131,148,159`、`backend/internal/api/asset_handlers.go:211,216`；`backend/internal/store/governance_workflow_pg.go:594,633,875,881` 有父单锁和提交人、核销人区分。需验证五角色与归属组合；P2-35 是按钮契约，不能据此判定服务授权结果|
|10. 四组导航、低频折叠、空库与四模板|**主体存在，部署与验收有缺口**。`frontend/src/App.tsx:71,82,91`、`frontend/src/components/settings/SettingsAdvancedTab.tsx:101`；`backend/cmd/server/main.go:84,131` 默认不播种，`backend/internal/store/governance_workflow_pg.go:186,381,404` 显式导入并按 code/version 去重。P1-01、P1-19、P3-11 仍需阻断；尚未实测新库 4/0|
|11. 轻依赖优先|**未作新增依赖，已有实现需功能验收**。`AGENTS.md:73,74`、`backend/internal/store/backup_pg.go:129,288`、`backend/internal/api/evidence_bundle_handlers.go:98`、`frontend/src/components/ui/QrLabelModal.tsx:67`。备份与证据问题见 P1-04、P2-04、P2-26；未做真实异地联调或算法安全性评估|
|分层、分页、统一类型、全局 WS、状态色|**部分符合**。入口与存储职责总体可追踪，不能据此证明所有列表已分页。`frontend/tsconfig.json:1` 启用 strict，TS 检查通过；TanStack Query、全局 WS 入口存在。增量、状态、类型与查询契约见 P2-36、P2-37、P3-01、P3-05、P3-08 及待验证表|

## 9. 测试缺口与优先修复顺序

**第一批：确保环境可隔离、数据可恢复。** 先处理 P1-01 至 P1-06。准备两套一次性 PG16 和独立卷，禁止默认回退业务库；验证纯空库、含旧角色库、019 结构、重复迁移、失败回滚；源库添加自定义型号、采集器、事故、附件、手工 Wiki、计划和非默认承重，恢复到不同标识的新库，核对业务引用、文件内容和字段。不要用源库回灌代替灾备演练。

**第二批：让告警、证据和同步结果可信。** 优先 P1-11 至 P1-19、P1-24。数据库故障时不得发布未提交事件；新告警 ID 必须可查，重复、升级、维护、恢复在两条入口结果一致。验证停用模拟器时通知、失败再投和静默；测试附件大小边界、跨单回执、拒绝后逾期、月报与 CSV 同一时间窗、未批准模板拒绝及无真实同步时水位不变。

**第三批：证明 HA 和现场判断。** 处理 P1-07 至 P1-10、P1-20 至 P1-23、P2-20 至 P2-22。两节点无端口冲突，分别从不同节点取票与升级、写读附件；任一节点故障需产生独立离线事件，主故障在 10 秒内成功切换，旧任期无重复副作用。断网关页重开、弱网回传、新旧回执交错、缺测、单路、双路同源与未知上游均需真实浏览器用例。

**第四批：补足发布门禁，再清理剩余 P2/P3。** 在经授权、有独立可写缓存和一次性数据的 CI 中按 `AGENTS.md:114,115,116,117` 运行真实 `go vet ./...`、`go test -race -count=1 ./...`、Profile 专项、默认及标签组合完整构建与启动；记录必跑项是否跳过。跑写盘前端构建、public 复制、API 和浏览器全链路、Telegraf 配置加载、指标查询和部署就绪检查。清理 `frontend/src/components/governance/InspectionCardStepper.test.tsx:47` 等 `act` 环境警告，补现有 46 项没有覆盖的业务断言。

**建议放行条件**：涉及场景的 P1 逐项关闭并附可复验结果；上述实库、真实 Go 验证、产物启动、HA、浏览器、恢复演练有独立证据。未运行项保持“未验证”，不能用本报告的静态推演或前端单测替代。

### 判据索引

仓库判据：`AGENTS.md:46,78,97,114`、`ARCHITECTURE.md:51,76,307,327,353`、`CONTRIBUTING.md:18,44,60`、`.github/workflows/ci-build.yml:16,43,69,78,110,165`。外部语义仅按公开原始资料核对：Go `sync.RWMutex`、`cmd/go` 构建参数及 `internal/work/action.go` 的 NewBuilder；Vite 6 Build Options 中的 `build.write`；Docker Compose 的 Specify a project name、Using profiles with Compose、Compose Build Specification 中 Using build and image；PostgreSQL 16 §8.5 与 §9.9.4；RFC 1628 的 `upsOutputSource`。这些资料用于解释代码和配置，不是运行结果。
