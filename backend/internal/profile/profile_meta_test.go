package profile

import (
	"testing"

	"dcim/internal/domain"
)

func TestConvertNetBoxToProfile_AccuratePortGroupingAndWeight(t *testing.T) {
	raw := []byte(`
manufacturer: Huawei
model: S5735-L24T4X-A1
slug: huawei-s5735-l24t4x-a1
u_height: 1
is_full_depth: false
weight: 3.4
weight_unit: kg
airflow: front-to-rear
comments: Enterprise 24xGE + 4x10G SFP+ switch
power-ports:
  - name: PSU1
    maximum_draw: 45
  - name: PSU2
    maximum_draw: 45
interfaces:
  - name: GigabitEthernet0/0/1
    type: 1000base-t
  - name: GigabitEthernet0/0/2
    type: 1000base-t
  - name: GigabitEthernet0/0/3
    type: 1000base-t
  - name: GigabitEthernet0/0/4
    type: 1000base-t
  - name: XGigabitEthernet0/0/1
    type: 10gbase-x-sfpp
  - name: XGigabitEthernet0/0/2
    type: 10gbase-x-sfpp
  - name: MEth0/0/1
    type: 1000base-t
    mgmt_only: true
`)
	prof, yml, err := ConvertNetBoxToProfile(raw, "")
	if err != nil {
		t.Fatalf("ConvertNetBoxToProfile failed: %v", err)
	}
	if prof.Slug != "huawei-s5735-l24t4x-a1" {
		t.Fatalf("unexpected slug: %s", prof.Slug)
	}
	if prof.Category != "switch" {
		t.Fatalf("expected switch, got %s", prof.Category)
	}
	if prof.PowerInputs != 2 || prof.RatedPowerW != 45 || prof.WeightKG != 3.4 || prof.Airflow != "front_to_rear" {
		t.Fatalf("unexpected physical fields: power=%d rated=%d weight=%.2f airflow=%s", prof.PowerInputs, prof.RatedPowerW, prof.WeightKG, prof.Airflow)
	}
	if len(prof.PortLayout) != 3 {
		t.Fatalf("expected 3 port groups (GE/XGE/Mgmt), got %d: %+v", len(prof.PortLayout), prof.PortLayout)
	}
	if prof.PortLayout[0].Prefix != "GigabitEthernet0/0/" || prof.PortLayout[0].Count != 4 || prof.PortLayout[0].PortCategory != "ethernet" {
		t.Fatalf("unexpected group 0: %+v", prof.PortLayout[0])
	}
	if prof.PortLayout[1].Prefix != "XGigabitEthernet0/0/" || prof.PortLayout[1].Count != 2 || prof.PortLayout[1].PortCategory != "sfp_plus" || prof.PortLayout[1].SpeedMbps != 10000 {
		t.Fatalf("unexpected group 1: %+v", prof.PortLayout[1])
	}
	if prof.PortLayout[2].PortCategory != "mgmt" {
		t.Fatalf("expected mgmt port group, got %+v", prof.PortLayout[2])
	}
	if yml == "" {
		t.Fatal("expected non-empty YAML output")
	}

	// Round-trip ParseProfileYAML
	parsed, err := ParseProfileYAML([]byte(yml))
	if err != nil {
		t.Fatalf("round-trip ParseProfileYAML failed: %v", err)
	}
	if parsed.Slug != prof.Slug || len(parsed.PortLayout) != 3 {
		t.Fatalf("round-trip mismatch: %+v", parsed)
	}
}

func TestValidateAndNormalize_PassiveAndSecurityGuards(t *testing.T) {
	p := domain.DeviceProfile{
		Vendor:      "CommScope",
		Model:       "Cat6A 24P Patch Panel",
		Category:    "patch_panel",
		USize:       1,
		RatedPowerW: 50,
		PowerInputs: 2,
	}
	if err := ValidateAndNormalize(&p); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if p.RatedPowerW != 0 || p.PowerInputs != 0 || p.Airflow != "passive" {
		t.Fatalf("passive category must normalize to 0W/0PSU/passive: %+v", p)
	}

	xss := p
	xss.FrontImageURL = "javascript:alert(1)"
	if err := ValidateAndNormalize(&xss); err == nil {
		t.Fatal("expected XSS image URL to be rejected")
	}
}
