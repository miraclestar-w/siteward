package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"dcim/internal/domain"
	"dcim/internal/filestore"
	"dcim/internal/obs"
	"dcim/internal/profile"
	"dcim/internal/report"
	"dcim/internal/service"
	"dcim/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type Simulator interface {
	TriggerDrill(context.Context, string, string) (*domain.Event, error)
}

type Server struct {
	operations          *service.GovernanceOperationsService
	netbox              *service.NetBoxImportService
	attachments         *service.AttachmentService
	plans               *service.InspectionPlanService
	incidents           *service.IncidentService
	reports             *service.MonthlyReportService
	governanceOverview  *service.GovernanceOverviewService
	ledger              *service.GovernanceLedgerService
	checklists          *service.ChecklistService
	inspections         *service.InspectionService
	rectifications      *service.RectificationService
	capacity            *service.CapacityService
	pg                  *store.PGStore
	vm                  *store.VMClient
	bus                 *store.Bus
	batch               *store.BatchIngestor
	fetchReadOnlyConfig ReadOnlyConfigFetcher
	collector           CollectorRuntime
	sched               SchedulerRuntime
	cluster             ClusterRuntime
	sim                 Simulator
	auth                *AuthManager
	wsHub               *WSHub
	metrics             *obs.Metrics
	metricsToken        string
	catalogDir          string
	uploadDir           string
	enableSim           bool
	telemetryEnabled    bool
	allowedOrigins      map[string]bool
	startedAt           time.Time
	mux                 *http.ServeMux

	cacheMu         sync.RWMutex
	overviewBuildMu sync.Mutex
	overviewCache   *domain.DashboardSummary
	overviewExp     time.Time

	apiTokenTouchMu sync.Mutex
	apiTokenTouched map[string]time.Time
}

func NewServer(pg *store.PGStore, vm *store.VMClient, bus *store.Bus, cm ClusterRuntime, sim Simulator, auth *AuthManager, catalogDir, uploadDir string, enableSim, telemetryEnabled bool, allowedOrigins []string) *Server {
	if auth != nil && pg != nil && pg.Pool != nil {
		auth.ticketStore = pg
	}
	origSet := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		o = strings.TrimSpace(o)
		if o != "" {
			origSet[o] = true
		}
	}
	s := &Server{
		pg:               pg,
		capacity:         service.NewCapacityService(pg),
		vm:               vm,
		bus:              bus,
		cluster:          cm,
		sim:              sim,
		auth:             auth,
		wsHub:            NewWSHub(auth, allowedOrigins),
		metrics:          obs.NewMetrics(),
		catalogDir:       catalogDir,
		uploadDir:        uploadDir,
		enableSim:        enableSim,
		telemetryEnabled: telemetryEnabled,
		allowedOrigins:   origSet,
		startedAt:        time.Now(),
		mux:              http.NewServeMux(),
		apiTokenTouched:  make(map[string]time.Time),
	}
	changed := func(actor, reason string) { s.autoSyncWikiAsync(&Claims{Username: actor}, reason) }
	s.governanceOverview = service.NewGovernanceOverviewService(pg, pg)
	s.ledger = service.NewGovernanceLedgerService(pg, changed)
	s.operations = service.NewGovernanceOperationsService(pg)
	s.netbox = service.NewNetBoxImportService(pg, profile.NetBoxConverter{})
	s.attachments = service.NewAttachmentService(pg, filestore.NewAttachments(uploadDir))
	s.plans = service.NewInspectionPlanService(pg)
	s.incidents = service.NewIncidentService(pg, changed)
	s.reports = service.NewMonthlyReportService(pg, report.Renderer{}, changed)
	s.checklists = service.NewChecklistService(pg, changed)
	s.inspections = service.NewInspectionService(pg, changed)
	s.rectifications = service.NewRectificationService(pg, pg, changed)

	if auth != nil && pg != nil {
		auth.SetAPITokenResolver(s.resolveAPITokenClaims)
		auth.SetUserSessionChecker(pg.GetUserTokenState)
	}
	s.wsHub.SetRoomAuthorizer(s.canAccessRoom)
	if bus != nil {
		_, _ = bus.Subscribe("dcim.events.>", func(raw []byte) {
			var msg store.BusMessage
			if json.Unmarshal(raw, &msg) == nil {
				if payloadMap, ok := msg.Payload.(map[string]any); ok {
					if msg.Type == "status" {
						if rid, ok := payloadMap["room_id"].(string); ok && rid != "" {
							s.wsHub.BroadcastScoped("room:"+rid, raw)
							return
						}
					}
					roomID := ""
					if rid, ok := payloadMap["room_id"].(string); ok && rid != "" {
						roomID = rid
					} else if lid, ok := payloadMap["location_id"].(string); ok && lid != "" {
						roomID = lid
					}
					s.wsHub.BroadcastEvent(roomID, raw)
					return
				}
			}
			// Fallback: broadcast only to unrestricted authenticated sessions
			s.wsHub.BroadcastEvent("", raw)
		})
	}
	s.routes()
	return s
}

