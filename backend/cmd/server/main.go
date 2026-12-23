package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"dcim/internal/api"
	"dcim/internal/cluster"
	"dcim/internal/poller"
	"dcim/internal/profile"
	"dcim/internal/simulator"
	"dcim/internal/store"
)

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
	listenAddr := envOr("LISTEN_ADDR", ":8081")
	advertiseURL := envOr("NODE_ADVERTISE_URL", "http://127.0.0.1"+listenAddr)
	peerURLs := strings.Split(envOr("PEER_URLS", ""), ",")
	dsn := envOr("DATABASE_URL", "postgres://dcim:dcim_dev_password@127.0.0.1:5432/dcim?sslmode=disable")
	enableTelemetry := envOr("ENABLE_TELEMETRY", "true") == "true"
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
	seedDemo := envOr("SEED_DEMO", "false") == "true"

	if envMode == "production" {
		if len(jwtSecret) < 24 {
			log.Fatalf("[%s] FATAL: ENV=production requires JWT_SECRET (>= 24 chars)", nodeID)
		}
		if len(peerSecret) < 16 {
			log.Fatalf("[%s] FATAL: ENV=production requires CLUSTER_PEER_SECRET (>= 16 chars)", nodeID)
		}
	} else {
		if jwtSecret == "" {
			jwtSecret = "dcim-local-dev-jwt-secret-only"
			log.Printf("[%s] WARN: using local dev JWT_SECRET; set ENV=production + strong JWT_SECRET in prod", nodeID)
		}
		if peerSecret == "" {
			peerSecret = "dcim-local-dev-peer-secret"
		}
	}

	pg, err := store.NewPGStore(ctx, dsn)
	if err != nil {
		log.Fatalf("[%s] postgres init failed: %v", nodeID, err)
	}
	defer pg.Close()

	migFiles := []string{
		"001_init.sql",
		"002_governance.sql",
		"003_enhancements.sql",
		"004_security_devices.sql",
		"005_infra_ap_ac_odf_ups_bat.sql",
		"006_governance_v2.sql",
		"007_wiki_knowledge.sql",
		"008_wiki_page_versions.sql",
		"009_partition_and_scale.sql",
		"010_wiki_manual_edit.sql",
	}
	if err := pg.RunMigrations(ctx, migrationsDir, migFiles); err != nil {
		log.Fatalf("[%s] %v", nodeID, err)
	}
	if evArch, auArch, maintErr := pg.RunScaleMaintenance(ctx); maintErr != nil {
		log.Printf("[%s] scale maintenance warn: %v", nodeID, maintErr)
	} else if evArch > 0 || auArch > 0 {
		log.Printf("[%s] scale maintenance archived %d events and %d audit logs", nodeID, evArch, auArch)
	}
	profilesDir := filepath.Join(catalogDir, "profiles")
	reg, err := profile.LoadDir(profilesDir)
	if err != nil {
		log.Fatalf("[%s] load profiles failed: %v", nodeID, err)
	}
	if err := pg.SyncProfiles(ctx, reg.All()); err != nil {
		log.Fatalf("[%s] sync profiles failed: %v", nodeID, err)
	}
	if seedDemo {
		runDemoSeeds(ctx, pg, nodeID)
	}
	enableMockTargets := envMode != "production" && enableTelemetry && seedDemo && envOr("ENABLE_MOCK_TARGETS", "true") == "true"
	startMockTargetsIfEnabled(ctx, pg, nodeID, enableMockTargets)

	var vm *store.VMClient
	if enableTelemetry {
		var tsdbErr error
		vm, tsdbErr = store.NewMetricsClientWithConfig(vmURL, tsdbDir, tsdbRetentionDays)
		if tsdbErr != nil {
			log.Printf("[%s] warning: metrics store init failed (%v), continuing degraded", nodeID, tsdbErr)
		} else {
			defer func() { _ = vm.Close() }()
		}
	}

	var bus *store.Bus
	if enableTelemetry {
		if natsURL != "" {
			b, err := store.NewBus(natsURL)
			if err != nil {
				log.Printf("[%s] warning: external nats unavailable (%v), falling back to embedded LocalBus", nodeID, err)
				bus = store.NewLocalBus()
			} else {
				bus = b
			}
		} else {
			bus = store.NewLocalBus()
		}
		defer bus.Close()
	}

	cm := cluster.NewManager(nodeID, advertiseURL, peerURLs, peerSecret, pg, vm, bus)
	go cm.Start(ctx)

	batch := store.NewBatchIngestor(pg, bus, nodeID)
	defer batch.Close()

	var collector *poller.Collector
	if enablePoller {
		pollerWorkers := 32
		if pw, convErr := strconv.Atoi(envOr("POLLER_WORKERS", "32")); convErr == nil && pw >= 4 && pw <= 256 {
			pollerWorkers = pw
		}
		collector = poller.NewCollector(pg, vm, bus, batch, cm, pollIntervalSec, trapListenAddr)
		collector.SetWorkers(pollerWorkers)
		go collector.Start(ctx)
	}

	sim := simulator.NewEngine(pg, vm, bus, cm, webhookURL)
	if enableSim {
		go sim.Start(ctx)
	} else if enableTelemetry && seedDemo {
		seedDemoTelemetryIfEnabled(ctx, sim, true)
	}

	auth := api.NewAuthManager(jwtSecret, peerSecret)
	if envOr("DEMO_NO_AUTH", "false") == "true" {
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
		log.Printf("[%s] DEMO_NO_AUTH=true: passwordless demo access enabled (user=%s role=%s)", nodeID, demoClaims.Username, demoClaims.Role)
	}
	srv := api.NewServer(pg, vm, bus, cm, sim, auth, catalogDir, uploadDir, enableSim, enableTelemetry, allowedOrigins)
	srv.SetRuntimeEngines(batch, collector)

	httpSrv := &http.Server{
		Addr:              listenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[%s] Workplace Governance & DCIM server listening on %s (env=%s, telemetry=%v, sim=%v, seed=%v, profiles=%d)",
			nodeID, listenAddr, envMode, enableTelemetry, enableSim, seedDemo, len(reg.All()))
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[%s] listen failed: %v", nodeID, err)
		}
	}()

	<-ctx.Done()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()
	_ = httpSrv.Shutdown(shutCtx)
	log.Printf("[%s] shutdown complete", nodeID)
}
