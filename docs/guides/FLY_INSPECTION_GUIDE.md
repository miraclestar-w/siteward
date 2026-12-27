# SiteWard 职场基础设施飞检标准化操作手册（FLY INSPECTION GUIDE）

本手册面向 **管理员 (`admin`)、本部评审 (`reviewer`)、职场属地负责人 (`site_owner`)、维保供应商 (`vendor`)**，完整说明一次职场飞检从「计划抽样 → 现场执行 → 整改流转 → 独立复验 → 月报与 Wiki 归档」的标准操作流程、系统防线及自动化验收脚本。

---

## 一、飞检闭环总览

```mermaid
flowchart LR
    S1["1. 验收标准库<br/>(/checklists)"] --> S2["2. 风险聚合与月度抽样<br/>(/ · 生成飞检计划)"]
    S2 --> S3["3. 手机端现场飞检<br/>(/inspections · /m/inspect/:id)"]
    S3 --> S4["4. 完结锁单 & 自动转整改<br/>(缺照片/待检拦截)"]
    S4 --> S5["5. 隔离整改 & 独立复验<br/>(/rectifications · 禁自提自验)"]
    S5 --> S6["6. 月报快照 & Wiki 沉淀<br/>(/incidents · /wiki)"]
```

---

## 二、标准操作流程（6 步闭环）

### 第 1 步：确认验收细则模板（`/checklists`）
* **操作角色**：`admin` 或 `reviewer`
* **操作步骤**：
  1. 进入左侧菜单「巡检与整改 → 验收标准」，核对网络、供电、门禁、布线等已发布（`approved`）模板。
  2. 如需新增细则，点击「+ 新建模板」，填写检查对象、验证方法、通过标准，并对关键物理核验项勾选 **必拍照片**（`require_photo`），保存后点击评审发布。
* **防线规则**：仅草稿可以审批发布；归档模板需显式恢复，迟到审批不会重新启用归档模板。审批不存在的模板返回 `404`，审批非草稿返回 `409`。同编号并发派生版本由数据库串行分配。

### 第 2 步：按职场风险生成可审计月度飞检计划（`/`）
* **操作角色**：`admin` 或 `reviewer`（`site_owner` / `vendor` 无权操作，接口返回 `403`）
* **操作步骤**：
  1. 进入首页「总览 → 风险总览」，查看按 `site`（职场）聚合的风险评分与排程建议（「本月必检 / 建议轮巡 / 常规跟进」）。
  2. 点击右上角「**生成飞检计划**」，填写月份（如 `2026-12`）、目标覆盖率（如 `50%`）与随机种子（留空由系统生成并持久化）。
* **系统抽样机制（防主观挑查）**：
  1. **必检池强制入列**：存在逾期整改、高风险评分或近期装修改造完成（`is_recently_renovated`）的职场优先纳入；
  2. **确定性随机抽样**：其余候选职场按持久化 `random_seed`（FNV-1a 哈希排序）补足覆盖率，生成带唯一编号的 `PLN-YYYYMM-XXXX` 计划并永久记录入选/未入选理由。

