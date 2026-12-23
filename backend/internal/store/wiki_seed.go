//go:build !nodemo

package store

import (
	"context"

	"dcim/internal/domain"
)

// SeedWikiDemoData populates realistic operational Q&A entries and runs an initial idempotent Wiki archive sync.
func (s *PGStore) SeedWikiDemoData(ctx context.Context) error {
	var cnt int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_qa`).Scan(&cnt); err != nil || cnt > 0 {
		return err
	}

	samples := []domain.KnowledgeQA{
		{
			Code:      "QA-2026-1001",
			Category:  "ups_power",
			Question:  "巡检发现机房 UPS 宣称双电源冗余，如何现场核查是否为「伪双电」？",
			AnswerMD:  "1. 在「供电路线图」与机柜后部追踪交换机/核心设备的 A、B 两路电源线走向；\n2. 核对两路输入最终是否真正汇入**同一台物理 UPS 主机**或同一台单路市电空气开关；\n3. 合规标准：双路负载应分别挂接不同物理 UPS/市电回路（A/B 独立空开），平台中同源设备已自动标记为 `pseudo_redundant` 告警项。",
			Tags:      []string{"伪双电", "UPS供电", "飞检红线"},
			CreatedBy: "reviewer",
			UpdatedBy: "reviewer",
		},
		{
			Code:        "QA-2026-1002",
			Category:    "ups_power",
			Question:    "APC SRT10K UPS 电池自检报警且实测满载续航低于 45 分钟怎么处理？",
			AnswerMD:    "**处理口诀：先核带载率 → 测单节内阻 → 同批次跨职场排查。**\n\n1. 先导出近期市电带载率曲线，确认未超额 70% 长期运行；\n2. 安排维保商使用内阻仪逐节检测 192V 电池包，替换超标模块；\n3. 闭环前必须补做不少于 15 分钟带载实测放电并拍照上传，复验人不能与提交人为同一账号。",
			Tags:        []string{"APC-UPS", "电池续航", "故障沉淀"},
			DeviceModel: "APC SRT10KRMXLI",
			CreatedBy:   "admin",
			UpdatedBy:   "admin",
		},
		{
			Code:        "QA-2026-1003",
			Category:    "circuit_outage",
			Question:    "运营商割接导致主专线持续高丢包（15%~20%）但物理口未 Down，为什么双线没有自动切换？",
			AnswerMD:    "1. 默认 BFD/接口物理 Down 触发仅感知物理断纤，对城域网劣化（半断网）无效；\n2. 须在出口防火墙（如 Huawei USG6555E）上配置 **NQA / SLA 连续丢包率阈值 (>3%) 联动路由权重切换**；\n3. 月度验收必须做「模拟拔主线 / NQA 超阈」切换实测，切换耗时须 ≤ 5 秒。",
			Tags:        []string{"专线主备切换", "丢包不切换", "中国电信"},
			DeviceModel: "Huawei USG6555E",
			Carrier:     "中国电信",
			CreatedBy:   "admin",
			UpdatedBy:   "admin",
		},
		{
			Code:      "QA-2026-1004",
			Category:  "access_control",
			Question:  "月度门禁合规核对出现「重名员工误判」或「外包已离职仍可刷卡」如何消除漏洞？",
			AnswerMD:  "1. 导出的门禁持卡名单与人事离职名单均建议采用 **工号唯一匹配（第 3 列填写工号，如 `张三,研发部,E10023`）**；\n2. 平台核对工具优先识别工号精确命中，若确实缺少工号才降级到姓名精确词匹配；\n3. 发现未回收门禁必须在 24 小时内注销并留存系统撤销截图。",
			Tags:      []string{"门禁审计", "离职清退", "工号匹配"},
			CreatedBy: "reviewer",
			UpdatedBy: "reviewer",
		},
		{
			Code:      "QA-2026-1005",
			Category:  "governance_policy",
			Question:  "职场整改单被拒绝自提自验、以及现场照片必须带水印的原因是什么？",
			AnswerMD:  "- **禁止自提自验**：防止属地负责人或提交人自己提交整改说明后直接自我审批关闭，复验必须由独立的本部评审人或管理员把关，每步流转永久记入审计流水；\n- **防伪水印与离线暂存**：移动端上传照片自动在前端压印「职场编码 / 飞检单号 / 拍摄时间戳」，防止挪用历史旧图；弱电间无网时草稿保留在本地队列，信号恢复后一键补传。",
			Tags:      []string{"治理制度", "防伪水印", "独立复验"},
			CreatedBy: "admin",
			UpdatedBy: "admin",
		},
		{
			Code:      "QA-2026-1006",
			Category:  "cabling",
			Question:  "核心上联跳线与 ODF 光配线架在验收时重点查哪些台账字段？",
			AnswerMD:  "1. 双端必须具备**机打印热缩标签**，格式统一为 `[本端设备-端口] <-> [对端设备-端口] / [光缆编号]`；\n2. 48 芯 ODF 须核对已熔接芯数与工位/上联去向一一对应，禁止私拉飞线未登记台账。",
			Tags:      []string{"ODF", "综合布线", "双端标签"},
			CreatedBy: "reviewer",
			UpdatedBy: "reviewer",
		},
	}

	for i := range samples {
		if err := s.CreateQA(ctx, &samples[i]); err != nil {
			return err
		}
	}

	_, _ = s.SyncWiki(ctx, "admin", "global", nil, "admin", "seed", false)
	return nil
}
