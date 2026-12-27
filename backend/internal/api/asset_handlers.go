package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerAssetAndSettingsRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	opAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner", "operator"}, h)
	}
	govWrite := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner"}, h)
	}
	reviewAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer"}, h)
	}
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole([]string{"admin"}, h) }

	// Locations / Rooms CRUD (creating top-level/arbitrary locations requires reviewer/admin)
	s.mux.HandleFunc("POST /api/v1/locations", reviewAuth(s.handleCreateLocation))
	s.mux.HandleFunc("PATCH /api/v1/locations/{id}", opAuth(s.handleUpdateLocation))
	s.mux.HandleFunc("PUT /api/v1/locations/{id}/layout", opAuth(s.handleSaveRoomLayout))

	// Racks CRUD
	s.mux.HandleFunc("POST /api/v1/racks", opAuth(s.handleCreateRack))
	s.mux.HandleFunc("PATCH /api/v1/racks/{id}", opAuth(s.handleUpdateRack))
	s.mux.HandleFunc("DELETE /api/v1/racks/{id}", opAuth(s.handleDeleteRack))

	// Devices Create & Delete (PATCH already registered)
	s.mux.HandleFunc("POST /api/v1/devices", opAuth(s.handleCreateDevice))
	s.mux.HandleFunc("DELETE /api/v1/devices/{id}", opAuth(s.handleDeleteDevice))

	// Power Feed Mapping
	s.mux.HandleFunc("POST /api/v1/power-feeds", govWrite(s.handleUpsertPowerFeed))

	// Auth self-service password + Admin user/scope management + Audit logs (global audit log restricted to admin/reviewer)
	s.mux.HandleFunc("POST /api/v1/auth/change-password", anyAuth(s.handleChangePassword))
	s.mux.HandleFunc("GET /api/v1/system/users", adminAuth(s.handleListUsers))
	s.mux.HandleFunc("POST /api/v1/system/users", adminAuth(s.handleCreateUser))
	s.mux.HandleFunc("PATCH /api/v1/system/users/{id}", adminAuth(s.handleUpdateUser))
	s.mux.HandleFunc("POST /api/v1/system/users/{id}/revoke-sessions", adminAuth(s.handleRevokeUserSessions))
	s.mux.HandleFunc("GET /api/v1/system/audit-logs", reviewAuth(s.handleListAuditLogs))
	s.mux.HandleFunc("GET /api/v1/system/audit-logs/export.csv", reviewAuth(s.handleExportAuditLogsCSV))
}

func (s *Server) handleCreateLocation(w http.ResponseWriter, r *http.Request) {
	var loc domain.Location
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := ClaimsFromContext(r.Context()).Username
	if err := s.pg.CreateLocation(r.Context(), actor, &loc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusCreated, loc)
}

func (s *Server) handleUpdateLocation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id := r.PathValue("id")
	if !s.canAccessRoom(ctx, c, id) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改该机房配置"})
		return
	}
	var patch domain.LocationPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.UpdateLocation(ctx, id, c.Username, patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	s.autoSyncWikiAsync(c, "location_updated")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleCreateRack(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var rk domain.Rack
	if err := json.NewDecoder(r.Body).Decode(&rk); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, rk.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在该机房新建机柜"})
		return
	}
	if err := s.pg.CreateRack(ctx, c.Username, &rk); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	s.autoSyncWikiAsync(c, "rack_created")
	writeJSON(w, http.StatusCreated, rk)
}

