package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"dcim/internal/domain"
)

const (
	maxDeviceImportBytes = 2 << 20 // 2 MiB CSV cap
	maxDeviceImportRows  = 500
)

type deviceImportRow struct {
	Line         int
	Name         string
	RoomRef      string
	RackRef      string
	UPosition    *int
	ProfileRef   string
	MgmtIP       string
	AssetTag     string
	SerialNumber string
	Status       string
	MountFace    string
}

type deviceImportRowError struct {
	Line int    `json:"line"`
	Name string `json:"name,omitempty"`
	Err  string `json:"error"`
}

type deviceImportResult struct {
	DryRun  bool                   `json:"dry_run"`
	Total   int                    `json:"total"`
	Valid   int                    `json:"valid"`
	Created int                    `json:"created"`
	Failed  int                    `json:"failed"`
	Errors  []deviceImportRowError `json:"errors"`
}

func (s *Server) registerDeviceImportRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	opAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner", "operator"}, h)
	}
	s.mux.HandleFunc("GET /api/v1/devices/import-template.csv", anyAuth(s.handleDeviceImportTemplateCSV))
	s.mux.HandleFunc("POST /api/v1/devices/import-csv", opAuth(s.handleImportDevicesCSV))
}

func (s *Server) handleDeviceImportTemplateCSV(w http.ResponseWriter, r *http.Request) {
	header := []string{
		"name", "room_code", "rack_code", "u_position", "profile_slug",
		"mgmt_ip", "asset_tag", "serial_number", "status", "mount_face",
	}
	sampleSlug := "cisco-c9300-48p"
	if s.pg != nil {
		if profiles, err := s.pg.ListProfiles(r.Context()); err == nil && len(profiles) > 0 {
			sampleSlug = profiles[0].Slug
		}
	}
	rows := [][]string{
		{"CORE-SW-01", "SH-DC1", "R01", "42", sampleSlug, "10.10.0.11", "AST-2026-001", "SN-SW-0001", "online", "front"},
		{"APP-SRV-02", "SH-DC1", "R01", "38", sampleSlug, "10.10.0.12", "AST-2026-002", "SN-SRV-0002", "online", "front"},
	}
	writeCSVDownload(w, "siteward-device-import-template.csv", header, rows)
}

func normalizeDeviceImportHeader(col string) string {
	c := strings.TrimSpace(strings.TrimPrefix(col, "\ufeff"))
	lower := strings.ToLower(c)
	switch lower {
	case "name", "hostname", "device_name", "设备名称", "主机名":
		return "name"
	case "room_code", "room_id", "room", "location", "location_code", "机房编码", "机房", "职场":
		return "room"
	case "rack_code", "rack_name", "rack_id", "rack", "机柜编号", "机柜":
		return "rack"
	case "u_position", "u_start", "u", "u位", "起始u位":
		return "u_position"
	case "profile_slug", "profile_id", "profile", "model", "型号slug", "设备型号", "型号":
		return "profile"
	case "mgmt_ip", "management_ip", "ip", "管理ip":
		return "mgmt_ip"
	case "asset_tag", "asset_code", "资产编号":
		return "asset_tag"
	case "serial_number", "sn", "序列号":
		return "serial_number"
	case "status", "状态":
		return "status"
	case "mount_face", "face", "安装面":
		return "mount_face"
	default:
		return lower
	}
}

