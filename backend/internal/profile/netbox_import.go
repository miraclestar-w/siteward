package profile

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// NetBoxDeviceType mirrors the subset of netbox-community/devicetype-library YAML fields
// needed to auto-generate a SiteWard declarative catalog profile.
type NetBoxDeviceType struct {
	Manufacturer string  `yaml:"manufacturer"`
	Model        string  `yaml:"model"`
	Slug         string  `yaml:"slug"`
	UHeight      float64 `yaml:"u_height"`
	IsFullDepth  *bool   `yaml:"is_full_depth"`
	Comments     string  `yaml:"comments"`
	Interfaces   []struct {
		Name string `yaml:"name"`
		Type string `yaml:"type"`
	} `yaml:"interfaces"`
	PowerPorts []struct {
		Name    string `yaml:"name"`
		MaxDraw int    `yaml:"maximum_draw"`
	} `yaml:"power-ports"`
}

// ConvertNetBoxDeviceTypeYAML converts a NetBox devicetype-library YAML definition into
// a SiteWard YAML device profile string plus inferred metadata.
func ConvertNetBoxDeviceTypeYAML(raw []byte, category string) (slug string, outYAML string, err error) {
	var nb NetBoxDeviceType
	if err := yaml.Unmarshal(raw, &nb); err != nil {
		return "", "", fmt.Errorf("parse netbox yaml: %w", err)
	}
	if strings.TrimSpace(nb.Model) == "" || strings.TrimSpace(nb.Manufacturer) == "" {
		return "", "", fmt.Errorf("netbox yaml requires manufacturer and model")
	}
	slug = strings.ToLower(strings.TrimSpace(nb.Slug))
	if slug == "" {
		slug = strings.ToLower(strings.ReplaceAll(nb.Manufacturer+"-"+nb.Model, " ", "-"))
	}
	if strings.TrimSpace(category) == "" {
		category = inferCategoryFromNetBox(nb.Model, len(nb.Interfaces))
	}
	uSize := nb.UHeight
	if uSize < 0 {
		uSize = 0
	}
	fullDepth := false
	if nb.IsFullDepth != nil {
		fullDepth = *nb.IsFullDepth
	}
	ratedW := 0
	for _, pp := range nb.PowerPorts {
		if pp.MaxDraw > ratedW {
			ratedW = pp.MaxDraw
		}
	}
	if ratedW == 0 {
		switch category {
		case "switch":
			ratedW = 120
		case "router", "firewall":
			ratedW = 150
		case "server":
			ratedW = 650
		case "ups":
			ratedW = 9000
		}
	}
	img := assetForCategory(category, nb.Manufacturer)
	fallback := "generic-rfc-switch"
	proto := "snmp"
	if category == "ups" {
		fallback = "generic-rfc1628-ups"
	} else if category == "server" {
		fallback = "generic-redfish-server"
		proto = "redfish"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "slug: %s\n", slug)
	fmt.Fprintf(&b, "category: %s\n", category)
	fmt.Fprintf(&b, "vendor: %s\n", nb.Manufacturer)
	fmt.Fprintf(&b, "model: %s\n", nb.Model)
	fmt.Fprintf(&b, "u_size: %.1f\n", uSize)
	fmt.Fprintf(&b, "is_full_depth: %t\n", fullDepth)
	fmt.Fprintf(&b, "rated_power_w: %d\n", ratedW)
	fmt.Fprintf(&b, "front_image_url: %s\n", img)
	fmt.Fprintf(&b, "netbox_library_ref: %s/%s.yaml\n", nb.Manufacturer, slug)
	fmt.Fprintf(&b, "specs:\n")
	fmt.Fprintf(&b, "  imported_from: \"netbox-community/devicetype-library\"\n")
	fmt.Fprintf(&b, "  interface_count: %d\n", len(nb.Interfaces))
	if nb.Comments != "" {
		safeNote := strings.ReplaceAll(strings.TrimSpace(nb.Comments), `"`, `'`)
		safeNote = strings.ReplaceAll(safeNote, "\n", " ")
		if len(safeNote) > 120 {
			safeNote = safeNote[:120]
		}
		fmt.Fprintf(&b, "  notes: \"%s\"\n", safeNote)
	}
	fmt.Fprintf(&b, "port_layout:\n")
	if len(nb.Interfaces) > 0 {
		cnt := len(nb.Interfaces)
		if cnt > 48 {
			cnt = 48
		}
		fmt.Fprintf(&b, "  - { group: \"Interfaces\", prefix: \"Port-\", start: 1, count: %d, rows: %d, port_category: ethernet, speed_mbps: 1000 }\n",
			cnt, func() int {
				if cnt > 24 {
					return 2
				}
				return 1
			}())
	} else {
		fmt.Fprintf(&b, "  []\n")
	}
	fmt.Fprintf(&b, "collect_template:\n")
	fmt.Fprintf(&b, "  primary_protocol: %s\n", proto)
	fmt.Fprintf(&b, "  fallback_profile: %s\n", fallback)
	fmt.Fprintf(&b, "  poll_interval_sec: 15\n")
	return slug, b.String(), nil
}

func inferCategoryFromNetBox(model string, ifCnt int) string {
	low := strings.ToLower(model)
	switch {
	case strings.Contains(low, "ups") || strings.Contains(low, "smart-ups"):
		return "ups"
	case strings.Contains(low, "pdu") || strings.Contains(low, "ap8"):
		return "pdu"
	case strings.Contains(low, "firewall") || strings.Contains(low, "usg") || strings.Contains(low, "asa") || strings.Contains(low, "fpr"):
		return "firewall"
	case strings.Contains(low, "isr") || strings.Contains(low, "router") || strings.Contains(low, "ar6"):
		return "router"
	case strings.Contains(low, "poweredge") || strings.Contains(low, "proliant") || strings.Contains(low, "thinksystem") || strings.Contains(low, "server"):
		return "server"
	case ifCnt >= 8:
		return "switch"
	default:
		return "switch"
	}
}

func assetForCategory(cat, vendor string) string {
	switch cat {
	case "router":
		return "/catalog/assets/router-1u.svg"
	case "firewall":
		return "/catalog/assets/firewall-ngfw.svg"
	case "server":
		return "/catalog/assets/server-2u.svg"
	case "ups":
		return "/catalog/assets/ups-rack.svg"
	case "ups_battery":
		return "/catalog/assets/ups-battery.svg"
	case "pdu":
		return "/catalog/assets/pdu-0u.svg"
	case "odf":
		return "/catalog/assets/odf-panel.svg"
	default:
		if strings.EqualFold(vendor, "Cisco") {
			return "/catalog/assets/cisco-switch-48t4x.svg"
		}
		return "/catalog/assets/huawei-switch-48t4x.svg"
	}
}
