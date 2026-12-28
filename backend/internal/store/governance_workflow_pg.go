package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
)

// --- Checklist Templates ---

var (
	ErrChecklistNotFound = domain.ErrChecklistNotFound
	ErrChecklistNotDraft = domain.ErrChecklistNotDraft
)

const insertChecklistSQL = `
	INSERT INTO checklist_templates (code, name, category, version, status, description, items, created_by)
	VALUES ($1,$2,$3,$4,'draft',$5,$6,$7) RETURNING id, created_at`

func (s *PGStore) ListChecklists(ctx context.Context) ([]domain.ChecklistTemplate, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at
		FROM checklist_templates ORDER BY category, code, version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ChecklistTemplate, 0)
	for rows.Next() {
		var t domain.ChecklistTemplate
		var raw []byte
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Category, &t.Version, &t.Status, &t.Description,
			&raw, &t.CreatedBy, &t.ApprovedBy, &t.ApprovedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &t.Items); err != nil {
			return nil, err
		}
		if t.Items == nil {
			t.Items = []domain.ChecklistItemSpec{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) GetChecklist(ctx context.Context, id string) (*domain.ChecklistTemplate, error) {
	var t domain.ChecklistTemplate
	var raw []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at
		FROM checklist_templates WHERE id = $1`, id).Scan(
		&t.ID, &t.Code, &t.Name, &t.Category, &t.Version, &t.Status, &t.Description,
		&raw, &t.CreatedBy, &t.ApprovedBy, &t.ApprovedAt, &t.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(raw, &t.Items)
	return &t, nil
}

func (s *PGStore) CreateChecklist(ctx context.Context, t *domain.ChecklistTemplate) error {
	raw, _ := json.Marshal(t.Items)
	t.Status = "draft"
	if t.Version <= 0 {
		t.Version = 1
	}
	return s.Pool.QueryRow(ctx, insertChecklistSQL,
		t.Code, t.Name, t.Category, t.Version, t.Description, raw, t.CreatedBy).Scan(&t.ID, &t.CreatedAt)
}

func (s *PGStore) UpdateChecklistDraft(ctx context.Context, id string, t *domain.ChecklistTemplate) (*domain.ChecklistTemplate, error) {
	existing, err := s.GetChecklist(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing.Status != "draft" {
		return nil, fmt.Errorf("checklist %s is %s and cannot be modified in place; clone a new version instead", existing.Code, existing.Status)
	}
	raw, _ := json.Marshal(t.Items)
	code := strings.TrimSpace(t.Code)
	if code == "" {
		code = existing.Code
	}
	cat := strings.TrimSpace(t.Category)
	if cat == "" {
		cat = existing.Category
	}
	var out domain.ChecklistTemplate
	var outRaw []byte
	err = s.Pool.QueryRow(ctx, `
		UPDATE checklist_templates
		SET code = $2, name = $3, category = $4, description = $5, items = $6
		WHERE id = $1 AND status = 'draft'
		RETURNING id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at`,
		id, code, strings.TrimSpace(t.Name), cat, strings.TrimSpace(t.Description), raw,
	).Scan(
		&out.ID, &out.Code, &out.Name, &out.Category, &out.Version, &out.Status, &out.Description,
		&outRaw, &out.CreatedBy, &out.ApprovedBy, &out.ApprovedAt, &out.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(outRaw, &out.Items)
	return &out, nil
}

func (s *PGStore) CloneChecklist(ctx context.Context, sourceID, mode, newCode, newName, createdBy string) (*domain.ChecklistTemplate, error) {
	src, err := s.GetChecklist(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	targetCode := strings.TrimSpace(newCode)
	targetVersion := 1
	targetName := strings.TrimSpace(newName)
	var tx pgx.Tx
	if mode == "copy" {
		if targetCode == "" {
			targetCode = fmt.Sprintf("%s-COPY-%d", src.Code, time.Now().Unix()%10000)
		}
		if targetName == "" {
			targetName = src.Name + "（副本）"
		}
	} else {
		// Serialize version allocation across control-plane instances by template code.
		targetCode = src.Code
		tx, err = s.Pool.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7042010, hashtext($1))`, targetCode); err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM checklist_templates WHERE code = $1`, targetCode).Scan(&targetVersion); err != nil {
			return nil, err
		}
		if targetName == "" {
			targetName = src.Name
		}
	}
	clone := &domain.ChecklistTemplate{
		Code:        targetCode,
		Name:        targetName,
		Category:    src.Category,
		Version:     targetVersion,
		Status:      "draft",
		Description: src.Description,
		Items:       src.Items,
		CreatedBy:   createdBy,
	}
	if tx != nil {
		raw, err := json.Marshal(clone.Items)
		if err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, insertChecklistSQL,
			clone.Code, clone.Name, clone.Category, clone.Version, clone.Description, raw, clone.CreatedBy,
		).Scan(&clone.ID, &clone.CreatedAt); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
	} else if err := s.CreateChecklist(ctx, clone); err != nil {
		return nil, err
	}
	return clone, nil
}

func (s *PGStore) SetChecklistArchive(ctx context.Context, id string, archived bool) (*domain.ChecklistTemplate, error) {
	existing, err := s.GetChecklist(ctx, id)
	if err != nil {
		return nil, err
	}
	nextStatus := "archived"
	if !archived {
		if existing.ApprovedBy != nil && *existing.ApprovedBy != "" {
			if err := domain.ValidateChecklistPublication(existing.Items); err != nil {
				return nil, err
			}
			nextStatus = "approved"
		} else {
			nextStatus = "draft"
		}
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE checklist_templates SET status = $2 WHERE id = $1`, id, nextStatus); err != nil {
		return nil, err
	}
	return s.GetChecklist(ctx, id)
}

