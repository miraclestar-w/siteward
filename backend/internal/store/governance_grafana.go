package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"dcim/internal/domain"
)

// DefaultEscalationPolicy returns the canonical default escalation thresholds.
func DefaultEscalationPolicy() domain.GovernanceEscalationPolicy {
	return domain.GovernanceEscalationPolicy{
		ID:                        "default",
		Enabled:                   true,
		L1OverdueDays:             3,
		L2OverdueDays:             7,
		L2CCRole:                  "regional_manager",
		RespectMaintenanceSilence: true,
		UpdatedBy:                 "system",
		UpdatedAt:                 time.Now().UTC(),
	}
}

// EvaluateEscalationTier classifies a single rectification against overdue days, policy, and active silence windows.
// Kept pure and exported so both PG queries and unit tests exercise the exact same rules.
func EvaluateEscalationTier(
	rec domain.Rectification,
	now time.Time,
	policy domain.GovernanceEscalationPolicy,
	activeSilences []domain.MaintenanceWindow,
) domain.RectificationEscalationItem {
	item := domain.RectificationEscalationItem{
		RectificationID: rec.ID,
		Code:            rec.Code,
		Title:           rec.Title,
		LocationID:      rec.LocationID,
		LocationName:    rec.LocationName,
		OwnerName:       rec.OwnerName,
		RiskLevel:       rec.RiskLevel,
		DueDate:         rec.DueDate,
		Status:          rec.Status,
		Tier:            "none",
		TierLabel:       "正常跟进",
	}

	if rec.Status == "verified" {
		item.TierLabel = "已闭环"
		return item
	}

	overdueDays := 0
	if rec.DueDate != "" {
		if due, err := time.Parse("2006-01-02", rec.DueDate[:minInt(10, len(rec.DueDate))]); err == nil {
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			diff := int(today.Sub(due).Hours() / 24)
			if diff > 0 {
				overdueDays = diff
			}
		}
	}
	if overdueDays == 0 && rec.IsOverdue {
		overdueDays = 1
	}
	item.OverdueDays = overdueDays

	// Check Grafana-style maintenance silence window (global or matching location)
	if policy.RespectMaintenanceSilence {
		for _, mw := range activeSilences {
			if now.Before(mw.StartAt) || !now.Before(mw.EndAt) {
				continue
			}
			if mw.LocationID == nil || *mw.LocationID == "" || *mw.LocationID == rec.LocationID {
				item.Tier = "silenced"
				item.TierLabel = "静默免打扰"
				item.SilenceTitle = mw.Title
				item.SilenceUntil = mw.EndAt.Format(time.RFC3339)
				return item
			}
		}
	}

	if !policy.Enabled || overdueDays <= 0 {
		return item
	}

	l1 := policy.L1OverdueDays
	if l1 <= 0 {
		l1 = 3
	}
	l2 := policy.L2OverdueDays
	if l2 <= l1 {
		l2 = l1 + 4
	}

	if overdueDays >= l2 || rec.EscalatedToHQ {
		item.Tier = "L2_escalate"
		item.TierLabel = fmt.Sprintf("L2 升级主管 (逾期%d天)", overdueDays)
	} else if overdueDays >= l1 {
		item.Tier = "L1_remind"
		item.TierLabel = fmt.Sprintf("L1 催办负责人 (逾期%d天)", overdueDays)
	} else {
		item.Tier = "none"
		item.TierLabel = fmt.Sprintf("已逾期 %d 天", overdueDays)
	}
	return item
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// BuiltInProvisioningPacks returns ready-to-import industry governance standards (Provisioning as Code).
func BuiltInProvisioningPacks() []domain.ProvisioningBundle {
	now := time.Now().UTC()
	return []domain.ProvisioningBundle{
		{
			SchemaVersion: "siteward.provisioning/v1",
			PackID:        "financial_branch",
			PackName:      "金融网点弱电间治理标准包",
			Description:   "面向银行/证券分支网点弱电间，强化双链路冗余、UPS 备电演练、门禁双人核验与日志留痕。",
			Industry:      "金融/政企",
			ExportedAt:    now,
			EscalationPolicy: &domain.GovernanceEscalationPolicy{
				ID:                        "default",
				Enabled:                   true,
				L1OverdueDays:             2,
				L2OverdueDays:             5,
				L2CCRole:                  "regional_manager",
				RespectMaintenanceSilence: true,
			},
			Checklists: []domain.ChecklistTemplate{
				{
					Code:        "PACK-FIN-NET-01",
					Name:        "金融网点双专线与核心接入合规检查表",
					Category:    "network",
					Version:     1,
					Status:      "approved",
					Description: "核验主备运营商双路由物理分离、切换时延及交换机端口标签一致性。",
					Items: []domain.ChecklistItemSpec{
						{Key: "fin_dual_isp", Category: "network", Title: "主备运营商专线物理双路由核验", Target: "广域网接入机柜", Method: "现场查勘+光猫标签比对", PassCriteria: "两家不同运营商且进线口独立", RequirePhoto: true},
						{Key: "fin_failover_sec", Category: "network", Title: "主备链路切换演练时延", Target: "核心防火墙/SD-WAN", Method: "拔插主链测试", PassCriteria: "业务切换 <= 30 秒", RequirePhoto: true, MetricUnit: "s"},
						{Key: "fin_port_label", Category: "cabling", Title: "上联光口/跳线双端标签规范率", Target: "核心交换机面板", Method: "逐端口抽检", PassCriteria: "100% 机打标签清晰无脱落", RequirePhoto: true},
					},
				},
				{
					Code:        "PACK-FIN-PWR-01",
					Name:        "金融网点 UPS 与环境安全检查表",
					Category:    "power",
					Version:     1,
					Status:      "approved",
					Description: "核验 UPS 负载率、电池组外观鼓包、漏水绳与独立空调温湿度。",
					Items: []domain.ChecklistItemSpec{
						{Key: "fin_ups_load", Category: "power", Title: "UPS 实时负载率与电池健康", Target: "机柜式 UPS", Method: "面板读数+电池目检", PassCriteria: "负载率 < 70% 且无鼓包漏液", RequirePhoto: true, MetricUnit: "%"},
						{Key: "fin_temp", Category: "power", Title: "弱电间机柜进风口温度", Target: "机柜中上部", Method: "红外测温枪", PassCriteria: "18~26°C 且温控正常", RequirePhoto: false, MetricUnit: "°C"},
						{Key: "fin_door_log", Category: "access", Title: "门禁刷卡记录与台账一致性", Target: "弱电间门禁", Method: "抽查近30天开门记录", PassCriteria: "无离职人员权限、无常开顶门", RequirePhoto: true},
					},
				},
			},
		},
		{
			SchemaVersion: "siteward.provisioning/v1",
			PackID:        "retail_store",
			PackName:      "连锁门店/营业厅机柜标准化包",
			Description:   "面向高分散连锁门店弱电箱/小机柜，聚焦收银网络高可用、理线防误碰与消防隐患清零。",
			Industry:      "连锁零售/门店",
			ExportedAt:    now,
			EscalationPolicy: &domain.GovernanceEscalationPolicy{
				ID:                        "default",
				Enabled:                   true,
				L1OverdueDays:             3,
				L2OverdueDays:             7,
				L2CCRole:                  "regional_manager",
				RespectMaintenanceSilence: true,
			},
			Checklists: []domain.ChecklistTemplate{
				{
					Code:        "PACK-RET-COMP-01",
					Name:        "连锁门店弱电箱综合飞检标准表",
					Category:    "comprehensive",
					Version:     1,
					Status:      "approved",
					Description: "15分钟门店快检：网络备链、UPS 收银保电、无杂物堆放与防鼠封堵。",
					Items: []domain.ChecklistItemSpec{
						{Key: "ret_4g_backup", Category: "network", Title: "门店 4G/5G 备用链路心跳正常", Target: "门店网关路由器", Method: "后台状态+现场指示灯", PassCriteria: "SIM 信号满格且拨号就绪", RequirePhoto: true},
						{Key: "ret_no_clutter", Category: "access", Title: "机柜周边无纸箱/易燃杂物堆放", Target: "弱电间/收银后仓", Method: "现场全景拍照", PassCriteria: "机柜前后 80cm 无杂物遮挡散热", RequirePhoto: true},
						{Key: "ret_pdu_fix", Category: "power", Title: "PDU 固定规范、无民用插线板串接", Target: "机柜内部供电", Method: "开门查验", PassCriteria: "工业 PDU 固定，零民用排插", RequirePhoto: true},
						{Key: "ret_cabling", Category: "cabling", Title: "弱电理线扎带规范、无悬空拉扯", Target: "配线架与交换机", Method: "面板拍照留证", PassCriteria: "走线槽清晰、水晶头无松脱", RequirePhoto: true},
					},
				},
			},
		},
		{
			SchemaVersion: "siteward.provisioning/v1",
			PackID:        "campus_riser",
			PackName:      "园区/写字楼楼层弱电井治理包",
			Description:   "面向多楼层办公园区与医院/高校楼层弱电井，重点管控强弱电分离、防火封堵与光纤熔接盒整洁。",
			Industry:      "园区/楼宇/医院",
			ExportedAt:    now,
			EscalationPolicy: &domain.GovernanceEscalationPolicy{
				ID:                        "default",
				Enabled:                   true,
				L1OverdueDays:             4,
				L2OverdueDays:             10,
				L2CCRole:                  "regional_manager",
				RespectMaintenanceSilence: true,
			},
			Checklists: []domain.ChecklistTemplate{
				{
					Code:        "PACK-CMP-RISER-01",
					Name:        "楼层弱电井布线与消防合规检查表",
					Category:    "cabling",
					Version:     1,
					Status:      "approved",
					Description: "核查桥架防火泥封堵、ODF 光纤盘纤半径、强弱电间距与门锁完好。",
					Items: []domain.ChecklistItemSpec{
						{Key: "cmp_firestop", Category: "access", Title: "楼层竖井孔洞防火泥封堵完好", Target: "竖井上下穿板处", Method: "手电照明查勘", PassCriteria: "无贯穿缝隙、防火包无破损", RequirePhoto: true},
						{Key: "cmp_odf", Category: "cabling", Title: "ODF 光纤尾纤弯曲半径与端口标识", Target: "楼层 ODF 架", Method: "面板查验", PassCriteria: "无死折、主干光缆标签齐全", RequirePhoto: true},
						{Key: "cmp_ground", Category: "power", Title: "机柜金属外壳等电位接地可靠", Target: "机柜底部接地排", Method: "拉拽检查+万用表抽测", PassCriteria: "黄绿接地线压接牢固", RequirePhoto: true},
					},
				},
			},
		},
	}
}

func (s *PGStore) GetEscalationPolicy(ctx context.Context) (domain.GovernanceEscalationPolicy, error) {
	p := DefaultEscalationPolicy()
	err := s.Pool.QueryRow(ctx, `
		SELECT id, enabled, l1_overdue_days, l2_overdue_days, l2_cc_role, respect_maintenance_silence, updated_by, updated_at
		FROM governance_escalation_policies
		WHERE id = 'default'
	`).Scan(&p.ID, &p.Enabled, &p.L1OverdueDays, &p.L2OverdueDays, &p.L2CCRole, &p.RespectMaintenanceSilence, &p.UpdatedBy, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return p, nil
		}
		return p, err
	}
	return p, nil
}

