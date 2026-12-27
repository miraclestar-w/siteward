//go:build nodemo

package main

import (
	"context"
	"dcim/internal/cluster"
	"dcim/internal/domain"
	"dcim/internal/store"
	"errors"
)

type disabledSimulation struct{}

func (disabledSimulation) Start(context.Context)                 {}
func (disabledSimulation) BackfillDemoTelemetry(context.Context) {}
func (disabledSimulation) TriggerDrill(context.Context, string, string) (*domain.Event, error) {
	return nil, errors.New("demo features were compiled out")
}
func demoCompiledIn() bool { return false }
func newSimulation(*store.PGStore, *store.VMClient, *store.Bus, *cluster.Manager, string) simulationEngine {
	return disabledSimulation{}
}
