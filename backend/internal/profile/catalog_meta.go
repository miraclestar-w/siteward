package profile

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"dcim/internal/domain"
)

var ValidCategories = []string{
	"switch", "router", "firewall", "server", "storage", "ups", "ups_battery", "pdu",
	"patch_panel", "cable_manager", "blank_panel", "shelf", "kvm",
	"odf", "ap", "ac", "access_control", "camera", "nvr",
	"temp_humi", "water_leak", "io_module", "gateway",
}

var validCategorySet = func() map[string]bool {
	m := make(map[string]bool, len(ValidCategories))
	for _, c := range ValidCategories {
		m[c] = true
	}
	return m
}()

var ValidFormFactors = []string{
	"rack", "tower", "floor_cabinet", "wall_ceiling", "desktop",
}

var validFormFactorSet = map[string]bool{
	"rack":          true,
	"tower":         true,
	"floor_cabinet": true,
	"wall_ceiling":  true,
	"desktop":       true,
}

var validAirflowSet = map[string]bool{
	"":              true,
	"front_to_rear": true,
	"rear_to_front": true,
	"side":          true,
	"passive":       true,
}

var slugSanitizer = regexp.MustCompile(`[^a-z0-9-]+`)
var slugDashCollapse = regexp.MustCompile(`-+`)

func IsValidCategory(cat string) bool {
	return validCategorySet[strings.ToLower(strings.TrimSpace(cat))]
}

func IsPassiveCategory(cat string) bool {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "patch_panel", "cable_manager", "blank_panel", "shelf", "odf":
		return true
	default:
		return false
	}
}

func DefaultFormFactor(cat string, uSize float64) string {
	if uSize > 0 {
		return "rack"
	}
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "ap", "camera", "access_control", "temp_humi", "water_leak", "ac":
		return "wall_ceiling"
	case "ups_battery", "ups":
		return "floor_cabinet"
	default:
		return "desktop"
	}
}

func IsNonRackFormFactor(ff string) bool {
	switch strings.ToLower(strings.TrimSpace(ff)) {
	case "tower", "floor_cabinet", "wall_ceiling", "desktop":
		return true
	default:
		return false
	}
}

func DefaultAirflow(cat string) string {
	if IsPassiveCategory(cat) {
		return "passive"
	}
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "temp_humi", "water_leak", "io_module", "camera", "ap", "access_control", "pdu", "ups_battery":
		return "passive"
	default:
		return "front_to_rear"
	}
}

func DefaultPowerInputs(cat string) int {
	if IsPassiveCategory(cat) {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "server", "storage", "firewall", "router", "ups":
		return 2
	case "temp_humi", "water_leak", "ups_battery":
		return 0
	default:
		return 1
	}
}

func NormalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = slugSanitizer.ReplaceAllString(s, "-")
	s = slugDashCollapse.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	return s
}

func BuildSlug(vendor, model string) string {
	return NormalizeSlug(vendor + "-" + model)
}

func normalizeOptionalDate(raw *string, field string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return nil, nil
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return nil, fmt.Errorf("%s 需使用 YYYY-MM-DD 日期格式", field)
	}
	return &v, nil
}

