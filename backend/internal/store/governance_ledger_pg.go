package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"dcim/internal/domain"
)

// --- Vendors ---

func (s *PGStore) ListVendors(ctx context.Context, scope *domain.ScopeFilter) ([]domain.Vendor, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, code, name, service_type, contact_name, contact_phone, sla_hours, attrs, created_at FROM vendors ORDER BY service_type, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var allowedVendorIDs map[string]bool
	if scope != nil && scope.Restricted {
		allowedVendorIDs = make(map[string]bool)
		if scope.VendorID != "" {
			allowedVendorIDs[scope.VendorID] = true
		} else {
			locKeys := make([]string, 0, len(scope.Locations))
			for k := range scope.Locations {
				locKeys = append(locKeys, k)
			}
			vRows, _ := s.Pool.Query(ctx, `
				SELECT DISTINCT vendor_id::text FROM rectifications WHERE vendor_id IS NOT NULL AND location_id::text = ANY($1)
				UNION
				SELECT DISTINCT vendor_id::text FROM circuits WHERE vendor_id IS NOT NULL AND location_id::text = ANY($1)`, locKeys)
			if vRows != nil {
				for vRows.Next() {
					var vid string
					if vRows.Scan(&vid) == nil {
						allowedVendorIDs[vid] = true
					}
				}
				vRows.Close()
			}
		}
	}

	out := make([]domain.Vendor, 0)
	for rows.Next() {
		var v domain.Vendor
		var raw []byte
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.ServiceType, &v.ContactName, &v.ContactPhone, &v.SLAHours, &raw, &v.CreatedAt); err != nil {
			return nil, err
		}
		if allowedVendorIDs != nil && !allowedVendorIDs[v.ID] {
			continue
		}
		_ = json.Unmarshal(raw, &v.Attrs)
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateVendor(ctx context.Context, v *domain.Vendor) error {
	raw, _ := json.Marshal(v.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO vendors (code, name, service_type, contact_name, contact_phone, sla_hours, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,COALESCE($7,'{}'::jsonb)) RETURNING id, created_at`,
		v.Code, v.Name, v.ServiceType, v.ContactName, v.ContactPhone, v.SLAHours, raw).Scan(&v.ID, &v.CreatedAt)
}

// --- Circuits ---

func (s *PGStore) ListCircuits(ctx context.Context, locationID string, scope *domain.ScopeFilter) ([]domain.Circuit, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id, c.location_id, l.code, l.name, c.vendor_id, COALESCE(v.name,''), c.carrier, c.circuit_code, c.role,
		       c.bandwidth_mbps, c.gateway_device_id, COALESCE(d.name,''), c.gateway_interface,
		       to_char(c.contract_expire, 'YYYY-MM-DD'), c.last_failover_sec, c.last_failover_tested, c.status, c.attrs
		FROM circuits c
		JOIN locations l ON l.id = c.location_id
		LEFT JOIN vendors v ON v.id = c.vendor_id
		LEFT JOIN devices d ON d.id = c.gateway_device_id
		WHERE ($1 = '' OR c.location_id::text = $1)
		ORDER BY l.code, c.role, c.circuit_code`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Circuit, 0)
	for rows.Next() {
		var c domain.Circuit
		var raw []byte
		if err := rows.Scan(&c.ID, &c.LocationID, &c.LocationCode, &c.LocationName, &c.VendorID, &c.VendorName, &c.Carrier, &c.CircuitCode, &c.Role,
			&c.BandwidthMbps, &c.GatewayDeviceID, &c.GatewayDeviceName, &c.GatewayInterface,
			&c.ContractExpire, &c.LastFailoverSec, &c.LastFailoverTested, &c.Status, &raw); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" {
				if c.VendorID == nil || *c.VendorID != scope.VendorID {
					continue
				}
			} else if !scope.AllowsLocation(c.LocationID) {
				continue
			}
		}
		_ = json.Unmarshal(raw, &c.Attrs)
		if value, ok := c.Attrs["last_failover_imported_at"].(string); ok {
			if importedAt, err := time.Parse(time.RFC3339Nano, value); err == nil {
				c.LastFailoverImportedAt = &importedAt
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateCircuit(ctx context.Context, c *domain.Circuit) error {
	if c.Attrs == nil {
		c.Attrs = domain.JSONMap{}
	}
	// Import provenance is set only by the batch importer.
	delete(c.Attrs, "last_failover_imported_at")
	c.LastFailoverImportedAt = nil
	raw, _ := json.Marshal(c.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO circuits (location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, status, attrs, last_failover_sec, last_failover_tested)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,'')::date,COALESCE(NULLIF($10,''),'active'),$11,$12,$13) RETURNING id`,
		c.LocationID, c.VendorID, c.Carrier, c.CircuitCode, c.Role, c.BandwidthMbps, c.GatewayDeviceID, c.GatewayInterface,
		derefStr(c.ContractExpire), c.Status, raw, c.LastFailoverSec, c.LastFailoverTested).Scan(&c.ID)
}

// --- Workplace Zones (UPS Coverage) ---

func (s *PGStore) ListZones(ctx context.Context, locationID string, scope *domain.ScopeFilter) ([]domain.WorkplaceZone, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT z.id, z.location_id, l.name, z.name, z.workstation_count, z.ups_device_id, COALESCE(d.name,''),
		       z.target_runtime_min, z.actual_runtime_min, z.attrs
		FROM workplace_zones z
		JOIN locations l ON l.id = z.location_id
		LEFT JOIN devices d ON d.id = z.ups_device_id
		WHERE ($1 = '' OR z.location_id::text = $1)
		ORDER BY l.code, z.name`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.WorkplaceZone, 0)
	for rows.Next() {
		var z domain.WorkplaceZone
		var raw []byte
		if err := rows.Scan(&z.ID, &z.LocationID, &z.LocationName, &z.Name, &z.WorkstationCount,
			&z.UPSDeviceID, &z.UPSDeviceName, &z.TargetRuntimeMin, &z.ActualRuntimeMin, &raw); err != nil {
			return nil, err
		}
		if !scope.AllowsLocation(z.LocationID) {
			continue
		}
		_ = json.Unmarshal(raw, &z.Attrs)
		out = append(out, z)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateZone(ctx context.Context, z *domain.WorkplaceZone) error {
	raw, _ := json.Marshal(z.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO workplace_zones (location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,COALESCE($7,'{}'::jsonb)) RETURNING id`,
		z.LocationID, z.Name, z.WorkstationCount, z.UPSDeviceID, z.TargetRuntimeMin, z.ActualRuntimeMin, raw).Scan(&z.ID)
}

type CircuitImportRow = domain.CircuitImportRow

func ParseCircuitRecords(records [][]string) ([]CircuitImportRow, []string) {
	return domain.ParseCircuitRecords(records)
}
func ParseCircuitsCSV(raw string) ([]CircuitImportRow, []string) { return domain.ParseCircuitsCSV(raw) }

// ImportCircuitRows upserts parsed circuit rows against PostgreSQL rooms matched by location code.
func (s *PGStore) ImportCircuitRows(ctx context.Context, parsed []CircuitImportRow, errs []string) (int, []string, error) {
	if len(parsed) == 0 {
		return 0, errs, nil
	}
	rooms, err := s.CircuitRoomsByCode(ctx)
	if err != nil {
		return 0, errs, err
	}
	resolved, errs := domain.ResolveCircuitRows(parsed, rooms, errs)
	return s.ImportResolvedCircuitRows(ctx, resolved, errs)
}

func (s *PGStore) CircuitRoomsByCode(ctx context.Context) (map[string]string, error) {
	locRows, err := s.Pool.Query(ctx, `SELECT id::text, code FROM locations WHERE type = 'room'`)
	if err != nil {
		return nil, err
	}
	defer locRows.Close()
	locByCode := make(map[string]string)
	for locRows.Next() {
		var id, code string
		if err := locRows.Scan(&id, &code); err != nil {
			return nil, err
		}
		locByCode[code] = id
	}
	return locByCode, locRows.Err()
}

func (s *PGStore) ImportResolvedCircuitRows(ctx context.Context, rows []domain.ResolvedCircuitRow, errs []string) (int, []string, error) {
	applied := 0
	for _, row := range rows {
		// An omitted measurement leaves the previous pair untouched. A new measurement
		// replaces both values, including an unknown date. Never date it from the upload.
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO circuits (location_id, carrier, circuit_code, role, bandwidth_mbps, status, last_failover_sec, last_failover_tested, attrs)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,CASE WHEN $7::double precision IS NULL THEN '{}'::jsonb
				ELSE jsonb_build_object('last_failover_imported_at', CURRENT_TIMESTAMP) END)
			ON CONFLICT (location_id, circuit_code) DO UPDATE SET
				carrier = EXCLUDED.carrier,
				role = EXCLUDED.role,
				bandwidth_mbps = EXCLUDED.bandwidth_mbps,
				status = EXCLUDED.status,
				last_failover_sec = COALESCE(EXCLUDED.last_failover_sec, circuits.last_failover_sec),
				last_failover_tested = CASE WHEN EXCLUDED.last_failover_sec IS NOT NULL THEN EXCLUDED.last_failover_tested ELSE circuits.last_failover_tested END,
				attrs = CASE WHEN EXCLUDED.last_failover_sec IS NULL THEN circuits.attrs
					ELSE COALESCE(NULLIF(circuits.attrs, 'null'::jsonb), '{}'::jsonb) || EXCLUDED.attrs END`,
			row.RoomID, row.Carrier, row.CircuitCode, row.Role, row.BandwidthMbps, row.Status, row.LastFailoverSec, row.LastFailoverTested)
		if err != nil {
			errs = append(errs, fmt.Sprintf("专线 %s 写入失败: %v", row.CircuitCode, err))
			continue
		}
		applied++
	}
	return applied, errs, nil
}

// ImportCircuitsCSV batch-upserts carrier circuits and external failover telemetry into PostgreSQL.
func (s *PGStore) ImportCircuitsCSV(ctx context.Context, rawCSV string) (int, []string, error) {
	parsed, errs := ParseCircuitsCSV(rawCSV)
	return s.ImportCircuitRows(ctx, parsed, errs)
}

func (s *PGStore) ResolveRoomIDByCode(ctx context.Context, code string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE UPPER(code) = UPPER($1) AND type = 'room' LIMIT 1`, strings.TrimSpace(code)).Scan(&id)
	return id, err
}
