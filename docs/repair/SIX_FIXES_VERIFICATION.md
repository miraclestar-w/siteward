# 六项修复与完整回归记录

2026-12-28；基线 HEAD `18b92ca`，前序基础改动与六项修复按两个独立提交保存，未发布。修复前的触发条件与失败证据保留在 `POST_FIX_REVIEW.md`。

## 六项处置

|编号|修复|主要文件|验收|
|---|---|---|---|
|R-01|生成重复检查项键时递增独立后缀，保证终止|`backend/internal/api/governance_workflow_handlers.go`|重复键子进程测试通过|
|R-02|在同一事务内锁定检查项，合并去重照片；显式删除优先；离线端只发送新增照片|`backend/internal/store/governance_workflow_pg.go`、`backend/internal/domain/governance.go`、`frontend/src/features/inspection/offlineInspectStore.ts`、`frontend/src/api/client.ts`|两个客户端共享旧快照的照片均保留，去重、空追加、显式删除及不存在检查项验证通过；前端旧快照测试通过|
|R-03|按模板 code 取得事务级 advisory lock，分配版本与插入同事务提交|`backend/internal/store/governance_workflow_pg.go`|4 个并发请求全部成功，生成连续不同版本|
|R-04|审批 UPDATE 限定 draft，拒绝迟到审批|`backend/internal/store/governance_workflow_pg.go`、`backend/internal/api/governance_workflow_handlers.go`|归档状态和原审批人保留，HTTP 409|
|R-05|检查审批影响行数，区分不存在与非草稿|同上|不存在 ID 返回存储层明确错误、HTTP 404|
|R-06|投递夹具追加完整迁移，保留历史备份夹具|`backend/internal/store/event_delivery_test.go`|原投递测试通过，完整实库 race 回归通过|

新增后端测试：`backend/internal/api/checklist_regression_test.go`、`backend/internal/store/governance_workflow_regression_test.go`。前端追加 `offlineInspectStore.test.ts` 回归。飞检指南记录照片追加/删除契约与审批状态码。

备份清理错误已定位为10秒等待超时，恢复断言通过。清理等待调整为60秒，使用 `DROP DATABASE IF EXISTS ... WITH (FORCE)`，保留底层错误诊断。当前完整回归通过；没有将一次通过表述为所有环境中的清理时延都已排除。

## 实际完整回归

- 后端 `go vet ./...`：通过。
- 后端 `go test -race -count=1 ./...`：通过（40.99 秒，当前模块拆分后的代码），显式可丢弃 PG16，`REQUIRE_LIVE_PG=true`。
- 默认构建、`go build -tags "nodemo notelemetry"`：通过。
- 前端 `npm run lint`、`npx tsc --noEmit`、`npm test`、`npm run build`：通过；27 文件、61 测试。既有 act 环境警告仍存在。
- 六项专项 Go 回归：全部通过。
- 全新 PG16 数据库 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`：通过；完整治理/API/真实 Chrome 页面与键盘回归，无未捕获异常和非预期 console 错误。
- 独立全新数据库先运行 `MODE=api FRESH=true` 建立真实闭环夹具，再运行 `MODE=offline FRESH=false`：通过；PNG 解码、JPEG 水印、本地照片队列、附件读回、断网冷重载、草稿持久化与重新认证回传。
- 另一全新数据库先运行同样的 API 夹具，再运行 `MODE=integrity FRESH=false`：通过；证据包 6 个文件的 SHA-256 校验。
- `git diff --check`：通过。

## 验证隔离与记录

只使用交接指定的带 marker 测试库，以及每个 E2E 模式新建的 PG16 数据库。全新库标记为生产用途，仅为验证生产启动与空库行为；没有连接生产业务库。API、上传目录、浏览器 profile 和凭据均为临时夹具。

日志与逐命令退出码位于本轮 scratch 的 `verification/review-20261228/`。`backend-fixed-results.json`、`frontend-fixed-results.json` 记录真实命令、退出码和耗时。

无头浏览器首次卡在页面/CDP 初始化，已中断并清理夹具；第二次返回 Page.navigate 超时。这两次未计为通过。最小 HTTP 页面对照确认：包装器重写 HOME 时导航超时并出现 macOS CVDisplayLink 错误，继承原环境时页面正常。修正本轮 scratch 包装器后，浏览器、离线和证据包全部通过。首次和隔离 HOME 失败日志单独保留，未通过的尝试不覆盖最终成功结果。Kettu 浏览器实际登录、飞检列表、明细和归档锁定已检查；登录前 `/auth/me` 的 401 是预期响应。

本轮未进行发布、远程 CI、真实设备或外部集成验证。所有六项修复和本机完整回归已完成，最终292文件源码清单与验收时一致。

所有本轮 E2E API/Web/Chrome 进程和新建数据库均已清理；交接指定的测试容器恢复停止状态。未对旧测试残留作批量删除。六项修复与要求的本机完整回归已完成；外部环境验收维持原边界。

最终核对发现同一工作区有并行模块拆分：离线实现已迁移到 `frontend/src/features/inspection/offlineInspectStore.ts`，原路径保留兼容导出。本次照片修复已确认保留在新实现中；当前后端vet/race/默认与精简构建、前端lint/typecheck/61测试/build已全部复验通过，最终 browser、offline、integrity 回归全部通过。源码内容清单覆盖292个文件，复验期间没有变化。

## Git 提交前的固定快照复验

经用户确认，前序基础改动与六项修复分为两个提交。基础提交包含237个变更文件；六项修复提交包含14个变更文件。后者的提交内容只在已具备必要迁移、告警租约与测试夹具的基础之上添加六项行为修复、测试及记录。

提交前对准确的最终快照复验：后端vet、全包race（67.84秒）与默认/精简构建通过；前端lint、typecheck、61项测试、build通过；全新PG16的browser、offline和integrity全部通过，证据包6个文件SHA-256校验通过。日志与逐命令退出码位于本轮scratch的 `verification/git-six-fixes/`。基础快照另已通过vet和精简构建。

提交检查修正了一个新文件末尾多余的空行。提交以捕获的文件快照为边界，捕获之后的工作区改动单独保留。