func (s *PGStore) SaveEscalationPolicy(ctx context.Context, p *domain.GovernanceEscalationPolicy) error {
	return saveEscalationPolicy(ctx, s.Pool, p)
}

type policyExecutor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func saveEscalationPolicy(ctx context.Context, db policyExecutor, p *domain.GovernanceEscalationPolicy) error {
	if p.ID == "" {
		p.ID = "default"
	}
	if p.L1OverdueDays <= 0 {
		p.L1OverdueDays = 3
	}
	if p.L2OverdueDays <= p.L1OverdueDays {
		p.L2OverdueDays = p.L1OverdueDays + 4
	}
	if strings.TrimSpace(p.L2CCRole) == "" {
		p.L2CCRole = "regional_manager"
	}
	if strings.TrimSpace(p.UpdatedBy) == "" {
		p.UpdatedBy = "admin"
	}
	_, err := db.Exec(ctx, `
		INSERT INTO governance_escalation_policies (
			id, enabled, l1_overdue_days, l2_overdue_days, l2_cc_role, respect_maintenance_silence, updated_by, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,now())
		ON CONFLICT (id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			l1_overdue_days = EXCLUDED.l1_overdue_days,
			l2_overdue_days = EXCLUDED.l2_overdue_days,
			l2_cc_role = EXCLUDED.l2_cc_role,
			respect_maintenance_silence = EXCLUDED.respect_maintenance_silence,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
	`, p.ID, p.Enabled, p.L1OverdueDays, p.L2OverdueDays, p.L2CCRole, p.RespectMaintenanceSilence, p.UpdatedBy)
	return err
}

