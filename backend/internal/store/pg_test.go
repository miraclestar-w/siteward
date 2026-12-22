package store

import (
	"testing"

	"dcim/internal/domain"
)

func TestMaskSecretsRecursive(t *testing.T) {
	cfg := domain.JSONMap{
		"community": "public_secret",
		"snmp": map[string]any{
			"version": "3",
			"v3": map[string]any{
				"user":      "netops",
				"auth_pass": "super_auth_pass",
				"priv_pass": "super_priv_pass",
			},
		},
	}
	MaskSecrets(cfg)

	if cfg["community"] != "******" {
		t.Fatalf("top-level community not masked: %v", cfg["community"])
	}
	v3 := cfg["snmp"].(map[string]any)["v3"].(map[string]any)
	if v3["auth_pass"] != "******" || v3["priv_pass"] != "******" {
		t.Fatalf("nested SNMPv3 secrets not masked: %+v", v3)
	}
	if v3["user"] != "netops" {
		t.Fatalf("non-secret user should remain intact, got %v", v3["user"])
	}
}
