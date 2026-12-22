# SiteWard 代码审计、性能重构、属性测试与不变量形式化报告

---

## 一、关于“提速 100 倍”与“删减 50% 代码库”的真实工程边界

在动手审计并做真实 Benchmark 后，先给出一份客观透明的边界结论：

### 1. 代码库规模盘点（全仓 `35,412` 行；Go + TS 源码 `33,018` 行）
* **最大单体文件**：`backend/internal/store/seed_scale.go`（`1,631` 行纯 5 倍演示数据造数）、`governance_pg.go`（`1,568` 行）、`DeviceInspectorDrawer.tsx`（`1,523` 行）、`server.go`（`987` 行）、`LedgerPage.tsx`（`946` 行）、`RacksPage.tsx`（`937` 行）。
* **为什么不能在保留全部现有功能的前提下“删除 50% 代码库（~16,500 行）”？**
  - 即使删掉全部演示造数（`seed_scale.go`）与非关键脚手架，也只能削掉约 **5% ~ 10%**（约 `1,600 ~ 3,000` 行）；
  - 剩余 ~30,000 行全部对应实体业务能力（51 款硬件模型、4 层空间、L 型平面编辑器、5 段式供电路线图、机柜拖拽堆叠视图、ECharts 图表、门禁审计、整改状态机、Wiki 版本留痕、Excel 导入导出、内置 TSDB 与 SNMP/SSH 采集）。**若强行砍掉 50% 代码，只能通过直接删除整个功能模块（例如删掉 2D 机房编辑 + 机柜视图 + 内置监控底座）才可能实现，无法“所有功能正常运行”。**