func (s *Server) SetRuntimeEngines(batch *store.BatchIngestor, collector CollectorRuntime) {
	s.batch = batch
	s.collector = collector
}

func (s *Server) SetScheduler(sched SchedulerRuntime) {
	s.sched = sched
}

func (s *Server) SetMetricsToken(token string) {
	s.metricsToken = strings.TrimSpace(token)
}

// resolveCORSOrigin returns (allowOrigin, allowCredentials).
// Never reflects arbitrary Origin together with Access-Control-Allow-Credentials: true.
func resolveCORSOrigin(origin, reqHost string, allowedOrigins map[string]bool) (string, bool) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return "", false
	}
	if allowedOrigins[origin] && origin != "*" {
		return origin, true
	}
	if isSameHostOrigin(origin, reqHost) {
		return origin, true
	}
	if allowedOrigins["*"] {
		return "*", false
	}
	return "", false
}

func (s *Server) Handler() http.Handler {
	inner := recoverPanic(csrfOriginGuard(s.allowedOrigins)(limitRequestBody(gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.observeAndServe(w, r, s.mux)
	})))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		applySecurityHeaders(w)
		if s.cluster != nil {
			w.Header().Set("X-DCIM-Node", s.cluster.NodeID())
		}
		if allowOrigin, allowCreds := resolveCORSOrigin(r.Header.Get("Origin"), r.Host, s.allowedOrigins); allowOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			if allowCreds {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Add("Vary", "Origin")
			}
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, X-Cluster-Secret, X-Request-ID")
		w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, X-DCIM-Node, Content-Disposition")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		inner.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	opAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner", "operator"}, h)
	}
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole([]string{"admin"}, h) }

	s.registerGovernanceRoutes()
	s.registerWikiRoutes()
	s.registerBackupRoutes()
	s.registerEnhancementRoutes()
	s.registerSSORoutes()
	s.registerAPITokenRoutes()
	s.registerExportCSVRoutes()
	s.registerDeviceImportRoutes()
	s.registerSearchRoutes(anyAuth)
	s.registerCapacityRoutes(anyAuth)
	s.registerEvidenceBundleRoutes(anyAuth)
	s.registerDeviceTimelineRoutes(anyAuth, opAuth)
	s.registerDiagnosticsRoutes(adminAuth)
	s.registerAssetAndSettingsRoutes()
	s.registerIngestAndScaleRoutes()

	// Public / internal health, readiness, metrics & auth
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /readyz", s.handleReady)
	s.mux.HandleFunc("GET /metrics", s.handleMetrics)
	s.mux.HandleFunc("GET /api/v1/internal/peer-health", s.auth.RequirePeerSecret(s.handlePeerHealth))
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/v1/auth/me", anyAuth(s.handleMe))
	s.mux.HandleFunc("POST /api/v1/auth/ws-ticket", anyAuth(s.handleWSTicket))

	// BFF View Endpoints (1 request per page)
	s.mux.HandleFunc("GET /api/v1/views/overview", anyAuth(s.handleDashboard))
	s.mux.HandleFunc("GET /api/v1/views/room/{id}", anyAuth(s.handleRoomView))
	s.mux.HandleFunc("GET /api/v1/views/device/{id}", anyAuth(s.handleDeviceView))

	// Standard REST APIs (all strictly authenticated!)
	s.mux.HandleFunc("GET /api/v1/dashboard", anyAuth(s.handleDashboard))
	s.mux.HandleFunc("GET /api/v1/locations/tree", anyAuth(s.handleLocationsTree))
	s.mux.HandleFunc("GET /api/v1/racks", anyAuth(s.handleRacks))
	s.mux.HandleFunc("GET /api/v1/devices", anyAuth(s.handleDevices))
	s.mux.HandleFunc("GET /api/v1/devices/{id}", anyAuth(s.handleDeviceDetail))
	s.mux.HandleFunc("PATCH /api/v1/devices/{id}", opAuth(s.handleUpdateDevice))
	s.mux.HandleFunc("GET /api/v1/devices/{id}/configs", anyAuth(s.handleDeviceConfigs))
	s.mux.HandleFunc("GET /api/v1/devices/{id}/telegraf-config", opAuth(s.handleDeviceTelegrafConfig))

	s.mux.HandleFunc("PATCH /api/v1/interfaces/{id}", opAuth(s.handleUpdateInterface))
	s.mux.HandleFunc("GET /api/v1/interfaces/{id}/telemetry", anyAuth(s.handleInterfaceTelemetry))
	s.mux.HandleFunc("GET /api/v1/interfaces/{id}/trace", anyAuth(s.handleInterfaceTrace))

	s.mux.HandleFunc("GET /api/v1/events", anyAuth(s.handleEvents))
	s.mux.HandleFunc("POST /api/v1/events/{id}/ack", opAuth(s.handleAckEvent))
	s.mux.HandleFunc("POST /api/v1/events/{id}/resolve", opAuth(s.handleResolveEvent))

	s.mux.HandleFunc("GET /api/v1/profiles", anyAuth(s.handleProfiles))
	s.registerProfileRoutes(anyAuth, opAuth, adminAuth)
	s.mux.HandleFunc("GET /api/v1/openapi.json", anyAuth(s.handleOpenAPI))
	s.mux.HandleFunc("GET /api/v1/collectors", anyAuth(s.handleCollectors))
	s.mux.HandleFunc("GET /api/v1/cluster/status", anyAuth(s.handleClusterStatus))

	// Simulator drill route ONLY registered when ENABLE_SIMULATOR=true AND restricted to admin!
	if s.enableSim {
		s.mux.HandleFunc("POST /api/v1/simulator/drill", adminAuth(s.handleDrill))
	}

	s.mux.Handle("/api/v1/ws", s.wsHub)

	assetsDir := filepath.Join(s.catalogDir, "assets")
	s.mux.Handle("GET /catalog/assets/", withStaticCache("public, max-age=86400", http.StripPrefix("/catalog/assets/", http.FileServer(http.Dir(assetsDir)))))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeInternalError(w http.ResponseWriter, op string, err error) {
	if err != nil {
		slog.Error("api internal error", "component", "api", "op", op, "error", err)
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	h := s.cluster.SelfHealth(r.Context())
	code := http.StatusOK
	if !h.PgOK {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{"status": code == http.StatusOK, "node_id": h.NodeID})
}

func (s *Server) handlePeerHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cluster.SelfHealth(r.Context()))
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.pg == nil || s.pg.Pool == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ready": false, "db": "uninitialized"})
		return
	}
	if err := s.pg.Pool.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ready": false, "db": "unreachable"})
		return
	}
	resp := map[string]any{"ready": true, "db": "ok"}
	if s.cluster != nil {
		resp["node_id"] = s.cluster.NodeID()
		resp["leader"] = s.cluster.IsLeader()
	}
	writeJSON(w, http.StatusOK, resp)
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	clientIP := ClientIPForRequest(r)
	// Broad per-IP cap (60/min) prevents credential stuffing while tolerating shared office NAT
	if !s.auth.AllowLoginWithLimit("ip:"+clientIP, 60) {
		s.metrics.RecordAuthAttempt("rate_limited")
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts, please retry later"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
		return
	}
	if retrySec, locked := s.auth.CheckAccountLockout(body.Username); locked {
		s.metrics.RecordAuthAttempt("account_locked")
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "account temporarily locked due to repeated failed logins, please retry later"})
		return
	}
	userKey := "acct:" + clientIP + ":" + strings.ToLower(strings.TrimSpace(body.Username))
	if !s.auth.AllowLoginWithLimit(userKey, 15) {
		s.metrics.RecordAuthAttempt("rate_limited")
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts for this account, please retry later"})
		return
	}
	u, err := s.pg.GetUserByUsername(r.Context(), body.Username)
	if err != nil || !u.IsActive {
		s.metrics.RecordAuthAttempt("invalid_credentials")
		if lockedNow, durSec := s.auth.RecordFailedLogin(body.Username); lockedNow {
			slog.Warn("account temporarily locked after repeated failed logins", "component", "auth", "username", strings.TrimSpace(body.Username), "client_ip", clientIP, "lockout_sec", durSec)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(body.Password)); err != nil {
		s.metrics.RecordAuthAttempt("invalid_credentials")
		if lockedNow, durSec := s.auth.RecordFailedLogin(body.Username); lockedNow {
			slog.Warn("account temporarily locked after repeated failed logins", "component", "auth", "username", u.Username, "client_ip", clientIP, "lockout_sec", durSec)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
	s.auth.ClearFailedLogins(u.Username)
	s.metrics.RecordAuthAttempt("success")
	vendorID := ""
	if u.VendorID != nil {
		vendorID = *u.VendorID
	}
	tok, err := s.auth.SignToken(u.ID, u.Username, u.DisplayName, u.Role, vendorID, u.SiteScopes)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "sign token failed"})
		return
	}
	// Set HttpOnly SameSite=Lax cookie (Secure automatically enabled under HTTPS) AND return user metadata
	http.SetCookie(w, &http.Cookie{
		Name:     "dcim_token",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   8 * 3600,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"user":              u,
		"simulator_enabled": s.enableSim,
		"telemetry_enabled": s.telemetryEnabled,
		"demo_no_auth":      s.auth.DemoClaims() != nil,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if tok := extractBearerOrCookie(r); tok != "" && !strings.HasPrefix(tok, "sw_pat_") {
		if c, err := s.auth.ParseToken(tok); err == nil && c != nil && c.UserID != "" {
			if s.pg != nil {
				issued := time.Now()
				if c.IssuedAtMs > 0 {
					issued = time.UnixMilli(c.IssuedAtMs)
				}
				if err := s.pg.RevokeUserTokensAfter(r.Context(), c.UserID, issued); err != nil {
					writeInternalError(w, "auth.logout", err)
					return
				}
			}
			s.auth.InvalidateUserSessionCache(c.UserID)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "dcim_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	notifyPhone := ""
	if u, err := s.pg.GetUserByUsername(r.Context(), c.Username); err == nil {
		notifyPhone = u.NotifyPhone
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":           c.UserID,
			"username":     c.Username,
			"display_name": c.DisplayName,
			"role":         c.Role,
			"vendor_id":    c.VendorID,
			"site_scopes":  c.SiteScopes,
			"notify_phone": notifyPhone,
		},
		"simulator_enabled": s.enableSim,
		"telemetry_enabled": s.telemetryEnabled,
		"demo_no_auth":      s.auth.DemoClaims() != nil,
	})
}

func (s *Server) handleWSTicket(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	ticket, err := s.auth.IssueWSTicket(c)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "issue ticket failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ticket": ticket})
}

