package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"dcim/internal/domain"
	"dcim/internal/service"
)

func (s *Server) handleListChecklists(w http.ResponseWriter, r *http.Request) {
	items, err := s.checklists.ListChecklists(r.Context())
	if err != nil {
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateChecklist(w http.ResponseWriter, r *http.Request) {
	var tpl domain.ChecklistTemplate
	if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	c := ClaimsFromContext(r.Context())
	if err := s.checklists.CreateChecklist(r.Context(), &tpl, c.Username); err != nil {
		var validation *service.ChecklistValidationError
		if errors.As(err, &validation) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("模板编号 %s (v%d) 已存在，请更换编号或派生新版本", tpl.Code, tpl.Version)})
			return
		}
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusCreated, tpl)
}

func (s *Server) handleUpdateChecklist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var tpl domain.ChecklistTemplate
	if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	c := ClaimsFromContext(r.Context())
	updated, err := s.checklists.UpdateChecklistDraft(r.Context(), id, &tpl, c.Username)
	if err != nil {
		var validation *service.ChecklistValidationError
		if errors.As(err, &validation) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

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
	cloned, err := s.checklists.CloneChecklist(r.Context(), id, req.Mode, req.Code, req.Name, c.Username)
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
	c := ClaimsFromContext(r.Context())
	updated, err := s.checklists.SetChecklistArchive(r.Context(), id, req.Archived, c.Username)
	if err != nil {
		if errors.Is(err, domain.ErrChecklistIncomplete) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "no rows") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "checklist template not found"})
			return
		}
		writeInternalError(w, "governance_workflow.archive_checklist", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteChecklist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c := ClaimsFromContext(r.Context())
	if err := s.checklists.DeleteChecklistDraft(r.Context(), id, c.Username); err != nil {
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
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted_id": id})
}

func (s *Server) handleApproveChecklist(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	if err := s.checklists.ApproveChecklist(r.Context(), r.PathValue("id"), c.Username); err != nil {
		if errors.Is(err, domain.ErrChecklistNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, domain.ErrChecklistNotDraft) || errors.Is(err, domain.ErrChecklistIncomplete) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

func (s *Server) handleImportBuiltinChecklists(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	res, err := s.checklists.ImportBuiltinChecklists(ctx, c.Username)
	if err != nil {
		writeInternalError(w, "checklists.import_builtin", err)
		return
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
	items, err := s.inspections.ListInspections(ctx, locID, scope)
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
	det, err := s.inspections.CreateInspection(ctx, &ins, c.Username)
	if err != nil {
		if errors.Is(err, domain.ErrInspectionTemplateUnavailable) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "governance_workflow", err)
		return
	}
	writeJSON(w, http.StatusCreated, det)
}

func (s *Server) handleGetInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	det, err := s.inspections.GetInspectionDetail(ctx, r.PathValue("id"))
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
	det, err := s.inspections.GetInspectionDetail(ctx, inspID)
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
	if err := s.inspections.UpdateInspectionItem(ctx, inspID, r.PathValue("itemId"), patch); err != nil {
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
	det, err := s.inspections.GetInspectionDetail(ctx, inspID)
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
	score, autoRects, err := s.inspections.CompleteInspection(ctx, inspID, c.Username, body.Summary)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":              "completed",
		"score_pct":           score.ScorePct,
		"score_status":        score.Status(),
		"applicable_count":    score.ApplicableCount,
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
	items, err := s.rectifications.ListRectifications(ctx, r.URL.Query().Get("status"), r.URL.Query().Get("location_id"), vendorFilter, scope)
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
	if err := s.rectifications.CreateRectification(ctx, &rec, c.Username); err != nil {
		writeInternalError(w, "rectifications.create", err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleStartRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rectID := r.PathValue("id")
	locID, _, err := s.rectifications.GetRectificationScope(ctx, rectID)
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
	if err := s.rectifications.StartRectification(ctx, rectID, c.Username, vendorGuard, body.Notes, c.Role == "vendor"); err != nil {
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
	locID, _, err := s.rectifications.GetRectificationScope(ctx, rectID)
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
	if err := s.rectifications.SubmitRectification(ctx, rectID, c.Username, vendorGuard, body.FixNotes, body.FixEvidenceURLs, c.Role == "vendor"); err != nil {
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
	locID, _, err := s.rectifications.GetRectificationScope(ctx, rectID)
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
	if err := s.rectifications.VerifyRectification(ctx, rectID, c.Username, body.Decision, body.VerifyNotes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": body.Decision})
}

func (s *Server) handleBatchRectifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
		Notes  string   `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	result, err := s.rectifications.BatchRectifications(ctx, c.Username, func(location string) bool { return s.canAccessRoom(ctx, c, location) }, service.BatchRectificationRequest{IDs: body.IDs, Action: body.Action, Notes: body.Notes})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
