package api

import (
	"dcim/internal/service"
	"math"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) registerCapacityRoutes(anyAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/capacity/summary", anyAuth(s.handleCapacitySummary))
	s.mux.HandleFunc("GET /api/v1/capacity/recommend", anyAuth(s.handleCapacityRecommend))
}

func (s *Server) handleCapacitySummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomFilter := strings.TrimSpace(r.URL.Query().Get("room_id"))
	if roomFilter != "" && !s.canAccessRoom(ctx, c, roomFilter) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: no access to requested room"})
		return
	}

	resp, err := s.capacity.Summary(ctx, roomFilter, func(roomID string) bool { return s.canAccessRoom(ctx, c, roomID) })
	if err != nil {
		writeInternalError(w, "capacity.summary", err)
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCapacityRecommend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	q := r.URL.Query()

	uHeight := 2
	if raw := strings.TrimSpace(q.Get("u_height")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 48 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "u_height must be between 1 and 48"})
			return
		}
		uHeight = n
	}
	powerW := 500
	if raw := strings.TrimSpace(q.Get("power_w")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 50000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "power_w must be between 0 and 50000"})
			return
		}
		powerW = n
	}
	weightKG := 0.0
	if raw := strings.TrimSpace(q.Get("weight_kg")); raw != "" {
		wVal, err := strconv.ParseFloat(raw, 64)
		if err != nil || wVal < 0 || wVal > 5000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "weight_kg must be between 0 and 5000"})
			return
		}
		weightKG = math.Round(wVal*10) / 10
	}
	mountFace := strings.ToLower(strings.TrimSpace(q.Get("mount_face")))
	if mountFace == "" {
		mountFace = "front"
	}
	if mountFace != "front" && mountFace != "rear" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mount_face must be front or rear"})
		return
	}
	fullDepth := true
	if raw := strings.TrimSpace(q.Get("full_depth")); raw != "" {
		fullDepth = strings.EqualFold(raw, "true") || raw == "1"
	}
	roomFilter := strings.TrimSpace(q.Get("room_id"))
	if roomFilter != "" && !s.canAccessRoom(ctx, c, roomFilter) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: no access to requested room"})
		return
	}

	resp, err := s.capacity.Recommend(ctx, service.PlacementRequest{
		UHeight: uHeight, PowerW: powerW, WeightKG: weightKG,
		MountFace: mountFace, FullDepth: fullDepth, RoomID: roomFilter,
	}, func(roomID string) bool { return s.canAccessRoom(ctx, c, roomID) })
	if err != nil {
		writeInternalError(w, "capacity.recommend", err)
		return
	}

	writeJSON(w, http.StatusOK, resp)
}
