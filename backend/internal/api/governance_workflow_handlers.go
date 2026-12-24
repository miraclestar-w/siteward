package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"dcim/internal/domain"
)

func (s *Server) handleListChecklists(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListChecklists(r.Context())
	if err != nil {
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func normalizeAndValidateChecklist(tpl *domain.ChecklistTemplate) error {
	tpl.Code = strings.TrimSpace(tpl.Code)
	tpl.Name = strings.TrimSpace(tpl.Name)
	tpl.Description = strings.TrimSpace(tpl.Description)
	if tpl.Name == "" {
		return fmt.Errorf("模板名称不能为空")
	}
	if tpl.Code == "" {
		tpl.Code = fmt.Sprintf("CHK-%d", len(tpl.Items))
	}
	switch tpl.Category {
	case "network", "power", "access", "cabling", "comprehensive":
	case "":
		tpl.Category = "comprehensive"
	default:
		return fmt.Errorf("不支持的模板分类: %s", tpl.Category)
	}
	if len(tpl.Items) == 0 {
		return fmt.Errorf("验收标准模板至少需要 1 条检查项")
	}
	seenKeys := make(map[string]bool, len(tpl.Items))
	for i := range tpl.Items {
		it := &tpl.Items[i]
		it.Title = strings.TrimSpace(it.Title)
		it.Target = strings.TrimSpace(it.Target)
		it.Method = strings.TrimSpace(it.Method)
		it.PassCriteria = strings.TrimSpace(it.PassCriteria)
		it.MetricUnit = strings.TrimSpace(it.MetricUnit)
		if it.Title == "" {
			return fmt.Errorf("第 %d 条检查项标题不能为空", i+1)
		}
		if strings.TrimSpace(it.Category) == "" {
			it.Category = tpl.Category
		}
		key := strings.TrimSpace(it.Key)
		if key == "" || seenKeys[key] {
			key = fmt.Sprintf("%02d", i+1)
			for seenKeys[key] {
				key = fmt.Sprintf("%02d-%d", i+1, len(seenKeys)+1)
			}
		}
		it.Key = key
		seenKeys[key] = true
	}
	return nil
}

func (s *Server) handleCreateChecklist(w http.ResponseWriter, r *http.Request) {
	var tpl domain.ChecklistTemplate
	if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := normalizeAndValidateChecklist(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	c := ClaimsFromContext(r.Context())
	tpl.CreatedBy = c.Username
	if err := s.pg.CreateChecklist(r.Context(), &tpl); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("模板编号 %s (v%d) 已存在，请更换编号或派生新版本", tpl.Code, tpl.Version)})
			return
		}
		writeInternalError(w, "governance_workflow", err)
		return
	}
	s.pg.RecordAudit(r.Context(), c.Username, "create_checklist", "checklist_template", tpl.ID, map[string]any{
		"code": tpl.Code, "version": tpl.Version, "item_count": len(tpl.Items),
	})
	writeJSON(w, http.StatusCreated, tpl)
}

func (s *Server) handleUpdateChecklist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var tpl domain.ChecklistTemplate
	if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := normalizeAndValidateChecklist(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	updated, err := s.pg.UpdateChecklistDraft(r.Context(), id, &tpl)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "no rows") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "checklist template not found"})
			return
		}
		if strings.Contains(msg, "cannot be modified") || strings.Contains(strings.ToLower(msg), "unique") || strings.Contains(strings.ToLower(msg), "duplicate") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": msg})
			return
		}
		writeInternalError(w, "governance_workflow.update_checklist", err)
		return
	}
	c := ClaimsFromContext(r.Context())
	s.pg.RecordAudit(r.Context(), c.Username, "update_checklist", "checklist_template", updated.ID, map[string]any{
		"code": updated.Code, "version": updated.Version, "item_count": len(updated.Items),
	})
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleCloneChecklist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Mode string `json:"mode"` // "new_version" (default) or "copy"
		Code string `json:"code"`
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	c := ClaimsFromContext(r.Context())
	cloned, err := s.pg.CloneChecklist(r.Context(), id, strings.TrimSpace(req.Mode), req.Code, req.Name, c.Username)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "no rows") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "source checklist template not found"})
			return
		}
		if strings.Contains(strings.ToLower(msg), "unique") || strings.Contains(strings.ToLower(msg), "duplicate") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "目标模板编号已存在，请更换编号"})
			return
		}
		writeInternalError(w, "governance_workflow.clone_checklist", err)
		return
	}
	s.pg.RecordAudit(r.Context(), c.Username, "clone_checklist", "checklist_template", cloned.ID, map[string]any{
		"source_id": id, "mode": req.Mode, "code": cloned.Code, "version": cloned.Version,
	})
	writeJSON(w, http.StatusCreated, cloned)
}

