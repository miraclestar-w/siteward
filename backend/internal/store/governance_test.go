package store

import (
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
)

func TestCalculateWorkplaceRiskScore(t *testing.T) {
	// Healthy site: 0 overdue, 0 high, 0 incidents, inspected 10d ago, dual circuits
	score, tier, _ := CalculateWorkplaceRiskScore(0, 0, 0, 10, true)
	if score != 0 || tier != "low" {
		t.Fatalf("expected healthy score=0 low, got %d %s", score, tier)
	}

	// Single-line site + 1 overdue critical rectification -> critical must-inspect
	score, tier, rec := CalculateWorkplaceRiskScore(1, 1, 2, 45, false)
	if tier != "critical" || score < 70 || !strings.Contains(rec, "必检") {
		t.Fatalf("expected critical risk score >=70, got score=%d tier=%s rec=%s", score, tier, rec)
	}
}

func TestRunAccessAudit(t *testing.T) {
	badges := []string{
		"张三, 研发部",
		"李四, 运维部",
		"王五, 外包测试",
	}
	departed := []string{"李四", "赵六"}
	res := RunAccessAudit(badges, departed)
	if res.TotalBadgeHolders != 3 || res.TotalDeparted != 2 || res.ViolationCount != 1 {
		t.Fatalf("unexpected access audit result: %+v", res)
	}
	if res.Violations[0].BadgeHolder != "李四" {
		t.Fatalf("expected 李四 violation, got %+v", res.Violations[0])
	}
}

func TestRenderMonthlyReportMarkdown(t *testing.T) {
	md := RenderMonthlyReportMarkdown(&domain.MonthlyReport{
		Month:              "2026-12",
		GeneratedAt:        time.Now(),
		RollingCoveragePct: 75.0,
		OverdueRectifications: []domain.Rectification{
			{Code: "REC-001", LocationName: "上海2F", RiskLevel: "critical", Title: "UPS电池更换", OwnerName: "王工", DueDate: "2026-12-18"},
		},
		HQEscalations: []string{"[REC-001] 需本部审批电池预算"},
	})
	for _, want := range []string{"2026-12", "75.0%", "REC-001", "需本部审批电池预算"} {
		if !strings.Contains(md, want) {
			t.Fatalf("report markdown missing %q:\n%s", want, md)
		}
	}

	htmlDoc := RenderMonthlyReportPrintHTML(&domain.MonthlyReport{
		Month:              "2026-12",
		ScopeKey:           "global",
		GeneratedAt:        time.Now(),
		RollingCoveragePct: 88.5,
		OverdueRectifications: []domain.Rectification{
			{Code: "REC-001", LocationName: "上海2F", RiskLevel: "critical", Title: "<script>UPS</script>", OwnerName: "王工", DueDate: "2026-12-18"},
		},
		HQEscalations: []string{"[REC-001] 需本部审批电池预算"},
	}, true)
	for _, want := range []string{"@page", "2026-12", "88.5%", "&lt;script&gt;UPS&lt;/script&gt;", "window.print()"} {
		if !strings.Contains(htmlDoc, want) {
			t.Fatalf("print HTML missing %q", want)
		}
	}
	if strings.Contains(htmlDoc, "<script>UPS</script>") {
		t.Fatalf("print HTML failed to escape untrusted text")
	}
}

func TestParseCircuitsCSV(t *testing.T) {
	csvInput := `location_code,carrier,circuit_code,role,bandwidth_mbps,status,last_failover_sec
BJ-A-MDF,中国电信,BJA-CT-901,primary,1000,active,1.8
SH-MDF,中国联通,SH-CU-202,backup,500,degraded,
bad_line`
	rows, errs := ParseCircuitsCSV(csvInput)
	if len(rows) != 2 || len(errs) != 1 {
		t.Fatalf("expected 2 parsed rows + 1 warning, got rows=%d errs=%v", len(rows), errs)
	}
	if rows[0].LastFailoverSec == nil || *rows[0].LastFailoverSec != 1.8 || rows[1].Status != "degraded" {
		t.Fatalf("unexpected parsed rows: %+v", rows)
	}
}

