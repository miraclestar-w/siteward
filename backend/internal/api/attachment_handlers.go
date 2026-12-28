package api

import (
	"dcim/internal/service"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

func (s *Server) attachmentIdentity(r *http.Request) service.AttachmentIdentity {
	c := ClaimsFromContext(r.Context())
	_, restricted := s.resolveAllowedRooms(r.Context(), c)
	return service.AttachmentIdentity{Actor: c.Username, Role: c.Role, VendorID: c.VendorID, Restricted: restricted, Authorize: func(room string) bool { return s.canAccessRoom(r.Context(), c, room) }}
}
func writeAttachmentError(w http.ResponseWriter, err error) {
	var failure *service.AttachmentError
	if !errors.As(err, &failure) {
		writeInternalError(w, "attachments", err)
		return
	}
	status := http.StatusBadRequest
	switch failure.Kind {
	case service.AttachmentTooLarge:
		status = http.StatusRequestEntityTooLarge
	case service.AttachmentNotFound:
		status = http.StatusNotFound
	case service.AttachmentForbidden:
		status = http.StatusForbidden
	case service.AttachmentInternal:
		writeInternalError(w, "attachments", err)
		return
	}
	writeJSON(w, status, map[string]string{"error": failure.Message})
}
func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file too large or invalid multipart"})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing file field"})
		return
	}
	defer file.Close()
	att, err := s.attachments.Upload(r.Context(), s.attachmentIdentity(r), service.AttachmentInput{FileName: header.Filename, Size: header.Size, Reader: file, LocationID: r.FormValue("location_id"), EntityType: r.FormValue("entity_type"), EntityID: r.FormValue("entity_id")})
	if err != nil {
		writeAttachmentError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": att.ID, "file_name": att.FileName, "url": "/api/v1/governance/attachments/" + att.ID})
}
func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	download, err := s.attachments.Download(r.Context(), s.attachmentIdentity(r), r.PathValue("id"))
	if err != nil {
		writeAttachmentError(w, err)
		return
	}
	defer download.Body.Close()
	att := download.Attachment
	safeFile := strings.NewReplacer(`"`, "", `\`, "", "\n", "", "\r", "").Replace(filepath.Base(att.FileName))
	if safeFile == "" {
		safeFile = "evidence"
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if download.ProfileImage {
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeFile))
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeFile))
	}
	if att.ContentType != "" {
		w.Header().Set("Content-Type", att.ContentType)
	}
	http.ServeContent(w, r, safeFile, download.Modified, download.Body)
}
