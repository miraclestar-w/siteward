package poller

import (
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
	"github.com/gosnmp/gosnmp"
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

func TestShouldPollDeviceAndSSHHostKeyPolicy(t *testing.T) {
	// Empty MgmtIP without snmp_host must not be polled even when poll_enabled=true
	if shouldPollDevice(domain.Device{ProtocolCfg: domain.JSONMap{"poll_enabled": true}}) {
		t.Fatalf("device without mgmt_ip and snmp_host must not be polled")
	}
	// Device with explicit snmp_host and poll_enabled=true is pollable
	if !shouldPollDevice(domain.Device{ProtocolCfg: domain.JSONMap{"poll_enabled": true, "snmp_host": "10.0.0.1"}}) {
		t.Fatalf("device with snmp_host and poll_enabled=true should be polled")
	}
	// Disabled device must not be polled
	if shouldPollDevice(domain.Device{MgmtIP: "192.0.2.1", ProtocolCfg: domain.JSONMap{"poll_enabled": false}}) {
		t.Fatalf("device with poll_enabled=false must not be polled")
	}

	// Strict SSH host key mode without known_hosts file must fail closed
	t.Setenv("SSH_KNOWN_HOSTS_FILE", "")
	t.Setenv("SSH_STRICT_HOST_KEY", "true")
	if _, err := resolveSSHHostKeyCallback(); err == nil {
		t.Fatalf("expected error when SSH_STRICT_HOST_KEY=true without SSH_KNOWN_HOSTS_FILE")
	}
}

func TestBuildSNMPClientV2cAndV3AuthPriv(t *testing.T) {
	// 1. Default SNMPv2c
	v2 := BuildSNMPClient(domain.Device{
		MgmtIP: "10.0.0.10",
		ProtocolCfg: domain.JSONMap{
			"community": "corp-ro",
			"snmp_port": float64(1161),
		},
	})
	if v2.Version != gosnmp.Version2c || v2.Community != "corp-ro" || v2.Port != 1161 || v2.Target != "10.0.0.10" {
		t.Fatalf("unexpected v2c client: version=%v community=%q port=%d target=%q", v2.Version, v2.Community, v2.Port, v2.Target)
	}

	// 2. SNMPv3 AuthPriv with SHA256 + AES256 + context
	v3 := BuildSNMPClient(domain.Device{
		MgmtIP: "10.0.0.20",
		ProtocolCfg: domain.JSONMap{
			"snmp_version": "v3",
			"snmp_user":    "dcim-ro",
			"auth_proto":   "SHA256",
			"auth_pass":    "AuthSecret#2026",
			"priv_proto":   "AES256",
			"priv_pass":    "PrivSecret#2026",
			"snmp_context": "vlan-10",
		},
	})
	if v3.Version != gosnmp.Version3 || v3.SecurityModel != gosnmp.UserSecurityModel || v3.MsgFlags != gosnmp.AuthPriv {
		t.Fatalf("unexpected v3 client flags: version=%v model=%v flags=%v", v3.Version, v3.SecurityModel, v3.MsgFlags)
	}
	usm, ok := v3.SecurityParameters.(*gosnmp.UsmSecurityParameters)
	if !ok {
		t.Fatalf("expected UsmSecurityParameters")
	}
	if usm.UserName != "dcim-ro" || usm.AuthenticationProtocol != gosnmp.SHA256 || usm.PrivacyProtocol != gosnmp.AES256 || v3.ContextName != "vlan-10" {
		t.Fatalf("unexpected v3 USM params: %+v context=%q", usm, v3.ContextName)
	}

	// 3. SNMPv3 AuthNoPriv inferred when only auth_pass is set
	v3AuthOnly := BuildSNMPClient(domain.Device{
		MgmtIP: "10.0.0.21",
		ProtocolCfg: domain.JSONMap{
			"snmp_user": "ro-user",
			"auth_pass": "OnlyAuthPass",
		},
	})
	if v3AuthOnly.Version != gosnmp.Version3 || v3AuthOnly.MsgFlags != gosnmp.AuthNoPriv {
		t.Fatalf("expected inferred AuthNoPriv, got version=%v flags=%v", v3AuthOnly.Version, v3AuthOnly.MsgFlags)
	}
}

func TestSSHPagingDisableAndOutputSanitization(t *testing.T) {
	if cmd := ReadOnlyDisablePagingCommand("Huawei"); cmd != "screen-length 0 temporary" {
		t.Fatalf("unexpected huawei disable paging cmd: %q", cmd)
	}
	if cmd := ReadOnlyDisablePagingCommand("Cisco"); cmd != "terminal length 0" {
		t.Fatalf("unexpected cisco disable paging cmd: %q", cmd)
	}
	if !HasPagingPrompt("sysname SW01\n  ---- More ----\n") || !HasPagingPrompt(" --More-- ") {
		t.Fatalf("expected HasPagingPrompt to detect pager strings")
	}
	if HasPagingPrompt("sysname SW01\ninterface GE0/0/1\n") {
		t.Fatalf("did not expect pager detection on clean config")
	}

	raw := "screen-length 0 temporary\r\ndisplay current-configuration\r\n\x1b[32msysname CORE-01\x1b[0m\r\n  ---- More ----\r\ninterface GE0/0/1\r\nquit\r\n"
	clean := SanitizeCLIOutput(raw, "screen-length 0 temporary", "display current-configuration", "quit")
	if strings.Contains(clean, "More") || strings.Contains(clean, "\x1b[") || strings.Contains(clean, "screen-length") {
		t.Fatalf("SanitizeCLIOutput left dirty output: %q", clean)
	}
	if !strings.Contains(clean, "sysname CORE-01") || !strings.Contains(clean, "interface GE0/0/1") {
		t.Fatalf("SanitizeCLIOutput stripped valid config lines: %q", clean)
	}
}
