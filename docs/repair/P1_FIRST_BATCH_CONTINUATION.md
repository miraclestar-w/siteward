# SiteWard 首批修复续验｜P1-01 至 P1-06

本次完成首批遗留门禁的修复和独立补验。**冻结候选的 Go 全包 race、前端回归与完整浏览器回归通过；默认 Make 单机/HA 启动也实测通过。** 这不代表正在被其他会话修改的整个工作区、全部 80 项或生产部署已经放行。

## 基线与本次修改

HEAD 仍为 `18b92ca36c52158610504cfea3d90eedf5b556ae`，补丁未提交、未发布。原首批工作流已完成，本次接续其报告中未通过的验证项，没有重复启动工作流。

本次业务仓库修改为 `scripts/e2e_smoke.mjs` 的浏览器启动与等待逻辑：

- 使用动态调试端口，从本次 Chrome 进程的 stderr 发现其 CDP 地址，避免固定 19222 被其他实例占用或串接。
- macOS 启动增加 `--password-store=basic`、`--use-mock-keychain`，解决临时 HOME 下导航挂起。
- CDP 连接、命令和端点查询设置超时，连接断开时拒绝未完成命令，失败时关闭本次 WebSocket。

事件投递测试的完整迁移补充在接手时已存在于 `backend/internal/store/event_delivery_test.go`；本次保留并复验，不重复修改。恢复专项继续只使用 001–019，未放宽历史版本验收条件。

## 根因与实际失败记录

原独立复验的 Go 失败为投递夹具只运行 019，而 `ingest_site_event` 在 020 创建。本次冻结源码已有补迁移，全包中该用例 PASS。

最小 Chrome/HTTP 对照：普通 HOME 下导航通过；使用临时 HOME 后，相同最小页面 `Page.navigate timeout`；临时 HOME 加 macOS 测试钥匙串参数后导航及 title 断言通过。另查到固定 19222 曾被其他 Chrome 实例占用，动态端口解决这项独立风险。

第一次补验仅采用动态端口，完整浏览器仍失败：`[E2E] FAILED: CDP command timeout: Page.navigate`，退出 1；保留在 `browser-first-failure.log`。随后按上述对照加入 macOS 参数，在另一全新生产标记 PG16 库重跑，完整脚本退出 0。没有跳过 UI 阶段，也没有延长外层超时冒充通过。

夹具初次创建期间碰到 PG 初始化服务切换，comment 命令报 `the database system is shutting down`；待服务就绪后重新外部标记成功。第一次启动检查命令早于 harness 文件生成，未运行测试；重新准备完成后才取得下列正式结果。两次准备失败不计为通过。

## 真实验证

验证在排除真实 env/运行数据的冻结源码中执行，数据库为新建、外部预置可丢弃标记的 PostgreSQL **16.16**，连接只使用 TEST_PG_DSN，无业务 DSN 回退。浏览器使用独立 production 标记数据库。

| 验证 | 结果 |
|---|---|
| 旧角色升级、用途拒错、异库 JSON/ZIP 恢复专项 | 全部通过，专项退出 0；恢复仍为两个不同数据库及 001–019 schema |
| `go vet ./...` | 退出 0 |
| `go test -race -count=1 -p 1 -v ./...` | 退出 0；122 PASS、0 FAIL、0 SKIP，store 37.574s；事件投递、调度器和 Profile 实库用例实际执行 |
| `go build -tags 'nodemo notelemetry' ... ./cmd/server` | 退出 0；浏览器实际使用本候选精简二进制 |
| 前端 lint、typecheck、npm test、生产 build | 全部退出 0；27 文件、61 测试通过；保留既有 act 警告 |
| `MODE=browser node scripts/e2e_smoke.mjs` | 退出 0；API/权限/证据 ZIP、真实登录、4 个总览图表、快捷导航、设置页、公开快照通过；异常和控制台错误均为零 |
| Kettu `browser_navigate` | 本次真实 Web 入口 HTTP 200，登录表单渲染；只计页面冒烟，完整 UI 通过依据为上面的脚本 |
| 实际 `make up-single` → `make down` → `make up-ha` | 默认宿主端口实测通过；单机、A/B/LB healthz/readyz 就绪，两个 node_id 不同 |
| 同主机 HA 附件与节点重建 | 双向上传、A/B/LB 长度/MIME/SHA-256/逐字节核对、401/403、各节点重建后原 ID 和归档月报读回全部通过 |
| Node 语法、`git diff --check` | 退出 0 |

Make 补验使用原 Makefile 和冻结 Compose 文件，独立随机项目、合成 env，不改默认端口。由于本机缺 `docker compose` 插件，harness 的临时 docker 适配器把 compose 子命令交给 OrbStack 独立 Compose，并注入项目名、合成 env 和禁模拟配置。原 Make 目标及服务/profile/端口路径实际执行；不宣称已修复或安装用户的 CLI 插件。Nginx 检查、实际共卷和非 root 用户断言通过。

## 六项状态与放行边界

| 编号 | 本地状态 | 仍需对应环境的事项 |
|---|---|---|
| P1-01 | 环境/用途/卷隔离既有实证保留；生产旧卷边界未关闭 | 旧生产卷归属确认、完整迁移与切回，不以合成库测试替代 |
| P1-02 | 本地安全守卫及强制实库回归通过 | 远程 CI 未执行 |
| P1-03 | PG16 旧角色升级及回滚专项通过 | 业务账号角色/归属由管理员审核，生产升级未执行 |
| P1-04 | 不同库、历史 019 schema 恢复及拒写/回滚通过 | 不补造旧 v2 包缺失数据，不宣称任意备份全库无损 |
| P1-05 | 默认 Make 路径补验通过，本地关闭 | 本机 CLI 适配条件如上，远程部署未执行 |
| P1-06 | 同主机 HA 附件及重建通过 | 跨主机共享存储和旧生产附件汇集未实测 |

本轮候选共有 478 个源码文件。运行期间其他会话继续修改仓库，末次对照有 20 个文件发生变化，清单为 `concurrent-source-changes.json`。这些改动全部保留；本报告的全包通过限定于记录的冻结候选，不能外推为最新全树已通过。最终发布应对最终合并快照运行统一门禁。

## 证据与清理

证据根目录：`/Users/wq/Library/Application Support/Kettu/scratch/scratch-2026-12-23-463e76/continuation`。

- `source-hashes.json`：候选各文件 SHA-256；清单自身 SHA-256：`9ce0e9eb8f811f424735de046b9bdb77974778448fc205e9bc97abe48d4fcd3e`。
- `go-results.json`、`go-targeted.log`、`go-full.log`、`go-vet.log`、`go-build.log`。
- `frontend-results.json`、`frontend-test.log`、`frontend-build.log`。
- `chrome_probe.mjs`：最小环境对照；`browser-first-failure.log`、`browser-e2e.log`、`browser-result.json`。
- `make-ha.log`，harness 为 `src/scripts/verifyha_make_default.mjs`。
- `cleanup.json`、`concurrent-source-changes.json`。

浏览器 API/Web/Chrome 和新建浏览器数据库已清理；默认 Make 验收脚本报告仅本次 project 已清理；专用 PG 容器经 fixture 标签核对后连同其匿名卷移除。保留其他会话的容器、数据库和源码改动。临时检查标签页已关闭。

没有读取真实部署 env、连接业务数据库、提交、推送或发布。本次新增修复及报告可审阅；不触碰其他会话的 HANDOFF.md。
