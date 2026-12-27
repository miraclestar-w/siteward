package profile

import (
	"path/filepath"
	"strings"
	"testing"

	"dcim/internal/domain"
	"gopkg.in/yaml.v3"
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
		`name = "in_octets_total"`,
		`name = "out_octets_total"`,
		`name = "optical_rx_dbm"`,
		`name = "dev_cpu_pct"`,
		`pause_between_requests = "200ms"`,
		`slave_id = 2`,
		`name = "env_temp_c"`,
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(cfg, tok) {
			t.Fatalf("compiled Telegraf config missing %q:\n%s", tok, cfg)
		}
	}
	_, modbus, hasModbus := strings.Cut(cfg, "[[inputs.modbus]]\n")
	fields, tags, hasTags := strings.Cut(modbus, "[inputs.modbus.tags]\n")
	if !hasModbus || !hasTags || !strings.Contains(fields, "holding_registers = [") || !strings.Contains(tags, `device_id = "dev-uuid-2"`) {
		t.Fatal("Modbus registers must be defined in the plugin table, before its tags subtable")
	}
}

func TestConvertNetBoxDeviceTypeYAML(t *testing.T) {
	nbSample := `
manufacturer: Juniper
model: EX4300-48T
slug: juniper-ex4300-48t
u_height: 1
is_full_depth: true
interfaces:
  - name: ge-0/0/0
    type: 1000base-t
  - name: ge-0/0/1
    type: 1000base-t
power-ports:
  - name: PSU0
    maximum_draw: 350
`
	slug, outYAML, err := ConvertNetBoxDeviceTypeYAML([]byte(nbSample), "")
	if err != nil || slug != "juniper-ex4300-48t" {
		t.Fatalf("ConvertNetBoxDeviceTypeYAML failed: err=%v slug=%s", err, slug)
	}
	var parsed domain.DeviceProfile
	if err := yaml.Unmarshal([]byte(outYAML), &parsed); err != nil {
		t.Fatalf("converted YAML unmarshal failed: %v\n%s", err, outYAML)
	}
	if err := Validate(parsed); err != nil || parsed.Vendor != "Juniper" || parsed.RatedPowerW != 350 {
		t.Fatalf("unexpected converted profile: err=%v profile=%+v", err, parsed)
	}
}