func (s *PGStore) DeleteChecklistDraft(ctx context.Context, id string) error {
	existing, err := s.GetChecklist(ctx, id)
	if err != nil {
		return err
	}
	if existing.Status != "draft" {
		return fmt.Errorf("only draft checklists can be deleted; archive approved templates instead")
	}
	var refs int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM inspections WHERE template_id = $1`, id).Scan(&refs); err == nil && refs > 0 {
		return fmt.Errorf("checklist is referenced by %d inspection(s) and cannot be deleted", refs)
	}
	_, err = s.Pool.Exec(ctx, `DELETE FROM checklist_templates WHERE id = $1 AND status = 'draft'`, id)
	return err
}

func (s *PGStore) ApproveChecklist(ctx context.Context, id, approver string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var raw []byte
	var status string
	err = tx.QueryRow(ctx, `SELECT items, status FROM checklist_templates WHERE id=$1 FOR UPDATE`, id).Scan(&raw, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrChecklistNotFound
	}
	if err != nil {
		return err
	}
	if status != "draft" {
		return ErrChecklistNotDraft
	}
	var items []domain.ChecklistItemSpec
	if err := json.Unmarshal(raw, &items); err != nil {
		return err
	}
	if err := domain.ValidateChecklistPublication(items); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE checklist_templates SET status='approved', approved_by=$2, approved_at=now() WHERE id=$1`, id, approver); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// BuiltinChecklistTemplates returns the 4 curated starter governance checklist templates
// (network, power, access, cabling) used for empty-DB cold-start onboarding.
func BuiltinChecklistTemplates() []domain.ChecklistTemplate {
	return []domain.ChecklistTemplate{
		{
			Code:        "STD-NET-01",
			Name:        "职场网络与双专线验收标准",
			Category:    "network",
			Version:     1,
			Status:      "approved",
			Description: "适用于多城市办公职场核心出口、双运营商专线冗余与无线网络基线飞检。",
			Items: []domain.ChecklistItemSpec{
				{
					Key:          "net-01",
					Category:     "network",
					Title:        "双运营商专线物理路由与入楼井道分离",
					Target:       "主备互联网/MPLS 专线光端机及尾纤",
					Method:       "核对运营商竣工路由图并现场核查弱电井入户光纤走向",
					PassCriteria: "主备专线来自不同运营商且无共用单点光猫或同一跳纤盘",
					RequirePhoto: true,
				},
				{
					Key:          "net-02",
					Category:     "network",
					Title:        "核心防火墙/路由器双机 HA 倒换验证",
					Target:       "职场核心出口防火墙 / 汇聚交换机",
					Method:       "检查 HA 同步状态并核对最近 90 天切换演练记录",
					PassCriteria: "主备状态 Active/Standby 正常，倒换丢包不超过 3 个 ICMP 包",
					RequirePhoto: false,
				},
				{
					Key:          "net-03",
					Category:     "network",
					Title:        "办公网 / 访客网 / 物联网 VLAN 隔离与合规",
					Target:       "接入交换机与无线控制器 SSID 策略",
					Method:       "在访客 SSID 尝试访问内网管理段与核心机房网段",
					PassCriteria: "访客与 IoT 终端无法互通内网核心段及设备管理口",
					RequirePhoto: false,
				},
				{
					Key:          "net-04",
					Category:     "network",
					Title:        "专线光衰与丢包率基线检测",
					Target:       "核心上联光模块与广域网链路",
					Method:       "查看光模块收发功率及连续 100 次 Ping 抖动/丢包",
					PassCriteria: "光功率在 -18 dBm ~ -3 dBm 区间，丢包率 0%",
					RequirePhoto: false,
					MetricUnit:   "dBm",
				},
			},
		},
		{
			Code:        "STD-PWR-01",
			Name:        "弱电间供电、UPS 与温湿度基线标准",
			Category:    "power",
			Version:     1,
			Status:      "approved",
			Description: "覆盖机房市电双路/UPS 备电、配电接地与空调温湿度/漏水动环基线核查。",
			Items: []domain.ChecklistItemSpec{
				{
					Key:          "pwr-01",
					Category:     "power",
					Title:        "机柜双路 PDU 电源隔离与空开标识完整",
					Target:       "机柜 A/B 路 PDU 与配电箱断路器",
					Method:       "现场核查双电源设备是否分接不同 PDU 且每个空开有清晰回路标签",
					PassCriteria: "无双电源插在同一插排的伪冗余，配电标签与台账一致",
					RequirePhoto: true,
				},
				{
					Key:          "pwr-02",
					Category:     "power",
					Title:        "UPS 负载率与电池备电健康度检查",
					Target:       "机房 UPS 主机与电池柜",
					Method:       "读取面板负载百分比、告警日志及最近一次放电测试记录",
					PassCriteria: "负载率 ≤ 70%，无电池老化/旁路告警，满载备电 ≥ 30 分钟",
					RequirePhoto: true,
					MetricUnit:   "%",
				},
				{
					Key:          "pwr-03",
					Category:     "power",
					Title:        "机柜接地铜排与静电防护合规",
					Target:       "机柜门板、立柱与机房等电位接地铜排",
					Method:       "目视检查接地跨接线紧固状态，确认无悬空或锈蚀",
					PassCriteria: "所有机柜与桥架可靠接地，无私拉民用插线板",
					RequirePhoto: false,
				},
				{
					Key:          "pwr-04",
					Category:     "power",
					Title:        "机房温湿度与精密空调排水/漏水检测",
					Target:       "机房冷通道温湿度计与空调排水管周边",
					Method:       "核对当前温度、相对湿度并检查地面与天花板有无冷凝水渍",
					PassCriteria: "温度 18~26℃，湿度 35%~65%，空调排水畅通无渗水",
					RequirePhoto: false,
					MetricUnit:   "℃",
				},
			},
		},
		{
			Code:        "STD-ACC-01",
			Name:        "弱电间门禁与人员离职权限核查标准",
			Category:    "access",
			Version:     1,
			Status:      "approved",
			Description: "强化机房物理门禁最小权限、视频留存与离职/外包人员门禁回收审计。",
			Items: []domain.ChecklistItemSpec{
				{
					Key:          "acc-01",
					Category:     "access",
					Title:        "弱电间门禁常闭、闭门器有效且无虚掩",
					Target:       "核心机房 / 楼层弱电间出入口门禁",
					Method:       "测试刷卡开门后自动闭锁及开门超时声光告警",
					PassCriteria: "门锁可靠吸合，无门挡抵门或门禁常开现象",
					RequirePhoto: true,
				},
				{
					Key:          "acc-02",
					Category:     "access",
					Title:        "离职及转岗人员机房门禁权限零残留",
					Target:       "门禁授权名单与 HR 离职名单交叉核对",
					Method:       "使用 SiteWard 门禁离职交叉比对工具核查当前有效卡号",
					PassCriteria: "离职/转岗人员未回收权限数量为 0",
					RequirePhoto: false,
				},
				{
					Key:          "acc-03",
					Category:     "access",
					Title:        "机房视频监控覆盖出入口且录像留存 ≥ 30 天",
					Target:       "机房安防摄像头与 NVR 存储",
					Method:       "抽检 30 天前录像回放并确认画面无遮挡、时间同步",
					PassCriteria: "出入口与主通道清晰可见，回放天数 ≥ 30 天",
					RequirePhoto: false,
					MetricUnit:   "天",
				},
				{
					Key:          "acc-04",
					Category:     "access",
					Title:        "机柜前后门锁具完好与外包进出登记",
					Target:       "机柜门锁、钥匙保管箱与纸质/电子进出登记簿",
					Method:       "抽查核心机柜锁定状态及近 30 天运营商/维保进出记录",
					PassCriteria: "机柜钥匙专人保管，第三方人员全程陪同并留存工单记录",
					RequirePhoto: false,
				},
			},
		},
		{
			Code:        "STD-CAB-01",
			Name:        "机柜综合布线与资产标识标准",
			Category:    "cabling",
			Version:     1,
			Status:      "approved",
			Description: "规范机柜强弱电走线、端口双端标签、风道盲板与资产扫码贴纸一致性。",
			Items: []domain.ChecklistItemSpec{
				{
					Key:          "cab-01",
					Category:     "cabling",
					Title:        "强弱电桥架分离与跳线理线规范",
					Target:       "机柜垂直理线槽与顶部桥架",
					Method:       "检查电源线与网线/光纤是否分侧绑扎，无飞线遮挡面板",
					PassCriteria: "强弱电分离走线，跳线长度适中无重力拉扯接口",
					RequirePhoto: true,
				},
				{
					Key:          "cab-02",
					Category:     "cabling",
					Title:        "设备与主干跳线双端标签清晰且与台账一致",
					Target:       "核心设备资产二维码标签与上联光纤/网线两端标签",
					Method:       "随机抽检 5 台设备扫码核对 U 位、IP 及端口对端记录",
					PassCriteria: "抽检设备台账一致率 100%，无缺失或褪色标签",
					RequirePhoto: true,
				},
				{
					Key:          "cab-03",
					Category:     "cabling",
					Title:        "机房内无纸箱杂物堆放与空 U 位风道规范",
					Target:       "机柜内部空位与机房地面/角落",
					Method:       "现场检查消防通道、机柜底部及静电地板周边",
					PassCriteria: "零纸箱/易燃包装物堆放，高密机柜空 U 位按需加装盲板",
					RequirePhoto: true,
				},
				{
					Key:          "cab-04",
					Category:     "cabling",
					Title:        "光纤尾纤盘纤与弯曲半径合规",
					Target:       "ODF 配线架与核心光口尾纤",
					Method:       "检查尾纤有无死折、挤压或未盖防尘帽的空闲光口",
					PassCriteria: "光纤弯曲半径 ≥ 30mm，闲置光口防尘帽齐全",
					RequirePhoto: false,
				},
			},
		},
	}
}

