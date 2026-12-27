package domain

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
)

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
