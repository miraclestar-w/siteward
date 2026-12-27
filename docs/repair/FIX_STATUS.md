# SiteWard 修复与核销报告

基线 HEAD：`18b92ca36c52158610504cfea3d90eedf5b556ae`，分支 master；改动仍在工作区，未提交、未发布。原始问题、行号和影响保留在 `docs/repair/BASELINE_AUDIT.md`。本报告逐项给出80项的处置、当前代码位置及验证边界；“代码已处理”不等于所有现场、故障或外部依赖都已验证。

## 实际验证矩阵

|编号|验证|实际结果与限制|
|---|---|---|
|R1|Go格式、vet、全包race、默认/精简构建|实际执行通过；显式可丢弃PG16、marker和REQUIRE_LIVE_PG。新增跨库恢复、原子布局、四实体attrs删除、并发上架、并发首管及投递租约测试。精简依赖规划中simulator/mocktarget为0；未统计所有Skip次数。|
|R2|前端lint/typecheck/test/build|通过，27个文件、60项测试；生产构建写盘成功。既有act环境提示未作为失败，未专项清理全部警告。|
|R3|Fresh PG16 + MODE=browser|核心API/治理闭环/真实附件/角色隔离/CSV/容量/型号/版本/快照/生产页面/键盘导航通过；无未捕获异常与console错误。|
|R4|两个真实Go控制面实例|节点1上传、节点2下载字节一致；节点1取票、节点2WS升级成功；独立node_offline及新主任期约7470ms出现。原生进程方式，未以Compose/Nginx运行。|
|R5|MODE=offline|真实Chrome照片解码/水印/入队/附件读回及断网重载、草稿持久化、再次重载及联网重新校验后回传通过。|
|R6|不同数据库恢复|自定义型号/已有目标型号不同ID、采集器、事件/事故引用、1777kg承重、手工Wiki、计划明细、附件字节保留；重复恢复通过；缺文件/缺引用全事务回滚。|
|R7|迁移/用途隔离|真实PG16迁移001–021通过；旧operator显式确认/禁用、记录保留、重复迁移和错用途拒绝通过。未接触业务库。|
|R8|实际Telegraf 1.36.4|network=none、合成file输入、enum处理及Prometheus输出通过：UPS原值5→规范2，序列名/稳定标签正确，最大uint64为正值输出。不是实机SNMP/Modbus采集。|
|R9|配置/脚本/文档|99份目录YAML、Compose和CI YAML解析，JSON与shell/Node语法、相对链接核对通过。Compose插件、PowerShell和远程CI未执行。|
|R10|自动隔离飞检脚本/证据校验|脚本自行建一次性PG/API/上传目录，Fresh业务空集合、模板4/0、月报和留证全链路通过并清理；证据包6个文件逐项SHA-256通过。|

## 逐项处置

下列链接指向当前工作区的主要实现位置；原始行号另见基线报告。动态覆盖按矩阵标记，未把通用测试冒充每个场景的专项复现。