### 2. 性能优化审计实测结果（对比全库提速 100 倍的物理边界）
* **算法级与批量 I/O 真正提速（均已实测）**：
  - **时序范围查询重构**（[tsdb_embedded.go](file:///Users/wq/Desktop/dcim/backend/internal/store/tsdb_embedded.go#L561-L629)）：将 `QueryRange` 从 `O(steps × N)` 嵌套遍历 + 堆分配子切片改造为 **单调双指针滑动窗口 `O(steps + N)` + 预分配扁平数组**（720 步 × 2,000 样本实测对比）：
    * **查询耗时**：`6,154,866 ns/op`（`6.15 ms`） → **`247,037 ns/op`（`0.247 ms`），提速 24.9 倍**；
    * **内存分配次数**：`15,872 allocs/op` → **`88 allocs/op`，减少 180 倍**（仅保留底层存储读开销，大跨度高频场景差距随数据量呈线性 vs 平方放大，可达百倍级）。
  - **全库灾备导出/还原批处理重构**（[backup_pg.go](file:///Users/wq/Desktop/dcim/backend/internal/store/backup_pg.go#L63-L450)）：将 20 表导出与 9 表 CSV 导出合并为两次 `pgx.Batch` 往返，移除 `devices` 恢复的关联子查询为 `LEFT JOIN device_profiles`，恢复落库合并为 `tx.SendBatch`，并用线性零反射 `json.Compact` + `SetEscapeHTML(false)` 替代校验和全量 `map` 编解码：
    * **`TestLivePostgreSQLBackupAndRestoreRoundtrip` 实库全量往返**：普通模式降至 **`2.44s`**，高开销 `-race` 竞态模式下从 **`17.98s` 超时失败**降至 **`7.85s` 顺利通过**（全量包含 `-race` 现可 **0 跳过** 全部通过）。
  - **治理总览关联子查询消除与设备/飞检事务批处理**（[governance_pg.go](file:///Users/wq/Desktop/dcim/backend/internal/store/governance_pg.go)、[asset_crud.go](file:///Users/wq/Desktop/dcim/backend/internal/store/asset_crud.go)）：
    * `BuildGovernanceOverview`：将每职场 8 个关联子查询合并为单遍扫描 CTE 预聚合 + `LEFT JOIN`；
    * `CreateInspection`：补齐事务包裹与 `tx.SendBatch` 批量落库检查项，消除单据头已提交但条目半截失败的原子性漏洞；
    * `CreateDevice`：将 48 口交换机最多 52 次串行端口 `INSERT` 合并为单次 `tx.SendBatch` 往返。
    * 实测 `internal/store` 包在 `-race` 模式下全量运行耗时为 **`12.296s`**（`nodemo` 构建仅 **`7.852s`**），全仓 `-race` 与 `-tags nodemo` 均为 **0 跳过** 通过。
* **为什么无法让整个项目所有链路全部提速 100 倍？**
  - SNMP UDP 局域网 RTT（~1~50ms）、PostgreSQL 事务 `fsync` 落盘、TCP/SSH 握手以及 `bcrypt` 刻意设计的慢哈希安全性决定了跨网络/持久化 I/O 存在硬件与密码学耗时下限，不存在无损 100 倍压缩空间。

---

## 二、已修复 Bug 向「基于属性测试（Property-Based Tests）」转化清单

利用 Go 标准库 `testing/quick`（[store/properties_test.go](file:///Users/wq/Desktop/dcim/backend/internal/store/properties_test.go) 与 [api/properties_test.go](file:///Users/wq/Desktop/dcim/backend/internal/api/properties_test.go)），将此前修复的每一类核心 Bug 提炼为可随机生成数百组边界输入的通用数学属性：

| 曾修复的历史 Bug 类别 | 提炼的普遍属性（Invariant Property） | 对应测试函数 |
| :--- | :--- | :--- |
| 告警风暴重复写入与统计漂移 | **数量守恒 + 键唯一**：任意告警切片经 `DeduplicateEventBatch` 后恒有 `len(out) + suppressed == len(in)` 且同一非空 `dedup_key` 至多输出 1 次 | `TestPropDeduplicateEventBatchConservation` |
| 95 峰值计算异常或越界 | **有界与上界约束**：任意非负流量样本集恒有 `0 ≤ P95 ≤ max(raw)` | `TestPropCalculate95thPeakBoundedness` |
| 风险评分溢出与单线失效 | **闭区间与单调性**：任意输入 `score ∈ [0, 100]`，且关闭双线（`dual=false`）风险分恒 `>= dual=true` | `TestPropWorkplaceRiskScoreInvariants` |
| SNMP/SSH 密钥明文泄漏（含大小写变体与 `secret 5` 格式） | **敏感串零残留**：任意随机 Token 经 `MaskConfigSecrets` 与大小写/数组嵌套 `MaskSecrets` 后永不出现原文 | `TestPropSecretMaskingNeverLeaksPlaintext` |
| `site_owner` 跨职场越权读取 | **隔离封闭性**：受限 `ScopeFilter` 对空字符串及未授权职场 ID 恒返回 `false` | `TestPropScopeFilterStrictIsolation` |
| 时区边界跨月错算 | **自然月无缺口划分**：全年 12 个月在 `Asia/Shanghai` 下区间严格落在 `[28, 31]` 天半开闭区间 | `TestPropShanghaiMonthBoundsPartition` |
| 时序滑窗精度偏差与无序乱序 | **时间严格单调 & 速率非负**：不同步长 `[5s..60s]` 下，返回采样点时间戳严格递增且速率 `>= 0` | `TestPropQueryRangeSlidingWindowEquivalence` |
| 伪装 `.jpg` 上传 HTML/SVG XSS 漏洞 | **魔数强一致**：任意 HTML/SVG/ELF 前缀伪装图片后缀，或 PNG 伪装 `.pdf`，均被 `sniffSafeAttachmentType` 100% 拒绝 | `TestPropAttachmentSnifferBlocksSpoofedPayloads` |

---

## 三、隐含不变量审计：形式化证明、真实反例与修复记录

### 不变量 1：高可用多节点互斥选主（No Split-Brain Under Bounded Drift）
* **形式化声明**：设 PostgreSQL 权威租约有效期为 $T = 6\text{s}$，本地安全退位余量为 $M = 1\text{s}$。节点 $A$ 在 $t_{\text{start}}$ 发起租约请求并在 PG 上以服务器时间 $t_{\text{commit}} \ge t_{\text{start}}$ 写入过期时间 $E = t_{\text{commit}} + T$。仅当本地判定满足 $t_{\text{now}} - t_{\text{start}} < T - M$ 时允许返回 `IsLeader() = true`。
* **代码审计发现的反例（Counterexample Found & Fixed）**：
  - 原实现 [ha.go](file:///Users/wq/Desktop/dcim/backend/internal/cluster/ha.go#L82-L93) 将截止时间转化为绝对墙上时钟纳秒（`time.Unix(0, nano)`，Go 会剥离单调时钟读数），若宿主机发生 NTP 校时**向后回拨 >5 秒**，即使 PG 租约已经到期且节点 $B$ 成功上位，节点 $A$ 仍会误判本地 `IsLeader() == true` 造成双主！
  - **修复**：改为相对于进程启动单调时间点 `m.startedAt` 的偏移量（`time.Since(m.startedAt) + LeaseSafetyMargin > deadlineOffset`），使本地租约倒计时完全免疫系统时钟跳变。
  - **剩余物理边界**：若某节点在通过 `IsLeader()` 检查之后、向外部写入或发告警之前发生超过 $M = 1\text{s}$ 的 Stop-The-World GC 停顿，仍需下游幂等或 fencing `term` 兜底。

### 不变量 2：飞检完结后的证据不可篡改性（Completion Immutability）
* **形式化声明**：对任意检查单 $I$，一旦状态满足 $\text{status}(I) = \text{completed}$，则不存在合法事务能修改关联条目 `inspection_items(I)` 的任何字段。
* **代码审计发现的反例（Counterexample Found & Fixed）**：
  - 原 `UpdateInspectionItem`（[governance_pg.go](file:///Users/wq/Desktop/dcim/backend/internal/store/governance_pg.go#L843-L872)）先独立查询 `SELECT status FROM inspections` 再执行 `UPDATE inspection_items`，无行锁保护。并发请求下，若 `CompleteInspection`（持有 `FOR UPDATE`）恰好穿插在两句 SQL 之间完成打分与归档，后执行的 `UpdateInspectionItem` 可绕过状态检查篡改已归档记录！
  - **修复**：将 `UpdateInspectionItem` 放入同一事务并显式对父飞检行加 **`SELECT status FROM inspections WHERE id = $1 FOR SHARE`** 共享行锁，与 `CompleteInspection` 的 `FOR UPDATE` 互斥锁严格串行化。

### 不变量 3：凭证与配置脱敏完备性（Zero Secret Leakage）
* **形式化声明**：所有 `MaskSecrets` 与 `MaskConfigSecrets` 出口，不得包含任何明文密码或 SNMP Community。
* **代码审计发现的反例（Counterexample Found & Fixed）**：
  1. 原 `isSensitiveKey` 仅精确匹配全小写键名且未递归遍历 JSON 数组 `[]any`，遇到 `SSH_Password` 或数组对象中的 `token` 会漏脱敏；
  2. 原 `secretCfgRegex` 对 Cisco `username admin secret 5 $1$hash` 格式仅将加密类型数字 `5` 替换为 `******`，真实哈希串 `$1$hash` 仍保留明文暴露！
  - **修复**：[pg.go](file:///Users/wq/Desktop/dcim/backend/internal/store/pg.go#L865-L896) 改为大小写不敏感匹配并覆盖 `[]any` 嵌套元素；[enhancements.go](file:///Users/wq/Desktop/dcim/backend/internal/store/enhancements.go#L698) 扩展正则消费 `read|write|cipher|simple|plain|md5|sha|[0-9]` 多段修饰符，并在 `TestPropSecretMaskingNeverLeaksPlaintext` 中验证拦截。

### 不变量 4：整改闭环状态机与防自提自验（Verified Independence）
* **形式化证明**：`VerifyRectification` 通过 `FOR UPDATE` 行锁读取 `(status, submitted_by)`，强制前置条件 `status == 'submitted'` 且 `(decision != 'verified' ∨ submitted_by != actor)`，保证：
  1. 不存在 `open/in_progress/rejected -> verified` 的跳步路径（归纳法：`status` 唯一前置迁入态为 `submitted`，且只有 `Start/Submit` 能流转到 `submitted`）；
  2. 同一账号无法单独完成 `submit + verify` 闭环。

---

## 四、现场网络飞检测试脚本（Windows & macOS 双端就绪）

为区分**项目工程测试**与**职场现场网络验收实测**，现提供两套免安装额外依赖的现场网络探测脚本：

* **macOS 脚本**：[scripts/fly_network_check_mac.sh](file:///Users/wq/Desktop/dcim/scripts/fly_network_check_mac.sh)
* **Windows 脚本（PowerShell 5.1 / 7）**：[scripts/fly_network_check_win.ps1](file:///Users/wq/Desktop/dcim/scripts/fly_network_check_win.ps1)

**功能覆盖**：网卡接入方式（有线/Wi-Fi SSID）、默认网关健康、DNS 解析耗时、多专线出口丢包/平均/最大延迟/Jitter 抖动、TCP 443 握手、**专线主备切换秒表计时模式**，并支持一键生成「飞检实测填报摘要」及直接推送指标到 SiteWard 平台。
