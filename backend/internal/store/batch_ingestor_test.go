package store

import (
	"testing"
	"time"

	"dcim/internal/domain"
)

func strPtr(v string) *string { return &v }

func TestDeduplicateEventBatch(t *testing.T) {
	now := time.Now()
	in := []*domain.Event{
		{
			OccurredAt: now,
			LocationID: strPtr("room-1"),
			DeviceID:   strPtr("dev-1"),
			DeviceName: "SW-CORE-01",
			EventType:  "link_flap",
			Severity:   "warning",
			Source:     "snmp",
			Summary:    "port Gi1/0/1 down",
			DedupKey:   "dev-1:Gi1/0/1:down",
		},
		{
			OccurredAt: now.Add(time.Second),
			LocationID: strPtr("room-1"),
			DeviceID:   strPtr("dev-1"),
			DeviceName: "SW-CORE-01",
			EventType:  "link_flap",
			Severity:   "warning",
			Source:     "snmp",
			Summary:    "port Gi1/0/1 down repeated",
			DedupKey:   "dev-1:Gi1/0/1:down",
		},
		{
			OccurredAt: now.Add(2 * time.Second),
			LocationID: strPtr("room-2"),
			DeviceID:   strPtr("dev-2"),
			DeviceName: "UPS-01",
			EventType:  "ups_battery",
			Severity:   "critical",
			Source:     "snmp",
			Summary:    "on battery",
			DedupKey:   "",
		},
	}

	out, counts, suppressed := DeduplicateEventBatch(in)
	if len(out) != 2 {
		t.Fatalf("expected 2 deduplicated events, got %d", len(out))
	}
	if suppressed != 1 || counts["dev-1:Gi1/0/1:down"] != 2 {
		t.Fatalf("expected suppressed=1 and hit=2, got suppressed=%d counts=%v", suppressed, counts)
	}
	if out[0].Summary != "port Gi1/0/1 down repeated" {
		t.Fatalf("expected latest dedup summary kept, got %s", out[0].Summary)
	}
	if out[1].DeviceName != "UPS-01" {
		t.Fatalf("expected second distinct event kept, got %s", out[1].DeviceName)
	}
}
