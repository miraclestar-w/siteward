package domain

import (
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type CircuitImportRow struct {
	LocationCode       string
	Carrier            string
	CircuitCode        string
	Role               string
	BandwidthMbps      int
	Status             string
	LastFailoverSec    *float64
	LastFailoverTested *time.Time
}

// ResolvedCircuitRow binds a file row to the room used for both authorization and persistence.
type ResolvedCircuitRow struct {
	CircuitImportRow
	RoomID string
}

// ResolveCircuitRows prefers an exact code and accepts case-insensitive matches only
// when unique. The database enforces uniqueness on the original spelling alone.
func ResolveCircuitRows(rows []CircuitImportRow, rooms map[string]string, warnings []string) ([]ResolvedCircuitRow, []string) {
	folded := make(map[string]string, len(rooms))
	for code, id := range rooms {
		key := strings.ToUpper(code)
		if _, exists := folded[key]; exists {
			folded[key] = "" // ambiguous
		} else {
			folded[key] = id
		}
	}
	resolved := make([]ResolvedCircuitRow, 0, len(rows))
	for _, row := range rows {
		room, ok := rooms[row.LocationCode]
		if !ok {
			room, ok = folded[strings.ToUpper(row.LocationCode)]
		}
		if !ok {
			warnings = append(warnings, fmt.Sprintf("未找到职场编码 %q（专线 %s 已跳过）", row.LocationCode, row.CircuitCode))
			continue
		}
		if room == "" {
			warnings = append(warnings, fmt.Sprintf("职场编码 %q 忽略大小写后不唯一（专线 %s 已跳过）", row.LocationCode, row.CircuitCode))
			continue
		}
		resolved = append(resolved, ResolvedCircuitRow{CircuitImportRow: row, RoomID: room})
	}
	return resolved, warnings
}

// FailoverTimeCells keeps both exports timezone-safe and leaves missing dates blank.
func (c Circuit) FailoverTimeCells() (tested, imported string) {
	if c.LastFailoverTested != nil {
		tested = c.LastFailoverTested.Format(time.RFC3339Nano)
	}
	if c.LastFailoverImportedAt != nil {
		imported = c.LastFailoverImportedAt.Format(time.RFC3339Nano)
	}
	return
}

// The time of a test must come from the original record, never the file's upload time.
func ValidateFailoverMeasurement(seconds *float64, tested *time.Time) error {
	if seconds != nil && (*seconds < 0 || math.IsInf(*seconds, 0) || math.IsNaN(*seconds)) {
		return errors.New("切换耗时必须为非负有限秒数")
	}
	if tested != nil {
		if seconds == nil {
			return errors.New("填写测试时间时必须同时填写切换耗时")
		}
		if tested.IsZero() || tested.After(time.Now()) {
			return errors.New("测试时间无效或晚于当前时间")
		}
	}
	return nil
}

func parseFailoverTime(value string) (*time.Time, error) {
	if tested, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return &tested, nil
	}
	// Unzoned dates in the ledger refer to the platform's Shanghai business clock.
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		zone = time.FixedZone("CST", 8*3600)
	}
	for _, layout := range []string{time.DateTime, "2006-01-02 15:04", time.DateOnly} {
		if tested, err := time.ParseInLocation(layout, value, zone); err == nil {
			return &tested, nil
		}
	}
	return nil, errors.New("测试时间格式错误，请使用 RFC3339 或上海时间 YYYY-MM-DD HH:MM:SS")
}

func importMeasurement(rec []string, testedColumn int) (*float64, *time.Time, error) {
	var seconds *float64
	if len(rec) > 6 && strings.TrimSpace(rec[6]) != "" {
		value, err := strconv.ParseFloat(strings.TrimSpace(rec[6]), 64)
		if err != nil {
			return nil, nil, errors.New("切换耗时格式错误，请填写秒数")
		}
		seconds = &value
	}
	var tested *time.Time
	if testedColumn >= 0 && testedColumn < len(rec) && strings.TrimSpace(rec[testedColumn]) != "" {
		value, err := parseFailoverTime(strings.TrimSpace(rec[testedColumn]))
		if err != nil {
			return nil, nil, err
		}
		tested = value
	}
	return seconds, tested, ValidateFailoverMeasurement(seconds, tested)
}

// ParseCircuitRecords normalizes 2D tabular rows (CSV or Excel) into CircuitImportRow records.
func ParseCircuitRecords(records [][]string) ([]CircuitImportRow, []string) {
	var rows []CircuitImportRow
	var errs []string
	testedColumn := 7
	for idx, rec := range records {
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		first := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(rec[0], "\ufeff")))
		if idx == 0 && (first == "location_code" || first == "职场编码" || first == "site") {
			// A legacy sheet can have comments or import metadata after its seven columns.
			// Only an explicit test-time header may supply the date in that case.
			testedColumn = -1
			for column, name := range rec {
				switch strings.ToLower(strings.TrimSpace(name)) {
				case "last_failover_tested", "切换测试时间", "测试时间", "实测时间":
					testedColumn = column
				}
			}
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
		failover, tested, err := importMeasurement(rec, testedColumn)
		if err != nil {
			errs = append(errs, fmt.Sprintf("第 %d 行%s（已跳过）", idx+1, err))
			continue
		}
		rows = append(rows, CircuitImportRow{
			LocationCode:       strings.TrimSpace(rec[0]),
			Carrier:            strings.TrimSpace(rec[1]),
			CircuitCode:        strings.TrimSpace(rec[2]),
			Role:               role,
			BandwidthMbps:      bw,
			Status:             status,
			LastFailoverSec:    failover,
			LastFailoverTested: tested,
		})
	}
	return rows, errs
}

// ParseCircuitsCSV accepts the original four to seven columns and an optional last_failover_tested.
func ParseCircuitsCSV(raw string) ([]CircuitImportRow, []string) {
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(strings.TrimSpace(raw), "\ufeff")))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, []string{"CSV 解析失败: " + err.Error()}
	}
	return ParseCircuitRecords(records)
}
