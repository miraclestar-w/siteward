package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"dcim/internal/cluster"
	"dcim/internal/domain"
	"dcim/internal/obs"
	"dcim/internal/poller"
	"dcim/internal/profile"
	"dcim/internal/scheduler"
	"dcim/internal/simulator"
	"dcim/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	pg               *store.PGStore
	vm               *store.VMClient
	bus              *store.Bus
	batch            *store.BatchIngestor
	collector        *poller.Collector
	sched            *scheduler.Engine
	cluster          *cluster.Manager
	sim              *simulator.Engine
	auth             *AuthManager
	wsHub            *WSHub
	metrics          *obs.Metrics
	metricsToken     string
	catalogDir       string
	uploadDir        string
	enableSim        bool
	telemetryEnabled bool
	allowedOrigins   map[string]bool
	mux              *http.ServeMux

	cacheMu         sync.RWMutex
	overviewBuildMu sync.Mutex
	overviewCache   *domain.DashboardSummary
	overviewExp     time.Time
}

func NewServer(pg *store.PGStore, vm *store.VMClient, bus *store.Bus, cm *cluster.Manager, sim *simulator.Engine, auth *AuthManager, catalogDir, uploadDir string, enableSim, telemetryEnabled bool, allowedOrigins []string) *Server {
	origSet := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		o = strings.TrimSpace(o)
		if o != "" {
			origSet[o] = true
		}
	}
	s := &Server{
		pg:               pg,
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
		mux:              http.NewServeMux(),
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

func (s *Server) SetRuntimeEngines(batch *store.BatchIngestor, collector *poller.Collector) {
	s.batch = batch
	s.collector = collector
}

func (s *Server) SetScheduler(sched *scheduler.Engine) {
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cluster != nil {
			w.Header().Set("X-DCIM-Node", s.cluster.NodeID())
		}
		if allowOrigin, allowCreds := resolveCORSOrigin(r.Header.Get("Origin"), r.Host, s.allowedOrigins); allowOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			if allowCreds {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Vary", "Origin")
			}
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Cluster-Secret, X-Request-ID")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.observeAndServe(w, r, s.mux)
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
	s.registerAssetAndSettingsRoutes()
	s.registerIngestAndScaleRoutes()

	// Public / internal health, metrics & auth
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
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

	s.mux.HandleFunc("GET /api/v1/events", anyAuth(s.handleEvents))
	s.mux.HandleFunc("POST /api/v1/events/{id}/ack", opAuth(s.handleAckEvent))
	s.mux.HandleFunc("POST /api/v1/events/{id}/resolve", opAuth(s.handleResolveEvent))

	s.mux.HandleFunc("GET /api/v1/profiles", anyAuth(s.handleProfiles))
	s.mux.HandleFunc("GET /api/v1/collectors", anyAuth(s.handleCollectors))
	s.mux.HandleFunc("GET /api/v1/cluster/status", anyAuth(s.handleClusterStatus))

	// Simulator drill route ONLY registered when ENABLE_SIMULATOR=true AND restricted to admin!
	if s.enableSim {
		s.mux.HandleFunc("POST /api/v1/simulator/drill", adminAuth(s.handleDrill))
	}

	s.mux.Handle("/api/v1/ws", s.wsHub)

	assetsDir := filepath.Join(s.catalogDir, "assets")
	s.mux.Handle("GET /catalog/assets/", http.StripPrefix("/catalog/assets/", http.FileServer(http.Dir(assetsDir))))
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
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts, please retry later"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
		return
	}
	userKey := "acct:" + clientIP + ":" + strings.ToLower(strings.TrimSpace(body.Username))
	if !s.auth.AllowLoginWithLimit(userKey, 15) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts for this account, please retry later"})
		return
	}
	u, err := s.pg.GetUserByUsername(r.Context(), body.Username)
	if err != nil || !u.IsActive {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(body.Password)); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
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
	http.SetCookie(w, &http.Cookie{
		Name:     "dcim_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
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

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := ClaimsFromContext(ctx)
	allowedRooms, restricted := s.resolveAllowedRooms(ctx, claims)

	// Only unrestricted global callers share the 10s overview cache
	if !restricted {
		s.cacheMu.RLock()
		if s.overviewCache != nil && time.Now().Before(s.overviewExp) {
			cached := *s.overviewCache
			s.cacheMu.RUnlock()
			writeJSON(w, http.StatusOK, cached)
			return
		}
		s.cacheMu.RUnlock()

		// Prevent concurrent overview rebuild stampedes on cold cache
		s.overviewBuildMu.Lock()
		defer s.overviewBuildMu.Unlock()
		s.cacheMu.RLock()
		if s.overviewCache != nil && time.Now().Before(s.overviewExp) {
			cached := *s.overviewCache
			s.cacheMu.RUnlock()
			writeJSON(w, http.StatusOK, cached)
			return
		}
		s.cacheMu.RUnlock()
	}

	counts, err := s.pg.GetDashboardCounts(ctx)
	if err != nil {
		writeInternalError(w, "dashboard.counts", err)
		return
	}
	_, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeInternalError(w, "dashboard.locations", err)
		return
	}
	devs, _ := s.pg.ListDevices(ctx, "", "")
	events, _ := s.pg.ListEvents(ctx, "", "", "", 20)
	clusterSt, _ := s.pg.GetClusterStatus(ctx, s.cluster.NodeID())

	if restricted {
		filteredRooms := make([]*domain.Location, 0, len(rooms))
		for _, rm := range rooms {
			if rm != nil && allowedRooms[rm.ID] {
				filteredRooms = append(filteredRooms, rm)
			}
		}
		rooms = filteredRooms

		devRoomMap := make(map[string]string, len(devs))
		filteredDevs := make([]domain.Device, 0, len(devs))
		onlineDevs := 0
		ratedPowerW := 0
		for _, d := range devs {
			devRoomMap[d.ID] = d.RoomID
			if allowedRooms[d.RoomID] {
				filteredDevs = append(filteredDevs, d)
				if d.Status == "online" || d.Status == "warning" {
					onlineDevs++
				}
				ratedPowerW += d.RatedPowerW
			}
		}
		devs = filteredDevs

		filteredEvents := make([]domain.Event, 0, len(events))
		activeAlerts, criticalAlerts := 0, 0
		for _, ev := range events {
			evRoom := ""
			if ev.LocationID != nil && *ev.LocationID != "" {
				evRoom = *ev.LocationID
			} else if ev.DeviceID != nil {
				evRoom = devRoomMap[*ev.DeviceID]
			}
			if evRoom != "" && allowedRooms[evRoom] {
				filteredEvents = append(filteredEvents, ev)
				if ev.ResolvedAt == nil {
					activeAlerts++
					if ev.Severity == "critical" {
						criticalAlerts++
					}
				}
			}
		}
		events = filteredEvents

		rackCount, usedU, totalU := 0, 0, 0
		if allRacks, rErr := s.pg.ListRacks(ctx, ""); rErr == nil {
			for _, rk := range allRacks {
				if allowedRooms[rk.RoomID] {
					rackCount++
					usedU += rk.UsedU
					totalU += rk.UHeight
				}
			}
		}
		counts.RoomCount = len(rooms)
		counts.RackCount = rackCount
		counts.TotalDevices = len(devs)
		counts.OnlineDevices = onlineDevs
		counts.ActiveAlerts = activeAlerts
		counts.CriticalAlerts = criticalAlerts
		counts.UsedU = usedU
		counts.TotalU = totalU
		counts.RatedPowerW = ratedPowerW
	}

	// Concurrent VictoriaMetrics queries using 64-bit cumulative counter rates!
	var (
		wg          sync.WaitGroup
		devTempMap  map[string]float64
		devPowerMap map[string]float64
		totalBps    float64
		totalPowerW float64
		avgUPSLoad  float64
		avgUPSBat   float64
		avgTemp     float64
		avgHumi     float64
		leakSum     float64
		inPts       []domain.TimePoint
		outPts      []domain.TimePoint
	)
	end := time.Now()
	start := end.Add(-45 * time.Minute)

	runAsync := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn()
		}()
	}
	runAsync(func() { devTempMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_temp_c`, profile.LabelDeviceID) })
	runAsync(func() { devPowerMap, _ = s.vm.QueryInstantMap(ctx, `dcim_dev_power_w`, profile.LabelDeviceID) })
	if !restricted {
		runAsync(func() {
			totalBps, _ = s.vm.QueryScalar(ctx, fmt.Sprintf(`sum(rate(%s[2m]) + rate(%s[2m])) * 8`, profile.MetricIfInOctetsTotal, profile.MetricIfOutOctetsTotal))
		})
		runAsync(func() { totalPowerW, _ = s.vm.QueryScalar(ctx, `sum(dcim_dev_power_w)`) })
		runAsync(func() { avgUPSLoad, _ = s.vm.QueryScalar(ctx, `avg(dcim_ups_load_pct)`) })
		runAsync(func() { avgUPSBat, _ = s.vm.QueryScalar(ctx, `avg(dcim_ups_battery_pct)`) })
		runAsync(func() { avgTemp, _ = s.vm.QueryScalar(ctx, `avg(dcim_env_temp_c)`) })
		runAsync(func() { avgHumi, _ = s.vm.QueryScalar(ctx, `avg(dcim_env_humi_pct)`) })
		runAsync(func() { leakSum, _ = s.vm.QueryScalar(ctx, `sum(dcim_env_water_leak)`) })
		stepSec := 60
		if rawStep, _ := strconv.Atoi(r.URL.Query().Get("step")); rawStep == 15 || rawStep == 30 || rawStep == 60 || rawStep == 300 {
			stepSec = rawStep
		}
		rateWin := rateWindowForStep(stepSec)
		runAsync(func() {
			inPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`sum(rate(%s[%s])) * 8 / 1e9`, profile.MetricIfInOctetsTotal, rateWin), start, end, stepSec)
		})
		runAsync(func() {
			outPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`sum(rate(%s[%s])) * 8 / 1e9`, profile.MetricIfOutOctetsTotal, rateWin), start, end, stepSec)
		})
	}
	wg.Wait()

	// Aggregate stable device_id metrics into rooms inside BFF (immune to device room moves!)
	roomTempSum := make(map[string]float64)
	roomTempCnt := make(map[string]int)
	roomPowerSum := make(map[string]float64)
	scopedTempSum, scopedTempCnt := 0.0, 0
	scopedPowerSum := 0.0
	for _, d := range devs {
		if t, ok := devTempMap[d.ID]; ok {
			roomTempSum[d.RoomID] += t
			roomTempCnt[d.RoomID]++
			scopedTempSum += t
			scopedTempCnt++
		}
		if pw, ok := devPowerMap[d.ID]; ok {
			roomPowerSum[d.RoomID] += pw
			scopedPowerSum += pw
		}
	}
	if restricted {
		totalPowerW = scopedPowerSum
		if scopedTempCnt > 0 {
			avgTemp = scopedTempSum / float64(scopedTempCnt)
		}
	}
	for _, rm := range rooms {
		if cnt := roomTempCnt[rm.ID]; cnt > 0 {
			avg := roomTempSum[rm.ID] / float64(cnt)
			rm.AvgTempC = &avg
		}
		if pw, ok := roomPowerSum[rm.ID]; ok {
			kw := pw / 1000.0
			rm.TotalPowerKW = &kw
		}
	}

	sum := domain.DashboardSummary{
		CityCount:         counts.CityCount,
		RoomCount:         counts.RoomCount,
		RackCount:         counts.RackCount,
		TotalDevices:      counts.TotalDevices,
		OnlineDevices:     counts.OnlineDevices,
		TotalInterfaces:   counts.TotalInterfaces,
		ActiveAlerts:      counts.ActiveAlerts,
		CriticalAlerts:    counts.CriticalAlerts,
		WaterLeakAlerts:   int(leakSum),
		TotalThroughputGb: totalBps / 1e9,
		TotalPowerKW:      totalPowerW / 1000.0,
		RatedPowerKW:      float64(counts.RatedPowerW) / 1000.0,
		AvgUPSLoadPct:     avgUPSLoad,
		AvgUPSBatteryPct:  avgUPSBat,
		AvgTempC:          avgTemp,
		AvgHumiPct:        avgHumi,
		UsedU:             counts.UsedU,
		TotalU:            counts.TotalU,
		CollectorOnline:   counts.CollectorOnline,
		CollectorTotal:    counts.CollectorTotal,
		ServedByNode:      s.cluster.NodeID(),
		Rooms:             rooms,
		RecentEvents:      events,
		TrafficSeries: []domain.TelemetrySeries{
			{Name: "入方向总流量", Unit: "Gbps", Points: inPts},
			{Name: "出方向总流量", Unit: "Gbps", Points: outPts},
		},
	}
	if clusterSt != nil {
		sum.ClusterTotal = len(clusterSt.Nodes)
		for _, n := range clusterSt.Nodes {
			if n.Status == "healthy" {
				sum.ClusterHealthy++
			}
		}
	}

	if !restricted {
		s.cacheMu.Lock()
		cp := sum
		s.overviewCache = &cp
		s.overviewExp = time.Now().Add(10 * time.Second)
		s.cacheMu.Unlock()
	}

	writeJSON(w, http.StatusOK, sum)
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

// BFF View: GET /api/v1/views/room/{id} — single request for Room Floorplan + Racks + Env Sensors + Live Readings
func (s *Server) handleRoomView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	roomID := r.PathValue("id")
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机房资产"})
		return
	}
	racks, err := s.pg.ListRacks(ctx, roomID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	allDevs, err := s.pg.ListDevices(ctx, roomID, "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sensors := make([]domain.Device, 0)
	unracked := make([]domain.Device, 0)
	for _, d := range allDevs {
		if d.RackID == nil {
			if d.MountFace == "room" || d.Category == "temp_humi" || d.Category == "water_leak" || d.Category == "access_control" || d.Category == "camera" || d.Category == "ap" {
				sensors = append(sensors, d)
			} else {
				unracked = append(unracked, d)
			}
		}
	}

	var (
		wg      sync.WaitGroup
		tempMap map[string]float64
		humiMap map[string]float64
		leakMap map[string]float64
		pwrMap  map[string]float64
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		tempMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_temp_c`, profile.LabelDeviceID)
	}()
	go func() {
		defer wg.Done()
		humiMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_humi_pct`, profile.LabelDeviceID)
	}()
	go func() {
		defer wg.Done()
		leakMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_water_leak`, profile.LabelDeviceID)
	}()
	go func() {
		defer wg.Done()
		pwrMap, _ = s.vm.QueryInstantMap(ctx, `dcim_dev_power_w`, profile.LabelDeviceID)
	}()
	wg.Wait()
	powerFeeds, _ := s.pg.ListRoomPowerFeeds(ctx, roomID)

	writeJSON(w, http.StatusOK, map[string]any{
		"room_id":      roomID,
		"racks":        racks,
		"sensors":      sensors,
		"unracked":     unracked,
		"power_feeds":  powerFeeds,
		"temp_by_dev":  tempMap,
		"humi_by_dev":  humiMap,
		"leak_by_dev":  leakMap,
		"power_by_dev": pwrMap,
		"served_by":    s.cluster.NodeID(),
	})
}