func (s *Server) handleUpdateRack(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rackID := r.PathValue("id")
	roomID, err := s.pg.GetRackRoomID(ctx, rackID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rack not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改该机房机柜"})
		return
	}
	var patch domain.RackPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.UpdateRack(ctx, rackID, c.Username, patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleDeleteRack(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rackID := r.PathValue("id")
	roomID, err := s.pg.GetRackRoomID(ctx, rackID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rack not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权删除该机房机柜"})
		return
	}
	if err := s.pg.DeleteRack(ctx, rackID, c.Username); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	s.autoSyncWikiAsync(c, "rack_deleted")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var d domain.Device
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, d.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在该机房上架设备"})
		return
	}
	if err := s.pg.CreateDevice(ctx, c.Username, &d); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	s.autoSyncWikiAsync(c, "device_created")
	created, _ := s.enrichDeviceWithLiveVM(ctx, d.ID)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id := r.PathValue("id")
	roomID, err := s.pg.GetDeviceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下架该机房设备"})
		return
	}
	if err := s.pg.DeleteDevice(ctx, id, c.Username); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	s.autoSyncWikiAsync(c, "device_deleted")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleUpsertPowerFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var raw json.RawMessage
	var fields map[string]json.RawMessage
	var pf domain.PowerFeed
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil || json.Unmarshal(raw, &fields) != nil || json.Unmarshal(raw, &pf) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	roomID, err := s.pg.GetDeviceRoomID(ctx, pf.DeviceID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权配置非管辖机房设备的供电馈线"})
		return
	}
	if err := s.pg.UpsertPowerFeed(ctx, &pf, fields["upstream_ups_id"] != nil, fields["upstream_pdu_id"] != nil, fields["circuit_breaker"] != nil); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, pf)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	c := ClaimsFromContext(r.Context())
	if err := s.pg.ChangePassword(r.Context(), c.UserID, body.OldPassword, body.NewPassword); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.auth.InvalidateUserSessionCache(c.UserID)
	// Re-issue fresh cookie for the caller so other devices/sessions are immediately revoked
	if freshTok, signErr := s.auth.SignToken(c.UserID, c.Username, c.DisplayName, c.Role, c.VendorID, c.SiteScopes); signErr == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "dcim_token",
			Value:    freshTok,
			Path:     "/",
			HttpOnly: true,
			Secure:   isHTTPSRequest(r),
			SameSite: http.SameSiteLaxMode,
			MaxAge:   8 * 3600,
		})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListUsers(r.Context())
	if err != nil {
		writeInternalError(w, "users.list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username    string   `json:"username"`
		Password    string   `json:"password"`
		DisplayName string   `json:"display_name"`
		Role        string   `json:"role"`
		VendorID    *string  `json:"vendor_id"`
		SiteScopes  []string `json:"site_scopes"`
		NotifyPhone string   `json:"notify_phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := ClaimsFromContext(r.Context()).Username
	u, err := s.pg.CreateUser(r.Context(), actor, body.Username, body.Password, body.DisplayName, body.Role, body.VendorID, body.SiteScopes, body.NotifyPhone)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisplayName *string   `json:"display_name"`
		Role        *string   `json:"role"`
		VendorID    **string  `json:"vendor_id"`
		SiteScopes  *[]string `json:"site_scopes"`
		IsActive    *bool     `json:"is_active"`
		NewPassword *string   `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := ClaimsFromContext(r.Context()).Username
	targetID := r.PathValue("id")
	if err := s.pg.UpdateUserAdmin(r.Context(), actor, targetID, body.DisplayName, body.Role, body.VendorID, body.SiteScopes, body.IsActive, body.NewPassword); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.auth.InvalidateUserSessionCache(targetID)
	if (body.NewPassword != nil && *body.NewPassword != "") || (body.IsActive != nil && *body.IsActive) {
		if uname, err := s.pg.GetUsernameByID(r.Context(), targetID); err == nil && uname != "" {
			s.auth.ClearFailedLogins(uname)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleRevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	actor := ClaimsFromContext(r.Context()).Username
	targetID := r.PathValue("id")
	uname, err := s.pg.RevokeUserSessionsAdmin(r.Context(), actor, targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	s.auth.InvalidateUserSessionCache(targetID)
	s.auth.ClearFailedLogins(uname)
	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "revoked",
		"user_id":  targetID,
		"username": uname,
	})
}

func parseAuditLogFilter(r *http.Request, defaultLimit int) store.AuditLogFilter {
	q := r.URL.Query()
	limit := defaultLimit
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	return store.AuditLogFilter{
		Actor:  q.Get("actor"),
		Action: q.Get("action"),
		Query:  q.Get("q"),
		Limit:  limit,
	}
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListAuditLogsFiltered(r.Context(), parseAuditLogFilter(r, 100))
	if err != nil {
		writeInternalError(w, "audit_logs.list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleExportAuditLogsCSV(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListAuditLogsFiltered(r.Context(), parseAuditLogFilter(r, 1000))
	if err != nil {
		writeInternalError(w, "audit_logs.export_csv", err)
		return
	}
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		diffBytes, _ := json.Marshal(it.Diff)
		rows = append(rows, []string{
			it.OccurredAt.Format(time.RFC3339),
			it.Actor,
			it.Action,
			it.EntityType,
			it.EntityID,
			string(diffBytes),
		})
	}
	fn := "siteward-audit-logs-" + time.Now().Format("20060102-1504") + ".csv"
	writeCSVDownload(w, fn, []string{"occurred_at", "actor", "action", "entity_type", "entity_id", "diff_json"}, rows)
}
