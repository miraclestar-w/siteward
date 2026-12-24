package store

import (
	"slices"
	"testing"
)

func TestIsPassiveLinkCategory(t *testing.T) {
	for _, cat := range []string{"odf", "patch_panel", "fiber_tray", "media_converter", "ODF"} {
		if !isPassiveLinkCategory(cat) {
			t.Fatalf("expected %q to be passive", cat)
		}
	}
	for _, cat := range []string{"switch", "router", "firewall", "server", "ups", ""} {
		if isPassiveLinkCategory(cat) {
			t.Fatalf("expected %q to be active", cat)
		}
	}
}

func TestPairPassivePortName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"LC-01-F", "LC-01-R"},
		{"LC-01-R", "LC-01-F"},
		{"Front-12", "Rear-12"},
		{"Port-04-IN", "Port-04-OUT"},
		{"Port-08A", "Port-08B"},
	}
	for _, tc := range cases {
		got := pairPassivePortName(tc.in)
		if !slices.Contains(got, tc.want) {
			t.Fatalf("pairPassivePortName(%q) = %v, want to contain %q", tc.in, got, tc.want)
		}
	}
}