// BFF View: GET /api/v1/views/device/{id} — single request for Device Inspector Drawer (Device + Live Interfaces + Configs + Recent Events)
func (s *Server) handleDeviceView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	dev, err := s.enrichDeviceWithLiveVM(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备所属机房"})
		return
	}
	configs, _ := s.pg.ListConfigSnapshots(ctx, id)
	events, _ := s.pg.ListEvents(ctx, id, "", "", 30)
	var stackMembers []domain.Device
	if sg, ok := dev.Attrs["stack_group"].(string); ok && sg != "" {
		stackMembers, _ = s.pg.ListStackMembers(ctx, sg)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device":        dev,
		"configs":       configs,
		"events":        events,
		"stack_members": stackMembers,
		"served_by":     s.cluster.NodeID(),
	})
}

func (s *Server) enrichDeviceWithLiveVM(ctx context.Context, id string) (*domain.Device, error) {
	dev, err := s.pg.GetDeviceDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	var (
		wg     sync.WaitGroup
		inMap  map[string]float64
		outMap map[string]float64
		optMap map[string]float64
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		inMap, _ = s.vm.QueryInstantMap(ctx, fmt.Sprintf(`rate(%s{%s=%q}[2m]) * 8`, profile.MetricIfInOctetsTotal, profile.LabelDeviceID, id), profile.LabelIfName)
	}()
	go func() {
		defer wg.Done()
		outMap, _ = s.vm.QueryInstantMap(ctx, fmt.Sprintf(`rate(%s{%s=%q}[2m]) * 8`, profile.MetricIfOutOctetsTotal, profile.LabelDeviceID, id), profile.LabelIfName)
	}()
	go func() {
		defer wg.Done()
		optMap, _ = s.vm.QueryInstantMap(ctx, fmt.Sprintf(`%s{%s=%q}`, profile.MetricIfOpticalRxDbm, profile.LabelDeviceID, id), profile.LabelIfName)
	}()
	wg.Wait()

	for idx := range dev.Interfaces {
		ifName := dev.Interfaces[idx].Name
		dev.Interfaces[idx].InBps = inMap[ifName]
		dev.Interfaces[idx].OutBps = outMap[ifName]
		if v, ok := optMap[ifName]; ok {
			val := v
			dev.Interfaces[idx].OpticalRxDbm = &val
		}
	}
	return dev, nil
}

