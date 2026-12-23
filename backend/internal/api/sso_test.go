package api

import (
	"testing"
	"time"
)

func TestSSOStateSignAndVerify(t *testing.T) {
	srv := &Server{
		auth: &AuthManager{secret: []byte("test-secret-key-for-sso-state-signing")},
	}
	valid := srv.signSSOState("oidc", "nonce1234", time.Now().Add(5*time.Minute).Unix())
	if err := srv.verifySSOState(valid, "oidc"); err != nil {
		t.Fatalf("expected valid state, got %v", err)
	}
	if err := srv.verifySSOState(valid, "feishu"); err == nil {
		t.Fatal("expected provider mismatch error")
	}
	expired := srv.signSSOState("oidc", "nonce1234", time.Now().Add(-1*time.Minute).Unix())
	if err := srv.verifySSOState(expired, "oidc"); err == nil {
		t.Fatal("expected expired state error")
	}
	if err := srv.verifySSOState(valid+"tampered", "oidc"); err == nil {
		t.Fatal("expected tampered state error")
	}
}
