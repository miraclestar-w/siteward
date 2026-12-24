package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) registerDeviceTimelineRoutes(
	anyAuth func(http.HandlerFunc) http.HandlerFunc,
	opAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	s.mux.HandleFunc("GET /api/v1/devices/{id}/timeline", anyAuth(s.handleDeviceTimeline))
	s.mux.HandleFunc("POST /api/v1/devices/{id}/check-in", opAuth(s.handleDeviceCheckIn))
	s.mux.HandleFunc("GET /api/v1/racks/{id}/check-ins", anyAuth(s.handleListRackCheckIns))
	s.mux.HandleFunc("POST /api/v1/racks/{id}/check-in", opAuth(s.handleRackCheckIn))
}

func normalizeCheckInCondition(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "ok":
		return "ok", true
	case "warning", "mismatch", "missing":
		return strings.ToLower(strings.TrimSpace(raw)), true
	default:
		return "", false
	}
}

func (s *Server) handleDeviceTimeline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing device id"})
		return
	}
	roomID, err := s.pg.GetDeviceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备变更轨迹"})
		return
	}

	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := s.pg.GetDeviceTimeline(ctx, id, limit)
	if err != nil {
		writeInternalError(w, "device.timeline", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id": id,
		"total":     len(items),
		"items":     items,
	})
}

func (s *Server) handleDeviceCheckIn(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing device id"})
		return
	}
	roomID, err := s.pg.GetDeviceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权对该设备执行现场盘点打卡"})
		return
	}

	var req struct {
		Condition string `json:"condition"`
		Note      string `json:"note"`
		Source    string `json:"source"`
		VerifiedU *int   `json:"verified_u,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的请求体"})
		return
	}
	cond, ok := normalizeCheckInCondition(req.Condition)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "盘点状态仅支持 ok / warning / mismatch / missing"})
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "qr_scan"
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > 500 {
		note = note[:500]
	}

	ev, err := s.pg.RecordDeviceCheckIn(ctx, id, requestActor(r), cond, note, source, req.VerifiedU)
	if err != nil {
		writeInternalError(w, "device.check_in", err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) handleListRackCheckIns(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rackID := strings.TrimSpace(r.PathValue("id"))
	if rackID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing rack id"})
		return
	}
	roomID, err := s.pg.GetRackRoomID(ctx, rackID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rack not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机柜盘点记录"})
		return
	}
	limit := 10
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := s.pg.ListRackCheckIns(ctx, rackID, limit)
	if err != nil {
		writeInternalError(w, "rack.check_ins", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rack_id": rackID,
		"total":   len(items),
		"items":   items,
	})
}

func (s *Server) handleRackCheckIn(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rackID := strings.TrimSpace(r.PathValue("id"))
	if rackID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing rack id"})
		return
	}
	roomID, err := s.pg.GetRackRoomID(ctx, rackID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rack not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权对该机柜执行现场盘点打卡"})
		return
	}
	var req struct {
		Condition string `json:"condition"`
		Note      string `json:"note"`
		Source    string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的请求体"})
		return
	}
	cond, ok := normalizeCheckInCondition(req.Condition)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "盘点状态仅支持 ok / warning / mismatch / missing"})
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "qr_scan"
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > 500 {
		note = note[:500]
	}

	rec, err := s.pg.RecordRackCheckIn(ctx, rackID, requestActor(r), cond, note, source)
	if err != nil {
		writeInternalError(w, "rack.check_in", err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}