func (s *Server) handleLocationsTree(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	roots, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if allowed, restricted := s.resolveAllowedRooms(ctx, ClaimsFromContext(ctx)); restricted {
		roots = filterLocationTree(roots, allowed)
		filteredRooms := make([]*domain.Location, 0)
		for _, rm := range rooms {
			if rm != nil && allowed[rm.ID] {
				filteredRooms = append(filteredRooms, rm)
			}
		}
		rooms = filteredRooms
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": roots, "rooms": rooms})
}

func (s *Server) handleRacks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomID := r.URL.Query().Get("room_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted && roomID != "" && !allowed[roomID] {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机房机柜"})
		return
	}
	racks, err := s.pg.ListRacks(ctx, roomID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if restricted && roomID == "" {
		filtered := make([]domain.Rack, 0)
		for _, rk := range racks {
			if allowed[rk.RoomID] {
				filtered = append(filtered, rk)
			}
		}
		racks = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": racks})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomID := r.URL.Query().Get("room_id")
	rackID := r.URL.Query().Get("rack_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted {
		if roomID != "" && !allowed[roomID] {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机房设备"})
			return
		}
		if rackID != "" {
			if rkRoom, err := s.pg.GetRackRoomID(ctx, rackID); err == nil && !allowed[rkRoom] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机柜设备"})
				return
			}
		}
	}
	devs, err := s.pg.ListDevices(ctx, roomID, rackID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if restricted {
		filtered := make([]domain.Device, 0)
		for _, d := range devs {
			if allowed[d.RoomID] {
				filtered = append(filtered, d)
			}
		}
		devs = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": devs})
}

func (s *Server) handleDeviceDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dev, err := s.enrichDeviceWithLiveVM(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备"})
		return
	}
	writeJSON(w, http.StatusOK, dev)
}

func (s *Server) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	c := ClaimsFromContext(ctx)
	roomID, err := s.pg.GetDeviceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改该机房设备"})
		return
	}
	var patch domain.DevicePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := "unknown"
	if c != nil {
		actor = c.Username
	}
	if err := s.pg.UpdateDevice(ctx, id, actor, patch); err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "conflict") {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	dev, _ := s.enrichDeviceWithLiveVM(ctx, id)
	writeJSON(w, http.StatusOK, dev)
}

