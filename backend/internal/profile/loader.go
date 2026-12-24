package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dcim/internal/domain"
	"gopkg.in/yaml.v3"
)

// CanonicalTrafficMetrics defines the single metric contract shared by Simulator and Telegraf.
const (
	MetricIfInOctetsTotal  = "dcim_if_in_octets_total"
	MetricIfOutOctetsTotal = "dcim_if_out_octets_total"
	MetricIfOperStatus     = "dcim_if_oper_status"
	MetricIfOpticalRxDbm   = "dcim_if_optical_rx_dbm"
	LabelDeviceID          = "device_id"
	LabelIfName            = "if_name"
)

// Registry holds all declarative device profiles loaded from catalog/profiles/*.yaml.
type Registry struct {
	bySlug map[string]domain.DeviceProfile
	list   []domain.DeviceProfile
}

// LoadDir parses and validates every YAML device profile in dir.
func LoadDir(dir string) (*Registry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read profiles dir %s: %w", dir, err)
	}
	reg := &Registry{bySlug: make(map[string]domain.DeviceProfile)}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		var p domain.DeviceProfile
		if err := yaml.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("parse %s: %w", entry.Name(), err)
		}
		if err := Validate(p); err != nil {
			return nil, fmt.Errorf("validate %s: %w", entry.Name(), err)
		}
		if p.Specs == nil {
			p.Specs = domain.JSONMap{}
		}
		if p.CollectTemplate == nil {
			p.CollectTemplate = domain.JSONMap{}
		}
		if p.CustomSchema == nil {
			p.CustomSchema = domain.JSONMap{}
		}
		if p.Source == "" {
			p.Source = "builtin"
		}
		if p.Airflow == "" {
			p.Airflow = DefaultAirflow(p.Category)
		}
		if p.FormFactor == "" {
			p.FormFactor = DefaultFormFactor(p.Category, p.USize)
		}
		if p.PowerInputs == 0 && !IsPassiveCategory(p.Category) {
			p.PowerInputs = DefaultPowerInputs(p.Category)
		}
		reg.bySlug[p.Slug] = p
		reg.list = append(reg.list, p)
	}
	sort.Slice(reg.list, func(i, j int) bool { return reg.list[i].Slug < reg.list[j].Slug })
	return reg, nil
}

func Validate(p domain.DeviceProfile) error {
	if strings.TrimSpace(p.Slug) == "" {
		return fmt.Errorf("missing slug")
	}
	if strings.TrimSpace(p.Category) == "" {
		return fmt.Errorf("missing category")
	}
	if strings.TrimSpace(p.Vendor) == "" {
		return fmt.Errorf("missing vendor")
	}
	if strings.TrimSpace(p.Model) == "" {
		return fmt.Errorf("missing model")
	}
	return nil
}

func (r *Registry) All() []domain.DeviceProfile {
	out := make([]domain.DeviceProfile, len(r.list))
	copy(out, r.list)
	return out
}

func (r *Registry) Get(slug string) (domain.DeviceProfile, bool) {
	p, ok := r.bySlug[slug]
	return p, ok
}

