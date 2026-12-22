//go:build !nodemo

package main

import (
	"context"
	"log"

	"dcim/internal/store"
)

func runDemoSeeds(ctx context.Context, pg *store.PGStore, nodeID string) {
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
	if err := pg.EnsureGovernanceSites(ctx); err != nil {
		log.Printf("[%s] warn: ensure governance sites: %v", nodeID, err)
	}
	if err := pg.SeedEnhancementDemoData(ctx); err != nil {
		log.Fatalf("[%s] seed enhancement demo data failed: %v", nodeID, err)
	}
	if err := pg.SeedWikiDemoData(ctx); err != nil {
		log.Printf("[%s] warn: seed wiki demo data: %v", nodeID, err)
	}
}
