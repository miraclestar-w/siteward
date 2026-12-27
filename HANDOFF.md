# SiteWard 当前进度与交接

## 1. 当前总目标与验收标准

2026-12-28 追加任务：用户要求修复补充审阅的 6 项问题并重跑完整回归，现已完成。当前真实结果与文件清单见 `docs/repair/SIX_FIXES_VERIFICATION.md`；修复前证据保留在 `docs/repair/POST_FIX_REVIEW.md`。前序基础改动与六项修复按两个独立提交保存，未发布；提交前固定快照的完整复验已通过，详见 `docs/repair/SIX_FIXES_VERIFICATION.md`。

目标为处置基线 `18b92ca36c52158610504cfea3d90eedf5b556ae` 的80项发现，并完成可运行的Go、前端、PG16、浏览器、离线、跨库恢复与HA回归。原只读审查已结束，后续用户要求“全部修复”；当前有80项代码处置和验收记录。外部/生产环境验收边界详见 `docs/repair/FINAL_FIX_REPORT.md`，不把这些未运行项当作生产放行结论。

仓库 `/Users/wq/Desktop/dev/dcim`，master，HEAD未变；补丁按前序基础与六项修复两个提交保存，未发布。Kettu的会话cwd是scratch而非仓库。不要再向已经结束的只读workflow报告Done。

## 2. 已完成改动清单

追加修复：`backend/internal/api/governance_workflow_handlers.go` 修复键碰撞与审批404/409；`backend/internal/store/governance_workflow_pg.go` 实现照片事务合并/显式删除、同编号版本事务锁与审批状态守卫；`backend/internal/domain/governance.go`、`frontend/src/api/client.ts` 声明删除字段；`frontend/src/features/inspection/offlineInspectStore.ts` 只发送新增照片，原app路径保留兼容导出。新增 `backend/internal/api/checklist_regression_test.go`、`backend/internal/store/governance_workflow_regression_test.go` 和前端旧快照回归。投递测试补完整迁移；备份清理失败增加原始错误诊断。指南及六项核销记录已更新。

完整80项对应的主要文件/行号、处置和验证位于 `docs/repair/FINAL_FIX_REPORT.md`，同内容已更新 `docs/repair/FIX_STATUS.md`；原始证据保留在 `docs/repair/BASELINE_AUDIT.md`。

新增/重点文件：

- `backend/internal/store/backup_v3.go`、`backup_cross_database_test.go`：依赖与文件完整恢复、跨库ID映射、回滚。
- `backend/internal/notify/`、`cmd/server/simulation*.go`、`store/event_delivery_test.go`：通用通知独立、投递有效性与租约、精简真实裁剪。
- `backend/migrations/020_delivery_and_ha.sql`、`021_rack_placement_guard.sql`：事件归并/维护窗/投递租约、统一上架校验。
- `backend/internal/store/{room_layout,room_layout_test,rack_placement_test,bootstrap_concurrent_test}.go`：原子布局、四实体属性删除、双面并集/并发上架、并发首管。
- `backend/internal/api/{room_layout_handlers,auth,server,ws,openapi}.go`：布局API、共享吊销读取/注销水位、共享票据、锁外广播、契约。
- `frontend/src/app/offlineAccess.ts`、`offlineInspectStore.ts`、`App.tsx`、`InspectionsPage.tsx`：账号/归属指纹/单号/时间限制、查询缓存隔离和所有输入先入队、预缓存、冷重载与回传。
- `frontend/src/components/ui/EntityAttrsEditor.tsx`、`ModalShell.tsx`、`lib/configDiff.ts`、机房/设备/台账页面：属性在线编辑、缺测、表单基线、键盘、差异与角色动作。
- `backend/internal/profile/{loader,resolve}.go`、poller、99份目录YAML：声明式继承与歧义检测、无厂商硬编码标准兜底、Counter64、SNMP/Modbus序列名与枚举。
- `scripts/{e2e_smoke,ha_smoke}.mjs`、`deploy/verify-fly-inspection.sh`、`verify-ha.sh`、Compose/SSH覆盖、CI、指南：隔离验证、完整留证、HA与实际能力说明。

## 3. 已运行验证与真实结果

