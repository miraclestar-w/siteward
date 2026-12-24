package store

import (
	"testing"

	"dcim/internal/domain"
)

func TestEscapeILIKEPattern(t *testing.T) {
	got := escapeILIKEPattern(`  core_sw%1\a  `)
	want := `%core\_sw\%1\\a%`
	if got != want {
		t.Fatalf("escapeILIKEPattern = %q, want %q", got, want)
	}
}

func TestScopeLocationIDs(t *testing.T) {
	if ids := scopeLocationIDs(nil); ids != nil {
		t.Fatalf("expected nil for nil scope, got %v", ids)
	}
	unrestricted := &domain.ScopeFilter{Restricted: false, Locations: map[string]bool{"r1": true}}
	if ids := scopeLocationIDs(unrestricted); ids != nil {
		t.Fatalf("expected nil for unrestricted scope, got %v", ids)
	}
	restricted := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{"r1": true, "r2": true, "": true}}
	ids := scopeLocationIDs(restricted)
	if len(ids) != 2 {
		t.Fatalf("expected 2 non-empty location ids, got %v", ids)
	}
}
