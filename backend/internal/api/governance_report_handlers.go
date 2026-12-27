package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/store"
)

var allowedAttachmentExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".heic": "image/heic",
	".heif": "image/heic",
	".pdf":  "application/pdf",
}

func sniffSafeAttachmentType(head []byte, origExt string) (safeExt, safeMIME string, ok bool) {
	extLow := strings.ToLower(strings.TrimSpace(origExt))
	expectedMIME, extOK := allowedAttachmentExts[extLow]
	if !extOK {
		return "", "", false
	}
	detected := http.DetectContentType(head)
	switch {
	case detected == "image/jpeg" && (extLow == ".jpg" || extLow == ".jpeg"):
		return ".jpg", "image/jpeg", true
	case detected == "image/png" && extLow == ".png":
		return ".png", "image/png", true
	case detected == "image/webp" && extLow == ".webp":
		return ".webp", "image/webp", true
	case detected == "application/pdf" && extLow == ".pdf":
		return ".pdf", "application/pdf", true
	case (extLow == ".heic" || extLow == ".heif") && len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		brand := string(head[8:12])
		if brand == "heic" || brand == "heix" || brand == "mif1" || brand == "msf1" {
			return extLow, expectedMIME, true
		}
	}
	return "", "", false
}

func (s *Server) handleAccessAudit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		LocationID   *string `json:"location_id"`
		BadgeText    string  `json:"badge_text"`
		DepartedText string  `json:"departed_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if body.LocationID != nil && *body.LocationID != "" && !s.canAccessRoom(ctx, c, *body.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权对非管辖职场执行门禁比对"})
		return
	}
	res := store.RunAccessAudit(strings.Split(body.BadgeText, "\n"), strings.Split(body.DepartedText, "\n"))
	s.pg.SaveAccessAuditRecord(ctx, body.LocationID, c.Username, res)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMonthlyReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	rep, err := s.pg.BuildMonthlyReport(ctx, r.URL.Query().Get("month"), scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	rep.ScopeKey = s.reportScopeKey(c)
	switch strings.ToLower(r.URL.Query().Get("format")) {
	case "markdown":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="workplace-governance-report-`+rep.Month+`.md"`)
		_, _ = w.Write([]byte(rep.Markdown))
		return
	case "pdf", "print":
		autoPrint := r.URL.Query().Get("autoprint") != "0"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="workplace-governance-report-`+rep.Month+`.html"`)
		_, _ = w.Write([]byte(store.RenderMonthlyReportPrintHTML(rep, autoPrint)))
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleArchiveMonthlyReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		Month string `json:"month"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	scope := s.resolveGovernanceScope(ctx, c)
	snap, err := s.pg.ArchiveMonthlyReport(ctx, body.Month, c.Username, s.reportScopeKey(c), scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	s.autoSyncWikiAsync(c, "monthly_report_archived")
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) handleListReportSnapshots(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scopeKey := s.reportScopeKey(c)
	if c.Role == "admin" || c.Role == "reviewer" {
		scopeKey = ""
	}
	items, err := s.pg.ListMonthlyReportSnapshots(ctx, scopeKey)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListInspectionPlans(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.pg.ListInspectionPlans(ctx, scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGenerateInspectionPlan(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		Month             string  `json:"month"`
		TargetCoveragePct float64 `json:"target_coverage_pct"`
		RandomSeed        int64   `json:"random_seed"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	scope := s.resolveGovernanceScope(ctx, c)
	plan, err := s.pg.GenerateInspectionPlan(ctx, body.Month, c.Username, body.TargetCoveragePct, body.RandomSeed, scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (s *Server) handleGetGovernanceSettings(w http.ResponseWriter, r *http.Request) {
	weights := s.pg.GetGovernanceRiskWeights(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"risk_weights": weights})
}

func (s *Server) handleSaveGovernanceSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RiskWeights domain.RiskWeightsConfig `json:"risk_weights"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.SaveGovernanceRiskWeights(r.Context(), ClaimsFromContext(r.Context()).Username, body.RiskWeights); err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleImportNetBoxProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAMLText string `json:"yaml_text"`
		Category string `json:"category"`
		Preview  bool   `json:"preview"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.YAMLText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yaml_text is required"})
		return
	}
	prof, outYAML, err := profile.ConvertNetBoxToProfile([]byte(body.YAMLText), body.Category)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.Preview {
		writeJSON(w, http.StatusOK, map[string]any{
			"slug":    prof.Slug,
			"profile": prof,
			"yaml":    outYAML,
		})
		return
	}
	actor := requestActor(r)
	saved, created, err := s.pg.UpsertImportedProfile(r.Context(), actor, &prof)
	if err != nil {
		var conflictErr *store.ProfileConflictError
		if errors.As(err, &conflictErr) {
			writeJSON(w, http.StatusConflict, conflictErr)
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"slug":    saved.Slug,
		"created": created,
		"profile": saved,
		"yaml":    outYAML,
	})
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	const maxUploadBytes = 12 << 20 // 10 MiB file + multipart overhead
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file too large or invalid multipart"})
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing file field"})
		return
	}
	defer file.Close()
	const maxFileBytes = 10 << 20
	if hdr.Size > maxFileBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "attachment exceeds 10 MiB"})
		return
	}

	// Sniff actual file magic bytes & strictly whitelist safe image/PDF formats (blocks HTML/SVG XSS!)
	head := make([]byte, 512)
	hn, _ := io.ReadFull(file, head)
	head = head[:hn]
	safeExt, safeMIME, validType := sniffSafeAttachmentType(head, filepath.Ext(hdr.Filename))
	if !validType {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅允许上传 JPG / PNG / WEBP / HEIC 图片或 PDF 文件（已拦截潜在脚本文件）"})
		return
	}

	locIDStr := strings.TrimSpace(r.FormValue("location_id"))
	entityType := strings.TrimSpace(r.FormValue("entity_type"))
	entityIDStr := strings.TrimSpace(r.FormValue("entity_id"))
	var vendorIDPtr *string
	if c.Role == "vendor" && c.VendorID != "" {
		v := c.VendorID
		vendorIDPtr = &v
	}
	if entityType == "rectification" && entityIDStr != "" {
		rLoc, rVend, rErr := s.pg.GetRectificationScope(ctx, entityIDStr)
		if rErr != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "rectification not found"})
			return
		}
		if c.Role == "vendor" && (c.VendorID == "" || c.VendorID != rVend) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权向非本司整改单上传证据文件"})
			return
		}
		locIDStr = rLoc
		if rVend != "" {
			vendorIDPtr = &rVend
		}
	}
	if locIDStr != "" && c.Role != "vendor" && !s.canAccessRoom(ctx, c, locIDStr) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权向非管辖职场上传证据文件"})
		return
	}

	if err := os.MkdirAll(s.uploadDir, 0o750); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "prepare upload dir failed"})
		return
	}
	rnd := make([]byte, 12)
	_, _ = rand.Read(rnd)
	safeName := hex.EncodeToString(rnd) + safeExt
	destPath := filepath.Join(s.uploadDir, safeName)

	out, err := os.Create(destPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "save file failed"})
		return
	}
	saved := false
	defer func() {
		if !saved {
			_ = os.Remove(destPath)
		}
	}()
	size, writeErr := io.Copy(out, io.LimitReader(io.MultiReader(bytes.NewReader(head), file), maxFileBytes+1))
	closeErr := out.Close()
	if size > maxFileBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "attachment exceeds 10 MiB"})
		return
	}
	if writeErr != nil || closeErr != nil || size != hdr.Size {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "save attachment failed"})
		return
	}
	var locPtr, entityPtr *string
	if locIDStr != "" {
		locPtr = &locIDStr
	}
	if entityIDStr != "" {
		entityPtr = &entityIDStr
	}
	att := &domain.Attachment{
		FileName:    filepath.Base(hdr.Filename),
		ContentType: safeMIME,
		SizeBytes:   size,
		StoragePath: safeName,
		UploadedBy:  c.Username,
		LocationID:  locPtr,
		EntityType:  entityType,
		EntityID:    entityPtr,
		VendorID:    vendorIDPtr,
	}
	if err := s.pg.InsertAttachment(ctx, att); err != nil {
		writeInternalError(w, "attachments.insert", err)
		return
	}
	saved = true
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        att.ID,
		"file_name": att.FileName,
		"url":       "/api/v1/governance/attachments/" + att.ID,
	})
}

func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	att, err := s.pg.GetAttachment(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	// Device profile faceplate images are shared catalog assets readable by all authenticated users.
	isProfileImage := att.EntityType == "device_profile" && strings.HasPrefix(att.ContentType, "image/")
	if !isProfileImage {
		// Strict scope check on governance evidence attachment download
		if c.Role == "vendor" {
			if att.UploadedBy != c.Username && (att.VendorID == nil || *att.VendorID != c.VendorID) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下载非本司整改证据附件"})
				return
			}
		} else if _, restricted := s.resolveAllowedRooms(ctx, c); restricted {
			if att.LocationID != nil && *att.LocationID != "" {
				if !s.canAccessRoom(ctx, c, *att.LocationID) {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下载非管辖职场附件"})
					return
				}
			} else if att.UploadedBy != c.Username {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下载未绑定职场的他方附件"})
				return
			}
		}
	}

	fullPath := filepath.Join(s.uploadDir, filepath.Base(att.StoragePath))
	safeFile := strings.NewReplacer(`"`, "", `\`, "", "\n", "", "\r", "").Replace(filepath.Base(att.FileName))
	if safeFile == "" {
		safeFile = "evidence"
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if isProfileImage {
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeFile))
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeFile))
	}
	if att.ContentType != "" {
		w.Header().Set("Content-Type", att.ContentType)
	}
	http.ServeFile(w, r, fullPath)
}
