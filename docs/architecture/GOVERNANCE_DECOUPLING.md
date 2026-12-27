# 治理主流程分层解耦

本轮接续容量模块解耦，将验收模板、飞检与整改的 19 个核心接口接入三个 service。保留现有路由、角色控制、职场范围、HTTP/JSON 响应、数据库事务与状态机；不新增依赖、表或迁移，不改前端。

## 依赖与职责

```mermaid
flowchart TD
  HTTP[governance_workflow_handlers<br/>请求解析 / HTTP错误映射 / 角色与范围入口]
  HTTP --> Checklist[ChecklistService<br/>模板校验 / 审计 / 导入幂等后续动作]
  HTTP --> Inspection[InspectionService<br/>创建默认检查人 / 回读 / 归档后续动作]
  HTTP --> Rectification[RectificationService<br/>供应商guard / 批量结果 / 催办通知]
  Checklist --> CR[ChecklistRepository]
  Inspection --> IR[InspectionRepository]
  Rectification --> RR[RectificationRepository]
  Rectification --> Notify[GovernanceNotifier]
  PG[PGStore<br/>SQL / 行锁 / 事务 / 状态机] -. 实现 .-> CR
  PG -. 实现 .-> IR
  PG -. 实现 .-> RR
  PG -. 提供当前通知实现 .-> Notify
  Checklist --> Changed[WorkflowChanged 回调]
  Inspection --> Changed
  Rectification --> Changed
  Wiki[Wiki异步集成] -. 实现 .-> Changed
```

三个服务的编译依赖仅为标准库与 domain。服务定义 repository、通知和后续动作的需求，PGStore 不反向引用 service。`api.NewServer` 构造服务并注入 PGStore 与既有 Wiki 异步回调，HTTP handler 不再直接引用 PGStore、执行审计或安排 Wiki 同步。

| 模块 | 服务职责 | 保留的边界 |
| --- | --- | --- |
| ChecklistService | 模板规范化与检查项唯一 key；创建/修改/派生/归档/删除审计；批准成功、归档成功和新增内置模板后的 Wiki 动作 | 模板版本锁、批准与草稿状态、并发派生仍在 PGStore |
| InspectionService | 创建时默认检查人；创建成功后的详情回读；归档成功后的 Wiki 动作 | HTTP 职场权限检查；检查项修改、必拍项/待检项校验、评分和自动整改单保持原事务 |
| RectificationService | 创建者归属；供应商 guard；复验成功后的 Wiki 动作；批量校验、去重、逐项结果、催办通知和批次审计 | HTTP 角色/职场入口；单项行锁、证据归属、状态机与四眼复验保持原事务 |

`governance_workflow_handlers.go` 从本轮开始时的 666 行收敛为 438 行。两个故障复盘 handler 原样移至 `governance_incident_handlers.go`，仍使用原存储调用，未把它们计入本轮完成的服务迁移。

## 保持与补强的行为

- 模板输入错误仍返回 400；编号冲突、批准非草稿、不存在模板等保留原 409/404 映射。检查项唯一 key 算法与本轮工作区快照完全一致。
- 模板持久化失败不产生成功审计；内置模板幂等导入未新增记录时不重复触发审计与 Wiki 动作。
- 飞检/整改的职场权限校验保持在请求解析与写入之前；供应商仍由接口角色控制与存储内的 vendor guard 共同约束。
- 补强空供应商身份：`role=vendor` 但 `vendor_id` 为空时，服务拒绝接单和提交，返回包含 `forbidden` 的错误，由 HTTP 映射为 403。避免空 guard 被存储解释成不限制供应商。
- 批量操作仍先限制原始 IDs 不超过 100 条，再去空与去重；按输入顺序保留逐项结果。越权、不存在、状态不允许或四眼复验失败的条目均不会计入成功数。
- 催办通知只包含有权限且未闭环的条目，一批仅发送一条通知。通知失败保留已完成的业务结果，并报告通知详情。
- 飞检创建后的详情回读、审计和催办记录保持既有 best-effort 行为；本轮未扩大其事务边界，也未将通知投递成功当作整改操作成功的前提。

## 可执行检查

- `backend/internal/architecture/dependencies_test.go` 除包级依赖规则外，对核心治理 handler 检查：禁止导入 store、直接访问 `s.pg` 或调用 `s.autoSyncWikiAsync`。
- `backend/internal/service/governance_test.go` 验证校验失败不写入、持久化失败不产生成功后续动作、导入幂等、检查人默认值、部分成功批量结果、职场隔离、四眼失败传递、通知范围、通知失败与空供应商身份。
- `backend/internal/api/governance_service_test.go` 验证真实 HTTP adapter 调用链中的 400/403/404、越权请求不执行修改、越权优先于无效 body、供应商 guard 和空身份拒绝。
- 原有 API 模板校验测试仍通过兼容测试辅助函数调用同一 service 算法；原始断言未放松。原有实库批准测试改为显式构造 ChecklistService。
- 与本轮工作区快照比较：故障复盘 handler，以及 CompleteInspection / StartRectification / SubmitRectification / VerifyRectification 的数据库事务实现完全一致。

## 后续独立边界

治理总览风险计算、供应商/专线/工位区台账、故障复盘与外部事件导入仍可按独立用例迁移。月报、附件与证据包适合另设报告渲染、附件存储及导出接口。当前部分错误映射仍兼容既有存储错误文本，后续可逐项改成共享类型化错误，并保留 HTTP 契约测试。

## 实际验证结果

- `go vet ./...`：通过。
- 新建 PostgreSQL 16、独立 `siteward_governance_test` 数据库与身份标记后执行 `go test -race -count=1 ./...`：通过，包含新增 service/HTTP 权限用例及现有实库测试；部分既有依赖已种子数据的用例仍按其原有条件决定是否跳过。
- `go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server` 和 `go build -o /tmp/siteward-full ./cmd/server`：通过。
- 另一套新空 PG16 环境执行 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`：通过，覆盖模板生命周期、飞检归档生成整改、四眼复验、批量催办/越态复验、证据包、导航与公开快照。
- 同一浏览器验证环境继续执行 `MODE=offline FRESH=false node scripts/e2e_smoke.mjs`：通过，覆盖水印照片、附件读取、断网冷重载、草稿持久化和认证重连回传；浏览器无未捕获异常及控制台错误。
- `git diff --check`、分层检查、模板算法与事务快照对比、21 个原有 handler 的完整保留检查：通过。

日志保存在 `/tmp/dcim-governance-backend.log` 与 `/tmp/dcim-governance-browser.log`。本轮只使用新建临时环境和合成数据，已清理验证容器、API 与预览进程。前端源文件未变更，本轮未重复执行前端单元检查。
