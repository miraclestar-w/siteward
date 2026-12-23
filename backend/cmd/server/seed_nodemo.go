//go:build nodemo

package main

import (
	"context"
	"log/slog"

	"dcim/internal/simulator"
	"dcim/internal/store"
)

func runDemoSeeds(_ context.Context, _ *store.PGStore, _ string) {
	slog.Info("production nodemo build: skipping built-in demo fixtures", "component", "seed")
}

func startMockTargetsIfEnabled(_ context.Context, _ *store.PGStore, _ string, _ bool) {}

func seedDemoTelemetryIfEnabled(_ context.Context, _ *simulator.Engine, _ bool) {}
