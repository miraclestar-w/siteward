package store

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"dcim/internal/domain"
)

func (s *PGStore) NextQACode(ctx context.Context) (string, error) {
	return s.nextSeqCode(ctx, "QA", "seq_qa_code"), nil
}

func (s *PGStore) ListQAs(ctx context.Context, category, keyword, deviceModel, carrier string) ([]domain.KnowledgeQA, error) {
	q := `
		SELECT id::text, code, category, question, answer_md, COALESCE(tags, '{}'::text[]),
		       device_model, carrier, source_incident_id::text, wiki_url, created_by, updated_by, created_at, updated_at
		FROM knowledge_qa
		WHERE 1=1`
	var args []any
	argN := 1
	if category != "" {
		q += fmt.Sprintf(" AND category = $%d", argN)
		args = append(args, category)
		argN++
	}
	if deviceModel != "" {
		q += fmt.Sprintf(" AND device_model ILIKE $%d", argN)
		args = append(args, "%"+deviceModel+"%")
		argN++
	}
	if carrier != "" {
		q += fmt.Sprintf(" AND carrier ILIKE $%d", argN)
		args = append(args, "%"+carrier+"%")
		argN++
	}
	if keyword != "" {
		q += fmt.Sprintf(" AND (question ILIKE $%d OR answer_md ILIKE $%d OR device_model ILIKE $%d OR carrier ILIKE $%d OR array_to_string(tags, ' ') ILIKE $%d)", argN, argN, argN, argN, argN)
		args = append(args, "%"+keyword+"%")
		argN++
	}
	q += " ORDER BY updated_at DESC, code DESC"

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.KnowledgeQA, 0)
	for rows.Next() {
		var item domain.KnowledgeQA
		if err := rows.Scan(
			&item.ID, &item.Code, &item.Category, &item.Question, &item.AnswerMD, &item.Tags,
			&item.DeviceModel, &item.Carrier, &item.SourceIncidentID, &item.WikiURL,
			&item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateQA(ctx context.Context, qa *domain.KnowledgeQA) error {
	if qa.Code == "" {
		code, err := s.NextQACode(ctx)
		if err != nil {
			return err
		}
		qa.Code = code
	}
	if qa.Category == "" {
		qa.Category = "governance_policy"
	}
	if qa.Tags == nil {
		qa.Tags = []string{}
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO knowledge_qa (code, category, question, answer_md, tags, device_model, carrier, source_incident_id, wiki_url, created_by, updated_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)
		RETURNING id::text, created_at, updated_at`,
		qa.Code, qa.Category, qa.Question, qa.AnswerMD, qa.Tags,
		qa.DeviceModel, qa.Carrier, qa.SourceIncidentID, qa.WikiURL, qa.CreatedBy,
	).Scan(&qa.ID, &qa.CreatedAt, &qa.UpdatedAt)
}

func (s *PGStore) UpdateQA(ctx context.Context, id string, category, question, answerMD, deviceModel, carrier *string, tags []string, updatedBy string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE knowledge_qa
		SET category = COALESCE($2, category),
		    question = COALESCE($3, question),
		    answer_md = COALESCE($4, answer_md),
		    device_model = COALESCE($5, device_model),
		    carrier = COALESCE($6, carrier),
		    tags = COALESCE($7, tags),
		    updated_by = $8,
		    updated_at = now()
		WHERE id = $1`, id, category, question, answerMD, deviceModel, carrier, tags, updatedBy)
	return err
}

// PromoteIncidentToQA converts a closed or reviewed incident record into a reusable Knowledge QA entry.
func (s *PGStore) PromoteIncidentToQA(ctx context.Context, incidentID, actor string, scope *domain.ScopeFilter) (*domain.KnowledgeQA, error) {
	var locID, title, category, carrier, model, rootCause, actionItems, hqNote, code string
	err := s.Pool.QueryRow(ctx, `
		SELECT location_id::text, code, title, category, carrier, device_model, root_cause, action_items, hq_coordination_note
		FROM incidents WHERE id = $1`, incidentID).
		Scan(&locID, &code, &title, &category, &carrier, &model, &rootCause, &actionItems, &hqNote)
	if err != nil {
		return nil, err
	}
	if scope != nil && scope.Restricted && !scope.AllowsLocation(locID) {
		return nil, fmt.Errorf("forbidden: incident outside caller scope")
	}

	var existingID string
	_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM knowledge_qa WHERE source_incident_id = $1 LIMIT 1`, incidentID).Scan(&existingID)
	if existingID != "" {
		list, _ := s.ListQAs(ctx, "", "", "", "")
		for i := range list {
			if list[i].ID == existingID {
				return &list[i], nil
			}
		}
	}

	var tags []string
	tags = append(tags, "故障沉淀", code)
	if model != "" {
		tags = append(tags, model)
	}
	if carrier != "" {
		tags = append(tags, carrier)
	}

	var sb strings.Builder
	sb.WriteString("**故障现象与定界：** ")
	sb.WriteString(title)
	sb.WriteString("\n\n**已核实根因：**\n")
	sb.WriteString(rootCause)
	sb.WriteString("\n\n**标准处置与防复发措施：**\n")
	sb.WriteString(actionItems)
	if hqNote != "" {
		sb.WriteString("\n\n**本部协同要求：** ")
		sb.WriteString(hqNote)
	}

	incPtr := incidentID
	qa := &domain.KnowledgeQA{
		Category:         category,
		Question:         fmt.Sprintf("遇到「%s」如何定位与防范？", title),
		AnswerMD:         sb.String(),
		Tags:             tags,
		DeviceModel:      model,
		Carrier:          carrier,
		SourceIncidentID: &incPtr,
		CreatedBy:        actor,
		UpdatedBy:        actor,
	}
	if err := s.CreateQA(ctx, qa); err != nil {
		return nil, err
	}
	return qa, nil
}

func (s *PGStore) GetWikiConfig(ctx context.Context) (*domain.WikiSyncConfig, error) {
	var cfg domain.WikiSyncConfig
	err := s.Pool.QueryRow(ctx, `
		SELECT provider, base_url, space_key, api_token, auto_sync_on_close, enabled, updated_by, updated_at
		FROM wiki_sync_configs WHERE id = 'default'`).
		Scan(&cfg.Provider, &cfg.BaseURL, &cfg.SpaceKey, &cfg.APIToken, &cfg.AutoSyncOnClose, &cfg.Enabled, &cfg.UpdatedBy, &cfg.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// MaskWikiConfig clears sensitive API token on responses while keeping presence indicator.
func MaskWikiConfig(cfg *domain.WikiSyncConfig) *domain.WikiSyncConfig {
	cp := *cfg
	if cp.APIToken != "" {
		cp.APIToken = "******"
	}
	return &cp
}

func (s *PGStore) SaveWikiConfig(ctx context.Context, cfg *domain.WikiSyncConfig) error {
	existing, _ := s.GetWikiConfig(ctx)
	token := strings.TrimSpace(cfg.APIToken)
	if token == "******" && existing != nil {
		token = existing.APIToken
	}
	if cfg.Provider == "" {
		cfg.Provider = "builtin_markdown"
	}
	if cfg.SpaceKey == "" {
		cfg.SpaceKey = "siteward-kb"
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO wiki_sync_configs (id, provider, base_url, space_key, api_token, auto_sync_on_close, enabled, updated_by, updated_at)
		VALUES ('default', $1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (id) DO UPDATE SET
			provider = EXCLUDED.provider,
			base_url = EXCLUDED.base_url,
			space_key = EXCLUDED.space_key,
			api_token = EXCLUDED.api_token,
			auto_sync_on_close = EXCLUDED.auto_sync_on_close,
			enabled = EXCLUDED.enabled,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()`,
		cfg.Provider, strings.TrimSpace(cfg.BaseURL), strings.TrimSpace(cfg.SpaceKey),
		token, cfg.AutoSyncOnClose, cfg.Enabled, cfg.UpdatedBy)
	return err
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (s *PGStore) buildPageMeta(ctx context.Context, actor string) (map[string]domain.WikiSyncPage, []string) {
	out := make(map[string]domain.WikiSyncPage)
	var keys []string
	rows, err := s.Pool.Query(ctx, `
		SELECT doc_key, section, title, content_hash, markdown, external_url, last_synced_at, synced_by,
		       COALESCE(current_version, 1), COALESCE(manual_override, false)
		FROM wiki_sync_pages
		ORDER BY section ASC, doc_key ASC`)
	if err != nil {
		return out, keys
	}
	defer rows.Close()
	for rows.Next() {
		var p domain.WikiSyncPage
		if rows.Scan(&p.DocKey, &p.Section, &p.Title, &p.ContentHash, &p.Markdown, &p.ExternalURL, &p.LastSyncedAt, &p.SyncedBy, &p.CurrentVersion, &p.ManualOverride) == nil {
			out[p.DocKey] = p
			keys = append(keys, p.DocKey)
		}
	}
	return out, keys
}

// BuildWikiDocuments generates the 5-section Markdown knowledge base strictly scoped to the caller.
func (s *PGStore) BuildWikiDocuments(ctx context.Context, role, scopeKey string, scope *domain.ScopeFilter, telemetryEnabled bool) ([]domain.WikiSyncPage, error) {
	nowStr := time.Now().In(ShanghaiLoc).Format("2006-01-02 15:04:05")
	meta, metaKeys := s.buildPageMeta(ctx, role)
	var pages []domain.WikiSyncPage
	emittedKeys := make(map[string]bool)

	appendPage := func(key, section, title, md string) {
		emittedKeys[key] = true
		p := domain.WikiSyncPage{
			DocKey:         key,
			Section:        section,
			Title:          title,
			ContentHash:    sha256Hex(md),
			CurrentVersion: 1,
			Markdown:       md,
			LastSyncedAt:   time.Now(),
			SyncedBy:       "live",
		}
		if m, ok := meta[key]; ok {
			p.ExternalURL = m.ExternalURL
			p.LastSyncedAt = m.LastSyncedAt
			p.SyncedBy = m.SyncedBy
			if m.CurrentVersion > 0 {
				p.CurrentVersion = m.CurrentVersion
			}
			if m.ManualOverride {
				p.ManualOverride = true
				if strings.TrimSpace(m.Title) != "" {
					p.Title = m.Title
				}
				p.Markdown = m.Markdown
				p.ContentHash = sha256Hex(m.Markdown)
			}
		}
		pages = append(pages, p)
	}

	// Vendors only see Q&A + their own assigned rectifications archive (no company-wide ledgers or templates).
	if role != "vendor" {
		ov, err := s.BuildGovernanceOverview(ctx, telemetryEnabled, scope)
		if err != nil {
			return nil, err
		}
		circuits, err := s.ListCircuits(ctx, "", scope)
		if err != nil {
			return nil, err
		}
		vendors, _ := s.ListVendors(ctx, scope)

		// 01-ledger/workplaces-overview
		var sbOverview strings.Builder
		sbOverview.WriteString(fmt.Sprintf("# 01. 职场基础设施活台账总册（更新于 %s）\n\n", nowStr))
		sbOverview.WriteString("> 本文档由 SiteWard 台账数据库实时生成，作为可读台账镜像同步至 Wiki。\n\n")
		sbOverview.WriteString("| 职场 | 编码 | 机房数 | 机柜/设备 | 双专线 | 未闭环整改 | 风险分 |\n| :--- | :--- | ---: | :--- | :---: | ---: | ---: |\n")
		for _, w := range ov.Workplaces {
			dual := "单线风险"
			if w.HasDualCircuits {
				dual = "双线正常"
			}
			rc := w.RoomCount
			if rc == 0 {
				rc = 1
			}
			sbOverview.WriteString(fmt.Sprintf("| %s · %s | `%s` | %d | %d柜 / %d台 | %s | %d（逾期 %d） | **%d** |\n",
				w.CityName, w.Name, w.Code, rc, w.RackCount, w.DeviceCount, dual, w.OpenRectifications, w.OverdueCount, w.RiskScore))
		}
		if len(vendors) > 0 {
			sbOverview.WriteString("\n## 维保与专线供应商名录\n\n| 编码 | 名称 | 服务类型 | 联系人 | 电话 | SLA |\n| :--- | :--- | :--- | :--- | :--- | ---: |\n")
			for _, v := range vendors {
				sbOverview.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s | %s | %dh |\n", v.Code, v.Name, v.ServiceType, v.ContactName, v.ContactPhone, v.SLAHours))
			}
		}
		appendPage("01-ledger/workplaces-overview", "01-活台账", "职场与供应商活台账总册", sbOverview.String())

		// 01-ledger/<SITE> per workplace (match all descendant room/floor IDs accurately)
		for _, w := range ov.Workplaces {
			siteScopes, _ := s.ExpandLocationScopes(ctx, []string{w.LocationID})
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s · %s（`%s`）职场台账\n\n", w.CityName, w.Name, w.Code))
			sb.WriteString(fmt.Sprintf("- **综合风险分**：%d（%s）\n- **纳管规模**：%d 间机房 · %d 个机柜 · %d 台设备\n- **最近飞检日期**：%s\n- **排程建议**：%s\n\n",
				w.RiskScore, w.RiskTier, maxInt(w.RoomCount, 1), w.RackCount, w.DeviceCount,
				func() string {
					if w.LastInspectedDate != nil {
						return *w.LastInspectedDate
					}
					return "暂未检查"
				}(), w.ScheduleRecommendation))

			sb.WriteString("## 专线台账\n\n| 专线号 | 运营商 | 角色 | 带宽 | 合同到期 | 状态 |\n| :--- | :--- | :--- | ---: | :--- | :--- |\n")
			cirCnt := 0
			for _, c := range circuits {
				if c.LocationID == w.LocationID || siteScopes[c.LocationID] || (w.PrimaryRoomID != "" && c.LocationID == w.PrimaryRoomID) {
					cirCnt++
					exp := "-"
					if c.ContractExpire != nil && *c.ContractExpire != "" {
						exp = *c.ContractExpire
					}
					sb.WriteString(fmt.Sprintf("| `%s` | %s | %s | %d Mbps | %s | %s |\n",
						c.CircuitCode, c.Carrier, c.Role, c.BandwidthMbps, exp, c.Status))
				}
			}
			if cirCnt == 0 {
				sb.WriteString("| - | 暂未登记直属专线 | - | - | - | - |\n")
			}
			appendPage("01-ledger/"+w.Code, "01-活台账", fmt.Sprintf("%s（%s）台账", w.Name, w.Code), sb.String())
		}

		// 02-sop/standards
		templates, err := s.ListChecklists(ctx)
		if err == nil {
			var sbSOP strings.Builder
			sbSOP.WriteString("# 02. 职场验收细则与检查表标准库\n\n")
			for _, tpl := range templates {
				sbSOP.WriteString(fmt.Sprintf("## %s（`%s` v%d · %s）\n\n", tpl.Name, tpl.Code, tpl.Version, tpl.Status))
				if tpl.Description != "" {
					sbSOP.WriteString(tpl.Description + "\n\n")
				}
				sbSOP.WriteString("| 序号 | 分类 | 检查项 | 验证方法 | 合格红线 |\n| ---: | :--- | :--- | :--- | :--- |\n")
				for idx, it := range tpl.Items {
					sbSOP.WriteString(fmt.Sprintf("| %d | %s | %s | %s | %s |\n", idx+1, it.Category, it.Title, it.Method, it.PassCriteria))
				}
				sbSOP.WriteString("\n")
			}
			appendPage("02-sop/standards", "02-验收标准", "验收细则与现场检查 SOP 库", sbSOP.String())
		}
	}

	// 03-archive/inspections-rectifications
	rects, _ := s.ListRectifications(ctx, "", "", "", scope)
	insps, _ := s.ListInspections(ctx, "", scope)
	var sbArc strings.Builder
	sbArc.WriteString("# 03. 飞检与整改闭环归档\n\n")
	if role != "vendor" {
		sbArc.WriteString("## 已完成现场飞检\n\n| 单号 | 类型 | 职场 | 得分 | 检查人 | 完成时间 |\n| :--- | :--- | :--- | ---: | :--- | :--- |\n")
		for _, ins := range insps {
			if ins.Status == "completed" {
				ct := "-"
				if ins.CompletedAt != nil {
					ct = ins.CompletedAt.In(ShanghaiLoc).Format("2006-01-02 15:04")
				}
				score := 0.0
				if ins.ScorePct != nil {
					score = *ins.ScorePct
				}
				sbArc.WriteString(fmt.Sprintf("| `%s` | %s | %s | %.1f%% | %s | %s |\n",
					ins.Code, ins.InspectionType, ins.LocationName, score, ins.Inspector, ct))
			}
		}
		sbArc.WriteString("\n")
	}
	sbArc.WriteString("## 整改与复验台账档案\n\n| 整改单号 | 职场 | 问题标题 | 责任方 | 期限 | 状态 | 复验结论 |\n| :--- | :--- | :--- | :--- | :--- | :--- | :--- |\n")
	for _, r := range rects {
		sbArc.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s | %s | %s | %s |\n",
			r.Code, r.LocationName, r.Title, r.OwnerName, r.DueDate, r.Status, strings.ReplaceAll(r.VerifyNotes, "\n", " ")))
	}
	appendPage("03-archive/inspections-rectifications", "03-飞检与整改", "飞检与整改闭环档案", sbArc.String())

	// 04-qa/qa-handbook
	qas, _ := s.ListQAs(ctx, "", "", "", "")
	var sbQA strings.Builder
	sbQA.WriteString("# 04. 运维治理与故障复盘 QA 知识库\n\n")
	for _, qa := range qas {
		sbQA.WriteString(fmt.Sprintf("## [%s] %s\n\n", qa.Code, qa.Question))
		metaLine := []string{"分类: `" + qa.Category + "`"}
		if qa.DeviceModel != "" {
			metaLine = append(metaLine, "型号: `"+qa.DeviceModel+"`")
		}
		if qa.Carrier != "" {
			metaLine = append(metaLine, "运营商: `"+qa.Carrier+"`")
		}
		if len(qa.Tags) > 0 {
			metaLine = append(metaLine, "标签: "+strings.Join(qa.Tags, ", "))
		}
		sbQA.WriteString("*" + strings.Join(metaLine, " · ") + "*\n\n")
		sbQA.WriteString(qa.AnswerMD + "\n\n---\n\n")
	}
	appendPage("04-qa/qa-handbook", "04-故障与QA", "运维标准 QA 与故障处置手册", sbQA.String())

	// 05-reports/snapshots
	if role != "vendor" {
		snaps, _ := s.ListMonthlyReportSnapshots(ctx, scopeKey)
		var sbRep strings.Builder
		sbRep.WriteString("# 05. 月度基础设施治理报告归档\n\n")
		if len(snaps) == 0 {
			liveRep, err := s.BuildMonthlyReport(ctx, "", scope)
			if err == nil {
				sbRep.WriteString(liveRep.Markdown)
			}
		} else {
			for _, sn := range snaps {
				sbRep.WriteString(fmt.Sprintf("## %s · %s (v%d)\n\n", sn.Month, sn.Title, sn.Version))
				sbRep.WriteString(sn.Markdown + "\n\n---\n\n")
			}
		}
		appendPage("05-reports/monthly-reports", "05-月报归档", "月度治理报告存档", sbRep.String())

		// Append any custom manually-created Wiki pages not emitted by automatic generators.
		for _, k := range metaKeys {
			if emittedKeys[k] {
				continue
			}
			if m, ok := meta[k]; ok && m.ManualOverride {
				pages = append(pages, m)
			}
		}
	}

	return pages, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// SyncWiki idempotently hashes and writes scoped Wiki pages to wiki_sync_pages & wiki_sync_runs,
// and optionally dispatches an HTTP payload to external Feishu/Confluence/Webhook targets.
func (s *PGStore) SyncWiki(ctx context.Context, role, scopeKey string, scope *domain.ScopeFilter, actor, triggerMode string, telemetryEnabled bool) (*domain.WikiSyncRun, error) {
	if triggerMode == "" {
		triggerMode = "manual"
	}
	cfg, err := s.GetWikiConfig(ctx)
	if err != nil {
		return nil, err
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7042009)`); err != nil {
		return nil, err
	}

	docs, err := s.BuildWikiDocuments(ctx, role, scopeKey, scope, telemetryEnabled)
	if err != nil {
		return nil, err
	}

	updated, skipped := 0, 0
	for _, doc := range docs {
		var prevHash string
		var prevVer int
		_ = tx.QueryRow(ctx, `SELECT content_hash, COALESCE(current_version, 1) FROM wiki_sync_pages WHERE doc_key = $1`, doc.DocKey).Scan(&prevHash, &prevVer)

		var verCount int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM wiki_page_versions WHERE doc_key = $1`, doc.DocKey).Scan(&verCount)

		if prevHash == doc.ContentHash && verCount > 0 {
			skipped++
			continue
		}

		nextVer := prevVer + 1
		if verCount == 0 {
			nextVer = 1
		}
		var maxVer int
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM wiki_page_versions WHERE doc_key = $1`, doc.DocKey).Scan(&maxVer)
		if maxVer+1 > nextVer {
			nextVer = maxVer + 1
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO wiki_page_versions (doc_key, version, section, title, content_hash, markdown, synced_by, change_summary)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			doc.DocKey, nextVer, doc.Section, doc.Title, doc.ContentHash, doc.Markdown, actor, triggerMode); err != nil {
			return nil, err
		}

		extURL := doc.ExternalURL
		if extURL == "" && cfg.BaseURL != "" && cfg.SpaceKey != "" {
			extURL = strings.TrimRight(cfg.BaseURL, "/") + "/" + cfg.SpaceKey + "/" + doc.DocKey
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO wiki_sync_pages (doc_key, section, title, content_hash, markdown, external_url, current_version, last_synced_at, synced_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,now(),$8)
			ON CONFLICT (doc_key) DO UPDATE SET
				section = EXCLUDED.section,
				title = EXCLUDED.title,
				content_hash = EXCLUDED.content_hash,
				markdown = EXCLUDED.markdown,
				external_url = CASE WHEN EXCLUDED.external_url <> '' THEN EXCLUDED.external_url ELSE wiki_sync_pages.external_url END,
				current_version = EXCLUDED.current_version,
				manual_override = wiki_sync_pages.manual_override,
				last_synced_at = now(),
				synced_by = EXCLUDED.synced_by`,
			doc.DocKey, doc.Section, doc.Title, doc.ContentHash, doc.Markdown, extURL, nextVer, actor); err != nil {
			return nil, err
		}
		updated++
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	status := "success"
	summary := fmt.Sprintf("全量扫描 %d 篇文档：内容变更同步 %d 篇，Hash 未变跳过 %d 篇", len(docs), updated, skipped)

	if cfg.Enabled && cfg.Provider != "builtin_markdown" && cfg.BaseURL != "" && updated > 0 {
		if urlErr := ValidateOutboundURL(cfg.BaseURL); urlErr != nil {
			status = "partial"
			summary += fmt.Sprintf("（外推目标地址被安全策略拦截: %v，已保留本地归档）", urlErr)
		} else {
			payload, _ := json.Marshal(map[string]any{
				"source":    "siteward",
				"space_key": cfg.SpaceKey,
				"actor":     actor,
				"updated":   updated,
				"pages":     docs,
			})
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL, bytes.NewReader(payload))
			if reqErr == nil {
				req.Header.Set("Content-Type", "application/json")
				if cfg.APIToken != "" {
					req.Header.Set("Authorization", "Bearer "+cfg.APIToken)
				}
				resp, postErr := OutboundHTTPClient().Do(req)
				if postErr != nil || (resp != nil && resp.StatusCode >= 400) {
					status = "partial"
					summary += fmt.Sprintf("（外推至 %s 失败，已保留本地归档）", cfg.Provider)
				} else {
					summary += fmt.Sprintf("（已推送至 %s）", cfg.Provider)
				}
				DrainAndClose(resp)
			}
		}
	}

	var run domain.WikiSyncRun
	err = s.Pool.QueryRow(ctx, `
		INSERT INTO wiki_sync_runs (provider, trigger_mode, pages_total, pages_updated, pages_skipped, status, summary, triggered_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id::text, provider, trigger_mode, pages_total, pages_updated, pages_skipped, status, summary, triggered_by, created_at`,
		cfg.Provider, triggerMode, len(docs), updated, skipped, status, summary, actor).
		Scan(&run.ID, &run.Provider, &run.TriggerMode, &run.PagesTotal, &run.PagesUpdated, &run.PagesSkipped, &run.Status, &run.Summary, &run.TriggeredBy, &run.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *PGStore) ListWikiRuns(ctx context.Context, limit int) ([]domain.WikiSyncRun, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, provider, trigger_mode, pages_total, pages_updated, pages_skipped, status, summary, triggered_by, created_at
		FROM wiki_sync_runs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.WikiSyncRun, 0)
	for rows.Next() {
		var r domain.WikiSyncRun
		if err := rows.Scan(&r.ID, &r.Provider, &r.TriggerMode, &r.PagesTotal, &r.PagesUpdated, &r.PagesSkipped, &r.Status, &r.Summary, &r.TriggeredBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListWikiPageVersions returns immutable historical revisions of a specific Wiki document (newest first).
func (s *PGStore) ListWikiPageVersions(ctx context.Context, docKey string) ([]domain.WikiPageVersion, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, doc_key, version, section, title, content_hash, markdown, synced_by, change_summary, created_at
		FROM wiki_page_versions
		WHERE doc_key = $1
		ORDER BY version DESC
		LIMIT 30`, docKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.WikiPageVersion, 0)
	for rows.Next() {
		var v domain.WikiPageVersion
		if err := rows.Scan(&v.ID, &v.DocKey, &v.Version, &v.Section, &v.Title, &v.ContentHash, &v.Markdown, &v.SyncedBy, &v.ChangeSummary, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveManualWikiPage persists a manual edit or custom Wiki document and appends an immutable version snapshot.
func (s *PGStore) SaveManualWikiPage(ctx context.Context, docKey, section, title, markdown, actor string) (*domain.WikiSyncPage, error) {
	docKey = strings.TrimSpace(strings.TrimSuffix(docKey, ".md"))
	section = strings.TrimSpace(section)
	title = strings.TrimSpace(title)
	if docKey == "" || strings.Contains(docKey, "..") || strings.HasPrefix(docKey, "/") {
		return nil, fmt.Errorf("invalid doc_key")
	}
	if section == "" {
		section = "01-活台账"
	}
	if title == "" || strings.TrimSpace(markdown) == "" {
		return nil, fmt.Errorf("title and markdown are required")
	}
	if actor == "" {
		actor = "admin"
	}
	hash := sha256Hex(markdown)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7042009)`); err != nil {
		return nil, err
	}

	var maxVer int
	_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM wiki_page_versions WHERE doc_key = $1`, docKey).Scan(&maxVer)
	nextVer := maxVer + 1

	if _, err := tx.Exec(ctx, `
		INSERT INTO wiki_page_versions (doc_key, version, section, title, content_hash, markdown, synced_by, change_summary)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'manual_edit')`,
		docKey, nextVer, section, title, hash, markdown, actor); err != nil {
		return nil, err
	}

	var saved domain.WikiSyncPage
	if err := tx.QueryRow(ctx, `
		INSERT INTO wiki_sync_pages (doc_key, section, title, content_hash, markdown, external_url, current_version, manual_override, last_synced_at, synced_by)
		VALUES ($1,$2,$3,$4,$5,'',$6,true,now(),$7)
		ON CONFLICT (doc_key) DO UPDATE SET
			section = EXCLUDED.section,
			title = EXCLUDED.title,
			content_hash = EXCLUDED.content_hash,
			markdown = EXCLUDED.markdown,
			current_version = EXCLUDED.current_version,
			manual_override = true,
			last_synced_at = now(),
			synced_by = EXCLUDED.synced_by
		RETURNING doc_key, section, title, content_hash, current_version, manual_override, markdown, external_url, last_synced_at, synced_by`,
		docKey, section, title, hash, markdown, nextVer, actor).
		Scan(&saved.DocKey, &saved.Section, &saved.Title, &saved.ContentHash, &saved.CurrentVersion, &saved.ManualOverride, &saved.Markdown, &saved.ExternalURL, &saved.LastSyncedAt, &saved.SyncedBy); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &saved, nil
}

// ResetManualWikiPage clears manual_override on a Wiki document and restores auto-generated ledger content (or removes custom docs).
func (s *PGStore) ResetManualWikiPage(ctx context.Context, docKey, role, scopeKey, actor string, scope *domain.ScopeFilter, telemetryEnabled bool) error {
	docKey = strings.TrimSpace(strings.TrimSuffix(docKey, ".md"))
	if docKey == "" {
		return fmt.Errorf("doc_key is required")
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE wiki_sync_pages SET manual_override = false WHERE doc_key = $1`, docKey); err != nil {
		return err
	}
	docs, err := s.BuildWikiDocuments(ctx, role, scopeKey, scope, telemetryEnabled)
	if err != nil {
		return err
	}
	isGenerated := false
	for _, d := range docs {
		if d.DocKey == docKey {
			isGenerated = true
			break
		}
	}
	if !isGenerated {
		_, err = s.Pool.Exec(ctx, `DELETE FROM wiki_sync_pages WHERE doc_key = $1`, docKey)
		return err
	}
	_, err = s.SyncWiki(ctx, role, scopeKey, scope, actor, "reset_auto", telemetryEnabled)
	return err
}

// BuildWikiZIPBytes builds an offline-importable Markdown knowledge base + ledger archive zip.
func BuildWikiZIPBytes(docs []domain.WikiSyncPage) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	var indexSB strings.Builder
	indexSB.WriteString("# SiteWard 职场治理知识库与活台账索引\n\n")
	for _, d := range docs {
		fn := d.DocKey
		if !strings.HasSuffix(fn, ".md") {
			fn += ".md"
		}
		indexSB.WriteString(fmt.Sprintf("- [%s · %s](./%s)\n", d.Section, d.Title, fn))
		w, err := zw.Create(fn)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(d.Markdown)); err != nil {
			return nil, err
		}
	}
	readmeW, err := zw.Create("README.md")
	if err != nil {
		return nil, err
	}
	if _, err := readmeW.Write([]byte(indexSB.String())); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