func (s *PGStore) EvaluateRectificationEscalations(ctx context.Context, scope *domain.ScopeFilter) ([]domain.RectificationEscalationItem, domain.GovernanceEscalationSummary, error) {
	policy, err := s.GetEscalationPolicy(ctx)
	if err != nil {
		return nil, domain.GovernanceEscalationSummary{}, err
	}
	recs, err := s.ListRectifications(ctx, "", "", "", scope)
	if err != nil {
		return nil, domain.GovernanceEscalationSummary{}, err
	}
	silences, err := s.ListMaintenanceWindows(ctx, scope)
	if err != nil {
		return nil, domain.GovernanceEscalationSummary{}, err
	}

	items, summary := evaluateEscalations(recs, silences, policy, time.Now().In(ShanghaiLoc))
	return items, summary, nil
}

func evaluateEscalations(recs []domain.Rectification, silences []domain.MaintenanceWindow, policy domain.GovernanceEscalationPolicy, now time.Time) ([]domain.RectificationEscalationItem, domain.GovernanceEscalationSummary) {
	activeSilences := make([]domain.MaintenanceWindow, 0)
	for _, mw := range silences {
		if !now.Before(mw.StartAt) && now.Before(mw.EndAt) {
			activeSilences = append(activeSilences, mw)
		}
	}

	summary := domain.GovernanceEscalationSummary{
		PolicyEnabled:      policy.Enabled,
		L1OverdueDays:      policy.L1OverdueDays,
		L2OverdueDays:      policy.L2OverdueDays,
		ActiveSilenceCount: len(activeSilences),
	}

	items := make([]domain.RectificationEscalationItem, 0, len(recs))
	for _, rec := range recs {
		if rec.Status == "verified" {
			continue
		}
		ev := EvaluateEscalationTier(rec, now, policy, activeSilences)
		switch ev.Tier {
		case "silenced":
			summary.SilencedCount++
		case "L1_remind":
			summary.L1RemindCount++
		case "L2_escalate":
			summary.L2EscalateCount++
		}
		items = append(items, ev)
	}

	sort.Slice(items, func(i, j int) bool {
		order := map[string]int{"L2_escalate": 0, "L1_remind": 1, "silenced": 2, "none": 3}
		if order[items[i].Tier] != order[items[j].Tier] {
			return order[items[i].Tier] < order[items[j].Tier]
		}
		return items[i].OverdueDays > items[j].OverdueDays
	})

	return items, summary
}