func (s *Server) handleArchiveChecklist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Archived bool `json:"archived"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.Archived = true
	}
	updated, err := s.pg.SetChecklistArchive(r.Context(), id, req.Archived)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "checklist template not found"})
			return
		}
		writeInternalError(w, "governance_workflow.archive_checklist", err)
		return
	}
	c := ClaimsFromContext(r.Context())
	s.pg.RecordAudit(r.Context(), c.Username, "archive_checklist", "checklist_template", updated.ID, map[string]any{
		"archived": req.Archived, "status": updated.Status,
	})
	s.autoSyncWikiAsync(c, "checklist_archived")
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteChecklist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.pg.DeleteChecklistDraft(r.Context(), id); err != nil {
		msg := err.Error()
		if strings.Contains(msg, "no rows") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "checklist template not found"})
			return
		}
		if strings.Contains(msg, "only draft") || strings.Contains(msg, "referenced") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": msg})
			return
		}
		writeInternalError(w, "governance_workflow.delete_checklist", err)
		return
	}
	c := ClaimsFromContext(r.Context())
	s.pg.RecordAudit(r.Context(), c.Username, "delete_checklist", "checklist_template", id, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted_id": id})
}

func (s *Server) handleApproveChecklist(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	if err := s.pg.ApproveChecklist(r.Context(), r.PathValue("id"), c.Username); err != nil {
		writeInternalError(w, "governance_workflow", err)
		return
	}
	s.autoSyncWikiAsync(c, "checklist_approved")
	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

func (s *Server) handleImportBuiltinChecklists(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	res, err := s.pg.ImportBuiltinChecklists(ctx, c.Username)
	if err != nil {
		writeInternalError(w, "checklists.import_builtin", err)
		return
	}
	if res.InsertedCount > 0 {
		s.pg.RecordAudit(ctx, c.Username, "import_builtin_checklists", "checklist_template", "", map[string]any{
			"inserted_count": res.InsertedCount,
			"skipped_count":  res.SkippedCount,
			"total_builtin":  res.TotalBuiltin,
		})
		s.autoSyncWikiAsync(c, "checklist_builtin_imported")
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListInspections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	locID := r.URL.Query().Get("location_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if locID != "" && scope.Restricted && !scope.AllowsLocation(locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖职场飞检记录"})
		return
	}
	items, err := s.pg.ListInspections(ctx, locID, scope)
	if err != nil {
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var ins domain.Inspection
	if err := json.NewDecoder(r.Body).Decode(&ins); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, ins.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权为非管辖职场创建飞检单"})
		return
	}
	if ins.Inspector == "" {
		ins.Inspector = c.Username
	}
	if err := s.pg.CreateInspection(ctx, &ins); err != nil {
		writeInternalError(w, "governance_workflow", err)
		return
	}
	det, _ := s.pg.GetInspectionDetail(ctx, ins.ID)
	writeJSON(w, http.StatusCreated, det)
}

func (s *Server) handleGetInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	det, err := s.pg.GetInspectionDetail(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), det.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问非管辖职场飞检单"})
		return
	}
	writeJSON(w, http.StatusOK, det)
}

func (s *Server) handleUpdateInspectionItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	inspID := r.PathValue("id")
	det, err := s.pg.GetInspectionDetail(ctx, inspID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, det.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改非管辖职场检查项"})
		return
	}
	var patch domain.InspectionItemPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.UpdateInspectionItem(ctx, inspID, r.PathValue("itemId"), patch); err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "forbidden") {
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleCompleteInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	inspID := r.PathValue("id")
	det, err := s.pg.GetInspectionDetail(ctx, inspID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, det.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权完结非管辖职场飞检单"})
		return
	}
	var body struct {
		Summary string `json:"summary"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	score, autoRects, err := s.pg.CompleteInspection(ctx, inspID, c.Username, body.Summary)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "inspection_completed")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":              "completed",
		"score_pct":           score,
		"auto_rectifications": autoRects,
	})
}

