package filestore

import (
	"context"
	"crypto/rand"
	"dcim/internal/domain"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Attachments struct{ dir string }

func NewAttachments(dir string) *Attachments { return &Attachments{dir: dir} }
func (s *Attachments) Save(ctx context.Context, extension string, input io.Reader, expected int64) (name string, size int64, err error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(s.dir, 0750); err != nil {
		return "", 0, fmt.Errorf("prepare upload dir failed")
	}
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return "", 0, fmt.Errorf("save file failed")
	}
	name = hex.EncodeToString(random) + extension
	path := filepath.Join(s.dir, name)
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", 0, fmt.Errorf("save file failed")
	}
	saved := false
	defer func() {
		if !saved {
			_ = os.Remove(path)
		}
	}()
	size, copyErr := io.Copy(output, io.LimitReader(input, domain.MaxAttachmentBytes+1))
	closeErr := output.Close()
	if size > domain.MaxAttachmentBytes {
		return "", size, domain.ErrAttachmentTooLarge
	}
	if copyErr != nil || closeErr != nil || size != expected {
		return "", size, fmt.Errorf("save attachment failed")
	}
	saved = true
	return name, size, nil
}
func (s *Attachments) Remove(ctx context.Context, name string) error {
	return os.Remove(filepath.Join(s.dir, filepath.Base(name)))
}
func (s *Attachments) Open(ctx context.Context, name string) (io.ReadSeekCloser, time.Time, error) {
	if err := ctx.Err(); err != nil {
		return nil, time.Time{}, err
	}
	file, err := os.Open(filepath.Join(s.dir, filepath.Base(name)))
	if err != nil {
		return nil, time.Time{}, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, time.Time{}, os.ErrNotExist
	}
	return file, info.ModTime(), nil
}
