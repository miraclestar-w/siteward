package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

func backupChecksum(bundle *BackupBundle) string {
	if bundle.SchemaVersion == "siteward-backup-v2" {
		return computeTablesChecksum(bundle.Tables)
	}
	files := bundle.Files
	if len(files) == 0 {
		files = nil
	}
	raw, _ := json.Marshal(struct {
		Tables map[string]json.RawMessage
		Files  map[string][]byte
	}{bundle.Tables, files})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validateBackupBundle(bundle *BackupBundle) error {
	if bundle.SchemaVersion != "siteward-backup-v3" {
		return nil
	}
	for _, spec := range backupTablesSpec {
		raw, ok := bundle.Tables[spec.name]
		if !ok {
			return fmt.Errorf("backup missing table %s", spec.name)
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			return fmt.Errorf("invalid table %s", spec.name)
		}
		count, ok := bundle.Counts[spec.name]
		if !ok || count != len(rows) {
			return fmt.Errorf("backup count mismatch for %s", spec.name)
		}
	}
	return nil
}

func (s *PGStore) exportBackupFiles(bundle *BackupBundle) error {
	var attachments []struct {
		StoragePath string `json:"storage_path"`
		Size        int64  `json:"size_bytes"`
	}
	if err := json.Unmarshal(bundle.Tables["attachments"], &attachments); err != nil {
		return err
	}
	bundle.Files = map[string][]byte{}
	var total int64
	for _, attachment := range attachments {
		name := filepath.Base(attachment.StoragePath)
		if name == "." || name == "" {
			return fmt.Errorf("attachment has no storage path")
		}
		info, err := os.Lstat(filepath.Join(s.BackupUploadDir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() != attachment.Size {
			return fmt.Errorf("attachment file unavailable or size mismatch")
		}
		total += info.Size()
		if total > 32<<20 {
			return fmt.Errorf("backup attachment data exceeds 32 MiB")
		}
		data, err := os.ReadFile(filepath.Join(s.BackupUploadDir, name))
		if err != nil {
			return fmt.Errorf("read attachment failed")
		}
		bundle.Files[name] = data
	}
	return nil
}

// restoreBackupV3 restores dependency records before their consumers. Existing model IDs are
// retained on slug conflicts, with all device/incident references explicitly remapped.
func (s *PGStore) restoreBackupV3(ctx context.Context, tx pgx.Tx, bundle *BackupBundle, actor string, res *BackupRestoreResult) (*BackupRestoreResult, error) {
	var createdFiles []string
	committed := false
	defer func() {
		if !committed {
			for _, name := range createdFiles {
				_ = os.Remove(name)
			}
		}
	}()

	for _, spec := range backupTablesSpec {
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal(bundle.Tables[spec.name], &rows); err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			res.ImportedRows[spec.name] = 0
			continue
		}
		// Interface peer references can point to rows inserted later in this same table.
		peerIDs := map[string]json.RawMessage{}
		if spec.name == "interfaces" {
			for _, row := range rows {
				var id string
				_ = json.Unmarshal(row["id"], &id)
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM interfaces WHERE id=$1::uuid)`, id).Scan(&exists); err != nil {
					return nil, err
				}
				if !exists {
					peerIDs[id] = row["peer_interface_id"]
				}
				row["peer_interface_id"] = json.RawMessage("null")
			}
		}
		columnRows, err := tx.Query(ctx, `SELECT column_name FROM information_schema.columns WHERE table_schema=current_schema() AND table_name=$1 ORDER BY ordinal_position`, spec.name)
		if err != nil {
			return nil, err
		}
		var columns []string
		for columnRows.Next() {
			var name string
			if err := columnRows.Scan(&name); err != nil {
				columnRows.Close()
				return nil, err
			}
			if _, ok := rows[0][name]; ok {
				columns = append(columns, name)
			}
		}
		err = columnRows.Err()
		columnRows.Close()
		if err != nil {
			return nil, err
		}
		var quoted []string
		for _, name := range columns {
			if spec.name == "collectors" && (name == "machine_token" || name == "attrs") {
				continue
			}
			quoted = append(quoted, pgx.Identifier{name}.Sanitize())
		}

		if len(columns) == 0 {
			return nil, fmt.Errorf("backup table %s has no known columns", spec.name)
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return nil, err
		}
		query := fmt.Sprintf(`INSERT INTO %s (%s) SELECT %s FROM json_populate_recordset(NULL::%s,$1::json) WHERE true ON CONFLICT DO NOTHING`, pgx.Identifier{spec.name}.Sanitize(), strings.Join(quoted, ","), strings.Join(quoted, ","), pgx.Identifier{spec.name}.Sanitize())
		tag, err := tx.Exec(ctx, query, string(raw))
		if err != nil {
			return nil, fmt.Errorf("restore table %s: %w", spec.name, err)
		}
		res.ImportedRows[spec.name] = int(tag.RowsAffected())
		res.TotalApplied += int(tag.RowsAffected())
		for id, peer := range peerIDs {
			if len(peer) > 0 && string(peer) != "null" {
				var target string
				if err := json.Unmarshal(peer, &target); err != nil {
					return nil, err
				}
				if _, err := tx.Exec(ctx, `UPDATE interfaces SET peer_interface_id=$2::uuid WHERE id=$1::uuid`, id, target); err != nil {
					return nil, err
				}
			}
		}
	}
	var attachments []struct {
		StoragePath string `json:"storage_path"`
		Size        int64  `json:"size_bytes"`
	}
	if err := json.Unmarshal(bundle.Tables["attachments"], &attachments); err != nil {
		return nil, err
	}
	if len(attachments) > 0 {
		if err := os.MkdirAll(s.BackupUploadDir, 0750); err != nil {
			return nil, err
		}
	}
	for _, attachment := range attachments {
		name := filepath.Base(attachment.StoragePath)
		data, ok := bundle.Files[name]
		if !ok || int64(len(data)) != attachment.Size {
			return nil, fmt.Errorf("backup missing attachment contents")
		}
		full := filepath.Join(s.BackupUploadDir, name)
		file, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(err) {
			existing, readErr := os.ReadFile(full)
			info, statErr := os.Lstat(full)
			if readErr != nil || statErr != nil || !info.Mode().IsRegular() || !bytes.Equal(existing, data) {
				return nil, fmt.Errorf("attachment target already contains different data")
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		createdFiles = append(createdFiles, full)
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil {
			return nil, writeErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	for _, seq := range []struct{ name, table string }{{"seq_inspection_code", "inspections"}, {"seq_rectification_code", "rectifications"}, {"seq_incident_code", "incidents"}, {"seq_qa_code", "knowledge_qa"}, {"seq_plan_code", "inspection_plans"}} {
		var count int64
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{seq.table}.Sanitize()).Scan(&count); err != nil {
			return nil, err
		}
		if err := restartBackupSequence(ctx, tx, seq.name, 1002+count); err != nil {
			return nil, err
		}
	}
	var eventSequence string
	if err := tx.QueryRow(ctx, `SELECT pg_get_serial_sequence('events','id')`).Scan(&eventSequence); err != nil {
		return nil, err
	}
	// pg_get_serial_sequence is schema qualified; each identifier is quoted separately.
	parts := strings.Split(eventSequence, ".")
	eventSequence = parts[len(parts)-1]
	var maximum int64
	if err := tx.QueryRow(ctx, `SELECT GREATEST(COALESCE((SELECT max(id) FROM events),0),COALESCE((SELECT max(id) FROM events_archive),0))+1`).Scan(&maximum); err != nil {
		return nil, err
	}
	if err := restartBackupSequence(ctx, tx, eventSequence, maximum); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor,action,entity_type,entity_id,diff) VALUES($1,'backup_restored','system','backup_manifest','{}'::jsonb)`, actor); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	committed = true
	return res, nil
}

func sortedBackupFileNames(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
