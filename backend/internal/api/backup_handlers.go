package api

import (
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerBackupRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin"}, h)
	}

	s.mux.HandleFunc("GET /api/v1/system/backup/health", anyAuth(s.handleGetBackupHealth))
	s.mux.HandleFunc("GET /api/v1/system/backup/runs", adminAuth(s.handleListBackupRuns))
	s.mux.HandleFunc("POST /api/v1/system/backup/run-now", adminAuth(s.handleRunScheduledBackupNow))
	s.mux.HandleFunc("POST /api/v1/system/backup/verify", adminAuth(s.handleVerifyBackupDrill))
	s.mux.HandleFunc("GET /api/v1/system/backup/export.zip", adminAuth(s.handleExportBackupZIP))
	s.mux.HandleFunc("GET /api/v1/system/backup/export.json", adminAuth(s.handleExportBackupJSON))
	s.mux.HandleFunc("POST /api/v1/system/backup/import", adminAuth(s.handleImportBackup))
}

func (s *Server) handleGetBackupHealth(w http.ResponseWriter, r *http.Request) {
	health := s.pg.GetBackupHealth(r.Context())
	writeJSON(w, http.StatusOK, health)
}

func (s *Server) handleListBackupRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.pg.ListBackupRuns(r.Context(), 20)
	if err != nil {
		writeInternalError(w, "backup.list_runs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": runs})
}

func (s *Server) handleRunScheduledBackupNow(w http.ResponseWriter, r *http.Request) {
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	targetDir := strings.TrimSpace(os.Getenv("BACKUP_AUTO_DIR"))
	s3Enabled := store.LoadBackupS3ConfigFromEnv().Enabled()
	if targetDir == "" && !s3Enabled {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未配置 BACKUP_AUTO_DIR 或 BACKUP_S3_*，请先配置归档目录/对象存储或使用手动导出"})
		return
	}
	run, err := s.pg.WriteScheduledLocalBackup(r.Context(), targetDir, actor, s.telemetryEnabled)
	if err != nil {
		writeInternalError(w, "backup.run_now", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "run": run})
}

