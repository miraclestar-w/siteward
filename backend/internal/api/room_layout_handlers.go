package api

import (
	"dcim/internal/store"
	"encoding/json"
	"errors"
	"net/http"
)

func (s *Server) handleSaveRoomLayout(w http.ResponseWriter, r *http.Request) {
	claims := ClaimsFromContext(r.Context())
	id := r.PathValue("id")
	if !s.canAccessRoom(r.Context(), claims, id) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权编辑该机房布局"})
		return
	}
	var patch store.RoomLayoutPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid layout payload"})
		return
	}
	if err := s.pg.SaveRoomLayout(r.Context(), id, claims.Username, patch); err != nil {
		if errors.Is(err, store.ErrRoomLayoutConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "room_layout.save", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}