// Match implements 3-tier vendor compatibility fallback:
// Tier 1: exact model slug -> Tier 2: SNMP sysObjectID prefix -> Tier 3: standard RFC/Modbus fallback.
func (r *Registry) Match(slug, sysObjectID, category string) (domain.DeviceProfile, string, bool) {
	if slug != "" {
		if p, ok := r.bySlug[slug]; ok {
			return p, "tier1_exact_model", true
		}
	}
	if sysObjectID != "" {
		var best *domain.DeviceProfile
		bestLen := 0
		for i := range r.list {
			p := r.list[i]
			if prefix, ok := p.Specs["sys_object_id_prefix"].(string); ok && prefix != "" {
				if strings.HasPrefix(sysObjectID, prefix) && len(prefix) > bestLen {
					cp := p
					best = &cp
					bestLen = len(prefix)
				}
			}
		}
		if best != nil {
			return *best, "tier2_vendor_oid", true
		}
	}
	fallbackSlugs := map[string]string{
		"switch":         "generic-rfc-switch",
		"router":         "generic-rfc-switch",
		"firewall":       "generic-rfc-switch",
		"server":         "generic-redfish-server",
		"ups":            "generic-rfc1628-ups",
		"ups_battery":    "huawei-ebm72v-battery",
		"pdu":            "apc-ap8953-pdu",
		"temp_humi":      "generic-modbus-temp-humi",
		"water_leak":     "generic-modbus-water-leak",
		"io_module":      "generic-io-module",
		"access_control": "hikvision-ds-k2604t-access",
		"camera":         "hikvision-ds-2cd3t46-camera",
		"nvr":            "hikvision-ds-7732nxi-nvr",
		"ap":             "huawei-airengine-ap",
		"ac":             "huawei-ac6508-ac",
		"odf":            "generic-odf-48lc",
		"storage":        "synology-rs1221rp-nas",
		"patch_panel":    "generic-patch-panel-24-cat6a",
		"cable_manager":  "generic-cable-manager-1u",
		"blank_panel":    "generic-blank-panel-1u",
		"shelf":          "generic-rack-shelf-1u",
		"kvm":            "aten-cl1008m-kvm",
	}
	if fb, ok := fallbackSlugs[category]; ok {
		if p, exists := r.bySlug[fb]; exists {
			return p, "tier3_standard_fallback", true
		}
	}
	return domain.DeviceProfile{}, "", false
}

// CompileTelegrafConfig generates a profile-driven Telegraf TOML config targeting local vmagent
// (for disk-backed buffering) with per-device stable `device_id` tags and canonical metric names.
func CompileTelegrafConfig(roomCode, vmAgentURL string, devices []domain.Device, profiles map[string]domain.DeviceProfile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Auto-compiled by DCIM Control Plane for room %s\n", roomCode)
	b.WriteString("# Recommended edge pipeline: Telegraf -> local vmagent (-remoteWrite.tmpDataPath) -> center vmauth (TLS+Token)\n")
	b.WriteString("[agent]\n  interval = \"15s\"\n  round_interval = true\n  flush_interval = \"10s\"\n\n")
	fmt.Fprintf(&b, "[[outputs.http]]\n  url = %q\n  data_format = \"prometheus\"\n  content_encoding = \"gzip\"\n\n", vmAgentURL)

	for _, d := range devices {
		if d.MgmtIP == "" {
			continue
		}
		prof, ok := profiles[d.ProfileSlug]
		if !ok && d.Profile != nil {
			prof = *d.Profile
		}
		proto := "snmp"
		if p, ok := prof.CollectTemplate["primary_protocol"].(string); ok && p != "" {
			proto = p
		}

		switch proto {
		case "snmp":
			compileSNMPDevice(&b, d, prof)
		case "modbus_tcp", "modbus_rtu":
			compileModbusDevice(&b, d, prof)
		}
	}

	b.WriteString("[[inputs.snmp_trap]]\n  service_address = \"udp://:1162\"\n")
	return b.String()
}

func asMap(v any) map[string]any {
	switch m := v.(type) {
	case map[string]any:
		return m
	case domain.JSONMap:
		return map[string]any(m)
	}
	return nil
}

