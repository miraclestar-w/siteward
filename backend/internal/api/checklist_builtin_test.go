package api

import (
	"testing"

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
