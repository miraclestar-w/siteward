package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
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

// RecordBackupRun persists a manual, scheduled, off-site, or restore-drill backup audit entry.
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

// GetBackupHealth returns the latest successful backup metadata, off-site S3 status, and latest restore drill status.
func (s *PGStore) GetBackupHealth(ctx context.Context) domain.BackupHealthSummary {
	autoDir := strings.TrimSpace(os.Getenv("BACKUP_AUTO_DIR"))
	intervalHours := 24
	if raw := strings.TrimSpace(os.Getenv("BACKUP_AUTO_INTERVAL_HOURS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			intervalHours = n
		}
	}
	s3Cfg := LoadBackupS3ConfigFromEnv()
	summary := domain.BackupHealthSummary{
		DaysSinceBackup:         -1,
		Status:                  "never",
		AutoBackupEnabled:       autoDir != "" || s3Cfg.Enabled(),
		AutoBackupIntervalHours: intervalHours,
		OffsiteS3Enabled:        s3Cfg.Enabled(),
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
		WHERE status = 'success' AND mode <> 'restore_drill'
		ORDER BY created_at DESC
		LIMIT 1`).Scan(&ts, &actor, &mode, &sizeBytes, &encrypted)
	if err == nil {
		summary.LastBackupAt = &ts
		summary.LastBackupBy = actor
		summary.LastBackupMode = mode
		summary.LastBackupSizeBytes = sizeBytes
		summary.LastBackupEncrypted = encrypted
		summary.DaysSinceBackup, summary.Status = ComputeBackupHealthStatus(&ts, time.Now())
	}

	var drillAt time.Time
	var drillStatus string
	if err := s.Pool.QueryRow(ctx, `
		SELECT created_at, status
		FROM backup_runs
		WHERE mode = 'restore_drill'
		ORDER BY created_at DESC
		LIMIT 1`).Scan(&drillAt, &drillStatus); err == nil {
		summary.LastDrillAt = &drillAt
		summary.LastDrillStatus = drillStatus
	}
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

// VerifyBackupPayload performs a non-destructive restore drill on raw (.zip/.json/.zip.enc) backup bytes,
// verifying decryption, ZIP archive integrity, schema_version, SHA-256 checksum, and table record counts.
func VerifyBackupPayload(raw []byte, passphrase, sourceLabel string) (*domain.BackupVerifyResult, error) {
	if len(raw) == 0 {
		return nil, errors.New("empty backup payload")
	}
	sizeBytes := int64(len(raw))
	encrypted := false
	plain := raw
	if IsEncryptedBackup(raw) {
		encrypted = true
		dec, err := DecryptBackupAESGCM(raw, passphrase)
		if err != nil {
			return nil, err
		}
		plain = dec
	}
	bundle, err := ParseBackupPayload(plain)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(bundle.Tables))
	total := 0
	for tbl, rawTbl := range bundle.Tables {
		if len(rawTbl) == 0 || string(rawTbl) == "null" {
			counts[tbl] = 0
			continue
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(rawTbl, &rows); err != nil {
			return nil, fmt.Errorf("invalid table %s array: %w", tbl, err)
		}
		counts[tbl] = len(rows)
		total += len(rows)
	}
	return &domain.BackupVerifyResult{
		Verified:      true,
		Source:        sourceLabel,
		Encrypted:     encrypted,
		SchemaVersion: bundle.SchemaVersion,
		ExportedAt:    bundle.ExportedAt,
		ExportedBy:    bundle.ExportedBy,
		SHA256:        bundle.SHA256,
		TableCounts:   counts,
		TotalRecords:  total,
		SizeBytes:     sizeBytes,
		VerifiedAt:    time.Now().In(ShanghaiLoc).Format(time.RFC3339),
	}, nil
}

// WriteScheduledLocalBackup writes a full backup ZIP (optionally AES-256-GCM encrypted via BACKUP_ENCRYPTION_KEY)
// into targetDir and/or off-site S3 (when BACKUP_S3_* is configured), recording audit runs in backup_runs.
func (s *PGStore) WriteScheduledLocalBackup(ctx context.Context, targetDir, actor string, telemetryEnabled bool) (*domain.BackupRun, error) {
	targetDir = strings.TrimSpace(targetDir)
	s3Cfg := LoadBackupS3ConfigFromEnv()
	if targetDir == "" && !s3Cfg.Enabled() {
		return nil, errors.New("neither BACKUP_AUTO_DIR nor BACKUP_S3_* is configured")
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

	var primaryRun *domain.BackupRun
	if targetDir != "" {
		if err := os.MkdirAll(targetDir, 0o750); err != nil {
			s.RecordBackupRun(ctx, domain.BackupRun{
				Mode:         "scheduled_local",
				Encrypted:    encrypted,
				Actor:        actor,
				Status:       "failed",
				ErrorMessage: err.Error(),
			})
			return nil, err
		}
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
		primaryRun = &run
	}

	if s3Cfg.Enabled() {
		uri, s3Err := UploadBackupToS3(ctx, s3Cfg, fn, raw)
		if s3Err != nil {
			s.RecordBackupRun(ctx, domain.BackupRun{
				Mode:         "scheduled_s3",
				Encrypted:    encrypted,
				SizeBytes:    int64(len(raw)),
				FilePath:     fn,
				Actor:        actor,
				Status:       "failed",
				ErrorMessage: s3Err.Error(),
			})
			return primaryRun, fmt.Errorf("offsite backup failed: %w", s3Err)
		} else {
			s3Run := domain.BackupRun{
				Mode:      "scheduled_s3",
				Encrypted: encrypted,
				SizeBytes: int64(len(raw)),
				FilePath:  uri,
				Actor:     actor,
				Status:    "success",
				CreatedAt: time.Now(),
			}
			s.RecordBackupRun(ctx, s3Run)
			if primaryRun == nil {
				primaryRun = &s3Run
			}
		}
	}
	return primaryRun, nil
}

// ScheduledBackupDue checks every configured destination independently.
func (s *PGStore) ScheduledBackupDue(ctx context.Context, interval time.Duration) (bool, error) {
	modes := []string{}
	if strings.TrimSpace(os.Getenv("BACKUP_AUTO_DIR")) != "" {
		modes = append(modes, "scheduled_local")
	}
	if LoadBackupS3ConfigFromEnv().Enabled() {
		modes = append(modes, "scheduled_s3")
	}
	for _, mode := range modes {
		var recent bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM backup_runs WHERE mode=$1 AND status='success' AND created_at >= $2)`, mode, time.Now().Add(-interval)).Scan(&recent); err != nil {
			return false, err
		}
		if !recent {
			return true, nil
		}
	}
	return false, nil
}