最新追加验证：实际 `go vet ./...`、显式marker测试库 `go test -race -count=1 ./...`（最新40.99秒）、默认/精简构建全部通过；前端lint/typecheck/27文件61测试/build通过。三个全新PG16数据库完成 browser、offline、integrity 回归，含照片冷重载回传与证据包6个文件SHA-256校验。Kettu浏览器检查登录、飞检列表、明细和归档锁定。包装器HOME导致的Chrome超时已通过最小对照定位并修正；未将失败尝试记为通过。跨库备份清理超时在模块拆分后复验中再次出现，恢复断言通过；清理等待已改60秒并用IF EXISTS，当前完整回归通过，保留失败日志。所有本轮E2E夹具已清理，原测试容器停止。模块拆分后的当前工作区已完整复验，292文件源码清单未变化。

- 实际 `go vet ./...`、显式一次性PG16的 `go test -race -count=1 ./...`、默认及 `nodemo notelemetry` 构建通过。精简依赖计划中simulator/mocktarget为0。
- 前端 `npm run lint && npx tsc --noEmit && npm test && npm run build` 通过；27文件、60测试。既有act提示未作为失败，未逐一清理所有警告。
- Fresh PG16 + `MODE=browser`、`MODE=offline` 与 `MODE=integrity` 通过；证据包6个文件SHA-256通过；冷重载/草稿/重新认证回传通过。
- 两个真实控制面：跨节点附件字节和WS票据升级通过，独立离线事件+新主任期约7.5秒出现。首次暴露并发首管唯一键竞态，已事务锁修复并加并发测试。
- 不同数据库的v3恢复、缺文件/外键回滚、承重/Wiki/计划/关联/附件验证通过。旧v2缺失的数据不能补造。
- 实际Telegraf 1.36.4、network=none、合成输入验证：UPS值5→2，规范序列/标签及uint64正值输出。
- 99份目录与Compose/CI YAML、JSON、shell/Node语法、相对链接、diff/格式检查通过。
- 未运行：业务库/生产卷和旧分区升级、Compose/Nginx/1panel完整容器链、真实VM/NATS/设备/SSH/S3/SSO/PowerShell、远程CI、移动设备水印/辅助技术/压力场景。

精简与默认二进制在 `/tmp/siteward-lean`、`/tmp/siteward-full`，前端dist是忽略的构建产物。验证期间只使用任务创建的容器/数据库和合成凭据；结束停止这些进程，保留 `siteward-repair-pg-20261227` 的隔离数据以便复查。

## 4. 未完成事项与下一步第一条指令

六项修复和本机完整回归已完成。后续先核对 `docs/repair/SIX_FIXES_VERIFICATION.md` 与当前diff；用户要求时再提交补丁，或开展原报告列出的外部验收。

如果继续验收，第一条可执行命令：

```sh
cd /Users/wq/Desktop/dev/dcim && git diff --check
```

接着完整读最终报告，核对现有diff。按用户实际资源安排报告列出的外部验收，或在用户要求时提交当前补丁。不要重复实现已完成的补丁，不要将未验证的生产项标成通过。

复验实库时可以 `docker start siteward-repair-pg-20261227`，在backend设置：`TEST_PG_DSN='postgres://siteward_test@127.0.0.1:55439/siteward_repair_test?sslmode=disable' TEST_PG_DISPOSABLE=true TEST_PG_MARKER=siteward-repair-fixture-20261227 REQUIRE_LIVE_PG=true`。数据库comment必须匹配。不要把PG_DSN/业务库作为回退。

## 5. 关键约束与已排雷结论

照片PATCH的 `photo_urls` 现在表示追加去重，空数组不清空证据；删除使用 `remove_photo_urls`，同一请求删除优先。离线端只发送新增URL。审批只允许draft，未知ID为404、非草稿为409。同编号派生在一个事务内按code加锁。复用历史备份夹具的投递测试须追加020/021迁移。运行Chrome测试时继承系统环境并使用独立profile，不重写HOME。

先读仓库AGENTS.md与ARCHITECTURE.md。厂商差异仍在YAML；设备配置只读；四坐标与attrs保留；不读取真实.env、不输出真实凭据、不连接业务库或真实设备。旧角色转换需显式确认并保留记录，不凭空升权。

开发/预览层已对坏编码链接返回友好400，客户端也提供安全返回。

原生采集支持SNMP，边缘编译支持SNMP/Modbus；asset-only不猜硬件规格，其他协议明确未支持，需要外部适配器。外部同步未配置时禁用/501。备份有32MiB附件和64MiB载荷上限，超限失败。认证共享状态每请求读取保证吊销，注意实际生产负载验收。

Docker daemon可用，compose插件不可用；使用原生进程做HA验证，自动飞检脚本自建/自清临时环境。没有派发Agent、发布、推送或声称已禁用客户端自动压缩。free.pirten.com的适用前提未确认，不应读取凭据辨认站点或切换模型。
