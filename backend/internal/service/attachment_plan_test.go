package service_test

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/filestore"
	"dcim/internal/service"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

type attachmentRepoFixture struct {
	service.AttachmentRepository
	err      error
	writes   int
	metadata *domain.Attachment
}

func (f *attachmentRepoFixture) InsertAttachment(_ context.Context, att *domain.Attachment) error {
	f.writes++
	if f.err != nil {
		return f.err
	}
	att.ID = "attachment"
	copy := *att
	f.metadata = &copy
	return nil
}
func (f *attachmentRepoFixture) GetAttachment(context.Context, string) (*domain.Attachment, error) {
	return f.metadata, nil
}
func (f *attachmentRepoFixture) GetRectificationScope(context.Context, string) (string, string, error) {
	return "hidden", "vendor-a", nil
}
func (f *attachmentRepoFixture) GetInspectionDetail(context.Context, string) (*domain.Inspection, error) {
	return &domain.Inspection{LocationID: "hidden"}, nil
}

type countedFiles struct {
	service.AttachmentFiles
	opens int
}

func (f *countedFiles) Open(ctx context.Context, name string) (io.ReadSeekCloser, time.Time, error) {
	f.opens++
	return f.AttachmentFiles.Open(ctx, name)
}
func pdfInput(location, entity string) service.AttachmentInput {
	payload := "%PDF-1.4\nsynthetic evidence"
	return service.AttachmentInput{FileName: "evidence.pdf", Size: int64(len(payload)), Reader: strings.NewReader(payload), LocationID: location, EntityType: entity, EntityID: "entity"}
}
func TestAttachmentRollbackAndDownloadAuthorization(t *testing.T) {
	root := t.TempDir()
	repo := &attachmentRepoFixture{err: errors.New("metadata failed")}
	files := &countedFiles{AttachmentFiles: filestore.NewAttachments(root)}
	svc := service.NewAttachmentService(repo, files)
	owner := service.AttachmentIdentity{Actor: "owner", Role: "site_owner", Restricted: true, Authorize: func(room string) bool { return room == "allowed" }}
	if _, err := svc.Upload(context.Background(), owner, pdfInput("allowed", "")); err == nil {
		t.Fatal("metadata failure accepted")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("metadata failure left an orphan file")
	}
	repo.err = nil
	att, err := svc.Upload(context.Background(), owner, pdfInput("allowed", ""))
	if err != nil {
		t.Fatal(err)
	}
	download, err := svc.Download(context.Background(), owner, att.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(download.Body)
	download.Body.Close()
	if err != nil || string(data) != "%PDF-1.4\nsynthetic evidence" {
		t.Fatal("download bytes changed")
	}
	denied := owner
	denied.Authorize = func(string) bool { return false }
	opens := files.opens
	var scopeError *service.AttachmentError
	if _, err := svc.Download(context.Background(), denied, att.ID); !errors.As(err, &scopeError) || scopeError.Kind != service.AttachmentForbidden || files.opens != opens {
		t.Fatal("unauthorized download opened file")
	}
}
func TestAttachmentEntityScopeOverridesClaimedLocation(t *testing.T) {
	repo := &attachmentRepoFixture{}
	svc := service.NewAttachmentService(repo, filestore.NewAttachments(t.TempDir()))
	owner := service.AttachmentIdentity{Actor: "owner", Role: "site_owner", Authorize: func(room string) bool { return room == "allowed" }}
	for _, entity := range []string{"rectification", "inspection"} {
		var denied *service.AttachmentError
		if _, err := svc.Upload(context.Background(), owner, pdfInput("allowed", entity)); !errors.As(err, &denied) || denied.Kind != service.AttachmentForbidden || repo.writes != 0 {
			t.Fatalf("claimed location bypassed %s binding: %v", entity, err)
		}
	}
	vendor := service.AttachmentIdentity{Actor: "vendor", Role: "vendor", VendorID: "vendor-b"}
	if _, err := svc.Upload(context.Background(), vendor, pdfInput("allowed", "rectification")); err == nil || repo.writes != 0 {
		t.Fatal("other vendor uploaded evidence")
	}
	vendor.VendorID = "vendor-a"
	att, err := svc.Upload(context.Background(), vendor, pdfInput("allowed", "rectification"))
	if err != nil || att.LocationID == nil || *att.LocationID != "hidden" || att.VendorID == nil || *att.VendorID != "vendor-a" {
		t.Fatalf("assigned vendor binding: %+v %v", att, err)
	}
}
func TestAttachmentFileFailureAndOversizeLeaveNoFiles(t *testing.T) {
	root := t.TempDir()
	files := filestore.NewAttachments(root)
	if _, _, err := files.Save(context.Background(), ".pdf", strings.NewReader("short"), 99); err == nil {
		t.Fatal("size mismatch accepted")
	}
	payload := "%PDF-1.4\n" + strings.Repeat("x", int(domain.MaxAttachmentBytes))
	if _, _, err := files.Save(context.Background(), ".pdf", strings.NewReader(payload), 1); !errors.Is(err, domain.ErrAttachmentTooLarge) {
		t.Fatalf("oversize: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("failed write left partial files")
	}
}