|编号|原始发现|代码处置与主要位置|验证状态|
|---|---|---|---|
|P1-01|生产和 Demo 可复用同一数据卷〔配置复核〕|分开生产/Demo项目和卷；启动校验数据库用途。 [deploy/docker-compose.prod.yml:8](/Users/wq/Desktop/dev/dcim/deploy/docker-compose.prod.yml:8)|R7；Compose静态核对|
|P1-02|本地全包测试可修改非测试库|测试只接显式可丢弃库，校验库名和外部marker；CI缺实库失败。 [backend/internal/testpg/testpg.go:23](/Users/wq/Desktop/dev/dcim/backend/internal/testpg/testpg.go:23)|R1、R7|
|P1-03|存量角色阻断 001 → 002 升级|先确认旧角色处置，再保留身份记录并禁用，随后收窄角色约束。 [backend/migrations/002_governance.sql:22](/Users/wq/Desktop/dev/dcim/backend/migrations/002_governance.sql:22)|R7|
|P1-04|同库恢复通过也不能证明异库可恢复|补依赖表并重映射型号ID；不同数据库恢复和失败回滚。 [backend/internal/store/backup_v3.go:89](/Users/wq/Desktop/dev/dcim/backend/internal/store/backup_v3.go:89)|R6|
|P1-05|文档化 HA 启动路径端口冲突〔配置复核〕|单机与HA入口隔离；移除固定容器名及端口冲突。 [deploy/docker-compose.yml:23](/Users/wq/Desktop/dev/dcim/deploy/docker-compose.yml:23)|配置静态；未运行Compose|
|P1-06|HA 附件仅在上传节点可用|共享持久上传目录；附件在另一实例读回一致。 [deploy/docker-compose.yml:11](/Users/wq/Desktop/dev/dcim/deploy/docker-compose.yml:11)|R4|
|P1-07|续租与慢探测串行，不能保证 10 秒内接管|续租与限时探测拆开；故障切换实测小于10秒。 [backend/internal/cluster/ha.go:123](/Users/wq/Desktop/dev/dcim/backend/internal/cluster/ha.go:123)|R4|
|P1-08|不同节点的故障可被归为同一事件|离线事件按故障节点构造专用键。 [backend/internal/cluster/ha.go:226](/Users/wq/Desktop/dev/dcim/backend/internal/cluster/ha.go:226)|R1、R4|
|P1-09|WS 广播存在递归读锁死锁路径|锁内只取客户端快照，锁外授权和发送。 [backend/internal/api/ws.go:282](/Users/wq/Desktop/dev/dcim/backend/internal/api/ws.go:282)|R1并发/race|
|P1-10|合法 WS 连接在跨实例分流时失败|共享短时票据，原子消费；跨实例升级成功。 [backend/internal/store/ws_tickets.go:8](/Users/wq/Desktop/dev/dcim/backend/internal/store/ws_tickets.go:8)|R4|
|P1-11|批写失败仍计成功、发布未持久化告警|检查批结果和提交，持久化后回填ID、计数与发布。 [backend/internal/store/batch_ingestor.go:225](/Users/wq/Desktop/dev/dcim/backend/internal/store/batch_ingestor.go:225)|R1|
|P1-12|批量和单条告警的恢复、静默、升级含义不同|统一归并、恢复、维护窗与严重度升级语义。 [backend/migrations/020_delivery_and_ha.sql:16](/Users/wq/Desktop/dev/dcim/backend/migrations/020_delivery_and_ha.sql:16)|R1；全局维护窗代码核对|
|P1-13|通用告警投递依赖模拟器，并在交付前确认|通用投递与模拟器拆开；领取/发送前复核/成功确认/失败再领。 [backend/internal/notify/notify.go:28](/Users/wq/Desktop/dev/dcim/backend/internal/notify/notify.go:28)|R1；HTTP与过期租约专项|
|P1-14|Modbus 编译结果将寄存器挂到 tags 下〔合成〕|寄存器位于插件主表，tags放最后。 [backend/internal/profile/loader.go:279](/Users/wq/Desktop/dev/dcim/backend/internal/profile/loader.go:279)|R1；未接真实Modbus设备|
|P1-15|超限附件可被截断后返回创建成功|超限多读一字节，检查写入和关闭，失败删除残件。 [backend/internal/api/governance_report_handlers.go:245](/Users/wq/Desktop/dev/dcim/backend/internal/api/governance_report_handlers.go:245)|R1、R3真实附件读回|
|P1-16|驳回的逾期整改会从月末报告消失|驳回不写关闭时间；月末逾期按状态/时间判断，失败不归档。 [backend/internal/store/governance_report_pg.go:17](/Users/wq/Desktop/dev/dcim/backend/internal/store/governance_report_pg.go:17)|R1、R3|
|P1-17|离线新草稿可被并发写或旧回执删除〔合成〕|在线/离线都先提交本地意图，再由统一版本队列发送并按已确认版本清理。 [frontend/src/app/offlineInspectStore.ts:225](/Users/wq/Desktop/dev/dcim/frontend/src/app/offlineInspectStore.ts:225)|R2离线并发测试|
|P1-18|整改说明和照片可串到其他工单〔合成〕|按工单保存草稿、上传和请求回执。 [frontend/src/pages/RectificationsPage.tsx:14](/Users/wq/Desktop/dev/dcim/frontend/src/pages/RectificationsPage.tsx:14)|R2切单/慢回执测试|
|P1-19|正式飞检能选中未批准或归档的模板|后端校验approved，前端只选可用版本，存量保留快照。 [backend/internal/store/governance_workflow_pg.go:532](/Users/wq/Desktop/dev/dcim/backend/internal/store/governance_workflow_pg.go:532)|R1、R3|
|P1-20|离线冷启动无法保证继续飞检〔合成，真机待验〕|预缓存资源；限时、按账号/归属指纹/已授权单号开放工作区，弱网重新校验，身份变化中止旧同步。 [frontend/src/app/offlineAccess.ts:12](/Users/wq/Desktop/dev/dcim/frontend/src/app/offlineAccess.ts:12)|R5真实冷重载/回传|
|P1-21|供电图把无馈线、仅 B 路画为独立双路〔合成〕|未知、任意单路、同源与独立双路分开；SVG写明显示范围。 [frontend/src/components/rack/classifyFeeds.ts:5](/Users/wq/Desktop/dev/dcim/frontend/src/components/rack/classifyFeeds.ts:5)|R2分类测试|
|P1-22|修改馈线会抹去既有 PDU 关系|保留未传PDU关系，区分显式解绑；表单完整回填。 [backend/internal/store/asset_crud.go:263](/Users/wq/Desktop/dev/dcim/backend/internal/store/asset_crud.go:263)|R1、R2|
|P1-23|缺测和离线可显示为正常、实时值|删除生产缺测常量；保留离线/维护/未知；估算有标识。 [frontend/src/pages/RacksPage.tsx:268](/Users/wq/Desktop/dev/dcim/frontend/src/pages/RacksPage.tsx:268)|R2；实测过期/来源模型仍需现场验收|
|P1-24|手动同步写入固定的成功水位|未配置适配器时按钮禁用、API501，不写虚假水位。 [backend/internal/api/enhancements_handlers.go:337](/Users/wq/Desktop/dev/dcim/backend/internal/api/enhancements_handlers.go:337)|R1专用HTTP测试；未实现外部适配器|
|P2-01|迁移和维护可能静默缺步。|全清单预检；脚本和登记同事务；错误向上传播。 [backend/internal/store/pg.go:189](/Users/wq/Desktop/dev/dcim/backend/internal/store/pg.go:189)|R1、R7|
|P2-02|归档事件后事故引用丢失。|有关联事故的事件保留热表，避免归档删除断引用。 [backend/internal/store/enhancements.go:321](/Users/wq/Desktop/dev/dcim/backend/internal/store/enhancements.go:321)|R6归档前后关联验证|
|P2-03|月分区边界受会话时区影响。|统一上海分区时区，已有函数在020更新设置。 [backend/migrations/009_partition_and_scale.sql:61](/Users/wq/Desktop/dev/dcim/backend/migrations/009_partition_and_scale.sql:61)|R1；生产旧分区边界需升级前核查|
|P2-04|恢复成功仍可能缺字段和关联数据。|承重、手工Wiki、计划/明细、附件元数据与内容双向保留。 [backend/internal/store/backup_v3.go:89](/Users/wq/Desktop/dev/dcim/backend/internal/store/backup_v3.go:89)|R6|
|P2-05|本地成功掩盖异地备份失败。|S3失败返回错误；每个目的地分别计算成功时间和重试条件。 [backend/internal/store/backup_health.go:352](/Users/wq/Desktop/dev/dcim/backend/internal/store/backup_health.go:352)|R1；未接真实S3|
|P2-06|只读 SSH 抓取可能把半份配置当新基线。|最终PTY错误、空输出和分页残件不能成为配置基线。 [backend/internal/poller/ssh_backup.go:289](/Users/wq/Desktop/dev/dcim/backend/internal/poller/ssh_backup.go:289)|R1；未接真实SSH设备|
|P2-07|嵌入式时序库可见数据与写入结果不一致。|持久化成功后发布热层；检查Scanner终态。 [backend/internal/store/tsdb_embedded.go:281](/Users/wq/Desktop/dev/dcim/backend/internal/store/tsdb_embedded.go:281)|R1|
|P2-08|三层回退没有贯通两条生产链路〔跨阶段合并、配置复核〕。|两条链路共享声明继承；循环/等长歧义拒绝；标准兜底无具体厂商。 [backend/internal/profile/resolve.go:25](/Users/wq/Desktop/dev/dcim/backend/internal/profile/resolve.go:25)|R1；未支持协议明确报错/asset-only|
|P2-09|64 位计数器高位失真，采集成功指标偏高。|Counter64按无符号大整数文本输出；写入成功才累计。 [backend/internal/poller/poller.go:257](/Users/wq/Desktop/dev/dcim/backend/internal/poller/poller.go:257)|R1、R8；Prom浮点精度限制保留|
|P2-10|UPS 实例地址及供电枚举未标准化。|声明完整实例地址及枚举；原生/边缘按映射规范化。 [catalog/profiles/generic-rfc1628-ups.yaml:24](/Users/wq/Desktop/dev/dcim/catalog/profiles/generic-rfc1628-ups.yaml:24)|R8枚举输出；未接UPS实机|
|P2-11|边缘样例与查询指标不一致。|字段与measurement组合产生规范序列名；保持device_id/if_name。 [backend/internal/profile/loader.go:238](/Users/wq/Desktop/dev/dcim/backend/internal/profile/loader.go:238)|R8；边缘样例已对齐|
|P2-12|Grafana 面板引用服务未导出的指标。|面板使用实际导出的写入、丢弃及Go运行时指标。 [deploy/grafana-dashboard-siteward.json:213](/Users/wq/Desktop/dev/dcim/deploy/grafana-dashboard-siteward.json:213)|JSON解析/指标名称静态核对|
|P2-13|ISP 异常阈值不统一，原始现场可能被丢弃。|平均延迟≥100、抖动≥20或丢包>0，后端和双端统一。 [scripts/fly_network_check_mac.sh:110](/Users/wq/Desktop/dev/dcim/scripts/fly_network_check_mac.sh:110)|R1、R9；PowerShell未执行|
|P2-14|双端测速只认 HTTP 成功，不核验接收量。|核对发送与入队数量；部分失败非零退出，区分入队/落库。 [scripts/fly_network_check_mac.sh:199](/Users/wq/Desktop/dev/dcim/scripts/fly_network_check_mac.sh:199)|R9；未执行实际外部测速|
|P2-15|局部告警数量从全局最新 20 条推算。|SQL按允许房间聚合warning/critical，列表上限不当总数。 [backend/internal/store/pg_events_cluster.go:87](/Users/wq/Desktop/dev/dcim/backend/internal/store/pg_events_cluster.go:87)|R1|
|P2-16|上架校验和推荐容量不共用占用模型。|柜锁与统一双面/全深度/U位校验；统计/推荐使用占用并集。 [backend/migrations/021_rack_placement_guard.sql:1](/Users/wq/Desktop/dev/dcim/backend/migrations/021_rack_placement_guard.sql:1)|R1并发/双面/越界专项|
|P2-17|整改提前升级，3/7 天策略失效。|先按3/7天分层；L1前none；自动总部升级按L2并尊重策略/静默。 [backend/internal/store/governance_grafana.go:36](/Users/wq/Desktop/dev/dcim/backend/internal/store/governance_grafana.go:36)|R1；阈值测试|
|P2-18|计划主记录与明细非原子。|主从同事务检查每项；读取关闭父结果后取子项。 [backend/internal/store/governance_report_pg.go:166](/Users/wq/Desktop/dev/dcim/backend/internal/store/governance_report_pg.go:166)|R1、R3|
|P2-19|证据包与月报选取的对象不同。|CSV复用月报完成飞检、月末逾期和事故集合。 [backend/internal/api/evidence_bundle_handlers.go:104](/Users/wq/Desktop/dev/dcim/backend/internal/api/evidence_bundle_handlers.go:104)|R3、R10；不是历史附件全集|
|P2-20|HA 验收会在未切换时返回成功〔合成〕。|停实际主节点，单调期限、新任期、独立离线事件及退出恢复。 [deploy/verify-ha.sh:25](/Users/wq/Desktop/dev/dcim/deploy/verify-ha.sh:25)|脚本语法；R4通过原生进程验证|
|P2-21|HA 和外部时序模式未传齐启用条件。|各模式显式启用条件和外部端点，避免只启动中间件不启遥测。 [deploy/docker-compose.yml:67](/Users/wq/Desktop/dev/dcim/deploy/docker-compose.yml:67)|配置静态；VM/NATS联调未运行|
|P2-22|同一生产配置拉取和本地构建的能力不同。|默认本地构建与full镜像一致；精简真正裁剪，冲突开关拒绝。 [backend/cmd/server/simulation_nodemo.go:20](/Users/wq/Desktop/dev/dcim/backend/cmd/server/simulation_nodemo.go:20)|R1；精简依赖无simulator/mocktarget|
|P2-23|Demo 要求预先存在外部网络。|Demo默认项目网络；外部1panel网络是可选覆盖。 [deploy/docker-compose.demo.1panel.yml:1](/Users/wq/Desktop/dev/dcim/deploy/docker-compose.demo.1panel.yml:1)|R9；未跑1panel|
|P2-24|生产 SSH 备份样例未贯通。|传全局SSH引用，known_hosts只读挂载；自动抓取缺文件拒绝启动。 [deploy/docker-compose.ssh.yml:5](/Users/wq/Desktop/dev/dcim/deploy/docker-compose.ssh.yml:5)|R9；真实SSH联调未运行|
|P2-25|飞检验收脚本未保证清理，且未覆盖宣称的月报。|自建一次性PG/API，测试月报与留证；退出清理容器、进程和文件。 [deploy/verify-fly-inspection.sh:8](/Users/wq/Desktop/dev/dcim/deploy/verify-fly-inspection.sh:8)|R10实际脚本通过并清理|
|P2-26|CI 冒烟能过状态流转却未证明留证。|上传/下载一致性；正确整改字段；ZIP逐文件校验SHA-256。 [scripts/e2e_smoke.mjs:242](/Users/wq/Desktop/dev/dcim/scripts/e2e_smoke.mjs:242)|R3、R10；6个文件校验通过|
|P2-27|同柜同 U 翻面被判为未移动〔合成〕。|移动判等包含安装面，与后端占用校验一致。 [frontend/src/pages/RacksPage.tsx:427](/Users/wq/Desktop/dev/dcim/frontend/src/pages/RacksPage.tsx:427)|R2、R1|
|P2-28|仅未检模式连续判定会跳项〔合成〕。|等待保存并以稳定ID保持焦点；过滤改变不跳项，失败保留、在途禁用。 [frontend/src/components/governance/InspectionCardStepper.tsx:94](/Users/wq/Desktop/dev/dcim/frontend/src/components/governance/InspectionCardStepper.tsx:94)|R2|
|P2-29|弱网草稿可能长期不重试。|启动纳入在途记录，在线失败定期重试，保留手动恢复。 [frontend/src/pages/InspectionsPage.tsx:184](/Users/wq/Desktop/dev/dcim/frontend/src/pages/InspectionsPage.tsx:184)|R2、R5|
|P2-30|切单期间显示和归档目标不一致。|显示/提交绑定检查ID，切单清旧缓存。 [frontend/src/pages/InspectionsPage.tsx:222](/Users/wq/Desktop/dev/dcim/frontend/src/pages/InspectionsPage.tsx:222)|R2、R5|
|P2-31|水印失败降级与部分上传失败不透明。|照片先入持久队列，统一合并回传；身份变化取消旧批次，水印失败不降级，逐批显示失败项。 [frontend/src/pages/InspectionsPage.tsx:1](/Users/wq/Desktop/dev/dcim/frontend/src/pages/InspectionsPage.tsx:1)|R2；相片弱网并发仍需专项现场验收|
|P2-32|批审可能包含筛选后不可见的旧单。|批审取可见/可办理集合交集，筛选变化清选择。 [frontend/src/pages/RectificationsPage.tsx:89](/Users/wq/Desktop/dev/dcim/frontend/src/pages/RectificationsPage.tsx:89)|R2|
|P2-33|上海月初可能显示上月，最近计划被当成本月〔合成〕。|统一上海年月；计划按目标月选择。 [frontend/src/lib/shanghaiMonth.ts:1](/Users/wq/Desktop/dev/dcim/frontend/src/lib/shanghaiMonth.ts:1)|R2月初边界测试|
|P2-34|历史快照标题、下载与正文错配。|选中ID驱动正文/标题/MD/打印；历史禁实时ZIP和重复归档。 [frontend/src/pages/IncidentsPage.tsx:80](/Users/wq/Desktop/dev/dcim/frontend/src/pages/IncidentsPage.tsx:80)|R2；历史打印布局需人工验收|
|P2-35|按钮可见性与后端角色契约不一致。|生成计划/删快照/新建供应商按复核权限；保留属地快速检查。 [frontend/src/pages/GovernanceOverviewPage.tsx:883](/Users/wq/Desktop/dev/dcim/frontend/src/pages/GovernanceOverviewPage.tsx:883)|R2、角色契约静态核对|
|P2-36|默认房间漏订阅，旧连接回调可清除新引用〔合成〕。|共享有效房间；旧回调不能清新连接。 [frontend/src/api/useLiveWS.ts:114](/Users/wq/Desktop/dev/dcim/frontend/src/api/useLiveWS.ts:114)|R2、R4；晚回调压力需专项|
|P2-37|WS 增量遗漏，整房刷新仍频繁。|同ID合并到severity缓存，房间失效限频，低频断线兜底。 [frontend/src/api/useLiveWS.ts:63](/Users/wq/Desktop/dev/dcim/frontend/src/api/useLiveWS.ts:63)|R2；整房补拉仍存在，压力验收未做|
|P2-38|扫码失效时会回退错误盘点对象。|失效扫码不回退首柜，手工选柜清扫描上下文。 [frontend/src/pages/RacksPage.tsx:914](/Users/wq/Desktop/dev/dcim/frontend/src/pages/RacksPage.tsx:914)|R2、代码核对|
|P2-39|后台刷新会重置未保存表单。|按ID初始化，保留脏字段/基线版本；机柜元数据变化拒绝覆盖并提示，后台刷新不覆写输入。 [frontend/src/components/inspector/DeviceInspectorDrawer.tsx:144](/Users/wq/Desktop/dev/dcim/frontend/src/components/inspector/DeviceInspectorDrawer.tsx:144)|R2；机柜元数据并发冲突仍需专项|
|P2-40|按行集合比较漏掉配置差异〔合成〕。|保序并保留重复行；大配置有界降级仍显示变化。 [frontend/src/lib/configDiff.ts:3](/Users/wq/Desktop/dev/dcim/frontend/src/lib/configDiff.ts:3)|R2重排/重复行测试|
|P2-41|四实体 attrs 编辑及删除不完整。|房间/柜/接口在线编辑；设备原入口支持删除；null明确移除。 [frontend/src/components/ui/EntityAttrsEditor.tsx:4](/Users/wq/Desktop/dev/dcim/frontend/src/components/ui/EntityAttrsEditor.tsx:4)|R1四实体写后回读、R2|
|P2-42|平面图坐标可部分保存。|整批坐标与布局同事务；跨房间/过期版本拒绝且全量回滚。 [backend/internal/store/room_layout.go:30](/Users/wq/Desktop/dev/dcim/backend/internal/store/room_layout.go:30)|R1专用原子性测试|
|P2-43|Wiki 表单在缓存命中时可能以默认值覆盖配置〔合成〕。|缓存数据初始化，独立脏编辑，未加载禁保存。 [frontend/src/pages/WikiPage.tsx:67](/Users/wq/Desktop/dev/dcim/frontend/src/pages/WikiPage.tsx:67)|R2|
|P3-01|OpenAPI 与实现不一致。|修正三处路径，模板参数声明，说明format=pdf为打印HTML。 [backend/internal/api/openapi.go:10](/Users/wq/Desktop/dev/dcim/backend/internal/api/openapi.go:10)|R1、R3；规范仍是核心子集|
|P3-02|Wiki 内容未变也会升版。|生成时间移出正文，实际正文决定hash/version。 [backend/internal/store/wiki_pg.go:305](/Users/wq/Desktop/dev/dcim/backend/internal/store/wiki_pg.go:305)|R1|
|P3-03|仿真回填速率及事件路径失真。|按实际步长积分；无目标类别跳过，事件走存储/总线。 [backend/internal/simulator/sim.go:33](/Users/wq/Desktop/dev/dcim/backend/internal/simulator/sim.go:33)|R1；Demo完整仿真未运行|
|P3-04|设备时间线允许 200 条，单源仅取 60 条。|每源按请求上限取数，稳定ID排序合并。 [backend/internal/store/device_timeline_pg.go:58](/Users/wq/Desktop/dev/dcim/backend/internal/store/device_timeline_pg.go:58)|R1、R3|
|P3-05|设备导入后总台账不失效〔合成〕。|导入刷新总台账和相关列表。 [frontend/src/pages/CatalogPage.tsx:159](/Users/wq/Desktop/dev/dcim/frontend/src/pages/CatalogPage.tsx:159)|R2|
|P3-06|首次加载失败可能被当作空态或持续加载。|区分首请求失败，提供重试，覆盖总览/机房/告警。 [frontend/src/pages/RacksPage.tsx:108](/Users/wq/Desktop/dev/dcim/frontend/src/pages/RacksPage.tsx:108)|R2|
|P3-07|损坏路由可在错误边界之前抛错〔合成〕。|容错解码并显示无效链接；开发/预览前置校验返回友好400，提供安全返回。 [frontend/src/App.tsx:124](/Users/wq/Desktop/dev/dcim/frontend/src/App.tsx:124)|R2|
|P3-08|未知和维护状态被显示成离线〔合成〕。|区分未知、维护与离线文字/颜色。 [frontend/src/components/ui/StatusBadge.tsx:3](/Users/wq/Desktop/dev/dcim/frontend/src/components/ui/StatusBadge.tsx:3)|R2|
|P3-09|弹层和 SVG 键盘操作不完整。|标题关联、焦点约束/恢复；SVG对象有键盘等效动作。 [frontend/src/components/ui/ModalShell.tsx:24](/Users/wq/Desktop/dev/dcim/frontend/src/components/ui/ModalShell.tsx:24)|R2；浏览器导航键盘通过，完整辅助技术验收未做|
|P3-10|CI 可跳过重点实库及浏览器用例。|独立实库强制入口、真实浏览器/FRESH作业，精简构建与启动验证。 [.github/workflows/ci-build.yml:104](/Users/wq/Desktop/dev/dcim/.github/workflows/ci-build.yml:104)|本机R1、R3、R10；远程CI未运行|
|P3-11|空库验收会复用意外存在的数据。|Fresh先验空业务集合，四模板导入4/0；复用模式显式分开。 [scripts/e2e_smoke.mjs:181](/Users/wq/Desktop/dev/dcim/scripts/e2e_smoke.mjs:181)|R10实际新库通过|
|P3-12|38 个型号不满足文档约定的资源及 schema 形式〔复核〕。|补最小schema；明确动态SVG图像例外。 [catalog/profiles/arista-dcs-7050sx3-48yc8.yaml:44](/Users/wq/Desktop/dev/dcim/catalog/profiles/arista-dcs-7050sx3-48yc8.yaml:44)|R1；99份YAML解析|
|P3-13|指南与当前规模、默认值和路径漂移〔复核〕。|规模99、迁移021、端口/路径/遥测默认/32并发/IndexedDB口径对齐。 [AGENTS.md:18](/Users/wq/Desktop/dev/dcim/AGENTS.md:18)|R9；相对链接核对|

