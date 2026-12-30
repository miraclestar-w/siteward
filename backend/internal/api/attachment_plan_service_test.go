package api

import (
	"bytes"
	"context"
	"dcim/internal/domain"
	"dcim/internal/filestore"
	"dcim/internal/service"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

type httpAttachmentRepo struct {
	service.AttachmentRepository
	metadata *domain.Attachment
}

func (f *httpAttachmentRepo) InsertAttachment(_ context.Context, att *domain.Attachment) error {
	att.ID = "attachment"
	copy := *att
	f.metadata = &copy
	return nil
}
func (f *httpAttachmentRepo) GetAttachment(context.Context, string) (*domain.Attachment, error) {
	return f.metadata, nil
}
func attachmentUploadRequest(t *testing.T, name string, data []byte, entity, location string, claims *Claims) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("location_id", location); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("entity_type", entity); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/governance/attachments", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request.WithContext(context.WithValue(request.Context(), claimsCtxKey, claims))
}
func TestAttachmentHTTPBytesRangeScopesAndProfileHeaders(t *testing.T) {
	repo := &httpAttachmentRepo{}
	server := &Server{attachments: service.NewAttachmentService(repo, filestore.NewAttachments(t.TempDir()))}
	owner := &Claims{Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
	payload := []byte("%PDF-1.4\nsynthetic evidence")
	uploaded := httptest.NewRecorder()
	server.handleUploadAttachment(uploaded, attachmentUploadRequest(t, "evidence.pdf", payload, "", "allowed", owner))
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", uploaded.Code, uploaded.Body.String())
	}
	var response map[string]string
	if err := json.Unmarshal(uploaded.Body.Bytes(), &response); err != nil || response["url"] != "/api/v1/governance/attachments/attachment" {
		t.Fatal("upload response contract changed")
	}
	request := workflowRequest(http.MethodGet, "attachment", "", owner)
	request.Header.Set("Range", "bytes=0-3")
	downloaded := httptest.NewRecorder()
	server.handleGetAttachment(downloaded, request)
	if downloaded.Code != http.StatusPartialContent || downloaded.Body.String() != "%PDF" || downloaded.Header().Get("Cache-Control") != "private, no-store" || downloaded.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
		t.Fatalf("range/headers: %d %v %q", downloaded.Code, downloaded.Header(), downloaded.Body.String())
	}
	outsider := &Claims{Username: "other", Role: "site_owner", SiteScopes: []string{"hidden"}}
	denied := httptest.NewRecorder()
	server.handleGetAttachment(denied, workflowRequest(http.MethodGet, "attachment", "", outsider))
	if denied.Code != http.StatusForbidden {
		t.Fatal("attachment download bypassed location scope")
	}
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	profileUpload := httptest.NewRecorder()
	server.handleUploadAttachment(profileUpload, attachmentUploadRequest(t, "face.png", png, "device_profile", "", owner))
	if profileUpload.Code != http.StatusCreated {
		t.Fatalf("profile upload: %d %s", profileUpload.Code, profileUpload.Body.String())
	}
	shared := httptest.NewRecorder()
	server.handleGetAttachment(shared, workflowRequest(http.MethodGet, "attachment", "", outsider))
	if shared.Code != http.StatusOK || shared.Header().Get("Cache-Control") != "private, max-age=3600" || shared.Header().Get("Content-Disposition") != `inline; filename="face.png"` {
		t.Fatalf("profile image headers: %d %v", shared.Code, shared.Header())
	}
}
