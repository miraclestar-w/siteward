# SiteWard 修复后补充审阅

> 修复进度：下文保留修复前证据；六项代码已修复，后端和前端完整回归已通过，后续验收记录见 `SIX_FIXES_VERIFICATION.md`。

审阅日期：2026-12-28。HEAD 为 `18b92ca`，审阅对象包含当前未提交补丁与新增文件。前序 80 项处置见 `FINAL_FIX_REPORT.md`；本报告补充当前代码的实际复现，不覆盖原始报告。

本轮没有修改业务代码、迁移或仓库测试。复现测试通过 Go `-overlay` 加载 scratch 文件；测试只连接交接指定且有用途标记的可丢弃 PG16。未提交、发布或连接业务数据库。

## 已确认的问题

### R-01 · P1 · 检查项键值碰撞使请求陷入死循环

- 位置：`backend/internal/api/governance_workflow_handlers.go:60`，`normalizeAndValidateChecklist`。
- 输入：三个有效标题的检查项，key 依次为 `03`、`03-3`、`03`。
- 第三项先生成 `03`，再生成 `03-3`；两者均已存在。循环内部的 `len(seenKeys)+1` 始终是 3，候选值不会继续变化。
- 实测：规范化进入函数后 1 秒仍未返回，测试杀掉子进程。将第三个 key 改为 `04` 的对照通过，并关闭 race 退出延迟以排除进程退出等待。
- 影响：创建和编辑模板请求会持续占用 CPU，不响应请求取消。
- 建议：递增独立后缀计数，直到找到未使用的键；补充多次碰撞用例。

### R-02 · P1 · 多客户端照片写入成功后仍丢失证据关联

- 位置：`backend/internal/store/governance_workflow_pg.go:620`，`UpdateInspectionItem`；调用方 `frontend/src/app/offlineInspectStore.ts:721`。
- 两个客户端读取同一检查项的空照片列表，分别上传 A、B。前端用各自读取的旧列表拼接照片，后端直接替换整个 `photo_urls`。
- 实库复现：两次 PATCH 均返回成功，最终只保留 `[/synthetic/photo-b.jpg]`。
- 影响：A 的照片从检查项中消失；成功回执还会让 A 的本地照片队列清空。父单锁只保护归档，不能防止此类覆盖。复现覆盖的是两个客户端共享旧快照后依次提交的确定性时序，未声称本轮完成双浏览器端到端验证。
- 建议：照片追加在数据库内原子合并去重，并明确删除操作；或以版本条件拒绝旧快照写入，再重新获取合并。

### R-03 · P2 · 并发派生版本争抢同一版本号

- 位置：`backend/internal/store/governance_workflow_pg.go:122`，`CloneChecklist`。
- `MAX(version)+1` 与 INSERT 分开执行，没有按模板 code 串行或冲突重试。
- 实库复现：用共享表锁允许 4 个请求读出版本号、同时阻塞 INSERT，随后放行。结果 1 个成功、3 个唯一键错误（SQLSTATE 23505）。
- 影响：正常并发操作收到冲突，接口却提示更换编号；`new_version` 模式始终沿用源编号，提示无法解决此次冲突。
- 建议：在同一事务内按 code 加锁并分配版本，或遇唯一键冲突重新读取和重试。

### R-04 · P2 · 迟到的审批会重新启用已归档模板

- 位置：`backend/internal/store/governance_workflow_pg.go:181`，`ApproveChecklist`。
- UPDATE 仅限定 id，没有限定当前状态为 draft。
- 实库复现：批准 → 归档 → 再次批准，最后 status 变为 `approved`。
- 影响：旧页面或迟到的审批请求会撤销归档效果，使模板再次进入可选飞检标准。
- 建议：限定合法状态迁移，非 draft 返回冲突；恢复归档继续使用专门的恢复接口。

### R-05 · P2 · 不存在的模板仍返回审批成功