func (s *Server) handleDeviceConfigs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if roomID, err := s.pg.GetDeviceRoomID(ctx, id); err == nil && !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备配置"})
		return
	}
	snaps, err := s.pg.ListConfigSnapshots(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": snaps})
}

func (s *Server) handleDeviceTelegrafConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dev, err := s.pg.GetDeviceDetail(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权导出该机房采集配置"})
		return
	}
	devs, _ := s.pg.ListDevices(ctx, dev.RoomID, "")
	profs, _ := s.pg.ListProfiles(ctx)
	profMap := make(map[string]domain.DeviceProfile, len(profs))
	for _, p := range profs {
		profMap[p.Slug] = p
	}
	toml := profile.CompileTelegrafConfig(dev.RoomID[:8], "http://127.0.0.1:8429/api/v1/import/prometheus", devs, profMap)
	writeJSON(w, http.StatusOK, map[string]string{"telegraf_toml": toml})
}

func (s *Server) handleUpdateInterface(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id := r.PathValue("id")
	roomID, err := s.pg.GetInterfaceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "interface not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改该机房设备接口"})
		return
	}
	var patch domain.InterfacePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := "unknown"
	if c != nil {
		actor = c.Username
	}
	if err := s.pg.UpdateInterface(ctx, id, actor, patch); err != nil {
		writeInternalError(w, "interface.update", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleInterfaceTelemetry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ifID := r.PathValue("id")
	ifc, err := s.pg.GetInterfaceByID(ctx, ifID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "interface not found"})
		return
	}
	if roomID, rErr := s.pg.GetDeviceRoomID(ctx, ifc.DeviceID); rErr != nil || !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看该机房接口遥测"})
		return
	}
	mins, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	if mins <= 0 || mins > 1440 {
		mins = 45
	}
	stepSec := 60
	if rawStep, _ := strconv.Atoi(r.URL.Query().Get("step")); rawStep == 5 || rawStep == 10 || rawStep == 15 || rawStep == 30 || rawStep == 60 || rawStep == 300 {
		stepSec = rawStep
	}
	// Guard chart payload density to <= 720 points regardless of long range + fine step combination
	for (mins*60)/stepSec > 720 && stepSec < 300 {
		switch {
		case stepSec < 15:
			stepSec = 15
		case stepSec < 30:
			stepSec = 30
		case stepSec < 60:
			stepSec = 60
		default:
			stepSec = 300
		}
	}
	rateWin := rateWindowForStep(stepSec)

	end := time.Now()
	start := end.Add(-time.Duration(mins) * time.Minute)
	var (
		wg     sync.WaitGroup
		inPts  []domain.TimePoint
		outPts []domain.TimePoint
		events []domain.Event
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		inPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`rate(%s{%s=%q,%s=%q}[%s]) * 8 / 1e6`,
			profile.MetricIfInOctetsTotal, profile.LabelDeviceID, ifc.DeviceID, profile.LabelIfName, ifc.Name, rateWin), start, end, stepSec)
	}()
	go func() {
		defer wg.Done()
		outPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`rate(%s{%s=%q,%s=%q}[%s]) * 8 / 1e6`,
			profile.MetricIfOutOctetsTotal, profile.LabelDeviceID, ifc.DeviceID, profile.LabelIfName, ifc.Name, rateWin), start, end, stepSec)
	}()
	go func() {
		defer wg.Done()
		events, _ = s.pg.ListEvents(ctx, "", ifID, "", 20)
	}()
	wg.Wait()

	writeJSON(w, http.StatusOK, map[string]any{
		"granularity_sec": stepSec,
		"minutes":         mins,
		"series": []domain.TelemetrySeries{
			{Name: "入方向速率", Unit: "Mbps", Points: inPts},
			{Name: "出方向速率", Unit: "Mbps", Points: outPts},
		},
		"events": events,
	})
}