// ValidateAndNormalize enforces consistent invariants before saving any DeviceProfile.
func ValidateAndNormalize(p *domain.DeviceProfile) error {
	p.Vendor = strings.TrimSpace(p.Vendor)
	p.Model = strings.TrimSpace(p.Model)
	p.Category = strings.ToLower(strings.TrimSpace(p.Category))
	p.FormFactor = strings.ToLower(strings.TrimSpace(p.FormFactor))
	p.FrontImageURL = strings.TrimSpace(p.FrontImageURL)
	p.RearImageURL = strings.TrimSpace(p.RearImageURL)
	p.Airflow = strings.ToLower(strings.TrimSpace(p.Airflow))

	if p.Vendor == "" || p.Model == "" {
		return fmt.Errorf("厂商与型号名称不能为空")
	}
	if !IsValidCategory(p.Category) {
		return fmt.Errorf("不支持的设备分类: %s", p.Category)
	}
	if p.Slug == "" {
		p.Slug = BuildSlug(p.Vendor, p.Model)
	} else {
		p.Slug = NormalizeSlug(p.Slug)
	}
	if p.Slug == "" {
		return fmt.Errorf("无法生成有效的型号标识 (slug)")
	}
	if p.USize < 0 || p.USize > 48 {
		return fmt.Errorf("设备 U 高必须在 0 ~ 48 之间")
	}
	if p.FormFactor == "" {
		p.FormFactor = DefaultFormFactor(p.Category, p.USize)
	}
	if !validFormFactorSet[p.FormFactor] {
		return fmt.Errorf("不支持的安装形态: %s", p.FormFactor)
	}
	if p.RatedPowerW < 0 || p.RatedPowerW > 200000 {
		return fmt.Errorf("额定功耗超出合理范围")
	}
	if p.WeightKG < 0 || p.WeightKG > 5000 {
		return fmt.Errorf("设备承重 (kg) 超出合理范围")
	}
	if p.Airflow == "" {
		p.Airflow = DefaultAirflow(p.Category)
	}
	if !validAirflowSet[p.Airflow] {
		return fmt.Errorf("不支持的风道方向: %s", p.Airflow)
	}
	if p.PowerInputs < 0 || p.PowerInputs > 8 {
		return fmt.Errorf("电源输入数量必须在 0 ~ 8 之间")
	}
	if IsPassiveCategory(p.Category) {
		p.RatedPowerW = 0
		p.PowerInputs = 0
	}

	var err error
	if p.EOSDate, err = normalizeOptionalDate(p.EOSDate, "eos_date"); err != nil {
		return err
	}
	if p.EOLDate, err = normalizeOptionalDate(p.EOLDate, "eol_date"); err != nil {
		return err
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

	totalPorts := 0
	cleanPorts := make([]domain.PortGroupSpec, 0, len(p.PortLayout))
	for i, pg := range p.PortLayout {
		pg.Group = strings.TrimSpace(pg.Group)
		pg.Prefix = strings.TrimSpace(pg.Prefix)
		pg.PortCategory = strings.ToLower(strings.TrimSpace(pg.PortCategory))
		if pg.Count <= 0 {
			continue
		}
		if pg.Count > 256 {
			return fmt.Errorf("第 %d 组端口数量不能超过 256", i+1)
		}
		if pg.Group == "" {
			pg.Group = fmt.Sprintf("PortGroup-%d", i+1)
		}
		if pg.Prefix == "" {
			pg.Prefix = "Port"
		}
		if pg.Rows <= 0 {
			if pg.Count >= 12 {
				pg.Rows = 2
			} else {
				pg.Rows = 1
			}
		}
		if pg.PortCategory == "" {
			pg.PortCategory = "ethernet"
		}
		if pg.SpeedMbps < 0 {
			pg.SpeedMbps = 0
		}
		totalPorts += pg.Count
		if totalPorts > 512 {
			return fmt.Errorf("单个型号总端口数不能超过 512")
		}
		cleanPorts = append(cleanPorts, pg)
	}
	p.PortLayout = cleanPorts

	// Guard image URLs against javascript: / data: XSS
	for _, u := range []string{p.FrontImageURL, p.RearImageURL} {
		if u == "" {
			continue
		}
		lu := strings.ToLower(u)
		if !(strings.HasPrefix(lu, "/") || strings.HasPrefix(lu, "https://") || strings.HasPrefix(lu, "http://")) {
			return fmt.Errorf("面板图片地址必须为相对路径或 http(s) URL")
		}
	}
	return nil
}

// MarshalProfileYAML exports a DeviceProfile into clean SiteWard catalog YAML.
func MarshalProfileYAML(p domain.DeviceProfile) (string, error) {
	b, err := yaml.Marshal(&p)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ParseProfileYAML parses a SiteWard catalog YAML document into a normalized DeviceProfile.
func ParseProfileYAML(raw []byte) (domain.DeviceProfile, error) {
	var p domain.DeviceProfile
	if err := yaml.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("YAML 格式无效: %w", err)
	}
	if p.PowerInputs == 0 && !IsPassiveCategory(p.Category) {
		p.PowerInputs = DefaultPowerInputs(p.Category)
	}
	if err := ValidateAndNormalize(&p); err != nil {
		return p, err
	}
	return p, nil
}