// ImportBuiltinChecklists idempotently inserts the 4 curated starter checklist templates
// as approved v1 standards without duplicating existing (code, version) rows.
func (s *PGStore) ImportBuiltinChecklists(ctx context.Context, actor string) (domain.BuiltinChecklistImportResult, error) {
	if strings.TrimSpace(actor) == "" {
		actor = "admin"
	}
	builtins := BuiltinChecklistTemplates()
	res := domain.BuiltinChecklistImportResult{
		TotalBuiltin: len(builtins),
		Items:        make([]domain.ChecklistTemplate, 0, len(builtins)),
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	codes := make([]string, 0, len(builtins))
	for _, tpl := range builtins {
		codes = append(codes, tpl.Code)
		raw, _ := json.Marshal(tpl.Items)
		tag, err := tx.Exec(ctx, `
			INSERT INTO checklist_templates
				(code, name, category, version, status, description, items, created_by, approved_by, approved_at)
			VALUES ($1,$2,$3,$4,'approved',$5,$6,$7,$7,now())
			ON CONFLICT (code, version) DO NOTHING`,
			tpl.Code, tpl.Name, tpl.Category, tpl.Version, tpl.Description, raw, actor)
		if err != nil {
			return res, err
		}
		if tag.RowsAffected() > 0 {
			res.InsertedCount++
		} else {
			res.SkippedCount++
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at
		FROM checklist_templates
		WHERE code = ANY($1) AND version = 1
		ORDER BY code`, codes)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var t domain.ChecklistTemplate
		var raw []byte
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Category, &t.Version, &t.Status, &t.Description,
			&raw, &t.CreatedBy, &t.ApprovedBy, &t.ApprovedAt, &t.CreatedAt); err != nil {
			rows.Close()
			return res, err
		}
		_ = json.Unmarshal(raw, &t.Items)
		res.Items = append(res.Items, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	return res, nil
}

// --- Inspections & Items ---

func (s *PGStore) ListInspections(ctx context.Context, locationID string, scope *domain.ScopeFilter) ([]domain.Inspection, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id, i.code, i.location_id, l.name, i.template_id, t.name, i.inspection_type, i.schedule_reason,
		       i.status, i.inspector, to_char(i.scheduled_date, 'YYYY-MM-DD'), i.completed_at, i.score_pct, i.summary, i.created_at,
		       (SELECT count(*) FROM inspection_items ii WHERE ii.inspection_id = i.id AND ii.result = 'pass'),
		       (SELECT count(*) FROM inspection_items ii WHERE ii.inspection_id = i.id AND ii.result = 'fail'),
		       (SELECT count(*) FROM inspection_items ii WHERE ii.inspection_id = i.id)
		FROM inspections i
		JOIN locations l ON l.id = i.location_id
		JOIN checklist_templates t ON t.id = i.template_id
		WHERE ($1 = '' OR i.location_id::text = $1)
		ORDER BY i.scheduled_date DESC, i.created_at DESC`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Inspection, 0)
	for rows.Next() {
		var ins domain.Inspection
		if err := rows.Scan(&ins.ID, &ins.Code, &ins.LocationID, &ins.LocationName, &ins.TemplateID, &ins.TemplateName,
			&ins.InspectionType, &ins.ScheduleReason, &ins.Status, &ins.Inspector, &ins.ScheduledDate, &ins.CompletedAt,
			&ins.ScorePct, &ins.Summary, &ins.CreatedAt, &ins.PassCount, &ins.FailCount, &ins.TotalCount); err != nil {
			return nil, err
		}
		if !scope.AllowsLocation(ins.LocationID) {
			continue
		}
		ins.ExcludeEmptyScore()
		out = append(out, ins)
	}
	return out, rows.Err()
}

func (s *PGStore) GetInspectionDetail(ctx context.Context, id string) (*domain.Inspection, error) {
	var ins domain.Inspection
	err := s.Pool.QueryRow(ctx, `
		SELECT i.id, i.code, i.location_id, l.name, i.template_id, t.name, i.inspection_type, i.schedule_reason,
		       i.status, i.inspector, to_char(i.scheduled_date, 'YYYY-MM-DD'), i.completed_at, i.score_pct, i.summary, i.created_at
		FROM inspections i
		JOIN locations l ON l.id = i.location_id
		JOIN checklist_templates t ON t.id = i.template_id
		WHERE i.id = $1`, id).Scan(
		&ins.ID, &ins.Code, &ins.LocationID, &ins.LocationName, &ins.TemplateID, &ins.TemplateName,
		&ins.InspectionType, &ins.ScheduleReason, &ins.Status, &ins.Inspector, &ins.ScheduledDate, &ins.CompletedAt,
		&ins.ScorePct, &ins.Summary, &ins.CreatedAt)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, inspection_id, item_key, category, title, target, method, pass_criteria, require_photo,
		       result, measured_value, scanned_code, notes, photo_urls, updated_at
		FROM inspection_items WHERE inspection_id = $1 ORDER BY item_key`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it domain.InspectionItem
		var photosRaw []byte
		if err := rows.Scan(&it.ID, &it.InspectionID, &it.ItemKey, &it.Category, &it.Title, &it.Target, &it.Method,
			&it.PassCriteria, &it.RequirePhoto, &it.Result, &it.MeasuredValue, &it.ScannedCode, &it.Notes, &photosRaw, &it.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(photosRaw, &it.PhotoURLs)
		ins.TotalCount++
		if it.Result == "pass" {
			ins.PassCount++
		} else if it.Result == "fail" {
			ins.FailCount++
		}
		ins.Items = append(ins.Items, it)
	}
	ins.ExcludeEmptyScore()
	return &ins, rows.Err()
}

func (s *PGStore) nextSeqCode(ctx context.Context, prefix, seqName string) string {
	var seq int64
	if err := s.Pool.QueryRow(ctx, "SELECT nextval('"+seqName+"')").Scan(&seq); err == nil && seq > 0 {
		return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102"), seq)
	}
	return fmt.Sprintf("%s-%s-%06d", prefix, time.Now().Format("20060102"), time.Now().UnixNano()%1000000)
}

var ErrInspectionTemplateUnavailable = domain.ErrInspectionTemplateUnavailable

func (s *PGStore) CreateInspection(ctx context.Context, ins *domain.Inspection) error {
	if ins.TemplateID == "" {
		return ErrInspectionTemplateUnavailable
	}
	if ins.Code == "" {
		ins.Code = s.nextSeqCode(ctx, "INS", "seq_inspection_code")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rawItems []byte
	var tplCat string
	if err := tx.QueryRow(ctx, `SELECT category, items FROM checklist_templates WHERE id = $1 AND status = 'approved' FOR SHARE`, ins.TemplateID).Scan(&tplCat, &rawItems); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInspectionTemplateUnavailable
		}
		return fmt.Errorf("load checklist template: %w", err)
	}
	var specs []domain.ChecklistItemSpec
	if err := json.Unmarshal(rawItems, &specs); err != nil {
		return fmt.Errorf("decode checklist template: %w", err)
	}
	if domain.ValidateChecklistPublication(specs) != nil {
		return ErrInspectionTemplateUnavailable
	}
	if ins.InspectionType == "" {
		ins.InspectionType = "spot_check"
	}
	if ins.ScheduledDate == "" {
		ins.ScheduledDate = time.Now().Format("2006-01-02")
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO inspections (code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, summary)
		VALUES ($1,$2,$3,$4,COALESCE(NULLIF($5,''),'routine'),'in_progress',$6,$7::date,$8) RETURNING id, created_at`,
		ins.Code, ins.LocationID, ins.TemplateID, ins.InspectionType, ins.ScheduleReason, ins.Inspector, ins.ScheduledDate, ins.Summary,
	).Scan(&ins.ID, &ins.CreatedAt); err != nil {
		return err
	}
	if len(specs) > 0 {
		itemBatch := &pgx.Batch{}
		for _, sp := range specs {
			cat := sp.Category
			if cat == "" {
				cat = tplCat
			}
			itemBatch.Queue(`
				INSERT INTO inspection_items (inspection_id, item_key, category, title, target, method, pass_criteria, require_photo)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				ins.ID, sp.Key, cat, sp.Title, sp.Target, sp.Method, sp.PassCriteria, sp.RequirePhoto)
		}
		br := tx.SendBatch(ctx, itemBatch)
		for range specs {
			if _, execErr := br.Exec(); execErr != nil {
				_ = br.Close()
				return execErr
			}
		}
		_ = br.Close()
	}
	return tx.Commit(ctx)
}

// UpdateInspectionItem enforces parent inspection FOR SHARE lock against concurrent CompleteInspection,
// prevents cross-inspection IDOR, and uses pointer fields so omitted inputs preserve existing values.
func (s *PGStore) UpdateInspectionItem(ctx context.Context, inspectionID, itemID string, patch domain.InspectionItemPatch) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var parentStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM inspections WHERE id = $1 FOR SHARE`, inspectionID).Scan(&parentStatus); err != nil {
		return fmt.Errorf("inspection not found")
	}
	if parentStatus == "completed" {
		return fmt.Errorf("forbidden: 飞检单已完成归档，现场检查项已锁定不可篡改")
	}
	var photosJSON []byte
	if patch.PhotoURLs != nil || patch.RemovePhotoURLs != nil {
		// Lock the item before merging so uploads based on an older client snapshot
		// cannot discard photos committed by another client.
		var currentJSON []byte
		if err := tx.QueryRow(ctx, `SELECT photo_urls FROM inspection_items WHERE id = $1 AND inspection_id = $2 FOR UPDATE`, itemID, inspectionID).Scan(&currentJSON); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("inspection item not found in this inspection")
			}
			return err
		}
		var current []string
		if err := json.Unmarshal(currentJSON, &current); err != nil {
			return err
		}
		removed := make(map[string]bool)
		if patch.RemovePhotoURLs != nil {
			for _, url := range *patch.RemovePhotoURLs {
				removed[url] = true
			}
		}
		if patch.PhotoURLs != nil {
			current = append(current, (*patch.PhotoURLs)...)
		}
		photos := make([]string, 0, len(current))
		seen := make(map[string]bool, len(current))
		for _, url := range current {
			if !removed[url] && !seen[url] {
				photos = append(photos, url)
				seen[url] = true
			}
		}
		photosJSON, err = json.Marshal(photos)
		if err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE inspection_items
		SET result = COALESCE(NULLIF($3,''), result),
		    measured_value = COALESCE($4, measured_value),
		    scanned_code = COALESCE($5, scanned_code),
		    notes = COALESCE($6, notes),
		    photo_urls = COALESCE($7::jsonb, photo_urls),
		    updated_at = now()
		WHERE id = $1 AND inspection_id = $2`,
		itemID, inspectionID, patch.Result, patch.MeasuredValue, patch.ScannedCode, patch.Notes, photosJSON)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("inspection item not found in this inspection")
	}
	return tx.Commit(ctx)
}

// CompleteInspection enforces completion preconditions (no pending items; required photos present),
// calculates score, marks inspection completed, and automatically opens draft rectifications for failed items.
func (s *PGStore) CompleteInspection(ctx context.Context, id, actor, summary string) (domain.InspectionScore, int, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.InspectionScore{}, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locID, curStatus, inspCode string
	if err := tx.QueryRow(ctx, `SELECT location_id::text, status, code FROM inspections WHERE id = $1 FOR UPDATE`, id).Scan(&locID, &curStatus, &inspCode); err != nil {
		return domain.InspectionScore{}, 0, fmt.Errorf("inspection not found")
	}
	if curStatus == "completed" {
		return domain.InspectionScore{}, 0, fmt.Errorf("检查单已归档，不可重复提交")
	}

	var pendingCnt, missingPhotoCnt, passCnt, totalApplicable int
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE result = 'pending'),
			count(*) FILTER (WHERE require_photo = true AND result IN ('pass','fail') AND jsonb_array_length(photo_urls) = 0),
			count(*) FILTER (WHERE result = 'pass'),
			count(*) FILTER (WHERE result IN ('pass','fail'))
		FROM inspection_items WHERE inspection_id = $1`, id).Scan(&pendingCnt, &missingPhotoCnt, &passCnt, &totalApplicable); err != nil {
		return domain.InspectionScore{}, 0, err
	}
	if pendingCnt > 0 {
		return domain.InspectionScore{}, 0, fmt.Errorf("仍有 %d 项处于待检查状态，无法完成归档", pendingCnt)
	}
	if missingPhotoCnt > 0 {
		return domain.InspectionScore{}, 0, fmt.Errorf("仍有 %d 项必拍核验项尚未上传现场照片证据", missingPhotoCnt)
	}

	score := domain.ScoreInspection(passCnt, totalApplicable-passCnt)
	if _, err := tx.Exec(ctx, `
		UPDATE inspections SET status = 'completed', completed_at = now(), score_pct = $2, summary = COALESCE(NULLIF($3,''), summary)
		WHERE id = $1`, id, score.ScorePct, summary); err != nil {
		return domain.InspectionScore{}, 0, err
	}

	// Backend-guaranteed auto creation of draft rectifications for failed inspection items
	fRows, err := tx.Query(ctx, `
		SELECT ii.id::text, ii.title, ii.target, ii.pass_criteria, ii.notes, ii.measured_value
		FROM inspection_items ii
		WHERE ii.inspection_id = $1 AND ii.result = 'fail'
		  AND NOT EXISTS (SELECT 1 FROM rectifications r WHERE r.inspection_item_id = ii.id)`, id)
	if err != nil {
		return domain.InspectionScore{}, 0, err
	}
	type failRow struct{ id, title, target, criteria, notes, measured string }
	var fails []failRow
	for fRows.Next() {
		var fr failRow
		if err := fRows.Scan(&fr.id, &fr.title, &fr.target, &fr.criteria, &fr.notes, &fr.measured); err != nil {
			fRows.Close()
			return domain.InspectionScore{}, 0, err
		}
		fails = append(fails, fr)
	}
	if err := fRows.Err(); err != nil {
		return domain.InspectionScore{}, 0, err
	}
	fRows.Close()

	today := time.Now().In(ShanghaiLoc)
	dueDate := today.AddDate(0, 0, 7).Format("2006-01-02")
	autoRects := 0
	for _, fr := range fails {
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('seq_rectification_code')`).Scan(&seq); err != nil {
			return domain.InspectionScore{}, 0, err
		}
		recCode := fmt.Sprintf("REC-%s-%04d", today.Format("20060102"), seq)
		desc := strings.TrimSpace(fmt.Sprintf("[%s] %s · 实测: %s · %s", inspCode, fr.target, fr.measured, fr.notes))
		var recID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO rectifications (code, location_id, inspection_id, inspection_item_id, title, description, impact_scope, risk_level, owner_name, due_date, verify_criteria, status, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'high',$8,$9::date,$10,'open',$8) RETURNING id::text`,
			recCode, locID, id, fr.id, fr.title+"（检查不合格待整改）", desc, fr.target, actor, dueDate, fr.criteria).Scan(&recID); err != nil {
			return domain.InspectionScore{}, 0, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
			VALUES ($1,'','open',$2,$3)`, recID, actor, "检查归档自动生成整改单"); err != nil {
			return domain.InspectionScore{}, 0, err
		}
		autoRects++
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.InspectionScore{}, 0, err
	}
	return score, autoRects, nil
}

// --- Rectifications (Scoped by vendor & location!) ---

func (s *PGStore) GetRectificationScope(ctx context.Context, id string) (locationID, vendorID string, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT location_id::text, COALESCE(vendor_id::text,'') FROM rectifications WHERE id = $1`, id).Scan(&locationID, &vendorID)
	return
}

func (s *PGStore) ListRectifications(ctx context.Context, status, locationID, vendorID string, scope *domain.ScopeFilter) ([]domain.Rectification, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.code, r.location_id, l.name, r.inspection_id, r.inspection_item_id, r.device_id, COALESCE(d.name,''),
		       r.title, r.description, r.impact_scope, r.risk_level, r.owner_name, r.vendor_id, COALESCE(v.name,''),
		       to_char(r.due_date,'YYYY-MM-DD'), (r.status <> 'verified' AND r.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date),
		       r.verify_criteria, r.status, r.fix_notes, r.fix_evidence_urls, r.submitted_by, r.submitted_at,
		       r.verified_by, r.verified_at, r.verify_notes, r.escalated_to_hq, r.created_by, r.created_at
		FROM rectifications r
		JOIN locations l ON l.id = r.location_id
		LEFT JOIN devices d ON d.id = r.device_id
		LEFT JOIN vendors v ON v.id = r.vendor_id
		WHERE ($1 = '' OR ($1 = 'overdue' AND r.status <> 'verified' AND r.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date) OR r.status = $1)
		  AND ($2 = '' OR r.location_id::text = $2)
		  AND ($3 = '' OR r.vendor_id::text = $3)
		ORDER BY (r.status <> 'verified' AND r.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date) DESC, r.due_date ASC`, status, locationID, vendorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Rectification, 0)
	rectIdx := make(map[string]int)
	for rows.Next() {
		var r domain.Rectification
		var evRaw []byte
		if err := rows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.InspectionID, &r.InspectionItemID,
			&r.DeviceID, &r.DeviceName, &r.Title, &r.Description, &r.ImpactScope, &r.RiskLevel, &r.OwnerName,
			&r.VendorID, &r.VendorName, &r.DueDate, &r.IsOverdue, &r.VerifyCriteria, &r.Status, &r.FixNotes, &evRaw,
			&r.SubmittedBy, &r.SubmittedAt, &r.VerifiedBy, &r.VerifiedAt, &r.VerifyNotes, &r.EscalatedToHQ, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" {
				if r.VendorID == nil || *r.VendorID != scope.VendorID {
					continue
				}
			} else if !scope.AllowsLocation(r.LocationID) {
				continue
			}
		}
		_ = json.Unmarshal(evRaw, &r.FixEvidenceURLs)
		rectIdx[r.ID] = len(out)
		out = append(out, r)
	}
	if len(out) > 0 {
		ids := make([]string, len(out))
		for i, r := range out {
			ids[i] = r.ID
		}
		tRows, tErr := s.Pool.Query(ctx, `
			SELECT id::text, rectification_id::text, from_status, to_status, actor, notes, evidence_urls, created_at
			FROM rectification_transitions
			WHERE rectification_id::text = ANY($1)
			ORDER BY created_at ASC`, ids)
		if tErr == nil {
			defer tRows.Close()
			for tRows.Next() {
				var tr domain.RectificationTransition
				var evRaw []byte
				if tRows.Scan(&tr.ID, &tr.RectificationID, &tr.FromStatus, &tr.ToStatus, &tr.Actor, &tr.Notes, &evRaw, &tr.CreatedAt) == nil {
					_ = json.Unmarshal(evRaw, &tr.EvidenceURLs)
					if idx, ok := rectIdx[tr.RectificationID]; ok {
						out[idx].Transitions = append(out[idx].Transitions, tr)
					}
				}
			}
		}
	}
	return out, rows.Err()
}

func (s *PGStore) CreateRectification(ctx context.Context, r *domain.Rectification) error {
	if r.Code == "" {
		r.Code = s.nextSeqCode(ctx, "REC", "seq_rectification_code")
	}
	if err := s.Pool.QueryRow(ctx, `
		INSERT INTO rectifications (code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, escalated_to_hq, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::date,$13,$14,$15) RETURNING id, created_at`,
		r.Code, r.LocationID, r.InspectionID, r.InspectionItemID, r.DeviceID, r.Title, r.Description,
		r.ImpactScope, r.RiskLevel, r.OwnerName, r.VendorID, r.DueDate, r.VerifyCriteria, r.EscalatedToHQ, r.CreatedBy,
	).Scan(&r.ID, &r.CreatedAt); err != nil {
		return err
	}
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,'','open',$2,$3)`, r.ID, r.CreatedBy, r.Description)
	return nil
}