### 第 3 步：发起飞检任务与手机端现场打卡（`/inspections` & `/m/inspect/:id`）
* **操作角色**：`admin`、`reviewer` 或管辖范围内的 `site_owner`（属地负责人仅可操作本人授权城市/楼栋职场，跨职场返回 `403`）
* **操作步骤**：
  1. 在「风险总览」列表行点击「发起飞检」，或在「巡检与整改 → 现场飞检」中选择职场、模板与任务类型（`月度飞检 spot_check` / `新职场验收 acceptance` / `整改复验 recheck`），创建任务后自动切换手机端执行视图（`/m/inspect/:id`）。
  2. 逐项点选大按钮：**`✓ 通过`**、**`✕ 不通过`** 或 **`— 不适用`**。
  3. **填写实测数值与扫码核对**：输入主备切换耗时（如 `1.8 秒`）、UPS 负载率（如 `42%`）或扫描机柜/专线资产码；**只改判定结果时，系统自动保留原有实测值和备注，不会覆盖清空**。
  4. **现场拍照与防伪水印**：
     - 对标注 `📷 必拍` 的检查项调用相机或相册上传照片（支持 JPG / PNG / WebP / HEIC / PDF）；
     - 前端上传前自动压缩，并在图片底部叠加 **职场编码 + 检查单号 + 现场时间水印**；
     - 后端读取文件前 512 字节魔数白名单校验，拦截伪装成 `.jpg` 的 HTML/SVG 恶意脚本。
  5. **弱网 / 离线草稿重传**：若弱电间无信号导致提交失败，条目录入自动缓存至浏览器 `IndexedDB`，顶部显示 `弱网/离线草稿待同步：N 项`，回到有网环境点击「**立即重试上传**」批量同步。
  6. **可选：门禁离职名单核对**：在飞检列表点击顶部「**门禁离职核对**」，粘贴门禁授权持卡人名单与 HR 离职名单，系统自动检出“离职未销卡”违规人员并一键转门禁清理整改单。

### 第 4 步：飞检完结归档与自动下发整改单
* **操作步骤**：全部检查项完成判定并上传必拍照片后，点击顶部「**完成并归档**」。
* **系统强校验与联动**：
  1. **缺漏拦截**：只要存在 `pending` 待检项或 `require_photo=true` 但未传照片的条目，系统直接阻断归档并提示缺失数量；
  2. **自动计分与锁单防篡改**：按通过率自动计算 `score_pct`，并将飞检单置为 `completed`。**一旦完结，所有明细彻底只读锁定，禁止任何账号事后修改实测值或照片**；
  3. **自动下发整改单**：所有判定为 `✕ 不通过` 的检查项会自动生成关联草稿整改单（`REC-YYYYMMDD-XXXX`，默认 7 天期限），并异步触发 Wiki 知识库留痕更新。

### 第 5 步：供应商隔离整改与独立复验（`/rectifications`）
* **流转状态机**：`open (待整改)` / `rejected (退回)` → `in_progress (整改中)` → `submitted (待复验)` → `verified (复验通过)` / `rejected (退回再改)`。
* **各角色分工**：
  1. **接单 (`start`)**：属地负责人或指派供应商点击接单进入 `in_progress`；`vendor` 仅可见指派给自己公司的工单，越权读写他方工单或下载附件均返回 `403`。
  2. **提交整改 (`submit`)**：填写整改措施并上传现场完工照片，提交至 `submitted`。
  3. **独立复验 (`verify`)**：仅 `admin` / `reviewer` 可执行复验。**系统强制校验禁止跳步（未提交不可直接核销）且严禁自提自验（提交人与复验核销人不能为同一账号）**。
  4. **审计流水**：每一次接单、提交、退回、通过都会追加写入 `rectification_transitions` 时间线表，事后核查可完整回溯多轮整改历史。

### 第 6 步：月度治理报告固化与 Wiki 台账归档（`/incidents` & `/wiki`）
* **月报冻结**：每月终了在「故障与月报」选择目标月份生成按 `Asia/Shanghai` 自然月切片的治理报告，点击存档生成带递增版本号（`v1, v2...`）的不可变月报快照，同时也可在「设置 → 系统状态与审计」导出 6 工作表 `.xlsx` 汇报工作簿。
* **Wiki 自动版本沉淀**：飞检完结与整改复验后，系统后台通过 `content_hash` 幂等更新 `03-飞检与整改` 知识目录并保留版本快照。

---

## 三、飞检关键防线自检表

| 风控点 | 预期系统行为 |
| :--- | :--- |
| 普通属地负责人 / 供应商点击生成月度飞检计划 | 返回 `403 Forbidden` |
| 北京属地负责人试图创建或修改上海职场飞检单 | 返回 `403 Forbidden` |
| 检查项仍处于 `pending` 时提交完结 | 返回 `400`，提示仍有项待检查 |
| `require_photo=true` 检查项未附照片时提交完结 | 返回 `400`，提示必拍项缺证据照片 |
| 上传 `<script>` 内容伪装成 `.jpg` 的文件 | 返回 `400`，魔数校验直接拦截 |
| 已完结（`completed`）飞检单再次修改实测值/结果 | 返回 `403 forbidden`，已锁定不可篡改 |
| 未提交整改（`open`）直接点复验通过 | 返回 `400`，必须先经 `submitted` 状态 |
| 提交人与复验人使用同一账号执行核销 | 返回 `400`，合规拦截自提自验 |
| 供应商越权访问非己方整改单或证据附件 | 返回 `403 Forbidden` |

