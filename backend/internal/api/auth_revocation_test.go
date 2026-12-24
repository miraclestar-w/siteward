package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestUserSessionRevocationAndDeactivation(t *testing.T) {
	auth := NewAuthManager("revocation-test-secret", "peer-secret")

	var mu sync.Mutex
	active := true
	validAfter := time.Unix(0, 0)

	auth.SetUserSessionChecker(func(ctx context.Context, userID string) (bool, time.Time, error) {
		mu.Lock()
		defer mu.Unlock()
		return active, validAfter, nil
	})

	tok1, err := auth.SignToken("u-1", "alice", "Alice", "admin", "", nil)
	if err != nil {
		t.Fatalf("SignToken 1 failed: %v", err)
	}

	// 1. Valid initially
	if _, err := auth.AuthenticateToken(context.Background(), tok1); err != nil {
		t.Fatalf("expected tok1 valid initially, got %v", err)
	}

	// 2. Simulate password change / logout 5ms later -> invalidate cache -> tok1 rejected immediately
	time.Sleep(5 * time.Millisecond)
	mu.Lock()
	validAfter = time.Now()
	mu.Unlock()
	auth.InvalidateUserSessionCache("u-1")

	if _, err := auth.AuthenticateToken(context.Background(), tok1); err == nil {
		t.Fatalf("expected tok1 to be rejected after token_valid_after advanced")
	}

	// 3. Re-sign within the same second (after 5ms) -> tok2 must be accepted via millisecond IssuedAtMs
	time.Sleep(5 * time.Millisecond)
	tok2, err := auth.SignToken("u-1", "alice", "Alice", "admin", "", nil)
	if err != nil {
		t.Fatalf("SignToken 2 failed: %v", err)
	}
	if _, err := auth.AuthenticateToken(context.Background(), tok2); err != nil {
		t.Fatalf("expected tok2 issued after revocation to succeed, got %v", err)
	}

	// 4. Deactivate user -> invalidate cache -> tok2 rejected immediately
	mu.Lock()
	active = false
	mu.Unlock()
	auth.InvalidateUserSessionCache("u-1")

	if _, err := auth.AuthenticateToken(context.Background(), tok2); err == nil {
		t.Fatalf("expected tok2 rejected when user deactivated")
	}
}

func TestWSRejectsExplicitInvalidTokenEvenInDemoMode(t *testing.T) {
	auth := NewAuthManager("ws-test-secret", "peer-secret")
	auth.SetDemoNoAuth(&Claims{UserID: "demo-admin", Username: "admin", Role: "admin"})
	hub := NewWSHub(auth, []string{"http://localhost:5173"})

	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Authorization", "Bearer invalid-jwt-token")
	rec := httptest.NewRecorder()
	hub.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for explicit invalid token on /ws, got %d", rec.Code)
	}
}

func TestAccountLockoutAndUnlock(t *testing.T) {
	auth := NewAuthManager("lockout-test-secret", "peer-secret")
	for i := 1; i < accountLockoutThreshold; i++ {
		if lockedNow, _ := auth.RecordFailedLogin("Alice"); lockedNow {
			t.Fatalf("should not lock on attempt %d", i)
		}
		if _, locked := auth.CheckAccountLockout("alice"); locked {
			t.Fatalf("expected unlocked before threshold on attempt %d", i)
		}
	}
	lockedNow, durSec := auth.RecordFailedLogin("ALICE")
	if !lockedNow || durSec != accountLockoutBaseSec {
		t.Fatalf("expected lockout %ds on threshold attempt, got locked=%v dur=%d", accountLockoutBaseSec, lockedNow, durSec)
	}
	rem, locked := auth.CheckAccountLockout("alice")
	if !locked || rem < 1 || rem > accountLockoutBaseSec {
		t.Fatalf("expected active lockout with 1..%ds remaining, got locked=%v rem=%d", accountLockoutBaseSec, locked, rem)
	}
	auth.ClearFailedLogins("alice")
	if _, stillLocked := auth.CheckAccountLockout("alice"); stillLocked {
		t.Fatalf("expected lockout cleared after ClearFailedLogins")
	}
}
