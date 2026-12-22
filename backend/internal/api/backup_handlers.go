package api

import (
	"io"
	"net/http"
	"strings"
	"time"

	"dcim/internal/store"
)

func (s *Server) registerBackupRoutes() {
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin"}, h)
	}

	s.mux.HandleFunc("GET /api/v1/system/backup/export.zip", adminAuth(s.handleExportBackupZIP))
	s.mux.HandleFunc("GET /api/v1/system/backup/export.json", adminAuth(s.handleExportBackupJSON))
	s.mux.HandleFunc("POST /api/v1/system/backup/import", adminAuth(s.handleImportBackup))
}

func (s *Server) handleExportBackupZIP(w http.ResponseWriter, r *http.Request) {
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil {
		actor = c.Username
	}
	raw, err := s.pg.BuildFullBackupZIPBytes(r.Context(), actor, s.telemetryEnabled)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	fn := "siteward-full-backup-" + time.Now().Format("20060102-1504") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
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
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	raw, err := store.EncodeBackupJSON(bundle)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	fn := "siteward-backup-" + time.Now().Format("20060102-1504") + ".json"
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

	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil {
		actor = c.Username
	}
	res, err := s.pg.RestoreBackupBundle(r.Context(), raw, actor)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "unsupported") || strings.Contains(err.Error(), "checksum") || strings.Contains(err.Error(), "missing") {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	_ = store.MaskWikiConfig
	writeJSON(w, http.StatusOK, res)
}
