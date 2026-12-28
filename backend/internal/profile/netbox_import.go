package profile

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"dcim/internal/domain"
	"gopkg.in/yaml.v3"
)

// NetBoxDeviceType mirrors the subset of netbox-community/devicetype-library YAML fields
// needed to accurately generate a SiteWard declarative catalog profile.
type NetBoxDeviceType struct {
	Manufacturer string  `yaml:"manufacturer"`
	Model        string  `yaml:"model"`
	Slug         string  `yaml:"slug"`
	UHeight      float64 `yaml:"u_height"`
	IsFullDepth  *bool   `yaml:"is_full_depth"`
	Weight       float64 `yaml:"weight"`
	WeightUnit   string  `yaml:"weight_unit"`
	Airflow      string  `yaml:"airflow"`
	Comments     string  `yaml:"comments"`
	Interfaces   []struct {
		Name     string `yaml:"name"`
		Type     string `yaml:"type"`
		MgmtOnly bool   `yaml:"mgmt_only"`
	} `yaml:"interfaces"`
	ConsolePorts []struct {
		Name string `yaml:"name"`
		Type string `yaml:"type"`
	} `yaml:"console-ports"`
	PowerPorts []struct {
		Name    string `yaml:"name"`
		MaxDraw int    `yaml:"maximum_draw"`
	} `yaml:"power-ports"`
	FrontPorts []struct {
		Name string `yaml:"name"`
		Type string `yaml:"type"`
	} `yaml:"front-ports"`
}

var trailingDigitsRe = regexp.MustCompile(`^(.*?)(\d+)$`)

// ConvertNetBoxToProfile parses a NetBox devicetype-library YAML into a structured DeviceProfile + canonical YAML.
func ConvertNetBoxToProfile(raw []byte, category string) (domain.DeviceProfile, string, error) {
	var nb NetBoxDeviceType
	if err := yaml.Unmarshal(raw, &nb); err != nil {
		return domain.DeviceProfile{}, "", fmt.Errorf("parse netbox yaml: %w", err)
	}
	if strings.TrimSpace(nb.Model) == "" || strings.TrimSpace(nb.Manufacturer) == "" {
		return domain.DeviceProfile{}, "", fmt.Errorf("netbox yaml requires manufacturer and model")
	}

	slug := NormalizeSlug(nb.Slug)
	if slug == "" {
		slug = BuildSlug(nb.Manufacturer, nb.Model)
	}
	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		cat = inferCategoryFromNetBox(nb.Model, len(nb.Interfaces), len(nb.FrontPorts))
	}
	uSize := nb.UHeight
	if uSize < 0 {
		uSize = 0
	}
	fullDepth := false
	if nb.IsFullDepth != nil {
		fullDepth = *nb.IsFullDepth
	} else if cat == "server" || cat == "storage" || cat == "ups" {
		fullDepth = true
	}

	ratedW := 0
	for _, pp := range nb.PowerPorts {
		if pp.MaxDraw > ratedW {
			ratedW = pp.MaxDraw
		}
	}
	if ratedW == 0 && !IsPassiveCategory(cat) {
		switch cat {
		case "switch":
			ratedW = 120
		case "router", "firewall":
			ratedW = 150
		case "server", "storage":
			ratedW = 650
		case "ups":
			ratedW = 9000
		}
	}

	powerInputs := len(nb.PowerPorts)
	if powerInputs == 0 {
		powerInputs = DefaultPowerInputs(cat)
	}
	if powerInputs > 8 {
		powerInputs = 8
	}

	weightKG := convertWeightToKG(nb.Weight, nb.WeightUnit)
	airflow := mapNetBoxAirflow(nb.Airflow, cat)
	portLayout := buildNetBoxPortLayout(nb)

	fallback := "generic-rfc-switch"
	proto := "snmp"
	switch cat {
	case "ups":
		fallback = "generic-rfc1628-ups"
	case "server", "storage":
		fallback = "generic-redfish-server"
		proto = "redfish"
	}

	specs := domain.JSONMap{
		"imported_from":      "netbox-community/devicetype-library",
		"netbox_library_ref": fmt.Sprintf("%s/%s.yaml", strings.TrimSpace(nb.Manufacturer), slug),
		"interface_count":    len(nb.Interfaces),
	}
	if len(nb.ConsolePorts) > 0 {
		specs["console_ports"] = len(nb.ConsolePorts)
	}
	if len(nb.FrontPorts) > 0 {
		specs["front_ports"] = len(nb.FrontPorts)
	}
	if strings.TrimSpace(nb.Comments) != "" {
		safeNote := strings.ReplaceAll(strings.TrimSpace(nb.Comments), "\n", " ")
		if len(safeNote) > 200 {
			safeNote = safeNote[:200]
		}
		specs["notes"] = safeNote
	}

	formFactor := DefaultFormFactor(cat, uSize)
	lowModel := strings.ToLower(nb.Model + " " + nb.Comments)
	if uSize == 0 {
		if strings.Contains(lowModel, "tower") || strings.Contains(lowModel, "塔式") {
			formFactor = "tower"
		} else if strings.Contains(lowModel, "cabinet") || strings.Contains(lowModel, "floor") || strings.Contains(lowModel, "电池柜") {
			formFactor = "floor_cabinet"
		}
	}

	prof := domain.DeviceProfile{
		Slug:          slug,
		Category:      cat,
		Vendor:        strings.TrimSpace(nb.Manufacturer),
		Model:         strings.TrimSpace(nb.Model),
		USize:         uSize,
		FormFactor:    formFactor,
		IsFullDepth:   fullDepth,
		RatedPowerW:   ratedW,
		WeightKG:      weightKG,
		Airflow:       airflow,
		PowerInputs:   powerInputs,
		Specs:         specs,
		FrontImageURL: "", // Dynamic parametric SVG faceplate renders exact port groups cleanly
		RearImageURL:  "",
		PortLayout:    portLayout,
		CollectTemplate: domain.JSONMap{
			"primary_protocol":  proto,
			"fallback_profile":  fallback,
			"poll_interval_sec": 15,
		},
		CustomSchema: domain.JSONMap{},
		Source:       "netbox",
	}
	if err := ValidateAndNormalize(&prof); err != nil {
		return domain.DeviceProfile{}, "", err
	}
	outYAML, err := MarshalProfileYAML(prof)
	if err != nil {
		return domain.DeviceProfile{}, "", err
	}
	return prof, outYAML, nil
}

