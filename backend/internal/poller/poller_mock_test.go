package poller

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
	"dcim/internal/mocktarget"
	"dcim/internal/profile"
	"dcim/internal/store"
	"golang.org/x/crypto/ssh"
)

func TestMockTargetSNMPAndReadOnlySSHFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mock, err := mocktarget.Start(ctx, "127.0.0.1:0", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("start mock target: %v", err)
	}
	defer func() { _ = mock.Close() }()

	snmpHost, snmpPortStr, _ := net.SplitHostPort(mock.SNMPAddr)
	snmpPort, _ := strconv.Atoi(snmpPortStr)

	tsdbDir := t.TempDir()
	vm, err := store.NewMetricsClient("", tsdbDir)
	if err != nil {
		t.Fatalf("embedded tsdb init: %v", err)
	}
	defer func() { _ = vm.Close() }()

	col := NewCollector(nil, vm, nil, nil, nil, 15, "")
	dev := domain.Device{
		ID:     "mock-dev-1",
		RoomID: "mock-room-1",
		Name:   "MOCK-CORE-01",
		Vendor: "Huawei",
		MgmtIP: "10.11.11.20",
		ProtocolCfg: domain.JSONMap{
			"poll_enabled": true,
			"snmp_host":    snmpHost,
			"snmp_port":    float64(snmpPort),
			"community":    "public",
		},
	}
	prof := domain.DeviceProfile{
		Slug: "huawei-ce6865",
		CollectTemplate: domain.JSONMap{
			"snmp": map[string]any{
				"device_metrics": map[string]any{
					"dcim_dev_cpu_pct": ".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.5",
					"dcim_dev_temp_c":  ".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.11",
				},
			},
		},
	}

	// Poll twice (1s apart) so Counter64 rate() produces non-zero bps inside EmbeddedTSDB
	lines1, n1, ok1 := col.pollDevice(ctx, dev, prof)
	if !ok1 || n1 < 8 {
		t.Fatalf("first poll expected ok=true and >=8 samples (6 interface counters + 2 scalars), got ok=%v n=%d lines=\n%s", ok1, n1, lines1)
	}
	if err := vm.ImportPrometheus(ctx, lines1); err != nil {
		t.Fatalf("import poll 1: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)

	lines2, n2, ok2 := col.pollDevice(ctx, dev, prof)
	if !ok2 || n2 < 8 {
		t.Fatalf("second poll expected ok=true and >=8 samples, got ok=%v n=%d", ok2, n2)
	}
	if err := vm.ImportPrometheus(ctx, lines2); err != nil {
		t.Fatalf("import poll 2: %v", err)
	}

	if vm.SeriesCount() < 8 {
		t.Fatalf("expected >=8 series indexed in embedded tstorage, got %d", vm.SeriesCount())
	}
	pts, err := vm.QueryRange(ctx, `rate(dcim_if_in_octets_total{device_id="mock-dev-1"}[2m]) * 8`, time.Now().Add(-2*time.Minute), time.Now().Add(2*time.Second), 15)
	if err != nil || len(pts) == 0 || pts[len(pts)-1].Value <= 0 {
		t.Fatalf("expected positive rate bps from mock 64-bit counter walk, got err=%v pts=%+v", err, pts)
	}
	tempPts, err := vm.QueryRange(ctx, `dcim_dev_temp_c{device_id="mock-dev-1"}`, time.Now().Add(-2*time.Minute), time.Now().Add(2*time.Second), 15)
	if err != nil || len(tempPts) == 0 || tempPts[len(tempPts)-1].Value < 30 {
		t.Fatalf("expected valid temp scalar from snmp.device_metrics, got err=%v pts=%+v", err, tempPts)
	}

	// Verify SSH Read-only config collection + secret masking + consecutive line diff
	pullCmd := ReadOnlyShowCommand(dev.Vendor)
	fetchCfg := func() string {
		cfg := &ssh.ClientConfig{
			User:            "siteward",
			Auth:            []ssh.AuthMethod{ssh.Password("siteward123")},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			Timeout:         4 * time.Second,
		}
		client, err := ssh.Dial("tcp", mock.SSHAddr, cfg)
		if err != nil {
			t.Fatalf("ssh dial mock failed: %v", err)
		}
		defer func() { _ = client.Close() }()
		sess, err := client.NewSession()
		if err != nil {
			t.Fatalf("ssh session failed: %v", err)
		}
		defer func() { _ = sess.Close() }()
		out, err := sess.CombinedOutput(pullCmd)
		if err != nil {
			t.Fatalf("ssh command %q failed: %v", pullCmd, err)
		}
		return store.MaskConfigSecrets(string(out))
	}

	cfg1 := fetchCfg()
	if strings.Contains(cfg1, "DemoSecretCommunity#2026") {
		t.Fatalf("expected community secret masked, got:\n%s", cfg1)
	}
	cfg2 := fetchCfg()
	diff := ComputeLineDiffSummary(cfg1, cfg2)
	if diff == "+0 行 / -0 行变更" {
		t.Fatalf("expected consecutive mock SSH snapshots to produce non-zero diff, got %q", diff)
	}
	_ = profile.LabelDeviceID
}
