//go:build nodemo

package main

import (
	"context"
	"log"

	"dcim/internal/simulator"
	"dcim/internal/store"
)

func runDemoSeeds(_ context.Context, _ *store.PGStore, nodeID string) {
	log.Printf("[%s] production nodemo build: skipping built-in demo fixtures", nodeID)
}

func startMockTargetsIfEnabled(_ context.Context, _ *store.PGStore, _ string, _ bool) {}

func seedDemoTelemetryIfEnabled(_ context.Context, _ *simulator.Engine, _ bool) {}