// ConvertNetBoxDeviceTypeYAML converts a NetBox devicetype-library YAML definition into
// a SiteWard YAML device profile string plus inferred metadata.
func ConvertNetBoxDeviceTypeYAML(raw []byte, category string) (slug string, outYAML string, err error) {
	prof, yml, err := ConvertNetBoxToProfile(raw, category)
	if err != nil {
		return "", "", err
	}
	return prof.Slug, yml, nil
}

func convertWeightToKG(w float64, unit string) float64 {
	if w <= 0 {
		return 0
	}
	var kg float64
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "g":
		kg = w / 1000.0
	case "lb", "lbs":
		kg = w * 0.45359237
	case "oz":
		kg = w * 0.02834952
	default:
		kg = w
	}
	return math.Round(kg*100) / 100
}

func mapNetBoxAirflow(raw, cat string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "front-to-rear", "front_to_rear":
		return "front_to_rear"
	case "rear-to-front", "rear_to_front":
		return "rear_to_front"
	case "left-to-right", "right-to-left", "side-to-rear", "rear-to-side", "side":
		return "side"
	case "passive":
		return "passive"
	default:
		return DefaultAirflow(cat)
	}
}

func classifyNetBoxInterface(name, nbType string, mgmtOnly bool) (portCategory string, speedMbps int) {
	lowType := strings.ToLower(strings.TrimSpace(nbType))
	lowName := strings.ToLower(strings.TrimSpace(name))
	if mgmtOnly || strings.Contains(lowName, "mgmt") || strings.Contains(lowName, "management") ||
		strings.HasPrefix(lowName, "me0") || strings.Contains(lowName, "idrac") ||
		strings.Contains(lowName, "ilo") || strings.Contains(lowName, "bmc") || strings.Contains(lowName, "ipmi") {
		return "mgmt", 1000
	}
	switch {
	case strings.Contains(lowType, "100gbase") || strings.Contains(lowType, "qsfp28"):
		return "qsfp28", 100000
	case strings.Contains(lowType, "40gbase") || strings.Contains(lowType, "qsfp"):
		return "qsfp28", 40000
	case strings.Contains(lowType, "25gbase") || strings.Contains(lowType, "sfp28"):
		return "sfp28", 25000
	case strings.Contains(lowType, "10gbase-x") || strings.Contains(lowType, "sfpp") || strings.Contains(lowType, "sfp+"):
		return "sfp_plus", 10000
	case strings.Contains(lowType, "10gbase-t"):
		return "ethernet", 10000
	case strings.Contains(lowType, "5gbase"):
		return "ethernet", 5000
	case strings.Contains(lowType, "2.5gbase"):
		return "ethernet", 2500
	case strings.Contains(lowType, "1000base-x") || strings.Contains(lowType, "sfp"):
		return "sfp", 1000
	case strings.Contains(lowType, "100base"):
		return "ethernet", 100
	case strings.Contains(lowType, "lc") || strings.Contains(lowType, "sc") || strings.Contains(lowType, "mpo"):
		return "fiber", 10000
	default:
		return "ethernet", 1000
	}
}

func groupLabelForPort(cat string, speedMbps int) string {
	switch cat {
	case "mgmt":
		return "管理口"
	case "qsfp28":
		if speedMbps >= 100000 {
			return "100G QSFP28 光口"
		}
		return "40G QSFP+ 光口"
	case "sfp28":
		return "25G SFP28 光口"
	case "sfp_plus":
		return "10G SFP+ 上行光口"
	case "sfp":
		return "1G SFP 光口"
	case "fiber":
		return "光纤耦合口"
	default:
		if speedMbps >= 10000 {
			return "10G 电口"
		}
		if speedMbps >= 2500 {
			return "2.5G/5G 多速率电口"
		}
		return "1G RJ45 业务电口"
	}
}