func (s *Server) handleListRectifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	vendorFilter := r.URL.Query().Get("vendor_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if c.Role == "vendor" {
		if c.VendorID == "" {
			writeJSON(w, http.StatusOK, map[string]any{"items": []domain.Rectification{}})
			return
		}
		vendorFilter = c.VendorID
	}
	items, err := s.pg.ListRectifications(ctx, r.URL.Query().Get("status"), r.URL.Query().Get("location_id"), vendorFilter, scope)
	if err != nil {
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var rec domain.Rectification
	if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, rec.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在非管辖职场下发整改单"})
		return
	}
	rec.CreatedBy = c.Username
	if err := s.pg.CreateRectification(ctx, &rec); err != nil {
		writeInternalError(w, "rectifications.create", err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleStartRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rectID := r.PathValue("id")
	locID, _, err := s.pg.GetRectificationScope(ctx, rectID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rectification not found"})
		return
	}
	if c.Role != "vendor" && !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权操作非管辖职场整改单"})
		return
	}
	var body struct {
		Notes string `json:"notes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	vendorGuard := ""
	if c.Role == "vendor" {
		vendorGuard = c.VendorID
	}
	if err := s.pg.StartRectification(ctx, rectID, c.Username, vendorGuard, body.Notes); err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "forbidden") {
			code = http.StatusForbidden
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "in_progress"})
}

func (s *Server) handleSubmitRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rectID := r.PathValue("id")
	locID, _, err := s.pg.GetRectificationScope(ctx, rectID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rectification not found"})
		return
	}
	if c.Role != "vendor" && !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权提交非管辖职场整改单"})
		return
	}
	var body struct {
		FixNotes        string   `json:"fix_notes"`
		FixEvidenceURLs []string `json:"fix_evidence_urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	vendorGuard := ""
	if c.Role == "vendor" {
		vendorGuard = c.VendorID
	}
	if err := s.pg.SubmitRectification(ctx, rectID, c.Username, vendorGuard, body.FixNotes, body.FixEvidenceURLs); err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "forbidden") {
			code = http.StatusForbidden
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "submitted"})
}

func (s *Server) handleVerifyRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rectID := r.PathValue("id")
	locID, _, err := s.pg.GetRectificationScope(ctx, rectID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rectification not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权复核非管辖职场整改单"})
		return
	}
	var body struct {
		Decision    string `json:"decision"` // verified | rejected
		VerifyNotes string `json:"verify_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.VerifyRectification(ctx, rectID, c.Username, body.Decision, body.VerifyNotes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "rectification_"+body.Decision)
	writeJSON(w, http.StatusOK, map[string]string{"status": body.Decision})
}

const maxBatchRectificationIDs = 100

type batchRectificationItemResult struct {
	ID     string `json:"id"`
	Code   string `json:"code,omitempty"`
	OK     bool   `json:"ok"`
	Status string `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}

