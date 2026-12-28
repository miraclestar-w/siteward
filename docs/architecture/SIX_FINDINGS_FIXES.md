# 六项审查发现修复

本轮修复全项目分层审查确认的 R1–R6。沿用既有表结构，不猜测历史快照的权限归属，不新增外部依赖。

| 发现 | 修复 | 对应回归 |
| --- | --- | --- |
| R1 scoped reviewer 读取其他范围月报 | 快照保存生成范围信息，列表按当前职场和供应商范围检查；Wiki 使用相同读取方法 | 真实 JWT scoped reviewer A/B 权限切换、管理员历史读取、供应商隔离 |
| R2 总览带出其他机房/供应商计数 | 位置权限只向下展开，不授予祖先；SQL 在职场聚合前过滤授权机房及供应商记录；待复验同时校验位置和供应商 | 同职场两机房、同机房两供应商、显式祖先授权、隐藏机柜计数 |
| R3 隐藏计划和候选池返回 | SQL 在 LIMIT 前过滤计划头和条目；受限列表清除无法逐项归属的候选池文本 | 全隐藏计划不返回、混合计划仅授权条目、候选池不泄露 |
| R4 月报并发版本冲突 | 在同一事务内按 month/scopeKey 加 advisory lock，读取版本并插入后提交 | 24 并发请求全成功，版本唯一且连续 |
| R5 催办记录失败仍报成功 | 写入失败返回逐项失败，不计 succeeded，不发送该条通知 | 注入写入失败后 succeeded=0、item.ok=false、无通知 |
| R6 负风险分与整数溢出 | 设置写入拒绝负权重并返回 400；评分忽略旧负贡献并用饱和乘法限制 0–100 | 所有权重负值拒绝、旧异常配置、极大整数、HTTP 400且不写入 |

## 主要文件

- `backend/internal/store/governance_pg.go`：位置范围展开、范围限定的总览加载与权重写入校验。
- `backend/internal/domain/governance_overview.go`：待复验按位置/供应商共同过滤。
- `backend/internal/store/governance_report_pg.go`：快照范围元信息、事务化版本分配、快照读取和计划头/条目过滤。
- `backend/internal/service/monthly_report.go`、`backend/internal/api/governance_report_handlers.go`、`backend/internal/store/wiki_pg.go`：显式传递读取/生成范围。
- `backend/internal/service/rectification.go`：催办失败处理。
- `backend/internal/domain/governance_risk.go`、`backend/internal/service/governance_operations.go`、`backend/internal/api/governance_operations_handlers.go`：非负校验和有界评分。

## 权限与兼容行为

新快照在 `stats_json` 记录 `scope_restricted`、`scope_location_ids` 和 `scope_vendor_id`。受限账号必须覆盖生成范围，供应商还须匹配生成供应商。缺少这些信息的旧快照不能证明归属，因此仅无范围限制的账号可读取；不补造历史权限。恢复后的范围信息也须与当前权限匹配。

账号只被授予某个机房时，不再获得其祖先职场的写入权限。树状 UI 仍可保留结构节点；显式授予职场/楼层的账号仍获得其后代范围。供应商整改与其他带供应商归属的统计在聚合前限定，不将其他供应商的记录纳入风险计算。

受限计划列表保留字段结构，`candidate_pool` 返回空数组；原始候选池仍保存在库中，供无范围限制的审阅账号查看。

负权重配置不再允许写入。已有异常配置不会被自动覆盖，运行评分以非负贡献和饱和计算保护，管理员可主动修正配置。

## 新增回归

- `backend/internal/api/snapshot_scope_regression_test.go`：真实 HTTP/JWT、范围切换、旧记录与供应商快照。
- `backend/internal/store/scope_consistency_regression_test.go`：范围限定总览、隐藏计划/候选池、24 请求并发归档。
- `backend/internal/service/six_findings_regression_test.go`：催办失败与无效权重不得到达存储。
- `backend/internal/domain/risk_validation_test.go`：非负校验和极值评分。
- `backend/internal/api/governance_operations_service_test.go`：无效权重 HTTP 400。