func (s *PGStore) StartRectification(ctx context.Context, id, actor, vendorGuard, notes string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, vid string
	if err := tx.QueryRow(ctx, `SELECT status, COALESCE(vendor_id::text,'') FROM rectifications WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus, &vid); err != nil {
		return fmt.Errorf("rectification not found")
	}
	if vendorGuard != "" && vid != vendorGuard {
		return fmt.Errorf("forbidden: 仅本司整改单可接单")
	}
	if curStatus != "open" && curStatus != "rejected" {
		return fmt.Errorf("当前状态 %q 不允许转为整改中（仅 open/rejected）", curStatus)
	}
	if _, err := tx.Exec(ctx, `UPDATE rectifications SET status = 'in_progress', updated_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,$2,'in_progress',$3,$4)`, id, curStatus, actor, notes)
	return tx.Commit(ctx)
}

func (s *PGStore) SubmitRectification(ctx context.Context, id, actor, vendorGuard, notes string, evidenceURLs []string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, vid string
	if err := tx.QueryRow(ctx, `SELECT status, COALESCE(vendor_id::text,'') FROM rectifications WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus, &vid); err != nil {
		return fmt.Errorf("rectification not found")
	}
	if vendorGuard != "" && vid != vendorGuard {
		return fmt.Errorf("forbidden: 无权提交非本司整改单")
	}
	if curStatus != "open" && curStatus != "in_progress" && curStatus != "rejected" {
		return fmt.Errorf("当前状态 %q 不允许提交验收（已闭环或已提交）", curStatus)
	}

	const evidencePrefix = "/api/v1/governance/attachments/"
	for _, evidenceURL := range evidenceURLs {
		attachmentID, ok := strings.CutPrefix(evidenceURL, evidencePrefix)
		if !ok || attachmentID == "" {
			return fmt.Errorf("整改证据必须是当前整改单的附件")
		}
		var belongs bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attachments
			WHERE id::text = $1 AND entity_type = 'rectification' AND entity_id = $2)`, attachmentID, id).Scan(&belongs); err != nil {
			return fmt.Errorf("validate rectification attachment: %w", err)
		}
		if !belongs {
			return fmt.Errorf("整改证据必须是当前整改单的附件")
		}
	}
	evJSON, _ := json.Marshal(evidenceURLs)
	if _, err := tx.Exec(ctx, `
		UPDATE rectifications
		SET status = 'submitted', fix_notes = $2, fix_evidence_urls = COALESCE($3::jsonb, fix_evidence_urls),
		    submitted_by = $4, submitted_at = now(), updated_at = now()
		WHERE id = $1`, id, notes, evJSON, actor); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes, evidence_urls)
		VALUES ($1,$2,'submitted',$3,$4,COALESCE($5::jsonb,'[]'::jsonb))`, id, curStatus, actor, notes, evJSON)
	return tx.Commit(ctx)
}

