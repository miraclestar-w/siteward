package service

import (
	"bytes"
	"context"
	"dcim/internal/domain"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

type AttachmentRepository interface {
	InsertAttachment(context.Context, *domain.Attachment) error
	GetAttachment(context.Context, string) (*domain.Attachment, error)
	GetRectificationScope(context.Context, string) (string, string, error)
	GetInspectionDetail(context.Context, string) (*domain.Inspection, error)
}
type AttachmentFiles interface {
	Save(context.Context, string, io.Reader, int64) (string, int64, error)
	Remove(context.Context, string) error
	Open(context.Context, string) (io.ReadSeekCloser, time.Time, error)
}
type AttachmentService struct {
	repo  AttachmentRepository
	files AttachmentFiles
}

func NewAttachmentService(repo AttachmentRepository, files AttachmentFiles) *AttachmentService {
	return &AttachmentService{repo: repo, files: files}
}

type AttachmentIdentity struct {
	Actor, Role, VendorID string
	Restricted            bool
	Authorize             func(string) bool
}

func (identity AttachmentIdentity) allows(location string) bool {
	return identity.Authorize != nil && identity.Authorize(location)
}

type AttachmentInput struct {
	FileName, LocationID, EntityType, EntityID string
	Size                                       int64
	Reader                                     io.Reader
}
type AttachmentErrorKind string

const (
	AttachmentInvalid   AttachmentErrorKind = "invalid"
	AttachmentTooLarge  AttachmentErrorKind = "too_large"
	AttachmentForbidden AttachmentErrorKind = "forbidden"
	AttachmentNotFound  AttachmentErrorKind = "not_found"
	AttachmentInternal  AttachmentErrorKind = "internal"
)

type AttachmentError struct {
	Kind    AttachmentErrorKind
	Message string
	Cause   error
}

func (e *AttachmentError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}
func (e *AttachmentError) Unwrap() error { return e.Cause }
func attachmentFailure(kind AttachmentErrorKind, message string, cause error) error {
	return &AttachmentError{Kind: kind, Message: message, Cause: cause}
}

func (s *AttachmentService) Upload(ctx context.Context, identity AttachmentIdentity, input AttachmentInput) (*domain.Attachment, error) {
	if input.Size > domain.MaxAttachmentBytes {
		return nil, attachmentFailure(AttachmentTooLarge, domain.ErrAttachmentTooLarge.Error(), nil)
	}
	head := make([]byte, 512)
	n, readErr := io.ReadFull(input.Reader, head)
	head = head[:n]
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return nil, attachmentFailure(AttachmentInternal, "save attachment failed", readErr)
	}
	extension, mime, valid := SniffAttachmentType(head, filepath.Ext(input.FileName))
	if !valid {
		return nil, attachmentFailure(AttachmentInvalid, "仅允许上传 JPG / PNG / WEBP / HEIC 图片或 PDF 文件（已拦截潜在脚本文件）", nil)
	}
	location := strings.TrimSpace(input.LocationID)
	entity := strings.TrimSpace(input.EntityType)
	id := strings.TrimSpace(input.EntityID)
	var vendor *string
	if identity.Role == "vendor" && identity.VendorID != "" {
		value := identity.VendorID
		vendor = &value
	}
	if entity == "rectification" && id != "" {
		actualLocation, actualVendor, err := s.repo.GetRectificationScope(ctx, id)
		if err != nil {
			return nil, attachmentFailure(AttachmentNotFound, "rectification not found", nil)
		}
		if identity.Role == "vendor" && (identity.VendorID == "" || identity.VendorID != actualVendor) {
			return nil, attachmentFailure(AttachmentForbidden, "无权向非本司整改单上传证据文件", nil)
		}
		location = actualLocation
		if actualVendor != "" {
			vendor = &actualVendor
		}
	}
	if entity == "inspection" && id != "" {
		inspection, err := s.repo.GetInspectionDetail(ctx, id)
		if err != nil {
			return nil, attachmentFailure(AttachmentNotFound, "inspection not found", nil)
		}
		location = inspection.LocationID
		if identity.Role == "vendor" {
			return nil, attachmentFailure(AttachmentForbidden, "无权向非本司整改单上传证据文件", nil)
		}
	}
	if location != "" && identity.Role != "vendor" && !identity.allows(location) {
		return nil, attachmentFailure(AttachmentForbidden, "无权向非管辖职场上传证据文件", nil)
	}
	name, size, err := s.files.Save(ctx, extension, io.MultiReader(bytes.NewReader(head), input.Reader), input.Size)
	if err != nil {
		kind := AttachmentInternal
		if errors.Is(err, domain.ErrAttachmentTooLarge) {
			kind = AttachmentTooLarge
		}
		return nil, attachmentFailure(kind, err.Error(), err)
	}
	att := &domain.Attachment{FileName: filepath.Base(input.FileName), ContentType: mime, SizeBytes: size, StoragePath: name, UploadedBy: identity.Actor, EntityType: entity, VendorID: vendor}
	if location != "" {
		att.LocationID = &location
	}
	if id != "" {
		att.EntityID = &id
	}
	if err := s.repo.InsertAttachment(ctx, att); err != nil {
		if cleanupErr := s.files.Remove(ctx, name); cleanupErr != nil {
			err = fmt.Errorf("%w; attachment cleanup failed: %v", err, cleanupErr)
		}
		return nil, attachmentFailure(AttachmentInternal, "save attachment failed", err)
	}
	return att, nil
}

