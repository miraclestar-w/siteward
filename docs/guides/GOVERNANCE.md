# SiteWard 多城市职场基础设施治理手册（GOVERNANCE）

本手册面向平台核心场景——**多城市职场基础设施治理闭环**：`标准验收模板 → 专线/机房/UPS/门禁/打印机台账 → 风险分驱动月度飞检与手机端离线拍照验收 → 供应商范围隔离整改与独立复验 → 同类故障复盘与不可变月报存档`。

> **极简部署原则**：治理核心模块**仅强依赖 PostgreSQL 16**。当未配置 `VM_URL` / `NATS_URL` 或设置 `ENABLE_TELEMETRY=false` 时，服务自动降级为纯治理模式，无需部署时序库或采集代理。

---

## 1. 五类角色与权限隔离矩阵

| 角色 | 账号（演示） | 可见职场范围 | 核心职责与越权防护 |
| :--- | :--- | :--- | :--- |
| `admin` | `admin` | 全国所有职场 | 全量台账维护、告警通知配置（Webhook 密钥仅 admin 可见）、账号权限范围管理、NetBox 物模型导入 |
| `reviewer` | `reviewer` | 全国受托职场 | 发布/修订检查表模板、生成可审计月度飞检计划、整改复验闭环（**禁止自提自验**）、生成/存档月报 |
| `site_owner` | `owner_bj` / `site_owner` | 仅限 `site_scopes` 绑定职场（支持 `city/site/building/room` 向下继承） | 仅可查看与操作本职场专线、机柜、飞检任务、整改单、故障记录与关联附件；跨职场读写返回 `403` |
| `vendor` | `vendor_ups` | 仅限指派给 `vendor_id` 本司的工单与关联职场 | 仅展示和提交本司负责的整改单及必要职场信息；跨供应商查询、上传非己方证据或下载他人附件返回 `403` |
| `viewer` | `viewer` | 受限只读范围 | 只读查看台账与总览，屏蔽写操作与敏感密钥字段 |

---

## 2. 职场级（`site`）风险评分与可审计飞检计划

* **统一职场聚合**：每个职场（`type='site'`）聚合名下所有弱电间与核心机房的未闭环整改、逾期项、90 天故障、专线主备冗余状态、近期装修改造标记（`is_recently_renovated`）及距上次飞检天数。
* **可配权重**：支持在 `governance_settings` 中调整整改、逾期、故障、单线风险、未巡检及改造权重。
* **可审计随机抽样（`POST /api/v1/governance/plans/generate`）**：
  1. 先按规则纳入 **必检池**（存在逾期整改、高风险或近期改造完成站点）；
  2. 再对剩余候选池基于确定性 `random_seed`（FNV-1a 哈希排序）抽取至目标月度覆盖率，完整持久化候选池与抽中理由（`PLN-YYYYMM-XXXX`），消除主观挑查争议。

---

## 3. 现场检查与整改流转状态机

1. **手机端现场验收**：
   * 强校验条目字段：仅修改结果时保留原实测值与备注；已完成的飞检任务（`status='completed'`）彻底锁定，禁止事后修改明细；存在 `pending` 或必拍项缺失照片时拒绝完成。
   * 对未通过（`fail`）项自动生成草稿整改单。
   * 支持客户端图片压缩、防伪水印叠加（职场编码 / 检查单号 / 时间戳）以及断网 `localStorage` 草稿队列重连续传。
2. **整改状态机与审计流水**：
   * 严格流转：`open` / `rejected` $\rightarrow$ `in_progress` $\rightarrow$ `submitted` $\rightarrow$ `verified` / `rejected`。
   * **禁止自提自验**：提交人与复验人必须为不同账号（严格审计环境下防止自批闭环）。
   * 每次流转强制写入不可篡改的 `rectification_transitions` 时间线表（操作人、原状态、目标状态、备注、证据链接）。

---

## 4. 安全附件与月报归档

* **安全附件**：上传时强制读取前 512 字节进行魔数 MIME 嗅探白名单校验（放行 JPEG/PNG/WebP/PDF，拦截 HTML/SVG/脚本防存储型 XSS）；下载强制输出 `Content-Disposition: attachment` 与 `X-Content-Type-Options: nosniff` 并校验职场与供应商归属。
* **月报严格边界与不可变快照**：按 `Asia/Shanghai` 自然月 `[monthStart, nextMonthStart)` 统计完结飞检、逾期整改与故障复盘；支持 `POST /api/v1/governance/reports/monthly/archive` 生成带递增版本号（`v1, v2...`）的不可变归档快照。

---

## 5. Wiki 知识库联动、活台账与 QA 沉淀

* **唯一事实源（Single Source of Truth）**：所有台账变更、验收标准、飞检归档、故障 QA 与月报均由 SiteWard 数据库实时渲染为 5 大知识目录（`01-活台账 / 02-验收标准 / 03-飞检与整改 / 04-故障与QA / 05-月报归档`），并按 `site_owner`/`vendor` 权限边界裁剪输出。
* **内容 Hash 幂等外推 + 离线压缩包**：支持一键同步到内置归档表 `wiki_sync_pages` 及可选外部飞书/Notion/Confluence/Webhook 通道（`api_token` 接口返回脱敏 `******`），也可直接下载标准化 `.zip` Markdown 知识库包。
* **故障一键沉淀 QA**：在「故障复盘」页可将已定位根因的故障单一键转化为结构化 `knowledge_qa` 条目，绑定型号、运营商与排查口诀。
