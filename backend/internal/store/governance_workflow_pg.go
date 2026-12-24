package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
)

// --- Checklist Templates ---

func (s *PGStore) ListChecklists(ctx context.Context) ([]domain.ChecklistTemplate, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at
		FROM checklist_templates ORDER BY category, code, version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ChecklistTemplate
	for rows.Next() {
		var t domain.ChecklistTemplate
		var raw []byte
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Category, &t.Version, &t.Status, &t.Description,
			&raw, &t.CreatedBy, &t.ApprovedBy, &t.ApprovedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &t.Items)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateChecklist(ctx context.Context, t *domain.ChecklistTemplate) error {
	raw, _ := json.Marshal(t.Items)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO checklist_templates (code, name, category, version, status, description, items, created_by)
		VALUES ($1,$2,$3,COALESCE(NULLIF($4,0),1),'draft',$5,$6,$7) RETURNING id, created_at`,
		t.Code, t.Name, t.Category, t.Version, t.Description, raw, t.CreatedBy).Scan(&t.ID, &t.CreatedAt)
}

func (s *PGStore) ApproveChecklist(ctx context.Context, id, approver string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE checklist_templates SET status = 'approved', approved_by = $2, approved_at = now() WHERE id = $1`, id, approver)
	return err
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
	return &ins, rows.Err()
}

func (s *PGStore) nextSeqCode(ctx context.Context, prefix, seqName string) string {
	var seq int64
	if err := s.Pool.QueryRow(ctx, "SELECT nextval('"+seqName+"')").Scan(&seq); err == nil && seq > 0 {
		return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102"), seq)
	}
	return fmt.Sprintf("%s-%s-%06d", prefix, time.Now().Format("20060102"), time.Now().UnixNano()%1000000)
}

func (s *PGStore) CreateInspection(ctx context.Context, ins *domain.Inspection) error {
	var rawItems []byte
	var tplCat string
	if err := s.Pool.QueryRow(ctx, `SELECT category, items FROM checklist_templates WHERE id = $1`, ins.TemplateID).Scan(&tplCat, &rawItems); err != nil {
		return fmt.Errorf("load checklist template: %w", err)
	}
	var specs []domain.ChecklistItemSpec
	_ = json.Unmarshal(rawItems, &specs)

	if ins.Code == "" {
		ins.Code = s.nextSeqCode(ctx, "INS", "seq_inspection_code")
	}
	if ins.InspectionType == "" {
		ins.InspectionType = "spot_check"
	}
	if ins.ScheduledDate == "" {
		ins.ScheduledDate = time.Now().Format("2006-01-02")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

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
	if patch.PhotoURLs != nil {
		photosJSON, _ = json.Marshal(*patch.PhotoURLs)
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
func (s *PGStore) CompleteInspection(ctx context.Context, id, actor, summary string) (float64, int, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locID, curStatus, inspCode string
	if err := tx.QueryRow(ctx, `SELECT location_id::text, status, code FROM inspections WHERE id = $1 FOR UPDATE`, id).Scan(&locID, &curStatus, &inspCode); err != nil {
		return 0, 0, fmt.Errorf("inspection not found")
	}
	if curStatus == "completed" {
		return 0, 0, fmt.Errorf("飞检单已完成，不可重复提交")
	}

	var pendingCnt, missingPhotoCnt, passCnt, totalApplicable int
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE result = 'pending'),
			count(*) FILTER (WHERE require_photo = true AND result IN ('pass','fail') AND jsonb_array_length(photo_urls) = 0),
			count(*) FILTER (WHERE result = 'pass'),
			count(*) FILTER (WHERE result IN ('pass','fail'))
		FROM inspection_items WHERE inspection_id = $1`, id).Scan(&pendingCnt, &missingPhotoCnt, &passCnt, &totalApplicable); err != nil {
		return 0, 0, err
	}
	if pendingCnt > 0 {
		return 0, 0, fmt.Errorf("仍有 %d 项处于待检查状态，无法完成归档", pendingCnt)
	}
	if missingPhotoCnt > 0 {
		return 0, 0, fmt.Errorf("仍有 %d 项必拍核验项尚未上传现场照片证据", missingPhotoCnt)
	}

	score := 100.0
	if totalApplicable > 0 {
		score = math.Round((float64(passCnt)/float64(totalApplicable))*1000) / 10
	}
	if _, err := tx.Exec(ctx, `
		UPDATE inspections SET status = 'completed', completed_at = now(), score_pct = $2, summary = COALESCE(NULLIF($3,''), summary)
		WHERE id = $1`, id, score, summary); err != nil {
		return 0, 0, err
	}

	// Backend-guaranteed auto creation of draft rectifications for failed inspection items
	fRows, err := tx.Query(ctx, `
		SELECT ii.id::text, ii.title, ii.target, ii.pass_criteria, ii.notes, ii.measured_value
		FROM inspection_items ii
		WHERE ii.inspection_id = $1 AND ii.result = 'fail'
		  AND NOT EXISTS (SELECT 1 FROM rectifications r WHERE r.inspection_item_id = ii.id)`, id)
	if err != nil {
		return 0, 0, err
	}
	type failRow struct{ id, title, target, criteria, notes, measured string }
	var fails []failRow
	for fRows.Next() {
		var fr failRow
		if fRows.Scan(&fr.id, &fr.title, &fr.target, &fr.criteria, &fr.notes, &fr.measured) == nil {
			fails = append(fails, fr)
		}
	}
	fRows.Close()

	dueDate := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	autoRects := 0
	for _, fr := range fails {
		var seq int64
		_ = tx.QueryRow(ctx, `SELECT nextval('seq_rectification_code')`).Scan(&seq)
		recCode := fmt.Sprintf("REC-%s-%04d", time.Now().Format("20060102"), seq)
		desc := strings.TrimSpace(fmt.Sprintf("[%s] %s · 实测: %s · %s", inspCode, fr.target, fr.measured, fr.notes))
		var recID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO rectifications (code, location_id, inspection_id, inspection_item_id, title, description, impact_scope, risk_level, owner_name, due_date, verify_criteria, status, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'high',$8,$9::date,$10,'open',$8) RETURNING id::text`,
			recCode, locID, id, fr.id, fr.title+"（飞检不合格待整改）", desc, fr.target, actor, dueDate, fr.criteria).Scan(&recID); err == nil {
			_, _ = tx.Exec(ctx, `
				INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
				VALUES ($1,'','open',$2,$3)`, recID, actor, "飞检归档自动生成整改单")
			autoRects++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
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
		SET status = $2, verified_by = $3, verified_at = now(), verify_notes = $4, updated_at = now()
		WHERE id = $1`, id, decision, actor, notes); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,'submitted',$2,$3,$4)`, id, decision, actor, notes)
	return tx.Commit(ctx)
}

type RectificationActionSummary struct {
	ID           string
	Code         string
	Title        string
	LocationID   string
	LocationName string
	OwnerName    string
	Status       string
	DueDate      string
}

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