type AttachmentDownload struct {
	Attachment   *domain.Attachment
	Body         io.ReadSeekCloser
	Modified     time.Time
	ProfileImage bool
}

func (s *AttachmentService) Download(ctx context.Context, identity AttachmentIdentity, id string) (*AttachmentDownload, error) {
	att, err := s.repo.GetAttachment(ctx, id)
	if err != nil {
		return nil, attachmentFailure(AttachmentNotFound, "attachment not found", nil)
	}
	profileImage := att.EntityType == "device_profile" && strings.HasPrefix(att.ContentType, "image/")
	if !profileImage {
		if identity.Role == "vendor" {
			sameVendor := identity.VendorID != "" && att.VendorID != nil && *att.VendorID == identity.VendorID
			if att.UploadedBy != identity.Actor && !sameVendor {
				return nil, attachmentFailure(AttachmentForbidden, "无权下载非本司整改证据附件", nil)
			}
		} else if identity.Restricted {
			if att.LocationID != nil && *att.LocationID != "" {
				if !identity.allows(*att.LocationID) {
					return nil, attachmentFailure(AttachmentForbidden, "无权下载非管辖职场附件", nil)
				}
			} else if att.UploadedBy != identity.Actor {
				return nil, attachmentFailure(AttachmentForbidden, "无权下载未绑定职场的他方附件", nil)
			}
		}
	}
	body, modified, err := s.files.Open(ctx, att.StoragePath)
	if err != nil {
		return nil, attachmentFailure(AttachmentNotFound, "attachment not found", nil)
	}
	return &AttachmentDownload{Attachment: att, Body: body, Modified: modified, ProfileImage: profileImage}, nil
}

var allowedAttachmentExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".heic": "image/heic",
	".heif": "image/heic",
	".pdf":  "application/pdf",
}

func SniffAttachmentType(head []byte, origExt string) (safeExt, safeMIME string, ok bool) {
	extLow := strings.ToLower(strings.TrimSpace(origExt))
	expectedMIME, extOK := allowedAttachmentExts[extLow]
	if !extOK {
		return "", "", false
	}
	detected := http.DetectContentType(head)
	switch {
	case detected == "image/jpeg" && (extLow == ".jpg" || extLow == ".jpeg"):
		return ".jpg", "image/jpeg", true
	case detected == "image/png" && extLow == ".png":
		return ".png", "image/png", true
	case detected == "image/webp" && extLow == ".webp":
		return ".webp", "image/webp", true
	case detected == "application/pdf" && extLow == ".pdf":
		return ".pdf", "application/pdf", true
	case (extLow == ".heic" || extLow == ".heif") && len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		brand := string(head[8:12])
		if brand == "heic" || brand == "heix" || brand == "mif1" || brand == "msf1" {
			return extLow, expectedMIME, true
		}
	}
	return "", "", false
}
