package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type ctxKey string

const claimsCtxKey ctxKey = "dcim_claims"

type Claims struct {
	UserID      string   `json:"uid"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Role        string   `json:"role"`
	VendorID    string   `json:"vendor_id,omitempty"`
	SiteScopes  []string `json:"site_scopes,omitempty"`
	IssuedAtMs  int64    `json:"iat_ms,omitempty"`
	jwt.RegisteredClaims
}

type userSessionState struct {
	active     bool
	validAfter time.Time
	cachedAt   time.Time
}

type wsTicketEntry struct {
	claims    *Claims
	expiresAt time.Time
}

type rateWindow struct {
	count   int
	resetAt time.Time
}

type accountLockoutEntry struct {
	failures    int
	strikes     int
	lockedUntil time.Time
	lastFailAt  time.Time
}

type ticketRepository interface {
	SaveWSTicket(context.Context, string, []byte) error
	TakeWSTicket(context.Context, string) ([]byte, error)
}
type AuthManager struct {
	ticketStore ticketRepository
	secret      []byte
	peerSecret  []byte

	mu                 sync.Mutex
	demoClaims         *Claims
	wsTickets          map[string]wsTicketEntry
	loginRate          map[string]rateWindow
	accountLockouts    map[string]accountLockoutEntry
	apiTokenResolver   func(ctx context.Context, rawToken string) (*Claims, error)
	userSessionChecker func(ctx context.Context, userID string) (active bool, validAfter time.Time, err error)
	userSessionCache   map[string]userSessionState
}

// SetAPITokenResolver registers a callback that resolves sw_pat_ API keys into RBAC Claims.
func (a *AuthManager) SetAPITokenResolver(fn func(ctx context.Context, rawToken string) (*Claims, error)) {
	a.mu.Lock()
	a.apiTokenResolver = fn
	a.mu.Unlock()
}

// SetUserSessionChecker registers a callback verifying account active state and token_valid_after timestamp.
func (a *AuthManager) SetUserSessionChecker(fn func(ctx context.Context, userID string) (active bool, validAfter time.Time, err error)) {
	a.mu.Lock()
	a.userSessionChecker = fn
	a.mu.Unlock()
}

// InvalidateUserSessionCache immediately evicts cached revocation state for a user on logout/password/role changes.
func (a *AuthManager) InvalidateUserSessionCache(userID string) {
	if userID == "" {
		return
	}
	a.mu.Lock()
	delete(a.userSessionCache, userID)
	a.mu.Unlock()
}

func (a *AuthManager) verifyUserSession(ctx context.Context, c *Claims) error {
	if c == nil || c.UserID == "" || strings.HasPrefix(c.UserID, "api_token:") || c.UserID == "demo-admin" {
		return nil
	}
	a.mu.Lock()
	checker := a.userSessionChecker
	a.mu.Unlock()
	if checker == nil {
		return nil
	}
	// Revocation is shared across instances; positive local caches must not hide a logout.
	active, validAfter, err := checker(ctx, c.UserID)
	if err != nil {
		return jwt.ErrTokenInvalidClaims
	}
	cached := userSessionState{active: active, validAfter: validAfter}

	if !cached.active {
		return jwt.ErrTokenInvalidClaims
	}
	if !cached.validAfter.IsZero() {
		if c.IssuedAtMs > 0 {
			if time.UnixMilli(c.IssuedAtMs).Before(cached.validAfter) {
				return jwt.ErrTokenInvalidClaims
			}
		} else if c.IssuedAt != nil && !c.IssuedAt.After(cached.validAfter.Truncate(time.Second)) {
			return jwt.ErrTokenInvalidClaims
		}
	}
	return nil
}

// AuthenticateToken validates either a signed JWT session token or a scoped sw_pat_ API key.
func (a *AuthManager) AuthenticateToken(ctx context.Context, tokenStr string) (*Claims, error) {
	tokenStr = strings.TrimSpace(tokenStr)
	if tokenStr == "" {
		return nil, jwt.ErrTokenMalformed
	}
	if strings.HasPrefix(tokenStr, "sw_pat_") {
		a.mu.Lock()
		resolver := a.apiTokenResolver
		a.mu.Unlock()
		if resolver == nil {
			return nil, jwt.ErrTokenInvalidClaims
		}
		claims, err := resolver(ctx, tokenStr)
		if err != nil || claims == nil {
			return nil, jwt.ErrTokenInvalidClaims
		}
		return claims, nil
	}
	claims, err := a.ParseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if err := a.verifyUserSession(ctx, claims); err != nil {
		return nil, err
	}
	return claims, nil
}

// SetDemoNoAuth enables or disables passwordless demo session fallback.
func (a *AuthManager) SetDemoNoAuth(c *Claims) {
	a.mu.Lock()
	a.demoClaims = c
	a.mu.Unlock()
}

// DemoClaims returns the fallback claims when DEMO_NO_AUTH is active, or nil.
func (a *AuthManager) DemoClaims() *Claims {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.demoClaims
}

func NewAuthManager(secret, peerSecret string) *AuthManager {
	return &AuthManager{
		secret:           []byte(secret),
		peerSecret:       []byte(peerSecret),
		wsTickets:        make(map[string]wsTicketEntry),
		loginRate:        make(map[string]rateWindow),
		accountLockouts:  make(map[string]accountLockoutEntry),
		userSessionCache: make(map[string]userSessionState),
	}
}

func (a *AuthManager) SignToken(uid, username, displayName, role, vendorID string, siteScopes []string) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID:      uid,
		Username:    username,
		DisplayName: displayName,
		Role:        role,
		VendorID:    vendorID,
		SiteScopes:  siteScopes,
		IssuedAtMs:  now.UnixMilli(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(8 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.secret)
}

func (a *AuthManager) ParseToken(tokenStr string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(
		tokenStr,
		&Claims{},
		func(t *jwt.Token) (any, error) {
			return a.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, err
	}
	if c, ok := tok.Claims.(*Claims); ok && tok.Valid {
		return c, nil
	}
	return nil, jwt.ErrTokenInvalidClaims
}

// IssueWSTicket generates a single-use 30-second ticket for authenticated WebSocket upgrade.
func (a *AuthManager) IssueWSTicket(claims *Claims) (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := hex.EncodeToString(buf)
	if a.ticketStore != nil {
		payload, err := json.Marshal(claims)
		if err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := a.ticketStore.SaveWSTicket(ctx, ticket, payload); err != nil {
			return "", err
		}
		return ticket, nil
	}
	a.mu.Lock()
	now := time.Now()
	for k, v := range a.wsTickets {
		if now.After(v.expiresAt) {
			delete(a.wsTickets, k)
		}
	}
	a.wsTickets[ticket] = wsTicketEntry{claims: claims, expiresAt: now.Add(30 * time.Second)}
	a.mu.Unlock()
	return ticket, nil
}

// ConsumeWSTicket validates and immediately revokes a single-use WS ticket.
func (a *AuthManager) ConsumeWSTicket(ticket string) (*Claims, bool) {
	if ticket == "" {
		return nil, false
	}
	if a.ticketStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		payload, err := a.ticketStore.TakeWSTicket(ctx, ticket)
		var claims Claims
		if err != nil || json.Unmarshal(payload, &claims) != nil || claims.UserID == "" {
			return nil, false
		}
		return &claims, true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	entry, ok := a.wsTickets[ticket]
	if !ok {
		return nil, false
	}
	delete(a.wsTickets, ticket)
	if time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.claims, true
}

// ClientIPForRequest extracts the real client IP safely. Proxy headers (X-Real-IP / X-Forwarded-For)
// are trusted only when TRUST_PROXY=true or the immediate peer is a loopback/private reverse proxy.
func ClientIPForRequest(r *http.Request) string {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = strings.TrimSpace(r.RemoteAddr)
	}
	trustProxy := strings.EqualFold(strings.TrimSpace(os.Getenv("TRUST_PROXY")), "true")
	if !trustProxy {
		if ip := net.ParseIP(remoteHost); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
			trustProxy = true
		}
	}
	if trustProxy {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(xri); ip != nil {
				return ip.String()
			}
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			// Pick the left-most valid client IP injected by our trusted proxy chain
			for _, p := range parts {
				cand := strings.TrimSpace(p)
				if ip := net.ParseIP(cand); ip != nil {
					return ip.String()
				}
			}
		}
	}
	return remoteHost
}

// AllowLogin enforces per-key login rate limiting (15 attempts/min by default) with lazy eviction to bound memory.
func (a *AuthManager) AllowLogin(remoteAddr string) bool {
	return a.AllowLoginWithLimit(remoteAddr, 15)
}

// AllowLoginWithLimit enforces a custom per-minute rate limit for the given key (IP or IP+username).
func (a *AuthManager) AllowLoginWithLimit(key string, limit int) bool {
	if limit <= 0 {
		limit = 15
	}
	if host, _, err := net.SplitHostPort(key); err == nil {
		key = host
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if len(a.loginRate) > 256 {
		for k, v := range a.loginRate {
			if now.After(v.resetAt) {
				delete(a.loginRate, k)
			}
		}
	}
	w, ok := a.loginRate[key]
	if !ok || now.After(w.resetAt) {
		a.loginRate[key] = rateWindow{count: 1, resetAt: now.Add(time.Minute)}
		return true
	}
	if w.count >= limit {
		return false
	}
	w.count++
	a.loginRate[key] = w
	return true
}

const (
	accountLockoutThreshold = 5
	accountLockoutWindow    = 15 * time.Minute
	accountLockoutBaseSec   = 60
	accountLockoutRepeatSec = 300
)

func normalizeLockoutKey(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

// CheckAccountLockout reports whether a username is currently locked after repeated failed logins
// across any source IP, along with the remaining Retry-After seconds.
func (a *AuthManager) CheckAccountLockout(username string) (int, bool) {
	key := normalizeLockoutKey(username)
	if key == "" {
		return 0, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	e, ok := a.accountLockouts[key]
	if !ok {
		return 0, false
	}
	now := time.Now()
	if now.Before(e.lockedUntil) {
		rem := int((e.lockedUntil.Sub(now) + time.Second - 1) / time.Second)
		if rem < 1 {
			rem = 1
		}
		return rem, true
	}
	if !e.lastFailAt.IsZero() && now.Sub(e.lastFailAt) > accountLockoutWindow {
		delete(a.accountLockouts, key)
	}
	return 0, false
}

// RecordFailedLogin records a failed login attempt for username and activates a temporary lockout
// (60s on first trigger, 300s on repeated strikes) when consecutive failures reach the threshold.
func (a *AuthManager) RecordFailedLogin(username string) (bool, int) {
	key := normalizeLockoutKey(username)
	if key == "" {
		return false, 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if len(a.accountLockouts) > 512 {
		for k, v := range a.accountLockouts {
			if now.After(v.lockedUntil) && now.Sub(v.lastFailAt) > accountLockoutWindow {
				delete(a.accountLockouts, k)
			}
		}
	}
	e := a.accountLockouts[key]
	if !e.lastFailAt.IsZero() && now.Sub(e.lastFailAt) > accountLockoutWindow {
		e = accountLockoutEntry{}
	}
	e.failures++
	e.lastFailAt = now
	if e.failures >= accountLockoutThreshold {
		e.strikes++
		e.failures = 0
		durSec := accountLockoutBaseSec
		if e.strikes >= 2 {
			durSec = accountLockoutRepeatSec
		}
		e.lockedUntil = now.Add(time.Duration(durSec) * time.Second)
		a.accountLockouts[key] = e
		return true, durSec
	}
	a.accountLockouts[key] = e
	return false, 0
}

// ClearFailedLogins resets any lockout / failed-attempt counter on successful login or admin unlock.
func (a *AuthManager) ClearFailedLogins(username string) {
	key := normalizeLockoutKey(username)
	if key == "" {
		return
	}
	a.mu.Lock()
	delete(a.accountLockouts, key)
	a.mu.Unlock()
}

// ActiveLockoutCount returns the number of usernames currently under brute-force lockout.
func (a *AuthManager) ActiveLockoutCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	cnt := 0
	for _, e := range a.accountLockouts {
		if now.Before(e.lockedUntil) {
			cnt++
		}
	}
	return cnt
}

// SecretStrengthOK reports whether the JWT signing secret meets production entropy guidelines.
func (a *AuthManager) SecretStrengthOK() bool {
	if len(a.secret) < 32 {
		return false
	}
	s := string(a.secret)
	return !strings.Contains(s, "dev-secret") && !strings.Contains(s, "change-me")
}

func (a *AuthManager) RequireRole(allowed []string, next http.HandlerFunc) http.HandlerFunc {
	allowSet := make(map[string]bool, len(allowed))
	for _, r := range allowed {
		allowSet[r] = true
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var claims *Claims
		tokenStr := extractBearerOrCookie(r)
		if tokenStr != "" {
			if parsed, err := a.AuthenticateToken(r.Context(), tokenStr); err == nil {
				claims = parsed
			}
		}
		if claims == nil && tokenStr == "" {
			claims = a.DemoClaims()
		}
		if claims == nil {
			if tokenStr == "" {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			} else {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired token"})
			}
			return
		}
		if len(allowSet) > 0 && !allowSet[claims.Role] {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "insufficient role permission"})
			return
		}
		ctx := context.WithValue(r.Context(), claimsCtxKey, claims)
		next(w, r.WithContext(ctx))
	}
}

func (a *AuthManager) RequirePeerSecret(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(a.peerSecret) == 0 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "cluster peer secret not configured"})
			return
		}
		got := []byte(r.Header.Get("X-Cluster-Secret"))
		if subtle.ConstantTimeCompare(got, a.peerSecret) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid cluster peer secret"})
			return
		}
		next(w, r)
	}
}

func extractBearerOrCookie(r *http.Request) string {
	if hdr := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(hdr, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	}
	if apiKey := strings.TrimSpace(r.Header.Get("X-API-Key")); apiKey != "" {
		return apiKey
	}
	if ck, err := r.Cookie("dcim_token"); err == nil && ck.Value != "" {
		return ck.Value
	}
	return ""
}

func ClaimsFromContext(ctx context.Context) *Claims {
	if c, ok := ctx.Value(claimsCtxKey).(*Claims); ok {
		return c
	}
	return nil
}

// AllowedRoomSet returns (allowedRoomIDs, restricted).
// - admin is never room-restricted.
// - site_owner is always restricted to assigned SiteScopes (empty = deny all).
// - reviewer / viewer are restricted whenever explicit SiteScopes are assigned; empty = global read/review.
func (c *Claims) AllowedRoomSet() (map[string]bool, bool) {
	if c == nil {
		return map[string]bool{}, true
	}
	if c.Role == "admin" {
		return nil, false
	}
	if c.Role == "site_owner" || len(c.SiteScopes) > 0 {
		m := make(map[string]bool, len(c.SiteScopes))
		for _, id := range c.SiteScopes {
			if id != "" {
				m[id] = true
			}
		}
		return m, true
	}
	return nil, false
}

// IsVendorScoped reports whether access must be constrained to rooms tied to the caller's VendorID.
func (c *Claims) IsVendorScoped() bool {
	return c != nil && c.Role == "vendor"
}