func (s *Server) invalidateOverviewCache() {
	s.cacheMu.Lock()
	s.overviewCache = nil
	s.cacheMu.Unlock()
}

func (s *Server) resolveAllowedRooms(ctx context.Context, c *Claims) (map[string]bool, bool) {
	if c == nil {
		return map[string]bool{}, true
	}
	if c.IsVendorScoped() {
		if s.pg == nil {
			return map[string]bool{}, true
		}
		m, err := s.pg.VendorGovernanceLocations(ctx, c.VendorID)
		if err != nil {
			return map[string]bool{}, true
		}
		return m, true
	}
	base, restricted := c.AllowedRoomSet()
	if !restricted {
		return nil, false
	}
	if s.pg == nil || len(c.SiteScopes) == 0 {
		return base, true
	}
	expanded, err := s.pg.ExpandLocationScopes(ctx, c.SiteScopes)
	if err != nil {
		return base, true
	}
	return expanded, true
}

func (s *Server) resolveGovernanceScope(ctx context.Context, c *Claims) *domain.ScopeFilter {
	if c == nil {
		return &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{}}
	}
	locs, restricted := s.resolveAllowedRooms(ctx, c)
	if !restricted {
		return &domain.ScopeFilter{Restricted: false}
	}
	f := &domain.ScopeFilter{
		Restricted: true,
		Locations:  locs,
	}
	if c.Role == "vendor" {
		f.VendorID = c.VendorID
	}
	return f
}

func (s *Server) canAccessRoom(ctx context.Context, c *Claims, roomID string) bool {
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if !restricted {
		return true
	}
	return roomID != "" && allowed[roomID]
}

func filterLocationTree(nodes []*domain.Location, allowed map[string]bool) []*domain.Location {
	out := make([]*domain.Location, 0)
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.Type == "room" {
			if allowed[n.ID] {
				cp := *n
				out = append(out, &cp)
			}
			continue
		}
		children := filterLocationTree(n.Children, allowed)
		if len(children) > 0 {
			cp := *n
			cp.Children = children
			out = append(out, &cp)
		}
	}
	return out
}
