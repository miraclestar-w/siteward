package api

import (
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) registerDeviceTimelineRoutes(anyAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/devices/{id}/timeline", anyAuth(s.handleDeviceTimeline))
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