此前各轮分层文档保留当时的兼容行为记录；涉及范围、版本、催办或权重语义时，以本修复说明为准。

## 最初六项修复的验证结果

原始实库复现场景已全部转为预期结果：机房/供应商各有 1 条授权整改时返回 1；隐藏计划不返回；scoped reviewer 的 HTTP 200 响应不含隐藏月报；24 次并发归档全部成功；催办写入失败 succeeded=0、item.ok=false；负权重历史场景评分为 0。

额外补回归：受限机房账号的计划目标使用已授权主机房，避免职场聚合 ID 导致新计划被自己的范围过滤；显式职场授权与无范围限制账号保留职场级目标。

- 新建隔离 PG16 上执行 `go vet ./...`、`go test -race -count=1 ./...`：通过，包含新增 HTTP/JWT 权限、聚合范围、计划元数据、24 并发归档、催办与评分测试。部分既有依赖种子数据的测试仍按原条件决定是否跳过。
- `go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server` 和默认构建：通过。
- 另一套新空 PG16 的 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`，随后 `MODE=offline FRESH=false`：通过，覆盖治理闭环、月报与证据、计划/导航、照片与草稿回传；浏览器无未捕获异常或控制台错误。
- 原六项复现调用真实业务代码重新验证，`git diff --check` 和分层检查：通过。

本轮仅使用新建临时数据库与合成数据；验证容器、API、预览和临时复现程序已清理。前端源文件未变更，未重复前端单元检查。

## 合并前复核（2026-12-29）

本次复核覆盖后端分层、治理前端、验收样表及其回归测试。各模块文档中的验收结果仅对应当时的分层改动。以下记录对应本次合并前的完整变更。

| 复核发现 | 处理与验证 |
| --- | --- |
| 受限账号可能看到全局 Wiki 内容或管理其他机房的看板快照 | 受限账号只读取授权范围的动态页面，无法访问全局手工覆盖、共享历史、同步记录及写入口。看板列表和删除均校验生成时的位置集合，旧快照仅允许全局账号管理。公开分享不返回内部范围字段。实库回归覆盖机房切换和跨范围删除。 |
| 月报证据包中的整改记录缺少复核信息 | 补全创建时间、整改说明、提交人、复验人和复验结论，实库测试解压并核对 CSV。 |
| 专线导入的机房匹配与写入可能不一致 | CSV 与 Excel 使用同一机房解析规则。优先精确匹配，忽略大小写后存在多个候选时跳过并提示。 |
| 配置导入可能部分生效，空模板和未完成的专项标准可能进入建单流程 | 模板和升级策略在同一事务中导入，审批信息随状态更新。发布和建单均校验检查项。恢复到已发布状态前再次校验，不完整时返回 HTTP 409。快速飞检排除专项模板，空草稿仍可编辑。 |
| 空库首页、无样本图表和旧快照展示异常 | 处理空列表、缺失趋势和历史覆盖率字段，保留无样本时的操作入口。补充图表、模板和页面回归。 |

### 本次验证结果

- 后端使用独立 PostgreSQL 16.16 测试库并开启 `REQUIRE_LIVE_PG=true`。`go vet ./...`、`go test -race ./...` 均通过。另执行 `go test -race -count=1 -json ./...`，210 项测试（含子测试）通过，无失败或跳过，另有 4 个包无测试文件。
- `go build -tags "nodemo notelemetry" -o /tmp/siteward-lean ./cmd/server` 和用于浏览器验证的 `nodemo` 构建通过。
- 前端 `npm run lint`、`npx tsc --noEmit`、`npm test`、`npm run build` 均通过。29 个测试文件共 72 项测试通过。
- 在另一个新建的 PostgreSQL 16.16 空库上关闭演示数据和遥测，执行 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`，再以 `FRESH=false` 依次执行 `offline`、`integrity` 模式，全部通过。无头 Chrome 未报告未捕获异常或控制台错误。证据包内 6 个文件的 SHA-256 校验全部通过。
