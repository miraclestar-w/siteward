# 门禁比对、治理设置与 NetBox 导入解耦

后续安全与一致性变更见 [六项审查发现修复](SIX_FINDINGS_FIXES.md)；本文记录原分层阶段的行为。

本轮将剩余治理操作的 4 个接口接入服务：门禁比对、风险权重读取/保存、NetBox 型号导入。保持路由、角色要求、匹配算法、设置写入语义与导入响应，不新增依赖或数据库迁移。

## 分层结构

```mermaid
flowchart TD
  HTTP[governance_operations_handlers] --> Operations[GovernanceOperationsService]
  HTTP --> Import[NetBoxImportService]
  Operations --> Matching[domain.RunAccessAudit]
  Operations --> OR[GovernanceOperationsRepository]
  Import --> Converter[NetBoxProfileConverter 接口]
  Import --> IR[ImportedProfileRepository]
  Profile[profile.NetBoxConverter] -. 实现 .-> Converter
  PG[PGStore 门禁记录 / 设置 / 型号持久化] -. 实现 .-> OR
  PG -. 实现 .-> IR
```

- **门禁比对**：service 负责文本行解析、调用领域匹配、保存比对记录；domain 负责原有员工 ID 优先、姓名/token 回退、大小写归一化与计数。HTTP 继续在比对前校验指定职场范围。
- **治理设置**：service 提供读取/保存网关，PGStore 保持默认值读取和完整权重覆盖写入。未添加负值校验、默认值合并或额外业务规则。
- **NetBox 导入**：service 区分转换、只读预览与持久化；转换器接口由现有 profile 适配器实现。预览不调用存储；持久化使用原 UpsertImportedProfile 的创建/更新、校验、冲突与审计行为。
- **共享冲突契约**：ProfileUConflict 与 ProfileConflictError 放入 domain，store 保留类型别名，其他接口及调用者仍识别同一错误类型。

service 只依赖 domain 与标准库。HTTP handler 不再直接导入 store/profile、访问 PGStore 或执行转换；构造入口注入具体仓储和转换器。门禁匹配的 store 兼容入口调用同一 domain 算法，没有两套实现。

## 保持的行为

1. 门禁比对指定职场越权仍为 403，不写比对记录；员工 ID、姓名回退、空行、计数和原中文结果字段保持原样。
2. 比对记录仍沿用原有 best-effort 保存方法，其失败没有新增加的 HTTP 错误语义。
3. 设置读取保留 `risk_weights` 响应，保存保留 `status=saved`。无效 JSON仍返回 400；存储失败使用原内部错误处理。角色限制仍由现有路由负责。
4. NetBox 缺少 YAML 或转换失败仍为 400；预览为 200 且响应不增加 created 字段；新建为 201、更新为 200，保留 slug/profile/yaml/created。
5. 持久化型号冲突仍为 409，保留 error/conflicts 结构；转换错误和持久化冲突区分处理，避免适配器错误被误判成数据库冲突。
6. 更新已有型号不自动补写设备端口，仍由既有显式端口同步接口负责；本轮未扩大导入副作用。

## 验证范围

- service/HTTP 测试：门禁匹配记录与职场范围、权重覆盖/读取/存储失败、NetBox 预览零写入、创建/更新状态、409 冲突结构和转换阶段错误。
- 实库测试：门禁记录落库；设置读写回读及写入者；真实 NetBox 转换预览零记录、创建/更新同一型号；更新后端口保持原数量，显式同步后新增端口回读。
- 现有角色矩阵继续覆盖治理设置与 NetBox 导入的管理员限制。
- 与本轮工作区快照对比：门禁匹配算法和 NetBox 持久化方法不变；分层检查禁止这些 handler 引用具体存储。

## 该模块分层时的验证结果

- `go vet ./...`、新建隔离 PG16 的 `go test -race -count=1 ./...`：通过，包含门禁记录、设置回读和 NetBox 创建/更新/显式端口同步实库用例。部分既有依赖种子数据的测试仍按原条件决定是否跳过。
- `go build -tags 'nodemo notelemetry' -o /tmp/siteward-lean ./cmd/server` 与 `go build -o /tmp/siteward-full ./cmd/server`：通过。
- 新空 PG16 的 `MODE=browser FRESH=true node scripts/e2e_smoke.mjs`，随后 `MODE=offline FRESH=false node scripts/e2e_smoke.mjs`：通过，覆盖型号库/NetBox 生命周期、系统设置、治理闭环、公开快照与离线照片/草稿回传；浏览器无未捕获异常或控制台错误。
- `git diff --check`、分层检查、匹配算法与导入持久化快照对比：通过。

本轮使用新建临时环境和合成数据，已清理测试容器、API 与预览进程。前端源文件未变更，本轮未重复前端单元检查。
