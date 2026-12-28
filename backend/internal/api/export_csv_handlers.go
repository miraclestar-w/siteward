package api

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"dcim/internal/domain"
)

// sanitizeCSVCell neutralizes spreadsheet formula injection (=, +, -, @, tab, CR) on exported CSV cells.
func sanitizeCSVCell(s string) string { return domain.SanitizeCSVCell(s) }

// writeCSVDownload streams a UTF-8 BOM Excel-safe CSV attachment with every cell sanitized.
func writeCSVDownload(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Microsoft Excel CJK compatibility
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = sanitizeCSVCell(cell)
		}
		_ = cw.Write(safe)
	}
	cw.Flush()
}

func (s *Server) registerExportCSVRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	s.mux.HandleFunc("GET /api/v1/governance/rectifications/export.csv", anyAuth(s.handleExportRectificationsCSV))
	s.mux.HandleFunc("GET /api/v1/governance/circuits/export.csv", anyAuth(s.handleExportCircuitsCSV))
	s.mux.HandleFunc("GET /api/v1/devices/export.csv", anyAuth(s.handleExportDevicesCSV))
}

func (s *Server) handleExportRectificationsCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	vendorFilter := r.URL.Query().Get("vendor_id")
	scope := s.resolveGovernanceScope(ctx, c)
	var items []domain.Rectification
	var err error
	if c.Role == "vendor" {
		if c.VendorID != "" {
			items, err = s.pg.ListRectifications(ctx, r.URL.Query().Get("status"), r.URL.Query().Get("location_id"), c.VendorID, scope)
		}
	} else {
		items, err = s.pg.ListRectifications(ctx, r.URL.Query().Get("status"), r.URL.Query().Get("location_id"), vendorFilter, scope)
	}
	if err != nil {
		writeInternalError(w, "rectifications.export_csv", err)
		return
	}
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		overdue := "否"
		if it.IsOverdue {
			overdue = "是"
		}
		escalated := "否"
		if it.EscalatedToHQ {
			escalated = "是"
		}
		rows = append(rows, []string{
			it.Code,
			it.LocationName,
			it.DeviceName,
			it.Title,
			it.RiskLevel,
			it.Status,
			it.OwnerName,
			it.VendorName,
			it.DueDate,
			overdue,
			escalated,
			it.VerifyCriteria,
			it.FixNotes,
			it.VerifyNotes,
			it.CreatedAt.Format(time.RFC3339),
		})
	}
	fn := "siteward-rectifications-" + time.Now().Format("20060102-1504") + ".csv"
	writeCSVDownload(w, fn, []string{
		"工单编号", "机房/职场", "关联设备", "整改标题", "风险等级", "状态",
		"责任人", "服务商", "截止日期", "是否逾期", "是否升级总部",
		"验收标准", "整改说明", "复核意见", "创建时间",
	}, rows)
}

func (s *Server) handleExportCircuitsCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	locID := r.URL.Query().Get("location_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if locID != "" && scope.Restricted && !scope.AllowsLocation(locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权导出非管辖职场专线"})
		return
	}
	items, err := s.ledger.ListCircuits(ctx, locID, scope)
	if err != nil {
		writeInternalError(w, "circuits.export_csv", err)
		return
	}
	writeCircuitCSV(w, items)
}

func writeCircuitCSV(w http.ResponseWriter, items []domain.Circuit) {
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		expire := ""
		if it.ContractExpire != nil {
			expire = *it.ContractExpire
		}
		failover := ""
		if it.LastFailoverSec != nil {
			failover = strconv.FormatFloat(*it.LastFailoverSec, 'f', -1, 64)
		}
		tested, imported := it.FailoverTimeCells()
		rows = append(rows, []string{
			it.LocationCode,
			it.Carrier,
			it.CircuitCode,
			it.Role,
			strconv.Itoa(it.BandwidthMbps),
			it.Status,
			failover,
			tested,
			imported,
			it.LocationName,
			it.GatewayDeviceName,
			it.GatewayInterface,
			it.VendorName,
			expire,
		})
	}
	fn := "siteward-circuits-" + time.Now().Format("20060102-1504") + ".csv"
	writeCSVDownload(w, fn, []string{
		"职场编码", "运营商", "电路编号", "线路角色", "带宽(Mbps)", "状态",
		"最近切换耗时(s)", "切换测试时间", "切换记录导入时间", "机房/职场",
		"接入网关", "接入端口", "维保服务商", "合同到期日",
	}, rows)
}

func (s *Server) handleExportDevicesCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomID := r.URL.Query().Get("room_id")
	rackID := r.URL.Query().Get("rack_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted && roomID != "" && !allowed[roomID] {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权导出该机房设备"})
		return
	}
	devs, err := s.pg.ListDevices(ctx, roomID, rackID)
	if err != nil {
		writeInternalError(w, "devices.export_csv", err)
		return
	}
	rows := make([][]string, 0, len(devs))
	for _, d := range devs {
		if restricted && !allowed[d.RoomID] {
			continue
		}
		rack := ""
		if d.RackID != nil {
			rack = *d.RackID
		}
		uPos := ""
		if d.UPosition != nil {
			uPos = strconv.Itoa(*d.UPosition)
		}
		rows = append(rows, []string{
			d.Name,
			d.AssetTag,
			d.SerialNumber,
			d.Category,
			d.Vendor,
			d.Model,
			d.MgmtIP,
			d.Status,
			d.RoomID,
			rack,
			uPos,
			strconv.Itoa(d.RatedPowerW),
			d.UpdatedAt.Format(time.RFC3339),
		})
	}
	fn := "siteward-devices-" + time.Now().Format("20060102-1504") + ".csv"
	writeCSVDownload(w, fn, []string{
		"设备名称", "资产编号", "序列号", "设备类型", "厂商", "型号",
		"管理IP", "状态", "所属机房ID", "所属机柜ID", "U位", "额定功率(W)", "更新时间",
	}, rows)
}
