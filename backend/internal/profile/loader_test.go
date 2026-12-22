package profile

import (
	"path/filepath"
	"strings"
	"testing"

	"dcim/internal/domain"
)

func TestLoadDirAndThreeTierMatch(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "catalog", "profiles")
	reg, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if len(reg.All()) < 18 {
		t.Fatalf("expected >=18 profiles, got %d", len(reg.All()))
	}

	// Tier 1: exact model
	p, tier, ok := reg.Match("huawei-s5735-l48t4x-a1", "", "switch")
	if !ok || tier != "tier1_exact_model" || p.Vendor != "Huawei" {
		t.Fatalf("tier1 match failed: ok=%v tier=%s vendor=%s", ok, tier, p.Vendor)
	}

	// Tier 2: vendor OID prefix
	p, tier, ok = reg.Match("unknown-cisco-model", ".1.3.6.1.4.1.9.1.9999", "switch")
	if !ok || tier != "tier2_vendor_oid" || p.Vendor != "Cisco" {
		t.Fatalf("tier2 match failed: ok=%v tier=%s vendor=%s", ok, tier, p.Vendor)
	}

	// Tier 3: generic RFC switch & RFC1628 UPS & Redfish server fallbacks
	p, tier, ok = reg.Match("unknown-vendor-sw", ".1.3.6.1.4.1.99999.1", "switch")
	if !ok || tier != "tier3_standard_fallback" || p.Slug != "generic-rfc-switch" {
		t.Fatalf("tier3 switch match failed: ok=%v tier=%s slug=%s", ok, tier, p.Slug)
	}
	p, tier, ok = reg.Match("unknown-ups", "", "ups")
	if !ok || tier != "tier3_standard_fallback" || p.Slug != "generic-rfc1628-ups" {
		t.Fatalf("tier3 ups match failed: ok=%v tier=%s slug=%s", ok, tier, p.Slug)
	}
	p, tier, ok = reg.Match("unknown-srv", "", "server")
	if !ok || tier != "tier3_standard_fallback" || p.Slug != "generic-redfish-server" {
		t.Fatalf("tier3 server match failed: ok=%v tier=%s slug=%s", ok, tier, p.Slug)
	}
}

func TestCompileTelegrafConfigMatchesCanonicalContract(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "catalog", "profiles")
	reg, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	profMap := make(map[string]domain.DeviceProfile)
	for _, p := range reg.All() {
		profMap[p.Slug] = p
	}

	cfg := CompileTelegrafConfig("BJ-A-3F", "http://127.0.0.1:8429/api/v1/import/prometheus", []domain.Device{
		{ID: "dev-uuid-1", Name: "BJ-A3F-SW01", Category: "switch", ProfileSlug: "huawei-s5735-l48t4x-a1", MgmtIP: "10.10.3.1"},
		{ID: "dev-uuid-2", Name: "BJ-A3F-TH01", Category: "temp_humi", ProfileSlug: "generic-modbus-temp-humi", MgmtIP: "10.10.3.221", Attrs: domain.JSONMap{"modbus_slave_id": float64(2)}},
	}, profMap)

	requiredTokens := []string{
		`device_id = "dev-uuid-1"`,
		`name = "if_name"`,
		`name = "dcim_if_in_octets_total"`,
		`name = "dcim_if_out_octets_total"`,
		`name = "dcim_if_optical_rx_dbm"`,
		`name = "dcim_dev_cpu_pct"`,
		`pause_between_requests = "200ms"`,
		`slave_id = 2`,
		`name = "dcim_env_temp_c"`,
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(cfg, tok) {
			t.Fatalf("compiled Telegraf config missing %q:\n%s", tok, cfg)
		}
	}
}
