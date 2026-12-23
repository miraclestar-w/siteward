package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateOutboundURLBlocksSSRFTargets(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_WEBHOOKS", "false")

	blocked := []string{
		"",
		"file:///etc/passwd",
		"ftp://example.com/data",
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:8081/api/v1/system/users",
		"http://localhost:8081/healthz",
		"http://10.0.0.1/internal",
		"http://192.168.1.10/admin",
		"http://[::1]:8080/",
	}
	for _, u := range blocked {
		if err := ValidateOutboundURL(u); err == nil {
			t.Fatalf("expected SSRF target %q to be blocked", u)
		}
	}

	if err := ValidateOutboundURL("https://oapi.dingtalk.com/robot/send?access_token=abc"); err != nil {
		t.Fatalf("expected public https webhook to be allowed, got: %v", err)
	}

	// Even when ALLOW_PRIVATE_WEBHOOKS=true, cloud metadata 169.254.169.254 MUST remain blocked
	t.Setenv("ALLOW_PRIVATE_WEBHOOKS", "true")
	if err := ValidateOutboundURL("http://10.0.0.50:8090/confluence/rest/api"); err != nil {
		t.Fatalf("expected private webhook allowed when ALLOW_PRIVATE_WEBHOOKS=true, got: %v", err)
	}
	if err := ValidateOutboundURL("http://169.254.169.254/latest/meta-data/"); err == nil {
		t.Fatalf("link-local cloud metadata IP MUST ALWAYS be blocked even with ALLOW_PRIVATE_WEBHOOKS=true")
	}
}

func TestParseBackupPayloadRequiresNonEmptyChecksum(t *testing.T) {
	bundle := BackupBundle{
		SchemaVersion: "siteward-backup-v2",
		ExportedAt:    "2026-12-22T18:00:00+08:00",
		ExportedBy:    "admin",
		SHA256:        "", // stripped checksum must be rejected
		Tables: map[string]json.RawMessage{
			"locations": json.RawMessage(`[]`),
		},
	}
	raw, _ := json.Marshal(bundle)
	_, err := ParseBackupPayload(raw)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected missing checksum error, got: %v", err)
	}
}

func TestBatchIngestorCloseWaitsCleanly(t *testing.T) {
	b := NewBatchIngestor(nil, nil, "test-node")
	b.Close()
	// Second Close must be idempotent and not panic
	b.Close()
}