func (s *PGStore) VerifyRectification(ctx context.Context, id, actor, decision, notes string) error {
	if decision != "verified" && decision != "rejected" {
		return fmt.Errorf("decision must be verified or rejected")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, submittedBy string
	if err := tx.QueryRow(ctx, `SELECT status, COALESCE(submitted_by,'') FROM rectifications WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus, &submittedBy); err != nil {
		return fmt.Errorf("rectification not found")
	}
	if curStatus != "submitted" {
		return fmt.Errorf("仅待复验 (submitted) 状态的整改单可执行复验，当前状态为 %q", curStatus)
	}
	if decision == "verified" && submittedBy != "" && submittedBy == actor {
		return fmt.Errorf("合规要求：提交人与复验核销人不能为同一账号 (%s)", actor)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE rectifications
		SET status = $2, verified_by = $3, verified_at = CASE WHEN $2 = 'verified' THEN now() ELSE NULL END,
		    verify_notes = $4, updated_at = now()
		WHERE id = $1`, id, decision, actor, notes); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,'submitted',$2,$3,$4)`, id, decision, actor, notes)
	return tx.Commit(ctx)
}

type RectificationActionSummary = domain.RectificationActionSummary

func (s *PGStore) GetRectificationActionSummary(ctx context.Context, id string) (*RectificationActionSummary, error) {
	var out RectificationActionSummary
	err := s.Pool.QueryRow(ctx, `
		SELECT r.id::text, r.code, r.title, r.location_id::text, COALESCE(l.name,''),
		       COALESCE(r.owner_name,''), r.status, to_char(r.due_date, 'YYYY-MM-DD')
		FROM rectifications r
		LEFT JOIN locations l ON l.id = r.location_id
		WHERE r.id = $1`, id).Scan(
		&out.ID, &out.Code, &out.Title, &out.LocationID, &out.LocationName,
		&out.OwnerName, &out.Status, &out.DueDate,
	)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *PGStore) RecordRectificationReminder(ctx context.Context, id, curStatus, actor, notes string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,$2,$2,$3,$4)`, id, curStatus, actor, notes)
	return err
}

