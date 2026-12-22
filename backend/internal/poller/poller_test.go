package poller

import (
	"strings"
	"testing"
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
