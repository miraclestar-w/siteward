package poller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
	pagingLineRe = regexp.MustCompile(`(?i)(----\s*more\s*----|--\s*more\s*--)`)
)

func resolveSSHHostKeyCallback() (ssh.HostKeyCallback, error) {
	khFile := strings.TrimSpace(os.Getenv("SSH_KNOWN_HOSTS_FILE"))
	strict := strings.EqualFold(strings.TrimSpace(os.Getenv("SSH_STRICT_HOST_KEY")), "true")
	if khFile != "" {
		cb, err := knownhosts.New(khFile)
		if err != nil {
			return nil, fmt.Errorf("load SSH_KNOWN_HOSTS_FILE %q: %w", khFile, err)
		}
		return cb, nil
	}
	if strict {
		return nil, fmt.Errorf("SSH_STRICT_HOST_KEY=true requires SSH_KNOWN_HOSTS_FILE")
	}
	slog.Warn("SSH_KNOWN_HOSTS_FILE not configured; skipping host key verification", "component", "ssh_backup")
	return ssh.InsecureIgnoreHostKey(), nil
}

// ReadOnlyDisablePagingCommand returns the session-only read-only command to disable CLI pagination
// (takes effect only for the current SSH session and never modifies running/startup configuration).
func ReadOnlyDisablePagingCommand(vendor string) string {
	v := strings.ToLower(strings.TrimSpace(vendor))
	switch {
	case strings.Contains(v, "huawei"), strings.Contains(v, "h3c"):
		return "screen-length 0 temporary"
	case strings.Contains(v, "cisco"), strings.Contains(v, "ruijie"), strings.Contains(v, "hillstone"):
		return "terminal length 0"
	default:
		return "terminal length 0"
	}
}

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

func readOnlyExitCommand(vendor string) string {
	v := strings.ToLower(strings.TrimSpace(vendor))
	if strings.Contains(v, "huawei") || strings.Contains(v, "h3c") {
		return "quit"
	}
	return "exit"
}

// HasPagingPrompt reports whether CLI output contains an interactive pagination prompt such as "--More--" or "---- More ----".
func HasPagingPrompt(raw string) bool {
	return pagingLineRe.MatchString(raw)
}

