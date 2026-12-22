package poller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
	"golang.org/x/crypto/ssh"
)

// ReadOnlyShowCommand returns the strictly read-only CLI display command for a vendor.
// Enforces AGENTS.md Invariant #5: NO write/configuration commands are ever permitted.
func ReadOnlyShowCommand(vendor string) string {
	v := strings.ToLower(strings.TrimSpace(vendor))
	switch {
	case strings.Contains(v, "huawei"), strings.Contains(v, "h3c"):
		return "display current-configuration"
	case strings.Contains(v, "cisco"), strings.Contains(v, "ruijie"):
		return "show running-config"
	default:
		return "show running-config"
	}
}

// ComputeLineDiffSummary calculates a concise unified-like change count between previous & new device configs.
func ComputeLineDiffSummary(prev, next string) string {
	if prev == "" {
		return fmt.Sprintf("首次基线采集（%d 行）", len(strings.Split(next, "\n")))
	}
	prevSet := make(map[string]int)
	for _, l := range strings.Split(prev, "\n") {
		prevSet[strings.TrimSpace(l)]++
	}
	added := 0
	for _, l := range strings.Split(next, "\n") {
		k := strings.TrimSpace(l)
		if k == "" {
			continue
		}
		if prevSet[k] > 0 {
			prevSet[k]--
		} else {
			added++
		}
	}
	removed := 0
	for k, n := range prevSet {
		if k != "" && n > 0 {
			removed += n
		}
	}
	return fmt.Sprintf("+%d 行 / -%d 行变更", added, removed)
}

// FetchReadOnlyConfigSnapshot runs a strictly read-only SSH inspection over a device's management IP
// (built-in Oxidized replacement), masking secrets and saving a new config_snapshots row only on checksum diff.
func FetchReadOnlyConfigSnapshot(ctx context.Context, pg *store.PGStore, dev domain.Device, sshUser, sshPass string) (*domain.ConfigSnapshot, bool, error) {
	if dev.MgmtIP == "" || sshUser == "" || sshPass == "" {
		return nil, false, fmt.Errorf("device mgmt_ip and ssh credentials required")
	}
	cfg := &ssh.ClientConfig{
		User:            sshUser,
		Auth:            []ssh.AuthMethod{ssh.Password(sshPass)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // Lab/internal device management network
		Timeout:         6 * time.Second,
	}
	sshHost := dev.MgmtIP
	sshPort := "22"
	if dev.ProtocolCfg != nil {
		if h, ok := dev.ProtocolCfg["ssh_host"].(string); ok && strings.TrimSpace(h) != "" {
			sshHost = strings.TrimSpace(h)
		}
		if pt, ok := dev.ProtocolCfg["ssh_port"].(float64); ok && pt > 0 {
			sshPort = fmt.Sprintf("%d", int(pt))
		}
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	addr := net.JoinHostPort(sshHost, sshPort)
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, false, fmt.Errorf("ssh tcp dial %s: %w", addr, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, false, fmt.Errorf("ssh handshake: %w", err)
	}
	client := ssh.NewClient(c, chans, reqs)
	defer func() { _ = client.Close() }()

	sess, err := client.NewSession()
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = sess.Close() }()

	cmd := ReadOnlyShowCommand(dev.Vendor)
	outBytes, err := sess.CombinedOutput(cmd)
	if err != nil {
		return nil, false, fmt.Errorf("read-only cmd %q: %w", cmd, err)
	}
	masked := store.MaskConfigSecrets(string(outBytes))
	sum := sha256.Sum256([]byte(masked))
	checksum := hex.EncodeToString(sum[:])

	existing, _ := pg.ListConfigSnapshots(ctx, dev.ID)
	prevContent := ""
	if len(existing) > 0 {
		if existing[0].Checksum == checksum {
			return &existing[0], false, nil
		}
		prevContent = existing[0].Content
	}

	snap := domain.ConfigSnapshot{
		DeviceID:    dev.ID,
		VersionRef:  "builtin-ssh-" + time.Now().Format("20060102-1504"),
		Source:      "builtin_ssh_ro",
		Checksum:    checksum,
		Content:     masked,
		DiffSummary: ComputeLineDiffSummary(prevContent, masked),
	}
	_, err = pg.Pool.Exec(ctx, `
		INSERT INTO config_snapshots (device_id, version_ref, source, checksum, content, diff_summary)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		snap.DeviceID, snap.VersionRef, snap.Source, snap.Checksum, snap.Content, snap.DiffSummary)
	if err != nil {
		return nil, false, err
	}
	return &snap, true, nil
}
