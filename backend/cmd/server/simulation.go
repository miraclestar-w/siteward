package main

import (
	"context"
	"dcim/internal/api"
)

type simulationEngine interface {
	api.Simulator
	Start(context.Context)
	BackfillDemoTelemetry(context.Context)
}