// SanitizeCLIOutput normalizes CRLF, strips ANSI escape sequences, and drops pagination/command-echo noise lines.
func SanitizeCLIOutput(raw, disableCmd, showCmd, exitCmd string) string {
	cleaned := strings.ReplaceAll(raw, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	cleaned = ansiEscapeRe.ReplaceAllString(cleaned, "")
	cleaned = pagingLineRe.ReplaceAllString(cleaned, "")

	lines := strings.Split(cleaned, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == disableCmd || trim == showCmd || trim == exitCmd {
			continue
		}
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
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

func runExecReadOnly(execCtx context.Context, client *ssh.Client, rawConn net.Conn, cmd string) ([]byte, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()

	type cmdResult struct {
		out []byte
		err error
	}
	resCh := make(chan cmdResult, 1)
	go func() {
		out, runErr := sess.CombinedOutput(cmd)
		resCh <- cmdResult{out: out, err: runErr}
	}()

	select {
	case res := <-resCh:
		return res.out, res.err
	case <-execCtx.Done():
		_ = sess.Close()
		_ = client.Close()
		_ = rawConn.Close()
		return nil, fmt.Errorf("read-only cmd %q timed out or canceled: %w", cmd, execCtx.Err())
	}
}

// runPTYReadOnly executes session-only pagination disabling followed by the vendor's read-only show command
// inside an interactive dumb PTY shell (required by many Huawei/H3C/Cisco network switches).
func runPTYReadOnly(execCtx context.Context, client *ssh.Client, rawConn net.Conn, vendor string) ([]byte, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()

	modes := ssh.TerminalModes{
		ssh.ECHO:          0,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sess.RequestPty("dumb", 0, 200, modes); err != nil {
		return nil, fmt.Errorf("request pty: %w", err)
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	var outBuf bytes.Buffer
	sess.Stdout = &outBuf
	sess.Stderr = &outBuf

	if err := sess.Shell(); err != nil {
		return nil, fmt.Errorf("start shell: %w", err)
	}

	disableCmd := ReadOnlyDisablePagingCommand(vendor)
	showCmd := ReadOnlyShowCommand(vendor)
	exitCmd := readOnlyExitCommand(vendor)

	doneCh := make(chan error, 1)
	go func() {
		_, _ = io.WriteString(stdin, disableCmd+"\n")
		time.Sleep(150 * time.Millisecond)
		_, _ = io.WriteString(stdin, showCmd+"\n")
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(stdin, exitCmd+"\n")
		_ = stdin.Close()
		doneCh <- sess.Wait()
	}()

	select {
	case waitErr := <-doneCh:
		raw := outBuf.String()
		if waitErr != nil {
			return nil, fmt.Errorf("read-only pty shell: %w", waitErr)
		}
		sanitized := SanitizeCLIOutput(raw, disableCmd, showCmd, exitCmd)
		return []byte(sanitized), nil
	case <-execCtx.Done():
		_ = sess.Close()
		_ = client.Close()
		_ = rawConn.Close()
		return nil, fmt.Errorf("read-only pty cmd %q timed out or canceled: %w", showCmd, execCtx.Err())
	}
}

// FetchReadOnlyConfigSnapshot runs a strictly read-only SSH inspection over a device's management IP
// (built-in Oxidized replacement), disabling CLI pagination if needed, masking secrets, and saving a new
// config_snapshots row only on checksum diff.
func FetchReadOnlyConfigSnapshot(ctx context.Context, pg *store.PGStore, dev domain.Device, sshUser, sshPass string) (*domain.ConfigSnapshot, bool, error) {
	if dev.MgmtIP == "" || sshUser == "" || sshPass == "" {
		return nil, false, fmt.Errorf("device mgmt_ip and ssh credentials required")
	}
	hostKeyCB, err := resolveSSHHostKeyCallback()
	if err != nil {
		return nil, false, err
	}
	cfg := &ssh.ClientConfig{
		User:            sshUser,
		Auth:            []ssh.AuthMethod{ssh.Password(sshPass)},
		HostKeyCallback: hostKeyCB,
		Timeout:         6 * time.Second,
	}
	sshHost := dev.MgmtIP
	sshPort := "22"
	preferPTY := false
	if dev.ProtocolCfg != nil {
		if h, ok := dev.ProtocolCfg["ssh_host"].(string); ok && strings.TrimSpace(h) != "" {
			sshHost = strings.TrimSpace(h)
		}
		if pt, ok := toInt(dev.ProtocolCfg["ssh_port"]); ok && pt > 0 && pt <= 65535 {
			sshPort = fmt.Sprintf("%d", pt)
		}
		if pty, ok := dev.ProtocolCfg["ssh_pty"].(bool); ok {
			preferPTY = pty
		}
	}
	execCtx, execCancel := context.WithTimeout(ctx, 20*time.Second)
	defer execCancel()

	dialer := &net.Dialer{Timeout: 5 * time.Second}
	addr := net.JoinHostPort(sshHost, sshPort)
	rawConn, err := dialer.DialContext(execCtx, "tcp", addr)
	if err != nil {
		return nil, false, fmt.Errorf("ssh tcp dial %s: %w", addr, err)
	}
	if deadline, ok := execCtx.Deadline(); ok {
		_ = rawConn.SetDeadline(deadline)
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, false, fmt.Errorf("ssh handshake: %w", err)
	}
	client := ssh.NewClient(c, chans, reqs)
	defer func() { _ = client.Close() }()

	cmd := ReadOnlyShowCommand(dev.Vendor)
	var outBytes []byte
	if preferPTY {
		outBytes, err = runPTYReadOnly(execCtx, client, rawConn, dev.Vendor)
	} else {
		outBytes, err = runExecReadOnly(execCtx, client, rawConn, cmd)
		// Auto-fallback to non-paginated PTY shell if exec failed or hit CLI "--More--" pagination prompt
		if (err != nil || HasPagingPrompt(string(outBytes))) && execCtx.Err() == nil {
			outBytes, err = runPTYReadOnly(execCtx, client, rawConn, dev.Vendor)
		}
	}
	if err != nil {
		return nil, false, fmt.Errorf("read-only cmd %q: %w", cmd, err)
	}
	if len(bytes.TrimSpace(outBytes)) == 0 || HasPagingPrompt(string(outBytes)) {
		return nil, false, fmt.Errorf("incomplete read-only configuration output")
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
