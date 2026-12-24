package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/store"
	"github.com/jackc/pgx/v5"
)

func requestActor(r *http.Request) string {
	if c := ClaimsFromContext(r.Context()); c != nil && strings.TrimSpace(c.Username) != "" {
		return c.Username
	}
	return "system"
}

func (s *Server) registerProfileRoutes(
	anyAuth func(http.HandlerFunc) http.HandlerFunc,
	opAuth func(http.HandlerFunc) http.HandlerFunc,
	adminAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	s.mux.HandleFunc("GET /api/v1/profiles/{id}", anyAuth(s.handleGetDeviceProfile))
	s.mux.HandleFunc("GET /api/v1/profiles/{id}/devices", anyAuth(s.handleListProfileDevices))
	s.mux.HandleFunc("POST /api/v1/profiles", opAuth(s.handleCreateDeviceProfile))
	s.mux.HandleFunc("PATCH /api/v1/profiles/{id}", opAuth(s.handleUpdateDeviceProfile))
	s.mux.HandleFunc("POST /api/v1/profiles/{id}/clone", opAuth(s.handleCloneDeviceProfile))
	s.mux.HandleFunc("POST /api/v1/profiles/{id}/reset-default", opAuth(s.handleResetDeviceProfileDefault))
	s.mux.HandleFunc("POST /api/v1/profiles/{id}/archive", opAuth(s.handleArchiveDeviceProfile))
	s.mux.HandleFunc("DELETE /api/v1/profiles/{id}", adminAuth(s.handleDeleteDeviceProfile))
	s.mux.HandleFunc("POST /api/v1/profiles/{id}/sync-ports", opAuth(s.handleSyncProfilePorts))
	s.mux.HandleFunc("GET /api/v1/profiles/{id}/export-yaml", anyAuth(s.handleExportProfileYAML))
	s.mux.HandleFunc("POST /api/v1/profiles/import-yaml", opAuth(s.handleImportProfileYAML))
	s.mux.HandleFunc("POST /api/v1/catalog/import-netbox", adminAuth(s.handleImportNetBoxProfile))
	s.mux.HandleFunc("POST /api/v1/devices/{id}/sync-ports", opAuth(s.handleSyncDevicePorts))
}

func (s *Server) handleGetDeviceProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.pg.GetProfileByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "设备型号不存在"})
			return
		}
		writeInternalError(w, "profiles.get", err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleListProfileDevices(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.pg.GetProfileByID(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "设备型号不存在"})
			return
		}
		writeInternalError(w, "profiles.devices.profile", err)
		return
	}
	items, err := s.pg.ListDevicesByProfile(r.Context(), id)
	if err != nil {
		writeInternalError(w, "profiles.devices.list", err)
		return
	}
	claims := ClaimsFromContext(r.Context())
	filtered := make([]store.ProfileDeviceUsage, 0, len(items))
	for _, it := range items {
		if it.RoomID == "" || s.canAccessRoom(r.Context(), claims, it.RoomID) {
			filtered = append(filtered, it)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profile_id": id,
		"count":      len(filtered),
		"items":      filtered,
	})
}

func (s *Server) handleCreateDeviceProfile(w http.ResponseWriter, r *http.Request) {
	var p domain.DeviceProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的 JSON 请求体"})
		return
	}
	p.Source = "custom"
	if err := s.pg.CreateProfile(r.Context(), requestActor(r), &p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	created, err := s.pg.GetProfileByID(r.Context(), p.ID)
	if err != nil {
		writeJSON(w, http.StatusCreated, p)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateDeviceProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p domain.DeviceProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的 JSON 请求体"})
		return
	}
	updated, err := s.pg.UpdateProfile(r.Context(), id, requestActor(r), &p)
	if err != nil {
		var conflictErr *store.ProfileConflictError
		if errors.As(err, &conflictErr) {
			writeJSON(w, http.StatusConflict, conflictErr)
			return
		}
		if strings.Contains(err.Error(), "not found") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "设备型号不存在"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleCloneDeviceProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Slug   string `json:"slug"`
		Vendor string `json:"vendor"`
		Model  string `json:"model"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	cloned, err := s.pg.CloneProfile(r.Context(), id, requestActor(r), body.Slug, body.Vendor, body.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, cloned)
}

func (s *Server) handleResetDeviceProfileDefault(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cur, err := s.pg.GetProfileByID(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "设备型号不存在"})
		return
	}
	if cur.Source != "builtin" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅内置标准型号支持恢复默认"})
		return
	}
	var builtinDef domain.DeviceProfile
	found := false
	if s.catalogDir != "" {
		if reg, loadErr := profile.LoadDir(filepath.Join(s.catalogDir, "profiles")); loadErr == nil {
			builtinDef, found = reg.Get(cur.Slug)
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到对应的出厂 YAML 定义文件"})
		return
	}
	updated, err := s.pg.ResetBuiltinProfile(r.Context(), id, requestActor(r), builtinDef)
	if err != nil {
		var conflictErr *store.ProfileConflictError
		if errors.As(err, &conflictErr) {
			writeJSON(w, http.StatusConflict, conflictErr)
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleArchiveDeviceProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Archived bool `json:"archived"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的请求体"})
		return
	}
	updated, err := s.pg.SetProfileArchived(r.Context(), id, requestActor(r), body.Archived)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteDeviceProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.pg.DeleteProfile(r.Context(), id, requestActor(r)); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "设备型号不存在"})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleSyncProfilePorts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := s.pg.SyncMissingInterfaces(r.Context(), id, "", requestActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSyncDevicePorts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	deviceID := r.PathValue("id")
	roomID, err := s.pg.GetDeviceRoomID(ctx, deviceID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权操作该机房设备"})
		return
	}
	res, err := s.pg.SyncMissingInterfaces(ctx, "", deviceID, requestActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExportProfileYAML(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.pg.GetProfileByID(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "设备型号不存在"})
		return
	}
	outYAML, err := profile.MarshalProfileYAML(p)
	if err != nil {
		writeInternalError(w, "profiles.export_yaml", err)
		return
	}
	if r.URL.Query().Get("format") == "json" {
		writeJSON(w, http.StatusOK, map[string]string{"slug": p.Slug, "yaml": outYAML})
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.yaml"`, p.Slug))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(outYAML))
}

func (s *Server) handleImportProfileYAML(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAMLText string `json:"yaml_text"`
		Preview  bool   `json:"preview"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.YAMLText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yaml_text is required"})
		return
	}
	p, err := profile.ParseProfileYAML([]byte(body.YAMLText))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	p.Source = "custom"
	outYAML, _ := profile.MarshalProfileYAML(p)
	if body.Preview {
		writeJSON(w, http.StatusOK, map[string]any{
			"slug":    p.Slug,
			"profile": p,
			"yaml":    outYAML,
		})
		return
	}
	saved, created, err := s.pg.UpsertImportedProfile(r.Context(), requestActor(r), &p)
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
