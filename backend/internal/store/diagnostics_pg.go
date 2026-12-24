package store

import (
	"context"
	"path/filepath"
	"strings"
)

type DBPoolDiagnostics struct {
	MaxConns      int32 `json:"max_conns"`
	TotalConns    int32 `json:"total_conns"`
	AcquiredConns int32 `json:"acquired_conns"`
	IdleConns     int32 `json:"idle_conns"`
}

type DBDiagnostics struct {
	Version          string            `json:"version"`
	DatabaseBytes    int64             `json:"database_bytes"`
	Pool             DBPoolDiagnostics `json:"pool"`
	TableCounts      map[string]int64  `json:"table_counts"`
	ActiveAPITokens  int64             `json:"active_api_tokens"`
	ActiveUsers      int64             `json:"active_users"`
	AttachmentDBRows int64             `json:"attachment_db_rows"`
}

func (s *PGStore) GetDBDiagnostics(ctx context.Context) (*DBDiagnostics, error) {
	out := &DBDiagnostics{
		TableCounts: make(map[string]int64, 10),
	}
	if s.Pool != nil {
		st := s.Pool.Stat()
		out.Pool = DBPoolDiagnostics{
			MaxConns:      st.MaxConns(),
			TotalConns:    st.TotalConns(),
			AcquiredConns: st.AcquiredConns(),
			IdleConns:     st.IdleConns(),
		}
	}

	_ = s.Pool.QueryRow(ctx, `SELECT current_setting('server_version'), pg_database_size(current_database())`).Scan(&out.Version, &out.DatabaseBytes)

	var rooms, racks, devices, inspections, rectifications, incidents, auditLogs, attachments, users, activeUsers, apiTokens, activeTokens int64
	if err := s.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM locations WHERE type = 'room'),
			(SELECT count(*) FROM racks),
			(SELECT count(*) FROM devices),
			(SELECT count(*) FROM inspections),
			(SELECT count(*) FROM rectifications),
			(SELECT count(*) FROM incidents),
			(SELECT count(*) FROM audit_logs),
			(SELECT count(*) FROM attachments),
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM users WHERE is_active = true),
			(SELECT count(*) FROM api_tokens),
			(SELECT count(*) FROM api_tokens WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now()))
	`).Scan(&rooms, &racks, &devices, &inspections, &rectifications, &incidents, &auditLogs, &attachments, &users, &activeUsers, &apiTokens, &activeTokens); err != nil {
		return nil, err
	}

	out.TableCounts["rooms"] = rooms
	out.TableCounts["racks"] = racks
	out.TableCounts["devices"] = devices
	out.TableCounts["inspections"] = inspections
	out.TableCounts["rectifications"] = rectifications
	out.TableCounts["incidents"] = incidents
	out.TableCounts["audit_logs"] = auditLogs
	out.TableCounts["attachments"] = attachments
	out.TableCounts["users"] = users
	out.TableCounts["api_tokens"] = apiTokens
	out.ActiveUsers = activeUsers
	out.ActiveAPITokens = activeTokens
	out.AttachmentDBRows = attachments
	return out, nil
}

// ListReferencedAttachmentFiles returns the set of basenames currently referenced by the attachments table.
func (s *PGStore) ListReferencedAttachmentFiles(ctx context.Context) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT storage_path FROM attachments`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err == nil {
			base := filepath.Base(strings.TrimSpace(p))
			if base != "" && base != "." && base != "/" {
				out[base] = true
			}
		}
	}
	return out, rows.Err()
}