func TestShanghaiBoundsAndBillingAndPowerAudit(t *testing.T) {
	start, end := ShanghaiDayBounds("2026-12-22")
	if start.Hour() != 0 || end.Sub(start) != 24*time.Hour {
		t.Fatalf("invalid Shanghai day bounds: %v ~ %v", start, end)
	}
	ms, me, label := ShanghaiMonthBounds("2026-12")
	if label != "2026-12" || me.Sub(ms) != 31*24*time.Hour {
		t.Fatalf("invalid Shanghai month bounds: %v ~ %v (%s)", ms, me, label)
	}

	raw, p95 := Calculate95thPeak([]float64{1000, 900, 500, 480, 470, 460, 450, 440, 430, 420, 410, 400, 390, 380, 370, 360, 350, 340, 330, 320})
	if raw != 1000 || p95 != 900 {
		t.Fatalf("expected raw=1000 p95=900 (drop top 1 of 20), got raw=%.1f p95=%.1f", raw, p95)
	}

	if EvaluateISPAnomaly(15, 2, 0) || !EvaluateISPAnomaly(105, 2, 0) || !EvaluateISPAnomaly(15, 25, 0) || !EvaluateISPAnomaly(15, 2, 1) {
		t.Fatalf("unexpected ISP anomaly evaluation")
	}

	upsA := "ups-a"
	findings := DetectPseudoRedundantPower([]domain.PowerFeed{
		{DeviceID: "d1", DeviceName: "SW1", FeedSlot: "A", UpstreamUPSID: &upsA, UpstreamUPS: "UPS-A"},
		{DeviceID: "d1", DeviceName: "SW1", FeedSlot: "B", UpstreamUPSID: &upsA, UpstreamUPS: "UPS-A"},
	}, map[string]string{"d1": "BJ-A"})
	if len(findings) != 1 || findings[0].Status != "pseudo_redundant" {
		t.Fatalf("expected pseudo_redundant finding, got %+v", findings)
	}

	payload := string(BuildDingTalkMarkdownPayload("测试标题", "正文", []string{"13800001111"}))
	if !strings.Contains(payload, "@13800001111") || !strings.Contains(payload, "atMobiles") {
		t.Fatalf("unexpected dingtalk payload: %s", payload)
	}
}

func TestParsePatchPortsCSV(t *testing.T) {
	csvInput := `device_name,port_name,face,peer_port_label,cable_label
# comment row
BJ-A3F-ODF01,LC-01,front,BJ-A3F-SW01/10GE1/0/1,FBR-001
BJ-A3F-ODF01,LC-02,后,中国电信主干光缆12芯,FBR-002
BJ-A3F-ODF01,LC-03,invalid_face,peer,
incomplete_line`
	rows, warns := ParsePatchPortsCSV(csvInput)
	if len(rows) != 2 || len(warns) != 2 {
		t.Fatalf("expected 2 parsed rows + 2 warnings, got rows=%d warns=%v", len(rows), warns)
	}
	if rows[0].Face != "front" || rows[0].CableLabel != "FBR-001" {
		t.Fatalf("unexpected first parsed patch row: %+v", rows[0])
	}
	if rows[1].Face != "rear" || rows[1].PeerPortLabel != "中国电信主干光缆12芯" {
		t.Fatalf("unexpected second parsed patch row: %+v", rows[1])
	}
}

func TestGovernanceV2RiskWeightsAccessAuditAndConfigMasking(t *testing.T) {
	// 1. Renovated site risk score with configurable weights
	w := DefaultRiskWeights()
	score, tier, rec := CalculateWorkplaceRiskScoreWithWeights(0, 0, 0, 10, true, true, w)
	if score < w.Renovated || tier != "high" || !strings.Contains(rec, "验收") {
		t.Fatalf("expected renovated site high tier acceptance, got score=%d tier=%s rec=%s", score, tier, rec)
	}

	// 2. Access control audit by Employee ID + name
	res := RunAccessAudit(
		[]string{"张三, 研发部, EMP101", "李四, 运维部, EMP102"},
		[]string{"EMP102 李四"},
	)
	if res.ViolationCount != 1 || !strings.Contains(res.Violations[0].BadgeHolder, "EMP102") {
		t.Fatalf("expected EMP102 violation matched, got %+v", res)
	}

	// 3. Config secret redaction before storing pushed snapshots
	rawCfg := "snmp-agent community read cipher MySecretRO\nlocal-user admin password cipher AdminPwd123\npre-shared-key simple VpnKey99"
	masked := MaskConfigSecrets(rawCfg)
	for _, secret := range []string{"MySecretRO", "AdminPwd123", "VpnKey99"} {
		if strings.Contains(masked, secret) {
			t.Fatalf("expected secret %q redacted in:\n%s", secret, masked)
		}
	}
}