func parseDeviceImportCSV(raw string) ([]deviceImportRow, []deviceImportRowError, error) {
	cleaned := strings.TrimPrefix(raw, "\ufeff")
	cr := csv.NewReader(strings.NewReader(cleaned))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	records, err := cr.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("CSV 解析失败: %w", err)
	}
	if len(records) < 2 {
		return nil, nil, fmt.Errorf("CSV 至少需要表头行和一条设备记录")
	}

	colIdx := make(map[string]int, len(records[0]))
	for i, h := range records[0] {
		key := normalizeDeviceImportHeader(h)
		if key != "" {
			if _, exists := colIdx[key]; !exists {
				colIdx[key] = i
			}
		}
	}
	if _, ok := colIdx["name"]; !ok {
		return nil, nil, fmt.Errorf("缺少必需表头列: name / 设备名称")
	}

	cell := func(rec []string, key string) string {
		idx, ok := colIdx[key]
		if !ok || idx < 0 || idx >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[idx])
	}

	validStatus := map[string]bool{
		"":            true,
		"online":      true,
		"offline":     true,
		"degraded":    true,
		"maintenance": true,
	}
	validFace := map[string]bool{
		"":      true,
		"front": true,
		"rear":  true,
		"room":  true,
	}

	var rows []deviceImportRow
	var errs []deviceImportRowError
	nonEmptyCount := 0
	for i := 1; i < len(records); i++ {
		lineNum := i + 1
		rec := records[i]
		allEmpty := true
		for _, v := range rec {
			if strings.TrimSpace(v) != "" {
				allEmpty = false
				break
			}
		}
		if allEmpty {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(rec[0]), "#") {
			continue
		}
		nonEmptyCount++
		if nonEmptyCount > maxDeviceImportRows {
			return nil, nil, fmt.Errorf("单次批量导入最多支持 %d 台设备", maxDeviceImportRows)
		}

		name := cell(rec, "name")
		if name == "" {
			errs = append(errs, deviceImportRowError{Line: lineNum, Err: "设备名称(name)不能为空"})
			continue
		}

		status := strings.ToLower(cell(rec, "status"))
		if !validStatus[status] {
			errs = append(errs, deviceImportRowError{Line: lineNum, Name: name, Err: fmt.Sprintf("非法状态 %q（允许 online/offline/degraded/maintenance）", status)})
			continue
		}
		if status == "" {
			status = "online"
		}

		face := strings.ToLower(cell(rec, "mount_face"))
		if !validFace[face] {
			errs = append(errs, deviceImportRowError{Line: lineNum, Name: name, Err: fmt.Sprintf("非法安装面 %q（允许 front/rear/room）", face)})
			continue
		}

		var uPos *int
		if rawU := cell(rec, "u_position"); rawU != "" {
			uVal, convErr := strconv.Atoi(rawU)
			if convErr != nil || uVal < 1 || uVal > 60 {
				errs = append(errs, deviceImportRowError{Line: lineNum, Name: name, Err: fmt.Sprintf("非法 U 位 %q（需为 1~60 的整数）", rawU)})
				continue
			}
			uPos = &uVal
		}

		rows = append(rows, deviceImportRow{
			Line:         lineNum,
			Name:         name,
			RoomRef:      cell(rec, "room"),
			RackRef:      cell(rec, "rack"),
			UPosition:    uPos,
			ProfileRef:   cell(rec, "profile"),
			MgmtIP:       cell(rec, "mgmt_ip"),
			AssetTag:     cell(rec, "asset_tag"),
			SerialNumber: cell(rec, "serial_number"),
			Status:       status,
			MountFace:    face,
		})
	}
	return rows, errs, nil
}

type rackUSlot struct {
	start int
	end   int
	name  string
}

func deviceUHeight(uSize float64) int {
	if uSize <= 0 {
		return 1
	}
	h := int(math.Ceil(uSize))
	if h < 1 {
		return 1
	}
	return h
}

func checkRackUOverlap(existing []rackUSlot, start, height, rackUHeight int) string {
	if rackUHeight <= 0 {
		rackUHeight = 42
	}
	end := start + height - 1
	if start < 1 || end > rackUHeight {
		return fmt.Sprintf("U 位越界（U%d~U%d 超出机柜高度 %dU）", start, end, rackUHeight)
	}
	for _, slot := range existing {
		if start <= slot.end && end >= slot.start {
			return fmt.Sprintf("U 位冲突（U%d~U%d 与现有设备 %s[U%d~U%d] 重叠）", start, end, slot.name, slot.start, slot.end)
		}
	}
	return ""
}

