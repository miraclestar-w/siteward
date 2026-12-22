//go:build !nodemo

package store

import (
	"context"
	"encoding/json"
	"time"

	"dcim/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// SeedGovernanceDemoData populates realistic multi-city workplace governance workflows if vendors table is empty.
func (s *PGStore) SeedGovernanceDemoData(ctx context.Context) error {
	var cnt int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM vendors`).Scan(&cnt); err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}

	// Lookup rooms
	roomIDByCode := make(map[string]string)
	rows, err := s.Pool.Query(ctx, `SELECT code, id::text FROM locations WHERE type = 'room'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var code, id string
		if rows.Scan(&code, &id) == nil {
			roomIDByCode[code] = id
		}
	}
	rows.Close()
	bjA3F := roomIDByCode["ROOM-BJ-A3F"]
	bjB1F := roomIDByCode["ROOM-BJ-B1F"]
	sh2F := roomIDByCode["ROOM-SH-2F"]
	sz4F := roomIDByCode["ROOM-SZ-4F"]
	if bjA3F == "" {
		return nil
	}

	// Lookup sample devices
	devIDByName := make(map[string]string)
	dRows, _ := s.Pool.Query(ctx, `SELECT name, id::text FROM devices`)
	for dRows.Next() {
		var n, id string
		if dRows.Scan(&n, &id) == nil {
			devIDByName[n] = id
		}
	}
	dRows.Close()

	// 1. Seed Vendors
	insertVendor := func(code, name, svc, contact, phone string, sla int) string {
		v := &domain.Vendor{Code: code, Name: name, ServiceType: svc, ContactName: contact, ContactPhone: phone, SLAHours: sla, Attrs: domain.JSONMap{}}
		_ = s.CreateVendor(ctx, v)
		return v.ID
	}
	vCT := insertVendor("VND-CT", "中国电信政企专线", "carrier", "赵经理", "139-0001-1001", 4)
	vCU := insertVendor("VND-CU", "中国联通政企专线", "carrier", "钱经理", "138-0002-2002", 4)
	vUPS := insertVendor("VND-UPS", "维谛/APC 动力维保服务商", "ups_power", "孙工", "137-0003-3003", 2)
	vCab := insertVendor("VND-CAB", "华北弱电与综合布线团队", "cabling", "周工", "136-0004-4004", 12)
	vAcc := insertVendor("VND-ACC", "门禁安防驻场维保", "access_security", "吴工", "135-0005-5005", 8)

	// 2. Seed additional governance RBAC roles (reviewer, site_owner, vendor_user)
	addUser := func(username, pass, display, role string, vendorID *string, roomIDs []string) {
		hash, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
		var uid string
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO users (username, password_hash, display_name, role, vendor_id)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (username) DO UPDATE SET role = EXCLUDED.role, vendor_id = EXCLUDED.vendor_id
			RETURNING id`, username, string(hash), display, role, vendorID).Scan(&uid)
		if err == nil {
			for _, rid := range roomIDs {
				if rid != "" {
					_, _ = s.Pool.Exec(ctx, `INSERT INTO user_location_scopes (user_id, location_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, uid, rid)
				}
			}
		}
	}
	addUser("reviewer", "reviewer123", "本部治理评审员", "reviewer", nil, nil)
	addUser("site_owner", "owner123", "北京属地负责人", "site_owner", nil, []string{bjA3F, bjB1F})
	addUser("vendor_ups", "vendor123", "动力维保供应商接口人", "vendor", &vUPS, nil)

	// 3. Seed Circuits Ledger (Primary & Backup lines across cities; BJ-B1F intentionally single-line for Risk Score demo!)
	strPtr := func(v string) *string { return &v }
	fltPtr := func(v float64) *float64 { return &v }
	now := time.Now()
	seedCircuit := func(locID, vendorID, carrier, code, role string, bw int, devName, ifName, exp string, failoverSec float64) string {
		var devPtr *string
		if id := devIDByName[devName]; id != "" {
			devPtr = &id
		}
		var cid string
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO circuits (location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, last_failover_sec, last_failover_tested, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::date,$10,$11,'active') RETURNING id`,
			locID, vendorID, carrier, code, role, bw, devPtr, ifName, exp, failoverSec, now.AddDate(0, -1, 0)).Scan(&cid)
		return cid
	}
	cirBJ1 := seedCircuit(bjA3F, vCT, "中国电信", "BJ-CT-DIA-001", "primary", 1000, "BJ-A3F-FW01", "XGigabitEthernet0/0/1", "2027-06-30", 1.8)
	seedCircuit(bjA3F, vCU, "中国联通", "BJ-CU-DIA-002", "backup", 500, "BJ-A3F-FW01", "XGigabitEthernet0/0/2", "2027-06-30", 2.1)
	seedCircuit(bjB1F, vCT, "中国电信", "BJB-CT-DIA-001", "primary", 300, "BJ-B1F-SW01", "XGigabitEthernet0/0/1", "2026-12-31", 0) // single line -> triggers risk score!
	cirSH1 := seedCircuit(sh2F, vCT, "中国电信", "SH-CT-DIA-001", "primary", 1000, "SH-2F-FW01", "XGigabitEthernet0/0/1", "2027-09-30", 2.4)
	seedCircuit(sh2F, vCU, "中国联通", "SH-CU-DIA-002", "backup", 500, "SH-2F-FW01", "XGigabitEthernet0/0/2", "2027-09-30", 2.6)
	seedCircuit(sz4F, vCT, "中国电信", "SZ-CT-DIA-001", "primary", 500, "SZ-4F-SW01", "Ten-GigabitEthernet1/0/49", "2027-03-31", 1.9)
	seedCircuit(sz4F, vCU, "中国联通", "SZ-CU-DIA-002", "backup", 300, "SZ-4F-SW02", "TenGigabitEthernet1/1/1", "2027-03-31", 2.2)

	// 4. Seed UPS-to-Workstation Zones
	seedZone := func(locID, name string, seats int, upsName string, target, actual int) {
		var uPtr *string
		if id := devIDByName[upsName]; id != "" {
			uPtr = &id
		}
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO workplace_zones (location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min)
			VALUES ($1,$2,$3,$4,$5,$6)`, locID, name, seats, uPtr, target, actual)
	}
	seedZone(bjA3F, "3F 研发核心工位区 (A区)", 140, "BJ-A3F-UPS01", 45, 48)
	seedZone(bjA3F, "3F 弱电间核心网络柜", 0, "BJ-A3F-UPS02", 60, 52)
	seedZone(bjB1F, "1F 客服与运维大厅", 85, "BJ-B1F-UPS01", 30, 22)
	seedZone(sh2F, "2F 张江研发工位区", 180, "SH-2F-UPS01", 45, 38)
	seedZone(sz4F, "4F 华南业务办公区", 110, "SZ-4F-UPS01", 30, 35)

	// 5. Seed Approved Versioned Checklist Templates
	seedTpl := func(code, name, cat, desc string, items []domain.ChecklistItemSpec) string {
		raw, _ := json.Marshal(items)
		var id string
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO checklist_templates (code, name, category, version, status, description, items, created_by, approved_by, approved_at)
			VALUES ($1,$2,$3,1,'approved',$4,$5,'admin','reviewer',now()) RETURNING id`,
			code, name, cat, desc, raw).Scan(&id)
		return id
	}
	tplComp := seedTpl("GOV-COMP-01", "多城市职场基础设施综合飞检标准 v1", "comprehensive", "覆盖主备线路切换、UPS 续航、门禁权限清理与机柜标签核对", []domain.ChecklistItemSpec{
		{Key: "NET-01", Category: "network", Title: "主备专线断网自动切换实测", Target: "出口防火墙主备 WAN 口", Method: "拔掉主线网线，秒表+长 ping 记录业务恢复时间", PassCriteria: "切换耗时 ≤ 5 秒，回切无丢包", RequirePhoto: true, MetricUnit: "秒"},
		{Key: "NET-02", Category: "network", Title: "工位随机抽测有线/无线速率与丢包", Target: "办公区随机 3 个工位", Method: "iPerf / 测速平台测试上下行及丢包率", PassCriteria: "丢包率 0%，时延 < 15ms", RequirePhoto: false, MetricUnit: "Mbps"},
		{Key: "PWR-01", Category: "power", Title: "UPS 负载率与电池健康巡检", Target: "机房全部在线式 UPS", Method: "查看 UPS 面板/SNMP 负载率、电池包鼓包情况与续航预估", PassCriteria: "负载 ≤ 70%，无电池告警，覆盖工位达标", RequirePhoto: true, MetricUnit: "%"},
		{Key: "ACC-01", Category: "access", Title: "弱电间门禁权限与离职名单比对", Target: "机房门禁系统导出名单", Method: "导入当月离职名单交叉核对，确认无离职/无关人员权限", PassCriteria: "违规未回收权限 = 0 人", RequirePhoto: false, MetricUnit: "人"},
		{Key: "CAB-01", Category: "cabling", Title: "机柜理线与端口标签（台账 vs 现场）核对", Target: "全部机柜上行口与电源线", Method: "扫码核对机柜内设备资产码及双端线缆标签", PassCriteria: "100% 与台账一致、无飞线堵塞风道", RequirePhoto: true},
	})
	seedTpl("NET-ACC-01", "新职场网络与双线验收细则 v1", "network", "新装修/搬迁职场网络交付验收强制标准", []domain.ChecklistItemSpec{
		{Key: "N1", Category: "network", Title: "双运营商不同物理路由入户核验", Target: "弱电井入户光纤", Method: "核对运营商施工单与入户光缆走向", PassCriteria: "无共管共井单点故障", RequirePhoto: true},
		{Key: "N2", Category: "network", Title: "核心/接入交换机配置归档与只读审计", Target: "全部网管交换机", Method: "确认已接入配置备份且 SNMPv3/只读账号合规", PassCriteria: "配置快照完整无明文弱口令", RequirePhoto: false},
	})
	seedTpl("PWR-ACC-01", "职场 UPS 与后备供电验收细则 v1", "power", "UPS 放电演练、双路供电与工位保障范围核验", []domain.ChecklistItemSpec{
		{Key: "P1", Category: "power", Title: "市电断开切换电池零中断验证", Target: "主 UPS 进线空开", Method: "模拟市电断开 10 分钟观察业务与电池压降", PassCriteria: "IT 负载零重启，续航满足工位清单要求", RequirePhoto: true, MetricUnit: "分钟"},
	})
	seedTpl("ACC-CAB-01", "弱电间门禁与布线安全专项细则 v1", "cabling", "针对飞线、无标签、门禁未闭环专项检查", []domain.ChecklistItemSpec{
		{Key: "C1", Category: "cabling", Title: "机柜前后门锁与门禁联动闭环", Target: "弱电间房门与机柜门", Method: "刷卡测试并核对进出日志留存 ≥ 90 天", PassCriteria: "门锁完好、日志完整可追溯", RequirePhoto: true},
	})

	// 6. Seed Inspections (1 completed for BJ-A3F, 1 in-progress for SH-2F ready for mobile demo!)
	inspBJ := &domain.Inspection{
		Code: "INS-202612-BJ01", LocationID: bjA3F, TemplateID: tplComp, InspectionType: "spot_check",
		ScheduleReason: "routine", Inspector: "admin", ScheduledDate: now.AddDate(0, 0, -12).Format("2006-01-02"),
		Summary: "北京总部 3F 核心机房月度飞检通过，仅发现 1 处理线标签待补齐",
	}
	if err := s.CreateInspection(ctx, inspBJ); err == nil {
		if det, err := s.GetInspectionDetail(ctx, inspBJ.ID); err == nil {
			for idx, it := range det.Items {
				res := "pass"
				val := "1.8 秒"
				if idx == 4 {
					res = "fail"
					val = "3 根跳线缺标签"
				}
				scanTag := "TAG-BJ-A01"
				noteText := "现场实测核验完成"
				_ = s.UpdateInspectionItem(ctx, inspBJ.ID, it.ID, domain.InspectionItemPatch{
					Result:        &res,
					MeasuredValue: &val,
					ScannedCode:   &scanTag,
					Notes:         &noteText,
				})
			}
		}
		_, _, _ = s.CompleteInspection(ctx, inspBJ.ID, "admin", inspBJ.Summary)
	}

	inspSH := &domain.Inspection{
		Code: "INS-202612-SH01", LocationID: sh2F, TemplateID: tplComp, InspectionType: "spot_check",
		ScheduleReason: "risk_priority", Inspector: "admin", ScheduledDate: now.Format("2006-01-02"),
		Summary: "上海张江 2F 汇聚机房现场飞检（进行中，可在手机端继续打卡拍照）",
	}
	_ = s.CreateInspection(ctx, inspSH)

	// 7. Seed Rectifications (overdue critical + open high + submitted waiting verify + verified closed)
	upsSH := devIDByName["SH-2F-UPS01"]
	swBJ := devIDByName["BJ-A3F-SW01"]
	seedRect := func(code, locID, devID, title, desc, scope, risk, owner string, vID *string, dueOffsetDays int, criteria, status string, escalated bool) {
		var dPtr *string
		if devID != "" {
			dPtr = &devID
		}
		due := now.AddDate(0, 0, dueOffsetDays).Format("2006-01-02")
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO rectifications (code, location_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, status, fix_notes, submitted_by, submitted_at, escalated_to_hq, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::date,$11,$12,$13,CASE WHEN $12='submitted' THEN 'vendor_ups' ELSE NULL END,CASE WHEN $12='submitted' THEN now() ELSE NULL END,$14,'admin')`,
			code, locID, dPtr, title, desc, scope, risk, owner, vID, due, criteria, status,
			func() string {
				if status == "submitted" {
					return "已更换老化电池模块并完成 15 分钟带载放电测试，待本部复验"
				}
				return ""
			}(), escalated)
	}
	seedRect("REC-2026-001", sh2F, upsSH, "SH-2F-UPS01 电池组内阻偏高导致续航不足 40 分钟", "实测放电 38 分钟即触发低电量预警，低于 45 分钟目标标准", "上海张江 2F 180 个研发工位", "critical", "王工", &vUPS, -4, "更换全组电池并实测满载续航 ≥ 45 分钟", "open", true)
	seedRect("REC-2026-002", bjB1F, "", "北京数据 B 栋 1F 缺少第二家运营商冗余备份专线", "当前仅有中国电信单线接入，断网无逃生通道", "B 栋 1F 85 个客服与运维工位", "high", "李工", &vCU, -2, "完成联通备份专线开通且主备切换 ≤ 5 秒", "open", true)
	seedRect("REC-2026-003", bjA3F, swBJ, "A02 机柜 3 根上行跳线缺失双端标识牌", "现场飞检发现端口标签与台账未完全对应", "A02 机柜虚拟化宿主机上行链路", "medium", "张工", &vCab, 5, "补齐双端热缩标签并拍照上传复验", "submitted", false)
	seedRect("REC-2026-004", sz4F, "", "华南节点 4F 弱电间 2 名离职人员门禁权限清理", "月度门禁核对发现 2 名上月离职外包人员权限未回收", "深圳 4F 核心弱电间物理安全", "high", "陈工", &vAcc, -10, "门禁系统撤销权限并导出最新名单复核为 0", "verified", false)

	// 8. Seed Incidents (with shared carriers & UPS models to showcase cross-workplace similar-cause search!)
	seedInc := func(code, locID, devID, cirID, vID, title, sev, cat, carrier, model string, seats int, daysAgo, downMin int, root, action, hq string) {
		var dPtr, cPtr, vPtr *string
		if devID != "" {
			dPtr = &devID
		}
		if cirID != "" {
			cPtr = &cirID
		}
		if vID != "" {
			vPtr = &vID
		}
		st := now.AddDate(0, 0, -daysAgo)
		rec := st.Add(time.Duration(downMin) * time.Minute)
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO incidents (code, location_id, device_id, circuit_id, vendor_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,'admin')`,
			code, locID, dPtr, cPtr, vPtr, title, sev, cat, carrier, model, seats, st, rec, downMin, root, action, hq)
	}
	seedInc("INC-2026-011", sh2F, "", cirSH1, vCT, "上海张江中国电信主专线市政施工挖断闪断", "p2", "circuit_outage", "中国电信", "Huawei USG6555E", 180, 18, 4, "市政道路施工挖断园区外光缆，防火墙 2.4 秒自动切至联通备线，部分 VPN 会话重连耗时 4 分钟", "核查电信备路由物理走向，优化 SD-WAN 健康检测间隔", "需本部采购部统一向电信索赔 SLA 违约并要求提供异路由证明")
	seedInc("INC-2026-012", bjA3F, "", cirBJ1, vCT, "北京总部中国电信城域网割接导致国际出口丢包", "p3", "circuit_outage", "中国电信", "Huawei USG6555E", 140, 35, 12, "运营商凌晨割接未提前通知，主线丢包 18% 未触发全断切换", "配置基于丢包率(>3%)的自动主备切换策略", "")
	seedInc("INC-2026-013", sh2F, upsSH, "", vUPS, "上海 2F APC SRT10K UPS 电池自检报警", "p2", "ups_power", "", "APC SRT10KRMXLI", 180, 9, 0, "电池服役满 3.5 年内阻升高，自检提示需更换电池包", "已开立整改单 REC-2026-001 督办更换并排查全国同型号 APC UPS", "请本部审批上海/北京同批次 APC SRT10K 电池集中更换预算")
	seedInc("INC-2026-014", bjA3F, devIDByName["BJ-A3F-UPS02"], "", vUPS, "北京 3F APC SRT10K UPS 市电波动切旁路告警", "p3", "ups_power", "", "APC SRT10KRMXLI", 60, 44, 0, "楼宇配电切换瞬间电压跌落触发 UPS 瞬时切电池保护（零中断）", "复核楼宇市电切换时间并检查同批次 APC 电池健康度", "")

	_ = strPtr
	_ = fltPtr
	return nil
}

// EnsureGovernanceSites groups multi-floor workplace buildings' rooms under workplace 'site' hierarchy nodes
// and flags a renovated workplace so risk aggregation & monthly spot-check planning work cleanly.
func (s *PGStore) EnsureGovernanceSites(ctx context.Context) error {
	siteMappings := []struct {
		buildingCode string
		siteCode     string
		siteName     string
		attrsJSON    string
	}{
		{"BLD-BJ-A", "SITE-BJ-A", "北京总部 A 栋研发职场", `{"owner":"张工","seat_count":420}`},
		{"BLD-BJ-B", "SITE-BJ-B", "北京 B 栋客服运维职场", `{"owner":"李工","seat_count":260}`},
		{"BLD-SH-R", "SITE-SH-ZJ", "上海张江研发中心职场", `{"owner":"王工","seat_count":360}`},
		{"BLD-SZ-S", "SITE-SZ-NQ", "深圳华南节点职场", `{"owner":"陈工","seat_count":210}`},
		{"BLD-HZ-C", "SITE-HZ-YJ", "杭州云研发园职场", `{"owner":"林工","seat_count":240}`},
		{"BLD-CD-W", "SITE-CD-XB", "成都西部智算职场", `{"owner":"周工","seat_count":180}`},
	}

	for _, m := range siteMappings {
		var bldID, siteID string
		_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE code = $1 AND type = 'building' LIMIT 1`, m.buildingCode).Scan(&bldID)
		if bldID == "" {
			continue
		}
		_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE code = $1 LIMIT 1`, m.siteCode).Scan(&siteID)
		if siteID == "" {
			_ = s.Pool.QueryRow(ctx, `
				INSERT INTO locations (parent_id, type, code, name, attrs)
				VALUES ($1, 'site', $2, $3, $4::jsonb)
				RETURNING id::text`, bldID, m.siteCode, m.siteName, m.attrsJSON).Scan(&siteID)
		}
		if siteID != "" {
			_, _ = s.Pool.Exec(ctx, `
				UPDATE locations SET parent_id = $1
				WHERE parent_id = $2 AND type IN ('floor','room') AND id <> $1`, siteID, bldID)
		}
	}

	_, _ = s.Pool.Exec(ctx, `
		UPDATE locations
		SET is_recently_renovated = true, site_event_type = 'renovation', renovation_date = (now() AT TIME ZONE 'Asia/Shanghai')::date - 5
		WHERE code IN ('ROOM-HZ-5F', 'SITE-HZ-YJ') AND is_recently_renovated = false`)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		SELECT id, 'open', 'in_progress', 'vendor_ups', '已领单并安排现场施工整改'
		FROM rectifications r
		WHERE r.code = 'REC-2026-003'
		  AND NOT EXISTS (SELECT 1 FROM rectification_transitions t WHERE t.rectification_id = r.id)`)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		SELECT id, 'in_progress', 'submitted', 'vendor_ups', '已补齐双端热缩标签并提交复验'
		FROM rectifications r
		WHERE r.code = 'REC-2026-003'
		  AND NOT EXISTS (SELECT 1 FROM rectification_transitions t WHERE t.rectification_id = r.id AND t.to_status = 'submitted')`)
	_ = s.SyncLocationLtreePaths(ctx)
	return nil
}
