//go:build !nodemo

package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"strconv"

	"dcim/internal/mocktarget"
	"dcim/internal/simulator"
	"dcim/internal/store"
)

func runDemoSeeds(ctx context.Context, pg *store.PGStore, _ string) {
	if err := pg.SeedDemoData(ctx); err != nil {
		fatalLog("seed demo data failed", "component", "seed", "error", err)
	}
	if err := pg.SeedScalePack5x(ctx); err != nil {
		fatalLog("seed 5x scale data failed", "component", "seed", "error", err)
	}
	if err := pg.EnsureMultiFloorTopology(ctx); err != nil {
		slog.Warn("ensure multi-floor topology failed", "component", "seed", "error", err)
	}
	if err := pg.EnsureSecurityDevices(ctx); err != nil {
		slog.Warn("ensure security devices failed", "component", "seed", "error", err)
	}
	if err := pg.EnsureInfraAndPowerTopology(ctx); err != nil {
		slog.Warn("ensure infra & power topology failed", "component", "seed", "error", err)
	}
	if err := pg.EnsurePrimaryUPSBatteries(ctx); err != nil {
		slog.Warn("ensure primary ups batteries failed", "component", "seed", "error", err)
	}
	if err := pg.EnsurePeerInterfaceLinks(ctx); err != nil {
		slog.Warn("ensure peer interface links failed", "component", "seed", "error", err)
	}
	if err := pg.EnsureStackTopology(ctx); err != nil {
		slog.Warn("ensure stack topology failed", "component", "seed", "error", err)
	}
	if err := pg.SeedGovernanceDemoData(ctx); err != nil {
		fatalLog("seed governance demo data failed", "component", "seed", "error", err)
	}
	if err := pg.EnsureGovernanceSites(ctx); err != nil {
		slog.Warn("ensure governance sites failed", "component", "seed", "error", err)
	}
	if err := pg.SeedEnhancementDemoData(ctx); err != nil {
		fatalLog("seed enhancement demo data failed", "component", "seed", "error", err)
	}
	if err := pg.SeedWikiDemoData(ctx); err != nil {
		slog.Warn("seed wiki demo data failed", "component", "seed", "error", err)
	}
}

func startMockTargetsIfEnabled(ctx context.Context, pg *store.PGStore, _ string, enabled bool) {
	if !enabled {
		return
	}
	srv, err := mocktarget.Start(ctx, "127.0.0.1:11610", "127.0.0.1:12222")
	if err != nil {
		srv, err = mocktarget.Start(ctx, "127.0.0.1:0", "127.0.0.1:0")
		if err != nil {
			slog.Warn("mock target start failed", "component", "mocktarget", "error", err)
			return
		}
	}
	snmpHost, snmpPortStr, _ := net.SplitHostPort(srv.SNMPAddr)
	sshHost, sshPortStr, _ := net.SplitHostPort(srv.SSHAddr)
	snmpPort, _ := strconv.Atoi(snmpPortStr)
	sshPort, _ := strconv.Atoi(sshPortStr)

	protoPatch, _ := json.Marshal(map[string]any{
		"poll_enabled": true,
		"snmp_host":    snmpHost,
		"snmp_port":    snmpPort,
		"community":    "public",
		"ssh_host":     sshHost,
		"ssh_port":     sshPort,
		"ssh_user":     "siteward",
		"ssh_password": "siteward123",
	})
	_, _ = pg.Pool.Exec(ctx, `
		UPDATE devices
		SET protocol_cfg = COALESCE(protocol_cfg, '{}'::jsonb) || $1::jsonb
		WHERE id = (
			SELECT d.id FROM devices d
			JOIN device_profiles p ON p.id = d.profile_id
			ORDER BY CASE
				WHEN d.name = 'BJ-A1F-IDF-R01-CORE-M1' THEN 0
				WHEN p.category IN ('switch', 'router') THEN 1
				ELSE 2
			END, d.name
			LIMIT 1
		)`, protoPatch)
	slog.Info("mock hardware targets ready", "component", "mocktarget", "snmp_addr", srv.SNMPAddr, "ssh_addr", srv.SSHAddr)
}

func seedDemoTelemetryIfEnabled(ctx context.Context, sim *simulator.Engine, enabled bool) {
	if !enabled || sim == nil {
		return
	}
	go sim.BackfillDemoTelemetry(ctx)
}