// --- Incidents & Cross-Workplace Similar-Cause Search ---

func (s *PGStore) ListIncidents(ctx context.Context, category, carrier, deviceModel, vendorID, profileID string, scope *domain.ScopeFilter) ([]domain.Incident, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT inc.id, inc.code, inc.location_id, l.name, inc.device_id, COALESCE(d.name,''), inc.circuit_id,
		       inc.vendor_id, COALESCE(v.name,''), inc.zone_id, inc.profile_id, inc.related_event_id, inc.title, inc.severity, inc.category,
		       inc.carrier, inc.device_model, inc.affected_workstations, inc.started_at, inc.recovered_at,
		       inc.downtime_minutes, inc.root_cause, inc.action_items, inc.hq_coordination_note, inc.created_by, inc.created_at
		FROM incidents inc
		JOIN locations l ON l.id = inc.location_id
		LEFT JOIN devices d ON d.id = inc.device_id
		LEFT JOIN vendors v ON v.id = inc.vendor_id
		WHERE ($1 = '' OR inc.category = $1)
		  AND ($2 = '' OR inc.carrier ILIKE '%' || $2 || '%')
		  AND ($3 = '' OR inc.device_model ILIKE '%' || $3 || '%')
		  AND ($4 = '' OR inc.vendor_id::text = $4)
		  AND ($5 = '' OR inc.profile_id::text = $5)
		ORDER BY inc.started_at DESC`, category, carrier, deviceModel, vendorID, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Incident, 0)
	for rows.Next() {
		var inc domain.Incident
		if err := rows.Scan(&inc.ID, &inc.Code, &inc.LocationID, &inc.LocationName, &inc.DeviceID, &inc.DeviceName,
			&inc.CircuitID, &inc.VendorID, &inc.VendorName, &inc.ZoneID, &inc.ProfileID, &inc.RelatedEventID, &inc.Title, &inc.Severity, &inc.Category,
			&inc.Carrier, &inc.DeviceModel, &inc.AffectedWorkstations, &inc.StartedAt, &inc.RecoveredAt,
			&inc.DowntimeMinutes, &inc.RootCause, &inc.ActionItems, &inc.HQCoordinationNote, &inc.CreatedBy, &inc.CreatedAt); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" {
				if inc.VendorID == nil || *inc.VendorID != scope.VendorID {
					continue
				}
			} else if !scope.AllowsLocation(inc.LocationID) {
				continue
			}
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateIncident(ctx context.Context, inc *domain.Incident) error {
	if inc.Code == "" {
		inc.Code = s.nextSeqCode(ctx, "INC", "seq_incident_code")
	}
	if inc.StartedAt.IsZero() {
		inc.StartedAt = time.Now()
	}
	// Derive downtime_minutes automatically from recovered_at - started_at when unset
	if inc.RecoveredAt != nil && !inc.RecoveredAt.IsZero() && inc.DowntimeMinutes <= 0 {
		diff := int(math.Round(inc.RecoveredAt.Sub(inc.StartedAt).Minutes()))
		if diff > 0 {
			inc.DowntimeMinutes = diff
		}
	}
	// Link affected_workstations from workplace_zones if zone_id is provided and count is unset
	if inc.ZoneID != nil && *inc.ZoneID != "" && inc.AffectedWorkstations <= 0 {
		var wsCnt int
		if s.Pool.QueryRow(ctx, `SELECT workstation_count FROM workplace_zones WHERE id = $1`, *inc.ZoneID).Scan(&wsCnt) == nil && wsCnt > 0 {
			inc.AffectedWorkstations = wsCnt
		}
	}
	// Populate profile_id automatically from device if device_id is given
	if inc.DeviceID != nil && *inc.DeviceID != "" && inc.ProfileID == nil {
		var pid string
		if s.Pool.QueryRow(ctx, `SELECT profile_id::text FROM devices WHERE id = $1`, *inc.DeviceID).Scan(&pid) == nil && pid != "" {
			inc.ProfileID = &pid
		}
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO incidents (code, location_id, device_id, circuit_id, vendor_id, zone_id, profile_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21) RETURNING id, created_at`,
		inc.Code, inc.LocationID, inc.DeviceID, inc.CircuitID, inc.VendorID, inc.ZoneID, inc.ProfileID, inc.RelatedEventID, inc.Title,
		inc.Severity, inc.Category, inc.Carrier, inc.DeviceModel, inc.AffectedWorkstations, inc.StartedAt,
		inc.RecoveredAt, inc.DowntimeMinutes, inc.RootCause, inc.ActionItems, inc.HQCoordinationNote, inc.CreatedBy,
	).Scan(&inc.ID, &inc.CreatedAt)
}

