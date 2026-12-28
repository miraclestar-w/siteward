# 附件与飞检计划分层解耦

后续安全与一致性变更见 [六项审查发现修复](SIX_FINDINGS_FIXES.md)；本文记录原分层阶段的行为。

本轮将附件上传/下载、飞检计划生成/列表的 4 个接口接入独立服务，拆出本地文件存储接口与领域抽样策略。不新增依赖或数据库迁移，前端保持原样。

## 依赖与职责

```mermaid
flowchart TD
  HTTP[附件与飞检计划 HTTP adapters] --> Attachment[AttachmentService<br/>类型 / 实体归属 / 范围 / 元数据协调]
  HTTP --> Plan[InspectionPlanService<br/>参数默认 / 月份 / 范围 / 保存编排]
  Attachment --> AR[AttachmentRepository]
  Attachment --> Files[AttachmentFiles 接口]
  Local[filestore.Attachments<br/>限量写入 / 文件清理 / 打开读取] -. 实现 .-> Files
  PG[PGStore SQL / 事务 / 元数据] -. 实现 .-> AR
  PG -. 实现 .-> PR[InspectionPlanRepository]
  Plan --> PR
  Plan --> Policy[domain.BuildInspectionPlan<br/>必检优先 / 固定种子随机抽样]
  Legacy[PGStore.GenerateInspectionPlan 兼容入口] --> Policy
```

- **AttachmentService**：文件类型白名单、元数据归属、供应商与职场权限；保存文件后插入元数据，元数据失败则删除已保存文件；授权完成后才打开下载流。
- **filestore.Attachments**：目录准备、随机文件名、排他创建、10 MiB 写入上限、真实字节数校验、关闭与失败清理；仅返回读取流和修改时间，不把本地路径传给 HTTP handler。
- **InspectionPlanService**：覆盖率默认 40%、缺省种子、上海业务月份、范围与数据读取编排、事务保存。
- **domain.BuildInspectionPlan**：原必检优先级、候选池描述、目标数量及固定种子随机抽样；无存储依赖。
- **PGStore.SaveInspectionPlan**：原计划头与条目的一致性事务；兼容 GenerateInspectionPlan 仍调用同一领域策略与保存方法。

服务只依赖 domain 与标准库；本地文件适配器只依赖 domain 与标准库。API 构造时注入 PGStore 与可替换的文件存储。附件和计划 handler 禁止直接访问 PGStore 或操作磁盘。

## 行为与边界

1. 保留图片/PDF 扩展名与真实文件头校验、10 MiB 文件上限、上传响应 URL，以及整改附件的实际职场/供应商派生。
2. 补强飞检绑定：`entity_type=inspection` 时，从真实检查单派生职场并校验权限，客户端的 location_id 不能替代检查单实际归属；供应商不能向飞检单上传整改证据。
3. 元数据插入失败会删除已写文件；复制失败、大小不符或超限会清理部分文件。文件排他创建为 0600，目录为 0750。随机数失败不继续创建文件；multipart 临时文件在请求结束清理。
4. 下载保留供应商、职场和未绑定附件的所有者校验；空供应商身份不能匹配他方附件的空 vendor_id。设备 Profile 图片继续作为认证后的共享目录资产。
5. 通过 `http.ServeContent` 提供下载流，保持字节范围请求；证据附件仍是 private/no-store 下载，Profile 图片仍为 private/max-age=3600 内联显示，保留 CSP 与 nosniff。
6. 飞检计划保留逾期/严重风险 → 改造 → 故障 → 缺少双专线的必检优先级；必检数量超过目标覆盖时仍全部入选，剩余名额按既有 Go 随机算法和固定种子抽样。
7. 计划的风险权重、候选池、创建者与条目结构保持原样；原列表范围过滤和事务 SQL 保留。无范围策略的服务调用被拒绝。

## 验证范围

- 本地文件与服务测试：元数据失败清理、大小不符/超限无残留、下载字节一致、越权不打开文件、实际实体归属覆盖伪造职场、供应商隔离。
- HTTP 测试：multipart 上传与原响应 URL、PDF Range 206、跨职场 403、Profile 共享图片缓存与内联头。
- 领域/服务测试：四类必检优先级、必检超目标、随机候选、固定种子重复性、上海月份边界、默认参数和读取失败不保存。
- PG16 实库测试：附件元数据与整改证据实际关联、文件回读；受范围约束的计划生成和列表回读；第二条计划项外键失败时，计划头和前一条项目整体回滚。
- 与本轮工作区快照比较：必检/随机抽样算法与计划事务实现完全一致。

剩余门禁比对、治理设置和 NetBox 导入仍在 `governance_operations_handlers.go`，未计入本轮已完成的服务迁移。附件内部失败统一由 HTTP 内部错误处理返回，缺失文件通过附件服务返回 404。

## 该模块分层时的验证结果

- `go vet ./...`、新建隔离 PG16 的 `go test -race -count=1 ./...`：通过，包含新增文件/元数据协调、整改证据关联与飞检计划事务回滚用例。部分既有依赖种子数据的测试仍按原条件决定是否跳过。
- `go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server` 与 `go build -o /tmp/siteward-full ./cmd/server`：通过。
- 新空 PG16 的 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`，随后 `MODE=offline FRESH=false node scripts/e2e_smoke.mjs`：通过，覆盖治理闭环、照片解码/水印/上传/读取、断网冷重载与草稿回传；浏览器无未捕获异常或控制台错误。
- `git diff --check`、分层检查、原抽样策略及计划事务快照对比：通过。

本轮使用新建临时环境与合成数据，已清理测试容器、API 和预览进程。前端源文件未变更，本轮未重复前端单元检查。
