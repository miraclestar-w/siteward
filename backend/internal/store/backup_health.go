package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
)

var encryptedBackupMagic = []byte("SWENC1")

// EncryptBackupAESGCM encrypts a backup payload using AES-256-GCM with a SHA-256 derived key and SWENC1 header.
func EncryptBackupAESGCM(plaintext []byte, passphrase string) ([]byte, error) {
	passphrase = strings.TrimSpace(passphrase)
	if len(passphrase) < 8 {
		return nil, errors.New("backup encryption key must be at least 8 characters")
	}
	key := sha256.Sum256([]byte(passphrase))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plaintext, encryptedBackupMagic)
	out := make([]byte, 0, len(encryptedBackupMagic)+len(nonce)+len(ct))
	out = append(out, encryptedBackupMagic...)
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

// DecryptBackupAESGCM decrypts a SWENC1 AES-256-GCM encrypted backup payload.
func DecryptBackupAESGCM(ciphertext []byte, passphrase string) ([]byte, error) {
	if !bytes.HasPrefix(ciphertext, encryptedBackupMagic) {
		return nil, errors.New("not an encrypted SiteWard backup")
	}
	passphrase = strings.TrimSpace(passphrase)
	if passphrase == "" {
		return nil, errors.New("missing backup encryption key to decrypt backup")
	}
	key := sha256.Sum256([]byte(passphrase))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	rest := ciphertext[len(encryptedBackupMagic):]
	if len(rest) < gcm.NonceSize() {
		return nil, errors.New("corrupted encrypted backup payload")
	}
	nonce := rest[:gcm.NonceSize()]
	body := rest[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, body, encryptedBackupMagic)
	if err != nil {
		return nil, errors.New("failed to decrypt backup: invalid encryption key or corrupted file")
	}
	return pt, nil
}

// IsEncryptedBackup returns true if raw bytes start with SiteWard's SWENC1 encrypted backup magic header.
func IsEncryptedBackup(raw []byte) bool {
	return bytes.HasPrefix(raw, encryptedBackupMagic)
}

// ComputeBackupHealthStatus classifies backup freshness into healthy (<=7d), warning (8-14d), overdue (>14d), or never.
func ComputeBackupHealthStatus(lastBackup *time.Time, now time.Time) (days int, status string) {
	if lastBackup == nil {
		return -1, "never"
	}
	d := int(now.Sub(*lastBackup).Hours() / 24)
	if d < 0 {
		d = 0
	}
	switch {
	case d <= 7:
		return d, "healthy"
	case d <= 14:
		return d, "warning"
	default:
		return d, "overdue"
	}
}

// RecordBackupRun persists a manual or scheduled backup execution audit entry.
func (s *PGStore) RecordBackupRun(ctx context.Context, run domain.BackupRun) {
	if s == nil || s.Pool == nil {
		return
	}
	if run.Status == "" {
		run.Status = "success"
	}
	if run.Actor == "" {
		run.Actor = "system"
	}
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO backup_runs (mode, encrypted, size_bytes, file_path, actor, status, error_message)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		run.Mode, run.Encrypted, run.SizeBytes, run.FilePath, run.Actor, run.Status, run.ErrorMessage)
}

// GetBackupHealth returns the latest successful backup metadata and freshness status.
func (s *PGStore) GetBackupHealth(ctx context.Context) domain.BackupHealthSummary {
	autoDir := strings.TrimSpace(os.Getenv("BACKUP_AUTO_DIR"))
	intervalHours := 24
	if raw := strings.TrimSpace(os.Getenv("BACKUP_AUTO_INTERVAL_HOURS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			intervalHours = n
		}
	}
	summary := domain.BackupHealthSummary{
		DaysSinceBackup:         -1,
		Status:                  "never",
		AutoBackupEnabled:       autoDir != "",
		AutoBackupIntervalHours: intervalHours,
	}
	if s == nil || s.Pool == nil {
		return summary
	}
	var ts time.Time
	var actor, mode string
	var sizeBytes int64
	var encrypted bool
	err := s.Pool.QueryRow(ctx, `
		SELECT created_at, actor, mode, size_bytes, encrypted
		FROM backup_runs
		WHERE status = 'success'
		ORDER BY created_at DESC
		LIMIT 1`).Scan(&ts, &actor, &mode, &sizeBytes, &encrypted)
	if err != nil {
		return summary
	}
	summary.LastBackupAt = &ts
	summary.LastBackupBy = actor
	summary.LastBackupMode = mode
	summary.LastBackupSizeBytes = sizeBytes
	summary.LastBackupEncrypted = encrypted
	summary.DaysSinceBackup, summary.Status = ComputeBackupHealthStatus(&ts, time.Now())
	return summary
}

// ListBackupRuns returns the most recent backup audit executions.
func (s *PGStore) ListBackupRuns(ctx context.Context, limit int) ([]domain.BackupRun, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, mode, encrypted, size_bytes, file_path, actor, status, error_message, created_at
		FROM backup_runs
		ORDER BY created_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.BackupRun, 0)
	for rows.Next() {
		var r domain.BackupRun
		if err := rows.Scan(&r.ID, &r.Mode, &r.Encrypted, &r.SizeBytes, &r.FilePath, &r.Actor, &r.Status, &r.ErrorMessage, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// WriteScheduledLocalBackup writes a full backup ZIP (optionally AES-256-GCM encrypted via BACKUP_ENCRYPTION_KEY)
// into targetDir and records the execution in backup_runs.
func (s *PGStore) WriteScheduledLocalBackup(ctx context.Context, targetDir, actor string, telemetryEnabled bool) (*domain.BackupRun, error) {
	targetDir = strings.TrimSpace(targetDir)
	if targetDir == "" {
		return nil, errors.New("BACKUP_AUTO_DIR is not configured")
	}
	if err := os.MkdirAll(targetDir, 0o750); err != nil {
		s.RecordBackupRun(ctx, domain.BackupRun{
			Mode:         "scheduled_local",
			Actor:        actor,
			Status:       "failed",
			ErrorMessage: err.Error(),
		})
		return nil, err
	}
	raw, err := s.BuildFullBackupZIPBytes(ctx, actor, telemetryEnabled)
	if err != nil {
		s.RecordBackupRun(ctx, domain.BackupRun{
			Mode:         "scheduled_local",
			Actor:        actor,
			Status:       "failed",
			ErrorMessage: err.Error(),
		})
		return nil, err
	}
	encrypted := false
	ext := ".zip"
	if key := strings.TrimSpace(os.Getenv("BACKUP_ENCRYPTION_KEY")); key != "" {
		enc, encErr := EncryptBackupAESGCM(raw, key)
		if encErr != nil {
			return nil, encErr
		}
		raw = enc
		encrypted = true
		ext = ".zip.enc"
	}
	fn := fmt.Sprintf("siteward-auto-backup-%s%s", time.Now().Format("20060102-150405"), ext)
	fullPath := filepath.Join(targetDir, fn)
	if err := os.WriteFile(fullPath, raw, 0o600); err != nil {
		s.RecordBackupRun(ctx, domain.BackupRun{
			Mode:         "scheduled_local",
			Encrypted:    encrypted,
			Actor:        actor,
			Status:       "failed",
			ErrorMessage: err.Error(),
		})
		return nil, err
	}
	run := domain.BackupRun{
		Mode:      "scheduled_local",
		Encrypted: encrypted,
		SizeBytes: int64(len(raw)),
		FilePath:  fn,
		Actor:     actor,
		Status:    "success",
		CreatedAt: time.Now(),
	}
	s.RecordBackupRun(ctx, run)
	return &run, nil
}
