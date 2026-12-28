# 治理总览与台账分层解耦

后续安全与一致性变更见 [六项审查发现修复](SIX_FINDINGS_FIXES.md)；本文记录原分层阶段的行为。

本轮迁移治理总览、供应商、专线、工位区与 CSV 导入的 8 个接口，并将 Excel 导入接入同一范围校验。保留公开路由、JSON、存储 SQL、风险权重与统计口径；不新增依赖或数据库迁移，不修改前端。

## 分层关系

```mermaid
flowchart TD
  HTTP[HTTP请求解析 / 身份与范围入口] --> Overview[GovernanceOverviewService]
  HTTP --> Ledger[GovernanceLedgerService]
  Overview --> Facts[GovernanceOverviewRepository]
  Overview --> Health[BackupHealthReader]
  Overview --> Projection[domain 总览投影与风险策略]
  Ledger --> Rows[GovernanceLedgerRepository]
  Ledger --> Parsing[domain CSV / 表格行解析]
  Ledger --> FollowUp[WorkflowChanged 回调]
  PG[PGStore SQL / 持久化] -. 实现 .-> Facts
  PG -. 实现 .-> Health
  PG -. 实现 .-> Rows
  Legacy[既有报表 / 计划 / Wiki] --> Compatibility[PGStore兼容入口]
  Compatibility --> Facts
  Compatibility --> Projection
```

- **总览服务**负责取得聚合事实、使用同一时间点完成领域投影，再按需要附加备份健康。快照使用 `Build`，普通总览使用 `Get`；快照保持原有不附加备份健康的行为。
- **总览 repository**负责原有 CTE 与待复验查询，返回 `GovernanceOverviewData`。领域投影负责范围匹配、主机房选择、风险、覆盖率、总数和排序。
- **台账服务**负责供应商/专线创建成功后的 Wiki 动作，以及整个导入批次的范围校验；仓储负责列表查询、实体写入和原有逐行 upsert。
- **domain**保存风险策略、总览投影、`CircuitImportRow` 和 CSV/表格行规范化。服务仅依赖 domain 与标准库。Excel 文件解码仍由既有适配器完成，随后进入相同的表格行规范化与导入服务。

`api.NewServer` 注入具体 PGStore、备份健康读取和既有 Wiki 回调。`governance_handlers.go` 不再访问 `s.pg` 或直接调用 Wiki 同步。外部故障导入 handler 原样移至 `governance_adapter_handlers.go`，不计入本轮服务迁移。

## 行为与兼容入口

1. 风险权重、0~100 封顶、逾期优先、改造标识和飞检推荐文字均使用原算法。缺少飞检日期仍按 999 天处理；90 天覆盖率仍包含第 90 天，并保留一位小数。
2. 总览保留原有职场聚合与范围匹配：范围命中职场或其子机房时保留该职场，子机房命中时选择有权限的主机房。未重新定义部分机房权限下的职场聚合口径。
3. 待复验保持原有职场/供应商过滤规则。补充查询失败仍采用既有 best-effort 行为；主聚合读取失败仍返回错误。
4. `store.BuildGovernanceOverview`、默认风险权重/评分函数与 CSV/表格解析函数保留兼容入口，实际调用同一 domain 实现。报表、计划、Wiki 与 HTTP 无两套风险算法。
5. CSV 角色、带宽、状态、切换耗时默认值、解析警告、未知职场跳过与逐行部分成功均保留。所有可解析条目的范围校验在第一次写入前完成。
6. CSV 与 Excel 共享范围校验。补强两处边界：受范围限制的 reviewer 也不能通过 Excel 导入其他职场；范围查询发生数据库等非“不存在”错误时，停止写入，避免查询失败后继续导入。未知编码仍交给 importer 产生原有跳过警告。
7. 供应商/专线创建失败不会触发 Wiki 动作；工位区仍保持原有不触发 Wiki 动作的行为。选择指定职场的列表与创建权限仍在 HTTP 层校验。

## 可执行验证

- 后端分层检查同时约束核心治理 workflow 与总览/台账 handler：禁止导入 store、访问 `s.pg`、直接调 Wiki 同步；服务仅依赖 domain。
- 领域测试覆盖风险排序、90/91 天覆盖边界、无检查日期、子机房匹配、供应商待复验、空范围和输入事实不被修改。
- 服务测试覆盖总览/快照的备份健康区别、缺少范围、读取失败、导入整批权限、未知编码、查询失败、默认值/警告、列表参数与成功后续动作。
- HTTP 测试覆盖跨职场读写拒绝、CSV 与真实 `.xlsx` 字节解析后的混合范围批次拒绝，以及受范围限制的 site_owner/reviewer。
- 新增 PG16 实库测试验证：成功导入落库；越权批次不会部分落库；未知编码与坏行保留警告；专线回读与总览一致。
- 与本轮工作区快照比较：原 CTE 聚合 SQL、专线 upsert 与外部故障导入 handler 完全一致。

后续可继续迁移故障复盘、外部故障导入与报表/附件编排；当前这些入口仍保留各自原有存储调用。

## 该模块分层时的验证结果

- `go vet ./...`、新建隔离 PG16 的 `go test -race -count=1 ./...`：通过，包括新增真实台账导入与总览用例。部分既有依赖种子数据的测试仍按原条件决定是否跳过。
- `go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server` 与 `go build -o /tmp/siteward-full ./cmd/server`：通过。
- 新空 PG16 环境执行 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`，随后执行 `MODE=offline FRESH=false node scripts/e2e_smoke.mjs`：通过，含治理看板、模板/飞检/整改闭环、公开快照、导航、照片与离线回传；浏览器无未捕获异常或控制台错误。
- `git diff --check`、包级/handler 分层检查与原 SQL/upsert/外部导入快照对比：通过。

本轮使用新建临时容器、数据库和合成数据，已清理 API、预览与测试容器。前端源文件未变更，本轮未重复前端单元检查。