func compileSNMPDevice(b *strings.Builder, d domain.Device, prof domain.DeviceProfile) {
	snmpCfg := asMap(prof.CollectTemplate["snmp"])
	version := "2"
	if v, ok := snmpCfg["version_default"].(string); ok && strings.HasPrefix(v, "3") {
		version = "3"
	}
	fmt.Fprintf(b, "[[inputs.snmp]]\n  agents = [\"udp://%s:161\"]\n  version = %s\n  community = \"${SNMP_COMMUNITY_%s}\"\n  name = \"dcim\"\n",
		d.MgmtIP, version, sanitizeEnvSuffix(d.Name))
	fmt.Fprintf(b, "  [inputs.snmp.tags]\n    %s = %q\n", LabelDeviceID, d.ID)

	// Device-level scalar metrics from profile YAML
	if devMetrics := asMap(snmpCfg["device_metrics"]); len(devMetrics) > 0 {
		keys := make([]string, 0, len(devMetrics))
		for k := range devMetrics {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, metricName := range keys {
			if oid, ok := devMetrics[metricName].(string); ok && oid != "" {
				fmt.Fprintf(b, "  [[inputs.snmp.field]]\n    name = %q\n    oid = %q\n", metricName, oid)
			}
		}
	}

	// Standard 64-bit interface counter table matching canonical metric contract
	if d.Category == "switch" || d.Category == "router" || d.Category == "firewall" {
		b.WriteString("  [[inputs.snmp.table]]\n    name = \"dcim_if\"\n    oid = \"IF-MIB::ifXTable\"\n")
		fmt.Fprintf(b, "    [[inputs.snmp.table.field]]\n      name = %q\n      oid = \".1.3.6.1.2.1.31.1.1.1.1\"\n      is_tag = true\n", LabelIfName)
		fmt.Fprintf(b, "    [[inputs.snmp.table.field]]\n      name = %q\n      oid = \".1.3.6.1.2.1.31.1.1.1.6\"\n", MetricIfInOctetsTotal)
		fmt.Fprintf(b, "    [[inputs.snmp.table.field]]\n      name = %q\n      oid = \".1.3.6.1.2.1.31.1.1.1.10\"\n", MetricIfOutOctetsTotal)
		fmt.Fprintf(b, "    [[inputs.snmp.table.field]]\n      name = %q\n      oid = \".1.3.6.1.2.1.2.2.1.8\"\n", MetricIfOperStatus)

		if optTbl := asMap(snmpCfg["optical_table"]); len(optTbl) > 0 {
			if rxOID, ok := optTbl[MetricIfOpticalRxDbm].(string); ok && rxOID != "" {
				fmt.Fprintf(b, "    [[inputs.snmp.table.field]]\n      name = %q\n      oid = %q\n", MetricIfOpticalRxDbm, rxOID)
			}
		}
	}
	b.WriteString("\n")
}

func compileModbusDevice(b *strings.Builder, d domain.Device, prof domain.DeviceProfile) {
	slaveID := 1
	if v, ok := d.Attrs["modbus_slave_id"].(float64); ok && v > 0 {
		slaveID = int(v)
	}
	fmt.Fprintf(b, "[[inputs.modbus]]\n  name = \"dcim_env\"\n  slave_id = %d\n  timeout = \"2s\"\n  pause_between_requests = \"200ms\"\n  controller = \"tcp://%s:502\"\n",
		slaveID, d.MgmtIP)
	fmt.Fprintf(b, "  [inputs.modbus.tags]\n    %s = %q\n", LabelDeviceID, d.ID)

	modbusCfg := asMap(prof.CollectTemplate["modbus"])
	if regs, ok := modbusCfg["registers"].([]any); ok && len(regs) > 0 {
		b.WriteString("  holding_registers = [\n")
		for _, raw := range regs {
			rm := asMap(raw)
			mName, _ := rm["metric"].(string)
			dt, _ := rm["data_type"].(string)
			scale := 1.0
			if sc, ok := rm["scale"].(float64); ok {
				scale = sc
			}
			addr := 0
			if ad, ok := rm["address"].(int); ok {
				addr = ad
			} else if adf, ok := rm["address"].(float64); ok {
				addr = int(adf)
			}
			fmt.Fprintf(b, "    { name = %q, byte_order = \"AB\", data_type = %q, scale = %g, address = [%d] },\n",
				mName, strings.ToUpper(dt), scale, addr)
		}
		b.WriteString("  ]\n")
	}
	b.WriteString("\n")
}

func sanitizeEnvSuffix(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}