- 位置：`backend/internal/store/governance_workflow_pg.go:181`，`ApproveChecklist`；`backend/internal/api/governance_workflow_handlers.go` 的 `handleApproveChecklist`。
- UPDATE 未检查 RowsAffected，合法格式但不存在的 UUID 不触发 SQL 错误。
- 实库复现：对全零 UUID 审批，存储方法返回 nil；handler 据此返回 200 和 `status: approved`。
- 影响：模板被删除或客户端持有旧 ID 时，界面得到虚假成功回执。
- 建议：检查受影响行数或使用 RETURNING，区分不存在（404）与非法状态（409）。

### R-06 · P2 · 告警投递测试夹具遗漏必需迁移

- 位置：`backend/internal/store/event_delivery_test.go:19` 调用 `newBackupFixtureDatabase`；该 helper 在 `backup_cross_database_test.go:52` 仅选取小于 `020_` 的迁移。
- `InsertEvent` 依赖 020 创建的 `ingest_site_event(jsonb, integer)`，临时库中不存在该函数。
- 原版全包与单独复跑均失败：`ERROR: function ingest_site_event(jsonb, unknown) does not exist (SQLSTATE 42883)`。
- 对照：只在 overlay 测试副本中为该投递夹具追加完整迁移，原投递测试通过。
- 影响：显式启用实库的全量回归失败，无法声称原版后端回归全部通过。
- 建议：投递测试加载它需要的迁移，或为 helper 提供明确的迁移版本参数；保留备份测试需要的历史 schema 场景。

## 本轮验证结果

|验证|实际结果|
|---|---|
|`git diff --check`|通过|
|`go vet ./...`|通过；执行后进入后续 race 测试|
|原版 `go test -race -count=1 ./...`，显式隔离 PG16|失败：告警投递函数缺失；跨库备份测试首次清理数据库失败|
|原版两项失败测试单独复跑|跨库备份通过（23.11 秒）；告警投递仍报 SQLSTATE 42883|
|`go build -tags "nodemo notelemetry" -o /tmp/siteward-review-lean ./cmd/server`|单独执行通过；首轮串行命令在 race 失败后未进入构建|
|前端 lint、`npx tsc --noEmit`、`npm test`、build|全部通过：27 文件、60 测试；既有 act 环境警告仍存在|
|5 个 overlay 行为复现测试|均按正确行为断言失败，分别对应 R-01 至 R-05；使用真实当前函数与隔离 PG16|
|投递测试迁移对照|补迁移的临时测试副本通过，原文件保持不变|

跨库备份首次报 `could not remove backup fixture database`，单独复跑通过。原测试未输出底层错误；本轮无法确认原因，作为间歇性清理问题保留，不计为已定位的业务恢复缺陷。首次清理失败可能留下临时测试数据库，不将单独复跑通过视为其已解决。

## 复查资料与下一步

复现文件位于本机 scratch：

`/Users/wq/Library/Application Support/Kettu/scratch/scratch-2026-12-23-463e76/verification/review-20261228/`

- `api_probe_test.go`、`store_probe_test.go`、`overlay.json`：R-01 至 R-05。
- `event_fixture_probe_test.go`、`event-overlay.json`：R-06 迁移对照。
- `backend-regression.log`、`backend-failures.log`、`frontend-regression.log`、`event-migration-control.log`：本轮回归记录。
- `diagnostic-overlay.json` 与 `backup_fixture_diagnostic_test.go` 是未运行的清理诊断副本，不构成已验证结果。

复现命令：

```sh
cd /Users/wq/Desktop/dev/dcim/backend
export TEST_PG_DSN='postgres://siteward_test@127.0.0.1:55439/siteward_repair_test?sslmode=disable'
export TEST_PG_DISPOSABLE=true
export TEST_PG_MARKER=siteward-repair-fixture-20261227
export REQUIRE_LIVE_PG=true
go test -race -count=1 -timeout=60s -overlay '/Users/wq/Library/Application Support/Kettu/scratch/scratch-2026-12-23-463e76/verification/review-20261228/overlay.json' ./internal/api ./internal/store -run '^TestReview' -v
```

以上是已知合成测试库配置，不是业务凭据。执行前需启动交接指定的隔离容器。下一步按 R-01、R-02 优先修复，再处理版本与审批契约、测试迁移，并复跑仓库要求的验证。发布、真实设备、生产库升级和外部集成验收仍不属于本轮结果。
