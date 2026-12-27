package store

import (
	"dcim/internal/domain"
	"testing"
)

func TestPowerRedundancyRequiresKnownIndependentUPS(t *testing.T) {
	first, second := "ups-a", "ups-b"
	for _, tc := range []struct {
		a, b *string
		want string
	}{
		{nil, nil, "unknown"}, {&first, nil, "unknown"}, {&first, &first, "pseudo_redundant"}, {&first, &second, "redundant"},
	} {
		result := DetectPseudoRedundantPower([]domain.PowerFeed{{DeviceID: "fixture", FeedSlot: "A", UpstreamUPSID: tc.a}, {DeviceID: "fixture", FeedSlot: "B", UpstreamUPSID: tc.b}}, nil)
		if len(result) != 1 || result[0].Status != tc.want {
			t.Fatalf("expected %s", tc.want)
		}
	}
	result := DetectPseudoRedundantPower([]domain.PowerFeed{{DeviceID: "fixture", FeedSlot: "B", UpstreamUPSID: &first}}, nil)
	if len(result) != 1 || result[0].Status != "single_feed" {
		t.Fatal("B-only feed must remain single")
	}
}
