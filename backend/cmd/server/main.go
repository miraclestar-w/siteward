package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"dcim/internal/api"
	"dcim/internal/cluster"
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
	if enableTelemetry {
		vmURL = envOr("VM_URL", "http://127.0.0.1:8428")
		natsURL = envOr("NATS_URL", "nats://127.0.0.1:4222")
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

	// Guard migrations & profile sync with PostgreSQL advisory lock so multi-node boot has zero race conditions
	if _, err := pg.Pool.Exec(ctx, `SELECT pg_advisory_lock(7042001)`); err != nil {
		log.Fatalf("[%s] advisory lock failed: %v", nodeID, err)
	}
	for _, mig := range []string{"001_init.sql", "002_governance.sql", "003_enhancements.sql", "004_security_devices.sql", "005_infra_ap_ac_odf_ups_bat.sql"} {
		migPath := filepath.Join(migrationsDir, mig)
		if _, statErr := os.Stat(migPath); statErr == nil {
			if err := pg.ApplyMigrationFile(ctx, migPath); err != nil {
				log.Fatalf("[%s] apply migration %s failed: %v", nodeID, mig, err)
			}
		}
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
		if err := pg.SeedDemoData(ctx); err != nil {
			log.Fatalf("[%s] seed demo data failed: %v", nodeID, err)
		}
		if err := pg.SeedScalePack5x(ctx); err != nil {
			log.Fatalf("[%s] seed 5x scale data failed: %v", nodeID, err)
		}
		if err := pg.EnsureMultiFloorTopology(ctx); err != nil {
			log.Printf("[%s] warn: ensure multi-floor topology: %v", nodeID, err)
		}
		if err := pg.EnsureSecurityDevices(ctx); err != nil {
			log.Printf("[%s] warn: ensure security devices: %v", nodeID, err)
		}
		if err := pg.EnsureInfraAndPowerTopology(ctx); err != nil {
			log.Printf("[%s] warn: ensure infra & power topology: %v", nodeID, err)
		}
		if err := pg.EnsurePrimaryUPSBatteries(ctx); err != nil {
			log.Printf("[%s] warn: ensure primary ups batteries: %v", nodeID, err)
		}
		if err := pg.EnsurePeerInterfaceLinks(ctx); err != nil {
			log.Printf("[%s] warn: ensure peer interface links: %v", nodeID, err)
		}
		if err := pg.EnsureStackTopology(ctx); err != nil {
			log.Printf("[%s] warn: ensure stack topology: %v", nodeID, err)
		}
		if err := pg.SeedGovernanceDemoData(ctx); err != nil {
			log.Fatalf("[%s] seed governance demo data failed: %v", nodeID, err)
		}
		if err := pg.SeedEnhancementDemoData(ctx); err != nil {
			log.Fatalf("[%s] seed enhancement demo data failed: %v", nodeID, err)
		}
	}
	_, _ = pg.Pool.Exec(ctx, `SELECT pg_advisory_unlock(7042001)`)

	vm := store.NewVMClient(vmURL)
	var bus *store.Bus
	if natsURL != "" {
		b, err := store.NewBus(natsURL)
		if err != nil {
			log.Printf("[%s] warning: nats unavailable (%v), continuing without pubsub", nodeID, err)
		} else {
			bus = b
			defer bus.Close()
		}
	}

	cm := cluster.NewManager(nodeID, advertiseURL, peerURLs, peerSecret, pg, vm, bus)
	go cm.Start(ctx)

	sim := simulator.NewEngine(pg, vm, bus, cm, webhookURL)
	if enableSim {
		go sim.Start(ctx)
	}

	auth := api.NewAuthManager(jwtSecret, peerSecret)
	srv := api.NewServer(pg, vm, bus, cm, sim, auth, catalogDir, uploadDir, enableSim, enableTelemetry, allowedOrigins)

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