## 回归中额外发现并修复

- 两实例同时首次引导管理员会撞唯一键，导致其中一台启动失败；已改为共享事务锁和原子空表检查，并用不同用户名并发夹具验证只生成一位首管。
- 一次性精简环境曾出现退出后旧JWT仍返回200；已以Token签发时间为下限推进吊销水位，错误不再被忽略，认证读取共享状态，避免实例正向缓存掩盖吊销。隔离脚本旧JWT重放401及同秒重登录通过。
- 验收脚本曾赶上PostgreSQL临时初始化服务退出；改为TCP就绪检查。CDP页面未建body时的测试探针也已容错，未归为产品异常。

## 交付边界和外部验收

本次没有发布、推送镜像、连接真实设备或业务数据库。剩余的外部验收包括：生产存量分区/卷升级、Compose/Nginx/1panel容器链、VM/NATS跨实例遥测、真实SNMP/Modbus/UPS/SSH、S3/SSO和PowerShell、远程CI以及移动端水印/辅助技术/压力场景。上述项目保持未验证。

原生采集当前支持SNMP，边缘编译支持SNMP/Modbus；没有标准能力的兜底型号使用asset-only，其他未支持协议明确返回错误，需要外部适配器。未配置的手动外部同步明确禁用并返回501。备份v3有32MiB附件及64MiB载荷上限，超限明确失败；旧v2包缺失的数据无法补造。Prometheus浮点表示的精度限制仍存在。

报告与进度文件：`docs/repair/FINAL_FIX_REPORT.md`、`docs/repair/FIX_STATUS.md`、`HANDOFF.md`。这些边界不应被解读为生产放行结论。
