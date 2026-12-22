package store

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type ExcelSheetSpec struct {
	Name    string
	Headers []string
	Rows    [][]any
}

// RenderExcelWorkbook builds a styled multi-sheet .xlsx workbook (frozen header, autofilter, readable widths)
// using embedded github.com/xuri/excelize/v2 without any external dependencies.
func RenderExcelWorkbook(sheets []ExcelSheetSpec) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF", Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#1E293B"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", Horizontal: "left"},
	})
	zebraStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: false},
	})

	for idx, sh := range sheets {
		sheetName := sh.Name
		if idx == 0 {
			_ = f.SetSheetName("Sheet1", sheetName)
		} else {
			_, _ = f.NewSheet(sheetName)
		}

		// Header row
		for colIdx, h := range sh.Headers {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
			_ = f.SetCellValue(sheetName, cell, h)
			_ = f.SetCellStyle(sheetName, cell, cell, headerStyle)
		}
		_ = f.SetRowHeight(sheetName, 1, 24)

		colWidths := make([]int, len(sh.Headers))
		for c, h := range sh.Headers {
			colWidths[c] = len([]rune(h)) + 4
		}

		for rIdx, row := range sh.Rows {
			rowNum := rIdx + 2
			for colIdx, val := range row {
				if colIdx >= len(sh.Headers) {
					break
				}
				cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowNum)
				_ = f.SetCellValue(sheetName, cell, val)
				if rIdx%2 == 1 {
					_ = f.SetCellStyle(sheetName, cell, cell, zebraStyle)
				}
				textLen := len([]rune(fmt.Sprintf("%v", val))) + 2
				if textLen > colWidths[colIdx] && textLen <= 46 {
					colWidths[colIdx] = textLen
				}
			}
		}

		for c, w := range colWidths {
			colName, _ := excelize.ColumnNumberToName(c + 1)
			if w < 12 {
				w = 12
			}
			_ = f.SetColWidth(sheetName, colName, colName, float64(w))
		}
		_ = f.SetPanes(sheetName, &excelize.Panes{
			Freeze:      true,
			Split:       false,
			XSplit:      0,
			YSplit:      1,
			TopLeftCell: "A2",
			ActivePane:  "bottomLeft",
		})
		if len(sh.Headers) > 0 {
			lastCol, _ := excelize.CoordinatesToCellName(len(sh.Headers), len(sh.Rows)+1)
			_ = f.AutoFilter(sheetName, "A1:"+lastCol, nil)
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseCircuitsExcel extracts rows from the first (or "专线台账") worksheet of an .xlsx file.
func ParseCircuitsExcel(rawXLSX []byte) ([]CircuitImportRow, []string) {
	f, err := excelize.OpenReader(bytes.NewReader(rawXLSX))
	if err != nil {
		return nil, []string{"Excel (.xlsx) 解析失败: " + err.Error()}
	}
	defer func() { _ = f.Close() }()

	sheetName := ""
	for _, name := range f.GetSheetList() {
		if strings.Contains(name, "专线") || strings.EqualFold(name, "circuits") {
			sheetName = name
			break
		}
	}
	if sheetName == "" {
		sheetName = f.GetSheetName(0)
	}
	if sheetName == "" {
		return nil, []string{"Excel 文件不包含有效工作表"}
	}
	records, err := f.GetRows(sheetName)
	if err != nil {
		return nil, []string{"读取工作表失败: " + err.Error()}
	}
	return ParseCircuitRecords(records)
}

func (s *PGStore) ImportCircuitsExcel(ctx context.Context, rawXLSX []byte) (int, []string, error) {
	parsed, errs := ParseCircuitsExcel(rawXLSX)
	return s.ImportCircuitRows(ctx, parsed, errs)
}

// BuildFullExcelWorkbook queries live governance & DCIM operational tables into a 6-sheet Excel report.
func (s *PGStore) BuildFullExcelWorkbook(ctx context.Context) ([]byte, error) {
	sheets := make([]ExcelSheetSpec, 0, 6)

	// 1. 职场总览
	roomRows := [][]any{}
	if rows, err := s.Pool.Query(ctx, `
		SELECT l.code, l.name,
			COUNT(DISTINCT r.id) AS rack_cnt,
			COUNT(DISTINCT d.id) AS dev_cnt,
			COUNT(DISTINCT c.id) AS circuit_cnt,
			l.is_recently_renovated,
			COALESCE(TO_CHAR(l.renovation_date, 'YYYY-MM-DD'), '-')
		FROM locations l
		LEFT JOIN racks r ON r.room_id = l.id
		LEFT JOIN devices d ON d.room_id = l.id
		LEFT JOIN circuits c ON c.location_id = l.id
		WHERE l.type = 'room'
		GROUP BY l.id, l.code, l.name, l.is_recently_renovated, l.renovation_date
		ORDER BY l.code`); err == nil {
		for rows.Next() {
			var code, name, renoDate string
			var rk, dv, cc int
			var reno bool
			if rows.Scan(&code, &name, &rk, &dv, &cc, &reno, &renoDate) == nil {
				renoTxt := "否"
				if reno {
					renoTxt = "是 (" + renoDate + ")"
				}
				roomRows = append(roomRows, []any{code, name, rk, dv, cc, renoTxt})
			}
		}
		rows.Close()
	}
	sheets = append(sheets, ExcelSheetSpec{
		Name:    "职场总览",
		Headers: []string{"职场编码", "职场名称", "机柜数", "设备数", "专线条数", "近期改造"},
		Rows:    roomRows,
	})

	// 2. 机柜设备
	devRows := [][]any{}
	if rows, err := s.Pool.Query(ctx, `
		SELECT l.code, COALESCE(r.code, '桌面/空间'), d.name, COALESCE(dp.vendor,'-'), COALESCE(dp.model,'-'),
			d.mgmt_ip, d.asset_tag, d.u_position, d.status
		FROM devices d
		JOIN locations l ON l.id = d.room_id
		LEFT JOIN racks r ON r.id = d.rack_id
		LEFT JOIN device_profiles dp ON dp.id = d.profile_id
		ORDER BY l.code, r.code NULLS LAST, d.u_position DESC`); err == nil {
		for rows.Next() {
			var lc, rc, dn, vn, md, ip, tag, st string
			var upos int
			if rows.Scan(&lc, &rc, &dn, &vn, &md, &ip, &tag, &upos, &st) == nil {
				devRows = append(devRows, []any{lc, rc, dn, vn, md, ip, tag, upos, st})
			}
		}
		rows.Close()
	}
	sheets = append(sheets, ExcelSheetSpec{
		Name:    "机柜设备",
		Headers: []string{"职场编码", "机柜", "设备名称", "厂商", "型号", "管理IP", "资产标签", "U位", "状态"},
		Rows:    devRows,
	})

	// 3. 专线台账 (Headers intentionally match import order so exported sheet can be edited & re-imported!)
	circuitRows := [][]any{}
	if rows, err := s.Pool.Query(ctx, `
		SELECT l.code, c.carrier, c.circuit_code, c.role, c.bandwidth_mbps, c.status, COALESCE(c.last_failover_sec, 0)
		FROM circuits c
		JOIN locations l ON l.id = c.location_id
		ORDER BY l.code, c.circuit_code`); err == nil {
		for rows.Next() {
			var lc, car, cc, role, st string
			var bw int
			var fo float64
			if rows.Scan(&lc, &car, &cc, &role, &bw, &st, &fo) == nil {
				circuitRows = append(circuitRows, []any{lc, car, cc, role, bw, st, fo})
			}
		}
		rows.Close()
	}
	sheets = append(sheets, ExcelSheetSpec{
		Name:    "专线台账",
		Headers: []string{"location_code", "carrier", "circuit_code", "role", "bandwidth_mbps", "status", "last_failover_sec"},
		Rows:    circuitRows,
	})

	// 4. 整改流水
	rectRows := [][]any{}
	if rows, err := s.Pool.Query(ctx, `
		SELECT rc.code, l.code, rc.title, rc.risk_level, rc.status, rc.owner_name,
			COALESCE(v.name, '-'), COALESCE(TO_CHAR(rc.due_date, 'YYYY-MM-DD'), '-')
		FROM rectifications rc
		JOIN locations l ON l.id = rc.location_id
		LEFT JOIN vendors v ON v.id = rc.vendor_id
		ORDER BY rc.created_at DESC`); err == nil {
		for rows.Next() {
			var code, lc, title, risk, st, owner, vn, due string
			if rows.Scan(&code, &lc, &title, &risk, &st, &owner, &vn, &due) == nil {
				rectRows = append(rectRows, []any{code, lc, title, risk, st, owner, vn, due})
			}
		}
		rows.Close()
	}
	sheets = append(sheets, ExcelSheetSpec{
		Name:    "整改流水",
		Headers: []string{"整改单号", "职场编码", "问题标题", "风险等级", "状态", "责任人", "关联供应商", "整改期限"},
		Rows:    rectRows,
	})

	// 5. 故障复盘
	incRows := [][]any{}
	if rows, err := s.Pool.Query(ctx, `
		SELECT i.code, l.code, i.title, i.severity, i.category, i.carrier, i.device_model,
			i.affected_workstations, i.downtime_minutes, TO_CHAR(i.started_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI')
		FROM incidents i
		JOIN locations l ON l.id = i.location_id
		ORDER BY i.started_at DESC`); err == nil {
		for rows.Next() {
			var code, lc, title, sev, cat, car, md, st string
			var ws, dm int
			if rows.Scan(&code, &lc, &title, &sev, &cat, &car, &md, &ws, &dm, &st) == nil {
				incRows = append(incRows, []any{code, lc, title, sev, cat, car, md, ws, dm, st})
			}
		}
		rows.Close()
	}
	sheets = append(sheets, ExcelSheetSpec{
		Name:    "故障复盘",
		Headers: []string{"故障编号", "职场编码", "故障标题", "级别", "分类", "运营商", "设备型号", "影响工位", "中断分钟", "发生时间"},
		Rows:    incRows,
	})

	// 6. QA库
	qaRows := [][]any{}
	if rows, err := s.Pool.Query(ctx, `
		SELECT code, category, question, device_model, carrier, updated_at
		FROM knowledge_qa
		ORDER BY code`); err == nil {
		for rows.Next() {
			var code, cat, q, md, car string
			var upd time.Time
			if rows.Scan(&code, &cat, &q, &md, &car, &upd) == nil {
				qaRows = append(qaRows, []any{code, cat, q, md, car, upd.In(ShanghaiLoc).Format("2006-01-02 15:04")})
			}
		}
		rows.Close()
	}
	sheets = append(sheets, ExcelSheetSpec{
		Name:    "QA库",
		Headers: []string{"QA编号", "分类", "问题", "涉及型号", "运营商", "更新时间"},
		Rows:    qaRows,
	})

	return RenderExcelWorkbook(sheets)
}