// handleVerifyBackupDrill runs a non-destructive restore drill (dry-run):
// - If a backup file (.zip/.json/.zip.enc) is uploaded, verifies that file.
// - Otherwise builds a live backup snapshot (encrypted if BACKUP_ENCRYPTION_KEY is set) and verifies full round-trip integrity.
func (s *Server) handleVerifyBackupDrill(w http.ResponseWriter, r *http.Request) {
	const maxBackupSize = 32 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupSize)
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	key := strings.TrimSpace(os.Getenv("BACKUP_ENCRYPTION_KEY"))

	var raw []byte
	sourceLabel := "live_roundtrip_drill"
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxBackupSize); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid multipart backup file"})
			return
		}
		file, hdr, ferr := r.FormFile("file")
		if ferr == nil {
			defer file.Close()
			sourceLabel = hdr.Filename
			var readErr error
			raw, readErr = io.ReadAll(io.LimitReader(file, maxBackupSize))
			if readErr != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read uploaded backup file"})
				return
			}
		}
	} else if r.ContentLength > 0 {
		body, readErr := io.ReadAll(io.LimitReader(r.Body, maxBackupSize))
		if readErr == nil && len(body) > 0 && body[0] != '{' {
			raw = body
			sourceLabel = "uploaded_payload"
		}
	}

	if len(raw) == 0 {
		zipBytes, err := s.pg.BuildFullBackupZIPBytes(r.Context(), actor, s.telemetryEnabled)
		if err != nil {
			s.pg.RecordBackupRun(r.Context(), domain.BackupRun{
				Mode:         "restore_drill",
				Actor:        actor,
				Status:       "failed",
				ErrorMessage: err.Error(),
			})
			writeInternalError(w, "backup.verify_build", err)
			return
		}
		if key != "" {
			enc, encErr := store.EncryptBackupAESGCM(zipBytes, key)
			if encErr != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": encErr.Error()})
				return
			}
			raw = enc
			sourceLabel = "live_encrypted_roundtrip"
		} else {
			raw = zipBytes
		}
	}

	res, err := store.VerifyBackupPayload(raw, key, sourceLabel)
	if err != nil {
		s.pg.RecordBackupRun(r.Context(), domain.BackupRun{
			Mode:         "restore_drill",
			Encrypted:    store.IsEncryptedBackup(raw),
			SizeBytes:    int64(len(raw)),
			FilePath:     sourceLabel,
			Actor:        actor,
			Status:       "failed",
			ErrorMessage: err.Error(),
		})
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.pg.RecordBackupRun(r.Context(), domain.BackupRun{
		Mode:      "restore_drill",
		Encrypted: res.Encrypted,
		SizeBytes: res.SizeBytes,
		FilePath:  res.Source,
		Actor:     actor,
		Status:    "success",
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExportBackupZIP(w http.ResponseWriter, r *http.Request) {
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil {
		actor = c.Username
	}
	raw, err := s.pg.BuildFullBackupZIPBytes(r.Context(), actor, s.telemetryEnabled)
	if err != nil {
		writeInternalError(w, "backup.export_zip", err)
		return
	}
	encrypted := false
	fn := "siteward-full-backup-" + time.Now().Format("20060102-1504") + ".zip"
	contentType := "application/zip"
	if r.URL.Query().Get("encrypt") == "1" {
		key := strings.TrimSpace(os.Getenv("BACKUP_ENCRYPTION_KEY"))
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未配置 BACKUP_ENCRYPTION_KEY，无法导出加密备份"})
			return
		}
		enc, encErr := store.EncryptBackupAESGCM(raw, key)
		if encErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": encErr.Error()})
			return
		}
		raw = enc
		encrypted = true
		fn += ".enc"
		contentType = "application/octet-stream"
	}
	s.pg.RecordBackupRun(r.Context(), domain.BackupRun{
		Mode:      "manual_zip",
		Encrypted: encrypted,
		SizeBytes: int64(len(raw)),
		FilePath:  fn,
		Actor:     actor,
		Status:    "success",
	})
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+fn+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleExportBackupJSON(w http.ResponseWriter, r *http.Request) {
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil {
		actor = c.Username
	}
	bundle, err := s.pg.ExportFullBackup(r.Context(), actor)
	if err != nil {
		writeInternalError(w, "backup.export_json", err)
		return
	}
	raw, err := store.EncodeBackupJSON(bundle)
	if err != nil {
		writeInternalError(w, "backup.encode_json", err)
		return
	}
	fn := "siteward-backup-" + time.Now().Format("20060102-1504") + ".json"
	s.pg.RecordBackupRun(r.Context(), domain.BackupRun{
		Mode:      "manual_json",
		Encrypted: false,
		SizeBytes: int64(len(raw)),
		FilePath:  fn,
		Actor:     actor,
		Status:    "success",
	})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fn+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleImportBackup(w http.ResponseWriter, r *http.Request) {
	const maxBackupSize = 32 << 20 // 32MB
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupSize)

	var raw []byte
	var err error
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxBackupSize); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid multipart backup file"})
			return
		}
		file, _, ferr := r.FormFile("file")
		if ferr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing backup file field"})
			return
		}
		defer file.Close()
		raw, err = io.ReadAll(io.LimitReader(file, maxBackupSize))
	} else {
		raw, err = io.ReadAll(io.LimitReader(r.Body, maxBackupSize))
	}
	if err != nil || len(raw) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "empty or unreadable backup payload"})
		return
	}
	if store.IsEncryptedBackup(raw) {
		key := strings.TrimSpace(os.Getenv("BACKUP_ENCRYPTION_KEY"))
		dec, decErr := store.DecryptBackupAESGCM(raw, key)
		if decErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": decErr.Error()})
			return
		}
		raw = dec
	}

	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil {
		actor = c.Username
	}
	res, err := s.pg.RestoreBackupBundle(r.Context(), raw, actor)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "unsupported") || strings.Contains(err.Error(), "checksum") || strings.Contains(err.Error(), "missing") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "backup.import", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