func rateWindowForStep(stepSec int) string {
	switch {
	case stepSec <= 10:
		return "30s"
	case stepSec <= 30:
		return "1m"
	case stepSec >= 300:
		return "5m"
	default:
		return "2m"
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	devID := r.URL.Query().Get("device_id")
	ifID := r.URL.Query().Get("interface_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted {
		if devID != "" {
			if roomID, err := s.pg.GetDeviceRoomID(ctx, devID); err == nil && !allowed[roomID] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖机房设备告警"})
				return
			}
		}
		if ifID != "" {
			if roomID, err := s.pg.GetInterfaceRoomID(ctx, ifID); err == nil && !allowed[roomID] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖机房接口告警"})
				return
			}
		}
	}
	evs, err := s.pg.ListEvents(ctx, devID, ifID, r.URL.Query().Get("severity"), limit)
	if err != nil {
		writeInternalError(w, "events.list", err)
		return
	}
	if restricted {
		devRooms := make(map[string]string)
		if devs, dErr := s.pg.ListDevices(ctx, "", ""); dErr == nil {
			for _, d := range devs {
				devRooms[d.ID] = d.RoomID
			}
		}
		filtered := make([]domain.Event, 0, len(evs))
		for _, ev := range evs {
			roomID := ""
			if ev.LocationID != nil && *ev.LocationID != "" {
				roomID = *ev.LocationID
			} else if ev.DeviceID != nil {
				roomID = devRooms[*ev.DeviceID]
			}
			if roomID != "" && allowed[roomID] {
				filtered = append(filtered, ev)
			}
		}
		evs = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": evs})
}

func (s *Server) handleAckEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid event id"})
		return
	}
	locID, err := s.pg.GetEventLocationID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "event not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权确认非管辖机房告警"})
		return
	}
	user := c.Username
	if err := s.pg.AckEvent(ctx, id, user); err != nil {
		writeInternalError(w, "events.ack", err)
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]string{"status": "acked"})
}

func (s *Server) handleResolveEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid event id"})
		return
	}
	locID, err := s.pg.GetEventLocationID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "event not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权解除非管辖机房告警"})
		return
	}
	user := c.Username
	if err := s.pg.ResolveEvent(ctx, id, user); err != nil {
		writeInternalError(w, "events.resolve", err)
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]string{"status": "resolved"})
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListProfiles(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCollectors(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListCollectors(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleClusterStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.pg.GetClusterStatus(r.Context(), s.cluster.NodeID())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDrill(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Kind) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing kind"})
		return
	}
	actor := ClaimsFromContext(r.Context()).Username
	ev, err := s.sim.TriggerDrill(r.Context(), body.Kind, actor)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	writeJSON(w, http.StatusOK, map[string]any{"event": ev, "served_by": s.cluster.NodeID()})
}