func (s *Server) handleImportDevicesCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	r.Body = http.MaxBytesReader(w, r.Body, maxDeviceImportBytes)

	var csvText string
	defaultRoomID := strings.TrimSpace(r.URL.Query().Get("default_room_id"))
	dryRun := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("dry_run")), "true")

	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "application/json") {
		var payload struct {
			CSVText       string `json:"csv_text"`
			DefaultRoomID string `json:"default_room_id"`
			DryRun        bool   `json:"dry_run"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
			return
		}
		csvText = payload.CSVText
		if strings.TrimSpace(payload.DefaultRoomID) != "" {
			defaultRoomID = strings.TrimSpace(payload.DefaultRoomID)
		}
		if payload.DryRun {
			dryRun = true
		}
	} else {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read csv body"})
			return
		}
		csvText = string(bytes.TrimSpace(raw))
	}

	if strings.TrimSpace(csvText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "csv_text 不能为空"})
		return
	}

	parsedRows, parseErrs, err := parseDeviceImportCSV(csvText)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	_, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeInternalError(w, "devices.import_csv.rooms", err)
		return
	}
	racks, err := s.pg.ListRacks(ctx, "")
	if err != nil {
		writeInternalError(w, "devices.import_csv.racks", err)
		return
	}
	profiles, err := s.pg.ListProfiles(ctx)
	if err != nil {
		writeInternalError(w, "devices.import_csv.profiles", err)
		return
	}
	existingDevs, err := s.pg.ListDevices(ctx, "", "")
	if err != nil {
		writeInternalError(w, "devices.import_csv.devices", err)
		return
	}

	roomByRef := make(map[string]string, len(rooms)*3)
	for _, rm := range rooms {
		roomByRef[strings.ToLower(rm.ID)] = rm.ID
		if rm.Code != "" {
			roomByRef[strings.ToLower(rm.Code)] = rm.ID
		}
		if rm.Name != "" {
			roomByRef[strings.ToLower(rm.Name)] = rm.ID
		}
	}

	rackByRoomRef := make(map[string]domain.Rack, len(racks)*3)
	for _, rk := range racks {
		prefix := rk.RoomID + "|"
		rackByRoomRef[prefix+strings.ToLower(rk.ID)] = rk
		if rk.Code != "" {
			rackByRoomRef[prefix+strings.ToLower(rk.Code)] = rk
		}
		if rk.Name != "" {
			rackByRoomRef[prefix+strings.ToLower(rk.Name)] = rk
		}
	}

	profileByRef := make(map[string]domain.DeviceProfile, len(profiles)*3)
	for _, p := range profiles {
		profileByRef[strings.ToLower(p.ID)] = p
		if p.Slug != "" {
			profileByRef[strings.ToLower(p.Slug)] = p
		}
		if p.Model != "" {
			profileByRef[strings.ToLower(p.Model)] = p
		}
		if p.Vendor != "" && p.Model != "" {
			profileByRef[strings.ToLower(p.Vendor+" "+p.Model)] = p
		}
	}

	// Track occupied U slots per rack+face so both existing and in-batch overlaps are caught during dry-run & apply.
	occupied := make(map[string][]rackUSlot)
	for _, d := range existingDevs {
		if d.RackID == nil || *d.RackID == "" || d.UPosition == nil || *d.UPosition <= 0 {
			continue
		}
		face := d.MountFace
		if face == "" {
			face = "front"
		}
		h := deviceUHeight(d.USize)
		key := *d.RackID + "|" + face
		occupied[key] = append(occupied[key], rackUSlot{
			start: *d.UPosition,
			end:   *d.UPosition + h - 1,
			name:  d.Name,
		})
	}

	errs := append([]deviceImportRowError{}, parseErrs...)
	validDevices := make([]struct {
		line int
		dev  domain.Device
	}, 0, len(parsedRows))

	for _, row := range parsedRows {
		roomRef := row.RoomRef
		if roomRef == "" {
			roomRef = defaultRoomID
		}
		roomID, ok := roomByRef[strings.ToLower(roomRef)]
		if !ok || roomID == "" {
			errs = append(errs, deviceImportRowError{Line: row.Line, Name: row.Name, Err: fmt.Sprintf("未找到机房 %q（请填写有效机房编码/名称或先在页面选定机房）", roomRef)})
			continue
		}
		if !s.canAccessRoom(ctx, c, roomID) {
			errs = append(errs, deviceImportRowError{Line: row.Line, Name: row.Name, Err: "无权向该机房导入设备"})
			continue
		}

		prof, ok := profileByRef[strings.ToLower(row.ProfileRef)]
		if !ok {
			if row.ProfileRef == "" && len(profiles) > 0 {
				prof = profiles[0]
			} else {
				errs = append(errs, deviceImportRowError{Line: row.Line, Name: row.Name, Err: fmt.Sprintf("未找到设备型号 %q（请参考型号库 Slug）", row.ProfileRef)})
				continue
			}
		}

		var rackIDPtr *string
		face := row.MountFace
		if row.RackRef != "" {
			rk, rkOK := rackByRoomRef[roomID+"|"+strings.ToLower(row.RackRef)]
			if !rkOK {
				errs = append(errs, deviceImportRowError{Line: row.Line, Name: row.Name, Err: fmt.Sprintf("目标机房下未找到机柜 %q", row.RackRef)})
				continue
			}
			idCopy := rk.ID
			rackIDPtr = &idCopy
			if face == "" || face == "room" {
				face = "front"
			}
			if row.UPosition != nil {
				h := deviceUHeight(prof.USize)
				key := rk.ID + "|" + face
				if msg := checkRackUOverlap(occupied[key], *row.UPosition, h, rk.UHeight); msg != "" {
					errs = append(errs, deviceImportRowError{Line: row.Line, Name: row.Name, Err: msg})
					continue
				}
				occupied[key] = append(occupied[key], rackUSlot{
					start: *row.UPosition,
					end:   *row.UPosition + h - 1,
					name:  row.Name,
				})
			}
		} else if face == "" {
			face = "room"
		}

		validDevices = append(validDevices, struct {
			line int
			dev  domain.Device
		}{
			line: row.Line,
			dev: domain.Device{
				RoomID:       roomID,
				RackID:       rackIDPtr,
				UPosition:    row.UPosition,
				MountFace:    face,
				ProfileID:    prof.ID,
				Name:         row.Name,
				AssetTag:     row.AssetTag,
				SerialNumber: row.SerialNumber,
				MgmtIP:       row.MgmtIP,
				Status:       row.Status,
			},
		})
	}

	res := deviceImportResult{
		DryRun: dryRun,
		Total:  len(parsedRows) + len(parseErrs),
		Valid:  len(validDevices),
		Errors: errs,
	}

	if !dryRun {
		for _, item := range validDevices {
			d := item.dev
			if err := s.pg.CreateDevice(ctx, c.Username, &d); err != nil {
				res.Errors = append(res.Errors, deviceImportRowError{Line: item.line, Name: d.Name, Err: err.Error()})
				continue
			}
			res.Created++
		}
		if res.Created > 0 {
			s.invalidateOverviewCache()
			s.autoSyncWikiAsync(c, "devices_csv_imported")
		}
	}
	res.Failed = len(res.Errors)
	writeJSON(w, http.StatusOK, res)
}
