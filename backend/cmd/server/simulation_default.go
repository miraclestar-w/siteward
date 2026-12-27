//go:build !nodemo

package main

import (
	"dcim/internal/cluster"
	"dcim/internal/simulator"
	"dcim/internal/store"
)

func demoCompiledIn() bool { return true }
func newSimulation(pg *store.PGStore, vm *store.VMClient, bus *store.Bus, cm *cluster.Manager, url string) simulationEngine {
	return simulator.NewEngine(pg, vm, bus, cm, url)
}
