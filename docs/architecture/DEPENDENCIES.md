# 项目依赖与分层

## 后端职责

`cmd/server` 创建组件、注入接口并管理生命周期。治理用例遵循 `api → service → repository 接口 → store`；部分系统与集成 handler 仍直接调用 store，尚未全部迁移。

| 模块 | 职责与依赖 |
| --- | --- |
| domain | 实体、DTO、评分、抽样与输入校验；不依赖其他内部包 |
| service | 容量、模板、飞检、整改、总览、台账、故障、月报、附件、计划、门禁及导入编排；只依赖 domain |
| store | SQL、事务、行锁、版本分配、持久化状态机及现有遥测/备份适配；不反向依赖 API、service 或运行引擎 |
| report / filestore | 报表格式渲染 / 本地附件访问；只依赖 domain |
| profile | YAML 解析、声明式匹配、协议编译与 NetBox 转换；只依赖 domain |
| api | HTTP/WS、认证、权限入口、请求解析、错误映射与组件装配 |
| cluster / poller / scheduler / simulator / notify | 运行引擎，通过最小接口检查 Leader；API 不依赖具体引擎 |

运行态经 `ClusterRuntime`、`CollectorRuntime`、`SchedulerRuntime` 和 `ReadOnlyConfigFetcher` 接口注入。关闭遥测时应注入真正的 nil，避免 typed nil 被视为启用。未注入配置读取能力的独立 API 实例返回 503。

## 业务一致性与权限

- 模板、飞检和整改服务协调校验、审计、通知及 Wiki 后续动作；持久化状态机、证据归属和四眼复验由数据库事务约束。
- 授权位置只向后代展开。总览、台账、月报、计划和附件共同校验位置与供应商范围，聚合及 LIMIT 前完成过滤。
- 月报快照保存生成范围。缺少范围元信息的历史快照仅允许无范围限制的账号读取，不推测历史归属。月报版本按月份与范围在事务内加锁分配。
- 受限计划列表只保留授权条目，不返回不能逐项证明归属的候选池。受限机房账号生成计划使用授权机房作为目标。
- 催办记录写入失败返回逐项失败，不计成功数，不发送该条通知。供应商身份缺少 vendor_id 时拒绝办理。
- 风险权重不允许负值；历史异常配置忽略负贡献，用饱和计算将评分限制在 0–100。
- 无适用检查项的归档记录与真实零分分开呈现。线路登记数量不代表物理独立或切换验收通过；导入时间与测试时间分别记录。

## 前端职责

`App` 与 `app` 管理路由和集成，`pages` 组合页面，`components` 提供交互，`features/inspection` 管理离线授权、队列、验收草稿和治理指标，`api` 管理请求与类型，`lib` 提供共享契约和工具。

`lib/navigation.ts` 提供导航类型，运行逻辑在 `app/router.ts`。旧离线路径保留兼容导出并指向同一模块实例；离线数据按账号和授权范围隔离。

## 持续验证

- `backend/internal/architecture/dependencies_test.go` 扫描生产 Go 文件（含构建标签），约束包依赖，禁止已迁移治理 handler 直接访问 PGStore 或安排 Wiki 同步。
- `frontend/eslint.config.js` 禁止底层模块通过相对导入反向依赖 app/pages；api/lib 不引用 components/features，第三方子路径不受影响。
- service、domain、HTTP adapter 与实库回归共同覆盖校验、范围隔离、状态机、并发归档和失败路径。完整命令和隔离 PG16 配置见 [贡献指南](../../CONTRIBUTING.md)。

## 保留的工程边界

备份恢复、部分 Excel 逻辑与遥测适配仍集中在 store，scheduler 仍复用 poller 的只读 SSH 实现，前端 API Client 仍为统一入口。继续拆分时须保留契约、事务与 Leader 单例边界。

目标环境仍需验证存量数据库与卷升级、跨主机附件存储、外接 VM/NATS、真实设备、S3/SSO、移动端和容量压力；本地回归不能替代生产验收。
