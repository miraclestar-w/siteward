package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"dcim/internal/domain"
)

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	devID := r.URL.Query().Get("device_id")
	ifID := r.URL.Query().Get("interface_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted {
		if devID != "" {
			if roomID, err := s.pg.GetDeviceRoomID(ctx, devID); err == nil && !allowed[roomID] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖机房设备告警"})
				return
			}
		}
		if ifID != "" {
			if roomID, err := s.pg.GetInterfaceRoomID(ctx, ifID); err == nil && !allowed[roomID] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖机房接口告警"})
				return
			}
		}
	}
	evs, err := s.pg.ListEvents(ctx, devID, ifID, r.URL.Query().Get("severity"), limit)
	if err != nil {
		writeInternalError(w, "events.list", err)
		return
	}
	if restricted {
		devRooms := make(map[string]string)
		if devs, dErr := s.pg.ListDevices(ctx, "", ""); dErr == nil {
			for _, d := range devs {
				devRooms[d.ID] = d.RoomID
			}
		}
		filtered := make([]domain.Event, 0, len(evs))
		for _, ev := range evs {
			roomID := ""
			if ev.LocationID != nil && *ev.LocationID != "" {
				roomID = *ev.LocationID
			} else if ev.DeviceID != nil {
				roomID = devRooms[*ev.DeviceID]
			}
			if roomID != "" && allowed[roomID] {
				filtered = append(filtered, ev)
			}
		}
		evs = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": evs})
}

func (s *Server) handleAckEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid event id"})
		return
	}
	locID, err := s.pg.GetEventLocationID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "event not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权确认非管辖机房告警"})
		return
	}
	user := c.Username
	if err := s.pg.AckEvent(ctx, id, user); err != nil {
		writeInternalError(w, "events.ack", err)
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]string{"status": "acked"})
}

func (s *Server) handleResolveEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid event id"})
		return
	}
	locID, err := s.pg.GetEventLocationID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "event not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权解除非管辖机房告警"})
		return
	}
	user := c.Username
	if err := s.pg.ResolveEvent(ctx, id, user); err != nil {
		writeInternalError(w, "events.resolve", err)
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]string{"status": "resolved"})
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListProfiles(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCollectors(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListCollectors(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleClusterStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.pg.GetClusterStatus(r.Context(), s.cluster.NodeID())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDrill(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Kind) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing kind"})
		return
	}
	actor := ClaimsFromContext(r.Context()).Username
	ev, err := s.sim.TriggerDrill(r.Context(), body.Kind, actor)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]any{"event": ev, "served_by": s.cluster.NodeID()})
}
