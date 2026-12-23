package store

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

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
		SELECT c.id, c.location_id, l.name, c.vendor_id, COALESCE(v.name,''), c.carrier, c.circuit_code, c.role,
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
		if err := rows.Scan(&c.ID, &c.LocationID, &c.LocationName, &c.VendorID, &c.VendorName, &c.Carrier, &c.CircuitCode, &c.Role,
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
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateCircuit(ctx context.Context, c *domain.Circuit) error {
	raw, _ := json.Marshal(c.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO circuits (location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, status, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,'')::date,COALESCE(NULLIF($10,''),'active'),COALESCE($11,'{}'::jsonb)) RETURNING id`,
		c.LocationID, c.VendorID, c.Carrier, c.CircuitCode, c.Role, c.BandwidthMbps, c.GatewayDeviceID, c.GatewayInterface,
		derefStr(c.ContractExpire), c.Status, raw).Scan(&c.ID)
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

type CircuitImportRow struct {
	LocationCode    string
	Carrier         string
	CircuitCode     string
	Role            string
	BandwidthMbps   int
	Status          string
	LastFailoverSec *float64
}

// ParseCircuitRecords normalizes 2D tabular rows (CSV or Excel) into CircuitImportRow records.
func ParseCircuitRecords(records [][]string) ([]CircuitImportRow, []string) {
	var rows []CircuitImportRow
	var errs []string
	for idx, rec := range records {
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		first := strings.ToLower(strings.TrimSpace(rec[0]))
		if idx == 0 && (first == "location_code" || first == "职场编码" || first == "site") {
			continue
		}
		if len(rec) < 4 {
			errs = append(errs, fmt.Sprintf("第 %d 行字段不足（至少需 职场编码,运营商,专线号,主备角色）", idx+1))
			continue
		}
		role := strings.ToLower(strings.TrimSpace(rec[3]))
		if role != "primary" && role != "backup" && role != "dedicated" {
			role = "backup"
		}
		bw := 100
		if len(rec) > 4 && strings.TrimSpace(rec[4]) != "" {
			if parsed, convErr := strconv.Atoi(strings.TrimSpace(rec[4])); convErr == nil && parsed > 0 {
				bw = parsed
			}
		}
		status := "active"
		if len(rec) > 5 && strings.TrimSpace(rec[5]) != "" {
			st := strings.ToLower(strings.TrimSpace(rec[5]))
			if st == "active" || st == "degraded" || st == "down" || st == "expired" {
				status = st
			}
		}
		var failover *float64
		if len(rec) > 6 && strings.TrimSpace(rec[6]) != "" {
			if fv, convErr := strconv.ParseFloat(strings.TrimSpace(rec[6]), 64); convErr == nil && fv >= 0 {
				failover = &fv
			}
		}
		rows = append(rows, CircuitImportRow{
			LocationCode:    strings.TrimSpace(rec[0]),
			Carrier:         strings.TrimSpace(rec[1]),
			CircuitCode:     strings.TrimSpace(rec[2]),
			Role:            role,
			BandwidthMbps:   bw,
			Status:          status,
			LastFailoverSec: failover,
		})
	}
	return rows, errs
}

// ParseCircuitsCSV parses CSV lines: location_code,carrier,circuit_code,role,bandwidth_mbps,status,last_failover_sec
func ParseCircuitsCSV(raw string) ([]CircuitImportRow, []string) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(raw)))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, []string{"CSV 解析失败: " + err.Error()}
	}
	return ParseCircuitRecords(records)
}

// ImportCircuitRows upserts parsed circuit rows against PostgreSQL rooms matched by location code.
func (s *PGStore) ImportCircuitRows(ctx context.Context, parsed []CircuitImportRow, errs []string) (int, []string, error) {
	if len(parsed) == 0 {
		return 0, errs, nil
	}
	locRows, err := s.Pool.Query(ctx, `SELECT id::text, code FROM locations WHERE type = 'room'`)
	if err != nil {
		return 0, errs, err
	}
	locByCode := make(map[string]string)
	for locRows.Next() {
		var id, code string
		if locRows.Scan(&id, &code) == nil {
			locByCode[strings.ToUpper(code)] = id
		}
	}
	locRows.Close()

	applied := 0
	for _, row := range parsed {
		locID := locByCode[strings.ToUpper(row.LocationCode)]
		if locID == "" {
			errs = append(errs, fmt.Sprintf("未找到职场编码 %q（专线 %s 已跳过）", row.LocationCode, row.CircuitCode))
			continue
		}
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO circuits (location_id, carrier, circuit_code, role, bandwidth_mbps, status, last_failover_sec, last_failover_tested)
			VALUES ($1,$2,$3,$4,$5,$6,$7,CASE WHEN $7::double precision IS NOT NULL THEN now() ELSE NULL END)
			ON CONFLICT (location_id, circuit_code) DO UPDATE SET
				carrier = EXCLUDED.carrier,
				role = EXCLUDED.role,
				bandwidth_mbps = EXCLUDED.bandwidth_mbps,
				status = EXCLUDED.status,
				last_failover_sec = COALESCE(EXCLUDED.last_failover_sec, circuits.last_failover_sec),
				last_failover_tested = CASE WHEN EXCLUDED.last_failover_sec IS NOT NULL THEN now() ELSE circuits.last_failover_tested END`,
			locID, row.Carrier, row.CircuitCode, row.Role, row.BandwidthMbps, row.Status, row.LastFailoverSec)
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
