package api

import (
	"testing"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func TestBuiltinChecklistTemplatesStructure(t *testing.T) {
	tpls := store.BuiltinChecklistTemplates()
	if len(tpls) != 4 {
		t.Fatalf("expected 4 builtin checklist templates, got %d", len(tpls))
	}

	seenCodes := map[string]bool{}
	seenCategories := map[string]bool{}
	validCategories := map[string]bool{
		"network":       true,
		"power":         true,
		"access":        true,
		"cabling":       true,
		"comprehensive": true,
	}

	for _, tpl := range tpls {
		if tpl.Code == "" || tpl.Name == "" || tpl.Description == "" {
			t.Fatalf("template missing metadata: %+v", tpl)
		}
		if seenCodes[tpl.Code] {
			t.Fatalf("duplicate builtin template code %q", tpl.Code)
		}
		seenCodes[tpl.Code] = true
		if !validCategories[tpl.Category] {
			t.Fatalf("invalid category %q on template %s", tpl.Category, tpl.Code)
		}
		seenCategories[tpl.Category] = true
		if tpl.Version != 1 || tpl.Status != "approved" {
			t.Fatalf("expected v1 approved template, got %s v%d status=%s", tpl.Code, tpl.Version, tpl.Status)
		}
		if len(tpl.Items) < 4 {
			t.Fatalf("expected at least 4 checklist items in %s, got %d", tpl.Code, len(tpl.Items))
		}
		seenItemKeys := map[string]bool{}
		for _, it := range tpl.Items {
			if it.Key == "" || it.Title == "" || it.Target == "" || it.Method == "" || it.PassCriteria == "" {
				t.Fatalf("incomplete item in %s: %+v", tpl.Code, it)
			}
			if seenItemKeys[it.Key] {
				t.Fatalf("duplicate item key %q in %s", it.Key, tpl.Code)
			}
			seenItemKeys[it.Key] = true
		}
	}

	for _, reqCat := range []string{"network", "power", "access", "cabling"} {
		if !seenCategories[reqCat] {
			t.Fatalf("missing required starter category %q", reqCat)
		}
	}
}

func TestNormalizeAndValidateChecklist(t *testing.T) {
	tpl := &domain.ChecklistTemplate{
		Code:     "  STD-CUSTOM-01  ",
		Name:     " 机房季度专项检查 ",
		Category: "power",
		Items: []domain.ChecklistItemSpec{
			{Key: "", Title: "UPS 负载检查", Target: "UPS", Method: "面板核对", PassCriteria: "<70%", RequirePhoto: true},
			{Key: "01", Title: "蓄电池巡检", Target: "电池组", Method: "内阻仪", PassCriteria: "无鼓包", RequirePhoto: true},
		},
	}
	if err := normalizeAndValidateChecklist(tpl); err != nil {
		t.Fatalf("expected valid checklist, got %v", err)
	}
	if tpl.Code != "STD-CUSTOM-01" || tpl.Name != "机房季度专项检查" {
		t.Fatalf("expected trimmed metadata, got %+v", tpl)
	}
	if tpl.Items[0].Key == tpl.Items[1].Key || tpl.Items[0].Key == "" || tpl.Items[1].Key == "" {
		t.Fatalf("expected deduplicated non-empty keys, got %+v", tpl.Items)
	}

	emptyItems := &domain.ChecklistTemplate{Code: "X", Name: "空条目", Category: "network"}
	if err := normalizeAndValidateChecklist(emptyItems); err == nil {
		t.Fatalf("expected error for empty items")
	}

	badCat := &domain.ChecklistTemplate{
		Code:     "X",
		Name:     "非法分类",
		Category: "unknown_cat",
		Items:    []domain.ChecklistItemSpec{{Title: "检查项"}},
	}
	if err := normalizeAndValidateChecklist(badCat); err == nil {
		t.Fatalf("expected error for invalid category")
	}
}
