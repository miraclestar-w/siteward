package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"dcim/internal/api"
	"dcim/internal/cluster"
	"dcim/internal/domain"
	"dcim/internal/notify"
	"dcim/internal/obs"
	"dcim/internal/poller"
	"dcim/internal/profile"
	"dcim/internal/scheduler"
	"dcim/internal/store"
)

func fatalLog(msg string, args ...any) {
	slog.Error(msg, args...)
	os.Exit(1)
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	envMode := envOr("ENV", "development")
	nodeID := envOr("NODE_ID", "dcim-node-1")
	obs.InitLogger(obs.LogConfig{
		Env:    envMode,
		Format: os.Getenv("LOG_FORMAT"),
		Level:  os.Getenv("LOG_LEVEL"),
		NodeID: nodeID,
	})
	listenAddr := envOr("LISTEN_ADDR", ":8081")
	advertiseURL := envOr("NODE_ADVERTISE_URL", "http://127.0.0.1"+listenAddr)
	peerURLs := strings.Split(envOr("PEER_URLS", ""), ",")
	dsn := envOr("DATABASE_URL", "postgres://dcim:dcim_dev_password@127.0.0.1:5432/dcim?sslmode=disable")
	if !telemetryCompiledIn() && envOr("ENABLE_TELEMETRY", "false") == "true" {
		fatalLog("telemetry was compiled out; use a full build", "component", "bootstrap")
	}
	enableTelemetry := telemetryCompiledIn() && envOr("ENABLE_TELEMETRY", "false") == "true"
	if !telemetryCompiledIn() {
		slog.Info("pure-governance notelemetry build active: embedded TSDB/poller/simulator disabled", "component", "bootstrap")
	}
	vmURL := ""
	natsURL := ""
	tsdbDir := envOr("TSDB_DIR", filepath.Join("data", "tsdb"))
	tsdbRetentionDays := 7
	if v, convErr := strconv.Atoi(envOr("TSDB_RETENTION_DAYS", "7")); convErr == nil && v >= 1 && v <= 365 {
		tsdbRetentionDays = v
	}
	trapListenAddr := envOr("TRAP_LISTEN_ADDR", "")
	enablePoller := enableTelemetry && envOr("ENABLE_POLLER", "true") == "true"
	pollIntervalSec := 15
	if v, convErr := strconv.Atoi(envOr("POLL_INTERVAL_SEC", "15")); convErr == nil && v >= 5 && v <= 300 {
		pollIntervalSec = v
	}
	if enableTelemetry {
		// Built-in embedded tstorage TSDB + in-process LocalBus are used by default when VM_URL / NATS_URL are empty.
		vmURL = strings.TrimSpace(os.Getenv("VM_URL"))
		natsURL = strings.TrimSpace(os.Getenv("NATS_URL"))
	}
	catalogDir := envOr("CATALOG_DIR", filepath.Join("..", "catalog"))
	uploadDir := envOr("UPLOAD_DIR", filepath.Join("data", "uploads"))
	migrationsDir := envOr("MIGRATIONS_DIR", "migrations")
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	peerSecret := strings.TrimSpace(os.Getenv("CLUSTER_PEER_SECRET"))
	allowedOrigins := strings.Split(envOr("ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,http://localhost:8080"), ",")
	webhookURL := envOr("ALERT_WEBHOOK_URL", "")
	enableSim := enableTelemetry && envOr("ENABLE_SIMULATOR", "false") == "true"
	if envOr("ENABLE_CONFIG_AUTO_BACKUP", "false") == "true" && strings.TrimSpace(os.Getenv("SSH_KNOWN_HOSTS_FILE")) == "" {
		fatalLog("automatic read-only SSH backup requires a known-hosts file", "component", "bootstrap")
	}
	seedDemo := envOr("SEED_DEMO", "false") == "true"
	if !demoCompiledIn() && (seedDemo || enableSim) {
		fatalLog("demo features were compiled out", "component", "bootstrap")
	}

	demoNoAuth := envOr("DEMO_NO_AUTH", "false") == "true"
	allowDemoNoAuthInProd := envOr("ALLOW_DEMO_NO_AUTH_IN_PROD", "false") == "true"

	if envMode == "production" {
		if len(jwtSecret) < 24 {
			fatalLog("production requires JWT_SECRET (>= 24 chars)", "component", "bootstrap")
		}
		if len(peerSecret) < 16 {
			fatalLog("production requires CLUSTER_PEER_SECRET (>= 16 chars)", "component", "bootstrap")
		}
		if demoNoAuth && !allowDemoNoAuthInProd {
			fatalLog("production forbids DEMO_NO_AUTH=true (set ALLOW_DEMO_NO_AUTH_IN_PROD=true ONLY for public demo sandboxes)", "component", "bootstrap")
		}
	} else {
		if jwtSecret == "" {
			jwtSecret = "dcim-local-dev-jwt-secret-only"
			slog.Warn("using local dev JWT_SECRET; set ENV=production + strong JWT_SECRET in prod", "component", "bootstrap")
		}
		if peerSecret == "" {
			peerSecret = "dcim-local-dev-peer-secret"
		}
	}

	databasePurpose := envOr("SITEWARD_DATABASE_PURPOSE", envMode)
	if databasePurpose == "production" {
		seedDemo = false
	}
	pg, err := store.NewPGStoreForPurpose(ctx, dsn, databasePurpose)
	if err != nil {
		fatalLog("postgres init failed", "component", "bootstrap", "error", err)
	}
	defer pg.Close()

	if err := pg.RunMigrations(ctx, migrationsDir, store.DefaultMigrationFiles); err != nil {
		fatalLog("database migration failed", "component", "bootstrap", "error", err)
	}
	if evArch, auArch, maintErr := pg.RunScaleMaintenance(ctx); maintErr != nil {
		slog.Warn("startup scale maintenance warning", "component", "maintenance", "error", maintErr)
	} else if evArch > 0 || auArch > 0 {
		slog.Info("startup scale maintenance archived records", "component", "maintenance", "events_archived", evArch, "audit_logs_archived", auArch)
	}
	profilesDir := filepath.Join(catalogDir, "profiles")
	reg, err := profile.LoadDir(profilesDir)
	if err != nil {
		fatalLog("load profiles failed", "component", "bootstrap", "error", err)
	}
	if err := pg.SyncProfiles(ctx, reg.All()); err != nil {
		fatalLog("sync profiles failed", "component", "bootstrap", "error", err)
	}
	if seedDemo {
		runDemoSeeds(ctx, pg, nodeID)
	}
	if bootPass := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"); strings.TrimSpace(bootPass) != "" {
		bootUser := envOr("BOOTSTRAP_ADMIN_USER", "admin")
		created, bootErr := pg.EnsureBootstrapAdmin(ctx, bootUser, bootPass)
		if bootErr != nil {
			fatalLog("bootstrap admin failed", "component", "bootstrap", "error", bootErr)
		}
		if created {
			slog.Info("bootstrapped initial production admin account", "component", "bootstrap", "username", bootUser)
		}
	}
	enableMockTargets := envMode != "production" && enableTelemetry && seedDemo && envOr("ENABLE_MOCK_TARGETS", "true") == "true"
	startMockTargetsIfEnabled(ctx, pg, nodeID, enableMockTargets)

	var vm *store.VMClient
	if enableTelemetry {
		var tsdbErr error
		vm, tsdbErr = store.NewMetricsClientWithConfig(vmURL, tsdbDir, tsdbRetentionDays)
		if tsdbErr != nil {
			slog.Warn("metrics store init failed, continuing degraded", "component", "tsdb", "error", tsdbErr)
		} else {
			defer func() { _ = vm.Close() }()
		}
	}

	var bus *store.Bus
	if enableTelemetry {
		if natsURL != "" {
			b, err := store.NewBus(natsURL)
			if err != nil {
				slog.Warn("external nats unavailable, falling back to embedded LocalBus", "component", "bus", "error", err)
				bus = store.NewLocalBus()
			} else {
				bus = b
			}
		} else {
			bus = store.NewLocalBus()
		}
		defer bus.Close()
	}

	bgCtx, bgCancel := context.WithCancel(context.Background())
	var bgWG sync.WaitGroup

	cm := cluster.NewManager(nodeID, advertiseURL, peerURLs, peerSecret, pg, vm, bus)
	bgWG.Add(1)
	go func() {
		defer bgWG.Done()
		cm.Start(bgCtx)
	}()

	// Leader-only background scheduler: overdue rectification escalation, opt-in read-only config baseline, & PG partition maintenance
	rectIntMin := 30
	if v, convErr := strconv.Atoi(envOr("SCHED_RECT_INTERVAL_MIN", "30")); convErr == nil && v >= 5 && v <= 1440 {
		rectIntMin = v
	}
	cfgIntHours := 6
	if v, convErr := strconv.Atoi(envOr("SCHED_CONFIG_BACKUP_HOURS", "6")); convErr == nil && v >= 1 && v <= 168 {
		cfgIntHours = v
	}
	sched := scheduler.New(pg, bus, cm, scheduler.Config{
		RectificationInterval: time.Duration(rectIntMin) * time.Minute,
		ConfigBackupInterval:  time.Duration(cfgIntHours) * time.Hour,
		MaintenanceInterval:   6 * time.Hour,
		EnableGlobalAutoSSH:   envOr("ENABLE_CONFIG_AUTO_BACKUP", "false") == "true",
	})
	bgWG.Add(1)
	go func() {
		defer bgWG.Done()
		sched.Start(bgCtx)
	}()

	batch := store.NewBatchIngestor(pg, bus, nodeID)

	var collector *poller.Collector
	if enablePoller {
		pollerWorkers := 32
		if pw, convErr := strconv.Atoi(envOr("POLLER_WORKERS", "32")); convErr == nil && pw >= 4 && pw <= 256 {
			pollerWorkers = pw
		}
		collector = poller.NewCollector(pg, vm, bus, batch, cm, pollIntervalSec, trapListenAddr)
		collector.SetWorkers(pollerWorkers)
		bgWG.Add(1)
		go func() {
			defer bgWG.Done()
			collector.Start(bgCtx)
		}()
	}

	sim := newSimulation(pg, vm, bus, cm, webhookURL)
	if webhookURL != "" {
		bgWG.Add(1)
		go func() { defer bgWG.Done(); notify.New(pg, cm, webhookURL).Start(bgCtx) }()
	}
	if enableSim {
		bgWG.Add(1)
		go func() {
			defer bgWG.Done()
			sim.Start(bgCtx)
		}()
	} else if enableTelemetry && seedDemo {
		seedDemoTelemetryIfEnabled(ctx, sim, true)
	}

	auth := api.NewAuthManager(jwtSecret, peerSecret)
	if demoNoAuth {
		demoClaims := &api.Claims{
			UserID:      "demo-admin",
			Username:    "admin",
			DisplayName: "演示管理员",
			Role:        "admin",
		}
		if u, uErr := pg.GetUserByUsername(ctx, "admin"); uErr == nil && u.IsActive {
			demoClaims.UserID = u.ID
			demoClaims.Username = u.Username
			demoClaims.DisplayName = u.DisplayName
			demoClaims.Role = u.Role
			if u.VendorID != nil {
				demoClaims.VendorID = *u.VendorID
			}
			demoClaims.SiteScopes = u.SiteScopes
		}
		auth.SetDemoNoAuth(demoClaims)
		slog.Warn("passwordless demo access enabled", "component", "auth", "user", demoClaims.Username, "role", demoClaims.Role)
	}
	srv := api.NewServer(pg, vm, bus, cm, sim, auth, catalogDir, uploadDir, enableSim, enableTelemetry, allowedOrigins)
	srv.SetRuntimeEngines(batch, nil)
	if collector != nil {
		srv.SetRuntimeEngines(batch, collector)
	}
	srv.SetScheduler(sched)
	srv.SetReadOnlyConfigFetcher(func(ctx context.Context, dev domain.Device, user, pass string) (*domain.ConfigSnapshot, bool, error) {
		return poller.FetchReadOnlyConfigSnapshot(ctx, pg, dev, user, pass)
	})
	if metricsToken := strings.TrimSpace(os.Getenv("METRICS_TOKEN")); metricsToken != "" {
		srv.SetMetricsToken(metricsToken)
	}

	httpSrv := &http.Server{
		Addr:              listenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("SiteWard server listening",
			"component", "http",
			"listen_addr", listenAddr,
			"env", envMode,
			"telemetry", enableTelemetry,
			"simulator", enableSim,
			"seed_demo", seedDemo,
			"profiles", len(reg.All()),
		)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatalLog("http listen failed", "component", "http", "error", err)
		}
	}()

	<-ctx.Done()
	// 1. Drain in-flight HTTP requests first
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()
	_ = httpSrv.Shutdown(shutCtx)

	// 2. Stop background workers (cluster HA, poller, simulator) and wait for clean exit
	bgCancel()
	bgWG.Wait()

	// 3. Flush remaining queued events/ISP metrics while PG/Bus are still open
	batch.Close()
	slog.Info("shutdown complete", "component", "bootstrap")
}
