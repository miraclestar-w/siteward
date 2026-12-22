package poller

import (
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
)

func TestReadOnlyShowCommandsAndDiff(t *testing.T) {
	if cmd := ReadOnlyShowCommand("Huawei"); cmd != "display current-configuration" {
		t.Fatalf("unexpected huawei command: %q", cmd)
	}
	if cmd := ReadOnlyShowCommand("Cisco"); cmd != "show running-config" {
		t.Fatalf("unexpected cisco command: %q", cmd)
	}
	for _, vendor := range []string{"Huawei", "Cisco", "H3C", "Ruijie"} {
		low := strings.ToLower(ReadOnlyShowCommand(vendor))
		if strings.Contains(low, "configure") || strings.Contains(low, "system-view") || strings.Contains(low, "write") {
			t.Fatalf("non-readonly command detected for %s: %s", vendor, low)
		}
	}

	diff := ComputeLineDiffSummary("interface Gi0/0/1\n description old\n", "interface Gi0/0/1\n description new\n")
	if !strings.Contains(diff, "+1") || !strings.Contains(diff, "-1") {
		t.Fatalf("unexpected diff summary: %s", diff)
	}
}

func TestPerDeviceAndProfilePollIntervalResolution(t *testing.T) {
	prof := domain.DeviceProfile{
		CollectTemplate: domain.JSONMap{"poll_interval_sec": float64(30)},
	}
	// 1. Device-level override wins
	devOverride := domain.Device{ID: "d1", ProtocolCfg: domain.JSONMap{"poll_interval_sec": float64(5)}}
	if got := ResolvePollIntervalSec(devOverride, prof, 15); got != 5 {
		t.Fatalf("expected device override 5s, got %d", got)
	}
	// 2. Profile-level fallback
	devProfile := domain.Device{ID: "d2"}
	if got := ResolvePollIntervalSec(devProfile, prof, 15); got != 30 {
		t.Fatalf("expected profile interval 30s, got %d", got)
	}
	// 3. Global fallback + clamp floor (<5s -> 5s)
	if got := ResolvePollIntervalSec(domain.Device{ProtocolCfg: domain.JSONMap{"poll_interval_sec": float64(1)}}, domain.DeviceProfile{}, 15); got != 5 {
		t.Fatalf("expected clamped minimum 5s, got %d", got)
	}

	// 4. Per-device nextPoll gate
	col := NewCollector(nil, nil, nil, nil, nil, 15, "")
	now := time.Now()
	if !col.isDueForPoll("d1", now) {
		t.Fatalf("initial poll should always be due")
	}
	col.scheduleNextPoll("d1", now, 30)
	if col.isDueForPoll("d1", now.Add(10*time.Second)) {
		t.Fatalf("device scheduled at 30s should not be due at +10s")
	}
	if !col.isDueForPoll("d1", now.Add(31*time.Second)) {
		t.Fatalf("device scheduled at 30s should be due at +31s")
	}
}