// GetGovernanceAnalytics builds Grafana-style time-series trends, event annotations, sparklines, and breakdowns.
func (s *PGStore) GetGovernanceAnalytics(ctx context.Context, telemetryEnabled bool, scope *domain.ScopeFilter, city string, windowDays int) (*domain.GovernanceAnalyticsResponse, error) {
	if windowDays != 7 && windowDays != 30 && windowDays != 90 && windowDays != 180 {
		windowDays = 30
	}

	data, err := s.LoadGovernanceOverview(ctx, scope)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(ShanghaiLoc)
	scope = data.ScopeForCity(scope, city)
	ov := domain.BuildGovernanceOverview(data, telemetryEnabled, scope, now)
	var inspections []domain.Inspection
	if scope == nil || scope.VendorID == "" {
		inspections, err = s.ListInspections(ctx, "", scope)
		if err != nil {
			return nil, err
		}
	}
	recs, err := s.ListRectifications(ctx, "", "", "", scope)
	if err != nil {
		return nil, err
	}
	incidents, err := s.ListIncidents(ctx, "", "", "", "", "", scope)
	if err != nil {
		return nil, err
	}
	silences, err := s.ListMaintenanceWindows(ctx, scope)
	if err != nil {
		return nil, err
	}
	policy, err := s.GetEscalationPolicy(ctx)
	if err != nil {
		return nil, err
	}
	// Vendor lists are also filtered by assignment. Keep only authorized
	// locations in the selected city for both the chart and escalation counts.
	if scope != nil && scope.VendorID != "" {
		visible := recs[:0]
		for _, r := range recs {
			if scope.AllowsLocation(r.LocationID) {
				visible = append(visible, r)
			}
		}
		recs = visible
	}
	_, escSummary := evaluateEscalations(recs, silences, policy, now)
	riskDist := map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0}
	var avgRiskSum float64
	for _, w := range ov.Workplaces {
		riskDist[w.RiskTier]++
		avgRiskSum += float64(w.RiskScore)
	}
	baseAvgRisk := 0.0
	if len(ov.Workplaces) > 0 {
		baseAvgRisk = avgRiskSum / float64(len(ov.Workplaces))
	}

	// Choose bucket granularity so charts stay clean (10-15 points across any window)
	numBuckets := 14
	if windowDays == 7 {
		numBuckets = 7
	} else if windowDays == 90 {
		numBuckets = 15
	} else if windowDays == 180 {
		numBuckets = 12
	}

	endDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ShanghaiLoc)
	startDay := endDay.AddDate(0, 0, -(windowDays - 1))
	stepDays := float64(windowDays) / float64(numBuckets)

	type bucket struct {
		start time.Time
		end   time.Time
		label string
		pt    domain.GovernanceTrendPoint
	}
	buckets := make([]bucket, numBuckets)
	for i := 0; i < numBuckets; i++ {
		bStart := startDay.AddDate(0, 0, int(math.Round(float64(i)*stepDays)))
		bEnd := startDay.AddDate(0, 0, int(math.Round(float64(i+1)*stepDays)))
		if i == numBuckets-1 {
			bEnd = endDay.AddDate(0, 0, 1)
		}
		buckets[i] = bucket{
			start: bStart,
			end:   bEnd,
			label: bStart.Format("2006-01-02"),
			pt: domain.GovernanceTrendPoint{
				Date: bStart.Format("2006-01-02"),
			},
		}
	}

	findBucket := func(t time.Time) int {
		for i := range buckets {
			if !t.Before(buckets[i].start) && t.Before(buckets[i].end) {
				return i
			}
		}
		return -1
	}

	annotations := make([]domain.GovernanceAnnotation, 0, 24)
	catBreakdown := map[string]int{}

	// 1. Completed inspections -> scores & inspection annotations
	scoreSums := make([]float64, numBuckets)
	scoreCounts := make([]int, numBuckets)
	for _, ins := range inspections {
		ts := ins.CreatedAt
		if ins.CompletedAt != nil {
			ts = *ins.CompletedAt
		}
		idx := findBucket(ts)
		if idx >= 0 && ins.Status == "completed" {
			buckets[idx].pt.InspectionsCompleted++
			if ins.ScorePct != nil {
				scoreSums[idx] += *ins.ScorePct
				scoreCounts[idx]++
			}
			sev := "info"
			scoreStr := ins.ScoreLabel()
			if ins.ScorePct != nil {
				scoreStr = "得分 " + scoreStr
				if *ins.ScorePct < 75 {
					sev = "warning"
				}
			}
			annotations = append(annotations, domain.GovernanceAnnotation{
				ID:           "ann-ins-" + ins.ID,
				Date:         buckets[idx].label,
				OccurredAt:   ts.Format(time.RFC3339),
				Category:     "inspection",
				Severity:     sev,
				Title:        fmt.Sprintf("检查归档 · %s", ins.LocationName),
				Detail:       fmt.Sprintf("%s（%s，异常 %d 项）", ins.Code, scoreStr, ins.FailCount),
				LocationID:   ins.LocationID,
				LocationName: ins.LocationName,
				EntityID:     ins.ID,
			})
		}
	}

	// 2. Rectifications -> active open/overdue curves & closure annotations
	for _, r := range recs {
		catBreakdown[r.RiskLevel]++
		created := r.CreatedAt
		closedAt := time.Time{}
		if r.VerifiedAt != nil {
			closedAt = *r.VerifiedAt
		}
		due, dueErr := time.ParseInLocation("2006-01-02", r.DueDate, ShanghaiLoc)
		for i := range buckets {
			asOf := buckets[i].end.Add(-time.Nanosecond)
			if asOf.After(now) {
				asOf = now
			}
			if !created.After(asOf) && (closedAt.IsZero() || closedAt.After(asOf)) {
				buckets[i].pt.OpenRectifications++
				if dueErr == nil && !asOf.Before(due.AddDate(0, 0, 1)) {
					buckets[i].pt.OverdueCount++
				}
			}
		}
		if r.VerifiedAt != nil {
			if idx := findBucket(*r.VerifiedAt); idx >= 0 {
				annotations = append(annotations, domain.GovernanceAnnotation{
					ID:           "ann-rec-" + r.ID,
					Date:         buckets[idx].label,
					OccurredAt:   r.VerifiedAt.Format(time.RFC3339),
					Category:     "rectification",
					Severity:     "info",
					Title:        fmt.Sprintf("整改闭环 · %s", r.LocationName),
					Detail:       fmt.Sprintf("%s %s", r.Code, r.Title),
					LocationID:   r.LocationID,
					LocationName: r.LocationName,
					EntityID:     r.ID,
				})
			}
		}
	}

	// 3. Incidents -> count & critical annotations
	for _, inc := range incidents {
		if !scope.AllowsLocation(inc.LocationID) {
			continue
		}
		if idx := findBucket(inc.StartedAt); idx >= 0 {
			buckets[idx].pt.IncidentsCount++
			sev := "warning"
			if inc.Severity == "critical" || inc.Severity == "p1" || inc.Severity == "high" {
				sev = "critical"
			}
			annotations = append(annotations, domain.GovernanceAnnotation{
				ID:           "ann-inc-" + inc.ID,
				Date:         buckets[idx].label,
				OccurredAt:   inc.StartedAt.Format(time.RFC3339),
				Category:     "incident",
				Severity:     sev,
				Title:        fmt.Sprintf("故障事件 · %s", inc.LocationName),
				Detail:       fmt.Sprintf("%s（影响 %d 分钟）", inc.Title, inc.DowntimeMinutes),
				LocationID:   inc.LocationID,
				LocationName: inc.LocationName,
				EntityID:     inc.ID,
			})
		}
	}

	// 4. Maintenance Silence Windows -> maintenance annotations
	for _, mw := range silences {
		if mw.LocationID != nil && !scope.AllowsLocation(*mw.LocationID) {
			continue
		}
		if idx := findBucket(mw.StartAt); idx >= 0 {
			locID := ""
			if mw.LocationID != nil {
				locID = *mw.LocationID
			}
			annotations = append(annotations, domain.GovernanceAnnotation{
				ID:         "ann-mw-" + mw.ID,
				Date:       buckets[idx].label,
				OccurredAt: mw.StartAt.Format(time.RFC3339),
				Category:   "maintenance",
				Severity:   "info",
				Title:      fmt.Sprintf("维护静默 · %s", mw.Title),
				Detail:     fmt.Sprintf("%s ~ %s", mw.StartAt.Format("01-02 15:04"), mw.EndAt.Format("01-02 15:04")),
				LocationID: locID,
				EntityID:   mw.ID,
			})
		}
	}

	// Empty buckets are gaps, not estimated inspection results.
	trend := make([]domain.GovernanceTrendPoint, numBuckets)
	compSpark := make([]*float64, numBuckets)
	overdueSpark := make([]float64, numBuckets)
	incSpark := make([]float64, numBuckets)
	riskSpark := make([]float64, numBuckets)

	for i := range buckets {
		pt := buckets[i].pt
		pt.SampleCount = scoreCounts[i]
		if pt.SampleCount > 0 {
			value := math.Round(scoreSums[i]*10/float64(pt.SampleCount)) / 10
			pt.CompliancePct = &value
		}
		pt.AvgRiskScore = math.Round(math.Max(5, math.Min(95, baseAvgRisk+float64(pt.OverdueCount-ov.OverdueRectifications)*1.5+float64(pt.IncidentsCount)*3))*10) / 10

		trend[i] = pt
		compSpark[i] = pt.CompliancePct
		overdueSpark[i] = float64(pt.OverdueCount)
		incSpark[i] = float64(pt.IncidentsCount)
		riskSpark[i] = pt.AvgRiskScore
	}

	// Sort annotations newest first, cap at 20 for visual clarity
	sort.Slice(annotations, func(i, j int) bool {
		return annotations[i].OccurredAt > annotations[j].OccurredAt
	})
	if len(annotations) > 20 {
		annotations = annotations[:20]
	}

	return &domain.GovernanceAnalyticsResponse{
		WindowDays:        windowDays,
		City:              city,
		Trend:             trend,
		Annotations:       annotations,
		ComplianceSpark:   compSpark,
		OverdueSpark:      overdueSpark,
		IncidentsSpark:    incSpark,
		RiskScoreSpark:    riskSpark,
		RiskDistribution:  riskDist,
		CategoryBreakdown: catBreakdown,
		EscalationSummary: escSummary,
		GeneratedAt:       now,
	}, nil
}