func (s *PGStore) SaveAccessAuditRecord(ctx context.Context, locationID *string, actor string, res domain.AccessAuditResult) {
	raw, _ := json.Marshal(res.Violations)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO access_audit_records (location_id, audited_by, total_badge_holders, total_departed, violation_count, violations_json)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		locationID, actor, res.TotalBadgeHolders, res.TotalDeparted, res.ViolationCount, raw)
}

// --- Attachments (Scoped + Metadata Bound) ---

func (s *PGStore) InsertAttachment(ctx context.Context, a *domain.Attachment) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO attachments (file_name, content_type, size_bytes, storage_path, uploaded_by, location_id, entity_type, entity_id, vendor_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id, created_at`,
		a.FileName, a.ContentType, a.SizeBytes, a.StoragePath, a.UploadedBy, a.LocationID, a.EntityType, a.EntityID, a.VendorID).Scan(&a.ID, &a.CreatedAt)
}

func (s *PGStore) GetAttachment(ctx context.Context, id string) (*domain.Attachment, error) {
	var a domain.Attachment
	err := s.Pool.QueryRow(ctx, `
		SELECT id, file_name, content_type, size_bytes, storage_path, uploaded_by, location_id::text, entity_type, entity_id::text, vendor_id::text, created_at
		FROM attachments WHERE id = $1`, id).Scan(
		&a.ID, &a.FileName, &a.ContentType, &a.SizeBytes, &a.StoragePath, &a.UploadedBy, &a.LocationID, &a.EntityType, &a.EntityID, &a.VendorID, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}