func buildNetBoxPortLayout(nb NetBoxDeviceType) []domain.PortGroupSpec {
	var groups []domain.PortGroupSpec

	type parsedIf struct {
		prefix string
		num    int
		hasNum bool
		cat    string
		speed  int
		raw    string
	}
	var parsed []parsedIf
	for _, ifc := range nb.Interfaces {
		name := strings.TrimSpace(ifc.Name)
		if name == "" {
			continue
		}
		cat, speed := classifyNetBoxInterface(name, ifc.Type, ifc.MgmtOnly)
		p := parsedIf{cat: cat, speed: speed, raw: name}
		if m := trailingDigitsRe.FindStringSubmatch(name); len(m) == 3 {
			if n, err := strconv.Atoi(m[2]); err == nil {
				p.prefix = m[1]
				p.num = n
				p.hasNum = true
			}
		}
		if !p.hasNum {
			p.prefix = name
		}
		parsed = append(parsed, p)
	}

	// Merge contiguous interfaces sharing prefix + port_category + speed
	for i := 0; i < len(parsed); {
		cur := parsed[i]
		if !cur.hasNum {
			groups = append(groups, domain.PortGroupSpec{
				Group:        groupLabelForPort(cur.cat, cur.speed),
				Prefix:       cur.prefix,
				Start:        1,
				Count:        1,
				Rows:         1,
				PortCategory: cur.cat,
				SpeedMbps:    cur.speed,
			})
			i++
			continue
		}
		j := i + 1
		expected := cur.num + 1
		for j < len(parsed) {
			nxt := parsed[j]
			if nxt.hasNum && nxt.prefix == cur.prefix && nxt.cat == cur.cat && nxt.speed == cur.speed && nxt.num == expected {
				expected++
				j++
				continue
			}
			break
		}
		count := j - i
		rows := 1
		if count >= 12 {
			rows = 2
		}
		groups = append(groups, domain.PortGroupSpec{
			Group:        groupLabelForPort(cur.cat, cur.speed),
			Prefix:       cur.prefix,
			Start:        cur.num,
			Count:        count,
			Rows:         rows,
			PortCategory: cur.cat,
			SpeedMbps:    cur.speed,
		})
		i = j
	}

	// Support passive patch panels / ODF defined via front-ports in NetBox
	if len(groups) == 0 && len(nb.FrontPorts) > 0 {
		cat := "ethernet"
		speed := 1000
		label := "RJ45 配线端口"
		for _, fp := range nb.FrontPorts {
			lt := strings.ToLower(fp.Type)
			if strings.Contains(lt, "lc") || strings.Contains(lt, "sc") || strings.Contains(lt, "fc") {
				cat = "fiber"
				speed = 10000
				label = "LC 光纤端口"
				break
			}
		}
		cnt := len(nb.FrontPorts)
		rows := 1
		if cnt >= 24 {
			rows = 2
		}
		groups = append(groups, domain.PortGroupSpec{
			Group:        label,
			Prefix:       "P",
			Start:        1,
			Count:        cnt,
			Rows:         rows,
			PortCategory: cat,
			SpeedMbps:    speed,
		})
	}
	return groups
}

func inferCategoryFromNetBox(model string, ifCnt, frontPortCnt int) string {
	low := strings.ToLower(model)
	switch {
	case strings.Contains(low, "patch") && strings.Contains(low, "panel"):
		return "patch_panel"
	case strings.Contains(low, "odf") || strings.Contains(low, "fiber patch"):
		return "odf"
	case strings.Contains(low, "cable") && strings.Contains(low, "manag"):
		return "cable_manager"
	case strings.Contains(low, "blank"):
		return "blank_panel"
	case strings.Contains(low, "kvm"):
		return "kvm"
	case strings.Contains(low, "ups") || strings.Contains(low, "smart-ups"):
		return "ups"
	case strings.Contains(low, "pdu") || strings.Contains(low, "ap8"):
		return "pdu"
	case strings.Contains(low, "firewall") || strings.Contains(low, "fortigate") || strings.Contains(low, "usg") || strings.Contains(low, "asa") || strings.Contains(low, "fpr") || strings.Contains(low, "pa-"):
		return "firewall"
	case strings.Contains(low, "isr") || strings.Contains(low, "router") || strings.Contains(low, "ar6"):
		return "router"
	case strings.Contains(low, "nas") || strings.Contains(low, "rackstation") || strings.Contains(low, "synology") || strings.Contains(low, "powerstore"):
		return "storage"
	case strings.Contains(low, "poweredge") || strings.Contains(low, "proliant") || strings.Contains(low, "thinksystem") || strings.Contains(low, "fusionserver") || strings.Contains(low, "server"):
		return "server"
	case frontPortCnt >= 12 && ifCnt == 0:
		return "patch_panel"
	default:
		return "switch"
	}
}

// NetBoxConverter is the conversion adapter injected into import use cases.
type NetBoxConverter struct{}

func (NetBoxConverter) Convert(raw []byte, category string) (domain.DeviceProfile, string, error) {
	return ConvertNetBoxToProfile(raw, category)
}
