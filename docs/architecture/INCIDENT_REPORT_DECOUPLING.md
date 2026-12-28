# 故障复盘与月报分层解耦

后续安全与一致性变更见 [六项审查发现修复](SIX_FINDINGS_FIXES.md)；本文记录原分层阶段的行为。

本轮将故障复盘、外部故障导入、月报与证据包的 7 个接口接入两个 service，并将格式渲染移入独立 `report` 包。保留原路由、角色/范围入口、关联字段、月度统计口径和导出格式，不新增依赖或数据库迁移。

## 依赖关系

```mermaid
flowchart TD
  HTTP[故障与报表 HTTP adapters] --> Incident[IncidentService]
  HTTP --> Monthly[MonthlyReportService]
  Incident --> IR[IncidentRepository]
  Monthly --> MR[MonthlyReportRepository]
  Monthly --> Renderer[MonthlyReportRenderer 接口]
  PG[PGStore SQL / 关联读取 / 月度筛选 / 快照持久化] -. 实现 .-> IR
  PG -. 实现 .-> MR
  Report[report Markdown / 打印HTML / CSV / ZIP] -. 实现 .-> Renderer
  Incident --> Changed[WorkflowChanged]
  Monthly --> Changed
  Wiki[既有Wiki异步集成] -. 实现 .-> Changed
  Compat[PGStore兼容月报入口] --> Report
```

- **IncidentService**：手工创建的创建者归属和成功后的 Wiki 动作；外部输入的职场编码解析、范围校验、默认级别/分类与来源前缀。
- **MonthlyReportService**：取得月报数据、设置范围标识、渲染 Markdown、归档编排、归档成功后的 Wiki 动作、证据包生成及成功导出审计。
- **report**：原有 Markdown 与自包含 A4 打印 HTML；带 UTF-8 BOM 与公式防护的 CSV；六个业务文件及 SHA-256 清单组成的 ZIP。
- **PGStore**：故障字段关联与持久化、月度半开时间窗、逾期查询、快照版本分配和保存。月报数据收集/筛选仍保留在存储层，本轮未扩大事务边界。

service 只依赖标准库和 domain；report 只依赖标准库和 domain。API 构造时注入 PGStore、report.Renderer 与既有 Wiki 回调。存储兼容 `BuildMonthlyReport` / `ArchiveMonthlyReport` / 渲染函数仍供报表、Wiki 等存量调用使用，渲染没有两套实现。

## 保留的接口行为

1. 手工故障创建仍在写入前校验职场范围；创建者由当前账号覆盖，持久化失败不触发 Wiki 动作。
2. 外部故障的显式 location_id 优先于 location_code；未知编码仍返回 400，越权仍返回 403。级别缺省 p3、分类缺省 circuit_outage、来源前缀及外部导入不触发手工录入 Wiki 动作均保持原样。
3. 供应商列表查询继续使用身份绑定的 vendor_id，用户查询参数不能覆盖它。
4. 月报 JSON、Markdown 下载和 PDF/print 对应的打印 HTML保持原格式、文件名和 autoprint 行为；月度时间窗与原有数据加载实现一致。
5. 归档保留原版本分配与持久化 SQL；成功保存后才触发后续动作。范围标识及 admin/reviewer 查看快照列表的既有行为保持原样。
6. 证据包仍含 report.json、report.md、report-print.html、inspections.csv、rectifications.csv、incidents.csv 与 MANIFEST.sha256。格式渲染失败不写成功导出审计。
7. ZIP 下载保留 application/zip、private/no-store、sandbox CSP 与 nosniff。共享 CSV 单元格防护移入 domain，其他 CSV 导出通过兼容函数使用同一算法。

附件上传/下载、门禁比对、飞检计划、治理设置和 NetBox 导入原样移至 `governance_operations_handlers.go`，本轮未将它们计作已解耦服务。

## 验证范围

- 服务测试：外部输入默认值、编码优先级、范围拒绝、创建者覆盖、失败不触发后续动作；月报范围、渲染、归档与导出审计。
- HTTP 测试：跨职场故障拒绝、外部导入 400/403/201、供应商身份过滤；月报格式、范围传递、ZIP 响应头与快照列表范围。
- report 测试：实际解包并核对六个文件的 SHA-256 与字节长度；CSV 公式防护/BOM，打印 HTML转义。
- 新增实库测试：故障落库、当月/上月筛选、月报归档与回读、证据 ZIP 生成和导出审计落库。
- 快照对比：打印 HTML与 Markdown 算法、月报数据加载实现、附件与飞检计划 handler 与本轮开始的工作区一致。
- 分层测试：故障、外部导入、月报、证据包 handler 禁止直接访问 PGStore 或执行 Wiki 同步；report 与 service 保持依赖方向。

## 该模块分层时的验证结果

- `go vet ./...`、新建隔离 PG16 的 `go test -race -count=1 ./...`：通过，包含新增故障→月报→归档→证据审计实库用例。部分既有依赖种子数据的测试仍按原条件决定是否跳过。
- `go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server` 与 `go build -o /tmp/siteward-full ./cmd/server`：通过。
- 新空 PG16 的 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`，随后 `MODE=offline FRESH=false node scripts/e2e_smoke.mjs`：通过，覆盖治理闭环、月报打印、证据清单校验、公开快照、导航与离线照片/草稿回传。
- `git diff --check`、分层检查、渲染与数据加载快照对比：通过。

本轮使用新建临时环境和合成数据，已清理测试容器、API 与预览进程。前端源文件未变更，本轮未重复前端单元检查。