func dedupeNonEmptyIDs(raw []string, limit int) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, id := range raw {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Server) handleBatchRectifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"` // verify_approve | remind
		Notes  string   `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action != "verify_approve" && action != "remind" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action 必须为 verify_approve 或 remind"})
		return
	}
	if len(body.IDs) > maxBatchRectificationIDs {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("单次批量操作最多支持 %d 条整改单", maxBatchRectificationIDs)})
		return
	}
	ids := dedupeNonEmptyIDs(body.IDs, maxBatchRectificationIDs)
	if len(ids) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请至少选择一条整改单"})
		return
	}

	notes := strings.TrimSpace(body.Notes)
	results := make([]batchRectificationItemResult, 0, len(ids))
	succeeded := 0
	remindedLines := make([]string, 0)

	for _, id := range ids {
		rec, err := s.pg.GetRectificationActionSummary(ctx, id)
		if err != nil {
			results = append(results, batchRectificationItemResult{ID: id, OK: false, Error: "整改单不存在"})
			continue
		}
		if !s.canAccessRoom(ctx, c, rec.LocationID) {
			results = append(results, batchRectificationItemResult{ID: id, Code: rec.Code, OK: false, Error: "无权操作非管辖职场整改单"})
			continue
		}

		switch action {
		case "verify_approve":
			vNote := notes
			if vNote == "" {
				vNote = "批量复验通过，闭环"
			}
			if err := s.pg.VerifyRectification(ctx, id, c.Username, "verified", vNote); err != nil {
				results = append(results, batchRectificationItemResult{ID: id, Code: rec.Code, OK: false, Status: rec.Status, Error: err.Error()})
				continue
			}
			succeeded++
			results = append(results, batchRectificationItemResult{ID: id, Code: rec.Code, OK: true, Status: "verified"})

		case "remind":
			if rec.Status == "verified" {
				results = append(results, batchRectificationItemResult{ID: id, Code: rec.Code, OK: false, Status: rec.Status, Error: "已闭环整改单无需催办"})
				continue
			}
			rNote := notes
			if rNote == "" {
				rNote = "管理员批量催办，请尽快完成现场整改并上传凭证"
			}
			_ = s.pg.RecordRectificationReminder(ctx, id, rec.Status, c.Username, "催办提醒: "+rNote)
			succeeded++
			owner := rec.OwnerName
			if owner == "" {
				owner = "未指定"
			}
			remindedLines = append(remindedLines, fmt.Sprintf("- [%s] %s（%s / 责任人:%s / 截止:%s）", rec.Code, rec.Title, rec.LocationName, owner, rec.DueDate))
			results = append(results, batchRectificationItemResult{ID: id, Code: rec.Code, OK: true, Status: rec.Status})
		}
	}

	notifSent := false
	notifDetail := ""
	if action == "remind" && len(remindedLines) > 0 {
		msgTitle := fmt.Sprintf("SiteWard 整改单批量催办（%d 项）", len(remindedLines))
		msgBody := fmt.Sprintf("发起人：%s\n备注：%s\n\n待闭环整改清单：\n%s", c.Username, notes, strings.Join(remindedLines, "\n"))
		if rep, err := s.pg.DispatchAlertNotificationByActor(ctx, msgTitle, msgBody, "warning", "", c.Username); err == nil && rep != nil {
			notifSent = rep.TotalSent > 0
			notifDetail = fmt.Sprintf("渠道发送成功 %d / %d", rep.TotalSent, len(rep.Results))
		} else if err != nil {
			notifDetail = err.Error()
		}
		s.pg.RecordAudit(ctx, c.Username, "rectification_batch_remind", "rectification", "", map[string]any{
			"total": len(ids), "succeeded": succeeded, "notification_sent": notifSent, "notes": notes,
		})
	} else if action == "verify_approve" && succeeded > 0 {
		s.autoSyncWikiAsync(c, "rectification_batch_verified")
		s.pg.RecordAudit(ctx, c.Username, "rectification_batch_verify", "rectification", "", map[string]any{
			"total": len(ids), "succeeded": succeeded, "skipped": len(ids) - succeeded, "notes": notes,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"action":              action,
		"total":               len(ids),
		"succeeded":           succeeded,
		"skipped":             len(ids) - succeeded,
		"notification_sent":   notifSent,
		"notification_detail": notifDetail,
		"results":             results,
	})
}

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	q := r.URL.Query()
	scope := s.resolveGovernanceScope(ctx, c)
	vendorQ := q.Get("vendor_id")
	if c.Role == "vendor" {
		vendorQ = c.VendorID
	}
	items, err := s.pg.ListIncidents(ctx, q.Get("category"), q.Get("carrier"), q.Get("device_model"), vendorQ, q.Get("profile_id"), scope)
	if err != nil {
		writeInternalError(w, "incidents.list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var inc domain.Incident
	if err := json.NewDecoder(r.Body).Decode(&inc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, inc.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在非管辖职场登记故障复盘"})
		return
	}
	inc.CreatedBy = c.Username
	if err := s.pg.CreateIncident(ctx, &inc); err != nil {
		writeInternalError(w, "incidents.create", err)
		return
	}
	s.autoSyncWikiAsync(c, "incident_created")
	writeJSON(w, http.StatusCreated, inc)
}