---

## 四、现场网络飞检测试脚本（Windows & macOS 现场笔记本直跑）

现场检查人员可在工位或弱电间直接使用随身笔记本运行双端网络验收脚本，实测接入网卡（Wi-Fi/有线）、默认网关、DNS 解析、专线出口丢包/延迟/抖动、TCP 业务端口握手与「**主备切换中断秒数**」：

### 1. macOS 笔记本 (`scripts/fly_network_check_mac.sh`)
```bash
# 基础现场网检（默认测网关 + 223.5.5.5 / 114.114.114.114 + DNS + HTTPS 握手）
bash scripts/fly_network_check_mac.sh

# 指定总部网关/核心域名 + 测 20 包 + 现场拔主线测主备切换秒数
bash scripts/fly_network_check_mac.sh --targets "223.5.5.5,114.114.114.114" --domain "www.baidu.com" --count 20 --failover-watch 223.5.5.5

# 实测后自动回传结果到 SiteWard 平台
bash scripts/fly_network_check_mac.sh --siteward-url http://127.0.0.1:8081 --location-id <职场ID> --user admin --pass admin123
```

### 2. Windows 笔记本 (`scripts/fly_network_check_win.ps1`)
```powershell
# 基础现场网检（免装任何工具，Win10/Win11 PowerShell 原生运行）
powershell -ExecutionPolicy Bypass -File .\scripts\fly_network_check_win.ps1

# 测 20 包 + 现场测专线主备切换中断秒数
powershell -ExecutionPolicy Bypass -File .\scripts\fly_network_check_win.ps1 -Targets "223.5.5.5,114.114.114.114" -Count 20 -FailoverWatch "223.5.5.5"

# 实测后自动回传结果到 SiteWard 平台
powershell -ExecutionPolicy Bypass -File .\scripts\fly_network_check_win.ps1 -SiteWardUrl "http://127.0.0.1:8081" -LocationId "<职场ID>" -User "admin" -Pass "admin123"
```

---

## 五、平台业务闭环自动化验收测试（Go + API）

检查项照片接口 `PATCH /api/v1/governance/inspections/{id}/items/{itemId}` 中，`photo_urls` 表示追加并去重，空数组不会清空已有证据。删除照片使用 `remove_photo_urls`，同一请求中删除优先于追加。后端加锁后读取当前照片集合并合并，离线客户端只发送本次新增照片，避免旧快照覆盖其他客户端的证据。

仓库已内置两套可随时复现的飞检测试：

### 1. Go 自动化端到端集成测试（连接 PostgreSQL 16，自动清理测试数据）
验证风险计划确定性抽样、局部修改防清空、缺照片拦截、完结锁单、自动转整改、防跳步、防自提自验与多轮退回流水：
```bash
cd backend && go test -v ./internal/store -run TestLiveFlyInspectionClosedLoopE2E
```

### 2. 在线 HTTP 全链路验收脚本（针对运行中的 `:8081` 服务端）
覆盖 5 角色登录、越权 `403` 拦截、恶意文件魔数屏蔽、合法 PNG 上传、飞检完结锁单、门禁离职核对、整改状态机流转及月报生成：
```bash
# 确保后端已启动（如 make dev-all 或 make dev-gov）
bash deploy/verify-fly-inspection.sh
```
> 注：可通过环境变量指定目标地址，例如 `BASE_URL=http://127.0.0.1:8081 bash deploy/verify-fly-inspection.sh`；脚本运行后会自动通过本地 PostgreSQL（或打印测试编号）清理验收过程中生成的临时测试工单。