func randomHexToken(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func (s *PGStore) CreateGovernanceSnapshot(ctx context.Context, snap *domain.GovernanceSnapshot, scope *domain.ScopeFilter) error {
	if scope == nil || scope.VendorID != "" {
		return errors.New("dashboard creation requires a non-vendor scope")
	}
	if snap.ID == "" {
		snap.ID = "snap-" + randomHexToken(8)
	}
	if snap.ShareToken == "" {
		snap.ShareToken = randomHexToken(16)
	}
	if snap.WindowDays <= 0 {
		snap.WindowDays = 30
	}
	// Keep authorization metadata out of both the creation response and public share.
	payload := make(domain.JSONMap, len(snap.Payload)+1)
	for k, v := range snap.Payload {
		payload[k] = v
	}
	delete(payload, "_scope_locations")
	if scope.Restricted {
		payload["_scope_locations"] = scope.LocationIDs()
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO governance_snapshots (id, share_token, title, scope_city, window_days, created_by, expires_at, payload_json)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING created_at
	`, snap.ID, snap.ShareToken, snap.Title, snap.ScopeCity, snap.WindowDays, snap.CreatedBy, snap.ExpiresAt, raw).Scan(&snap.CreatedAt)
}

// Legacy and global snapshots have no location array. Only global accounts
// can manage them. Apply the same restriction before LIMIT and during DELETE.
const dashboardScopePredicate = `($2::boolean OR (
    jsonb_typeof(payload_json->'_scope_locations') = 'array'
    AND jsonb_array_length(payload_json->'_scope_locations') > 0
    AND to_jsonb($3::text[]) @> (payload_json->'_scope_locations')
))`

func (s *PGStore) ListGovernanceSnapshots(ctx context.Context, limit int, scope *domain.ScopeFilter) ([]domain.GovernanceSnapshot, error) {
	if scope == nil || scope.VendorID != "" {
		return []domain.GovernanceSnapshot{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, share_token, title, scope_city, window_days, created_by, expires_at, created_at
		FROM governance_snapshots
        WHERE `+dashboardScopePredicate+`
		ORDER BY created_at DESC
		LIMIT $1
	`, limit, !scope.Restricted, scope.LocationIDs())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.GovernanceSnapshot, 0)
	for rows.Next() {
		var sn domain.GovernanceSnapshot
		if err := rows.Scan(&sn.ID, &sn.ShareToken, &sn.Title, &sn.ScopeCity, &sn.WindowDays, &sn.CreatedBy, &sn.ExpiresAt, &sn.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

func (s *PGStore) GetGovernanceSnapshotByToken(ctx context.Context, token string) (*domain.GovernanceSnapshot, error) {
	var sn domain.GovernanceSnapshot
	var raw []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT id, share_token, title, scope_city, window_days, created_by, expires_at, payload_json - '_scope_locations', created_at
		FROM governance_snapshots
		WHERE share_token = $1
	`, token).Scan(&sn.ID, &sn.ShareToken, &sn.Title, &sn.ScopeCity, &sn.WindowDays, &sn.CreatedBy, &sn.ExpiresAt, &raw, &sn.CreatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(raw, &sn.Payload)
	return &sn, nil
}

func (s *PGStore) DeleteGovernanceSnapshot(ctx context.Context, id string, scope *domain.ScopeFilter) error {
	if scope == nil || scope.VendorID != "" {
		return pgx.ErrNoRows
	}
	return s.Pool.QueryRow(ctx, `DELETE FROM governance_snapshots WHERE id = $1 AND `+dashboardScopePredicate+` RETURNING id`, id, !scope.Restricted, scope.LocationIDs()).Scan(&id)
}

func (s *PGStore) ExportProvisioningBundle(ctx context.Context, exportedBy string) (*domain.ProvisioningBundle, error) {
	checklists, err := s.ListChecklists(ctx)
	if err != nil {
		return nil, err
	}
	policy, err := s.GetEscalationPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return &domain.ProvisioningBundle{
		SchemaVersion:    "siteward.provisioning/v1",
		PackName:         "SiteWard 当前环境治理配置包",
		Description:      "导出当前全部飞检标准检查表与分级催办静默策略，可直接导入到其他环境。",
		ExportedAt:       time.Now().UTC(),
		ExportedBy:       exportedBy,
		EscalationPolicy: &policy,
		Checklists:       checklists,
	}, nil
}

// ImportProvisioningBundle idempotently upserts checklist templates and escalation policy from a declarative JSON pack.
func (s *PGStore) ImportProvisioningBundle(ctx context.Context, bundle *domain.ProvisioningBundle, actor string) (int, bool, error) {
	if bundle == nil {
		return 0, false, errors.New("provisioning bundle is empty")
	}
	if len(bundle.Checklists) == 0 && bundle.EscalationPolicy == nil {
		return 0, false, errors.New("bundle contains neither checklists nor escalation_policy")
	}

	validCats := map[string]bool{
		"network": true, "power": true, "access": true, "cabling": true, "comprehensive": true,
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, tpl := range bundle.Checklists {
		code := strings.TrimSpace(tpl.Code)
		name := strings.TrimSpace(tpl.Name)
		if code == "" || name == "" {
			return 0, false, fmt.Errorf("checklist code and name are required")
		}
		cat := tpl.Category
		if !validCats[cat] {
			cat = "comprehensive"
		}
		ver := tpl.Version
		if ver <= 0 {
			ver = 1
		}
		status := tpl.Status
		if status != "draft" && status != "approved" && status != "archived" {
			status = "approved"
		}
		if status == "approved" {
			if err := domain.ValidateChecklistPublication(tpl.Items); err != nil {
				return 0, false, err
			}
		}
		itemsJSON, err := json.Marshal(tpl.Items)
		if err != nil {
			return 0, false, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO checklist_templates AS existing (code, name, category, version, status, description, items, created_by, approved_by, approved_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8, CASE WHEN $5 = 'approved' THEN $8 ELSE NULL END, CASE WHEN $5 = 'approved' THEN now() ELSE NULL END)
			ON CONFLICT (code, version) DO UPDATE SET
				name = EXCLUDED.name,
				category = EXCLUDED.category,
				status = EXCLUDED.status,
				approved_by = EXCLUDED.approved_by,
				approved_at = EXCLUDED.approved_at,
				description = EXCLUDED.description,
				items = EXCLUDED.items
			WHERE (existing.name, existing.category, existing.status, existing.description, existing.items)
				IS DISTINCT FROM (EXCLUDED.name, EXCLUDED.category, EXCLUDED.status, EXCLUDED.description, EXCLUDED.items)
				OR (existing.status = 'approved' AND (existing.approved_by IS NULL OR existing.approved_at IS NULL))
				OR (existing.status = 'draft' AND (existing.approved_by IS NOT NULL OR existing.approved_at IS NOT NULL))
		`, code, name, cat, ver, status, tpl.Description, itemsJSON, actor)
		if err != nil {
			return 0, false, fmt.Errorf("upsert checklist %s: %w", code, err)
		}
	}

	if bundle.EscalationPolicy != nil {
		pol := *bundle.EscalationPolicy
		pol.ID = "default"
		pol.UpdatedBy = actor
		if err := saveEscalationPolicy(ctx, tx, &pol); err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, err
	}
	return len(bundle.Checklists), bundle.EscalationPolicy != nil, nil
}
