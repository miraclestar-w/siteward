//go:build notelemetry

package store

import (
	"errors"
	"time"

	"dcim/internal/domain"
)

// ErrTelemetryPruned is returned when embedded TSDB is requested in a `-tags notelemetry` binary.
var ErrTelemetryPruned = errors.New("embedded TSDB pruned at compile time (-tags notelemetry)")

// EmbeddedTSDB is a zero-dependency stub used when SiteWard is compiled in pure-governance mode (`-tags notelemetry`).
type EmbeddedTSDB struct{}

func NewEmbeddedTSDB(_ string) (*EmbeddedTSDB, error) {
	return nil, ErrTelemetryPruned
}

func NewEmbeddedTSDBWithRetention(_ string, _ int) (*EmbeddedTSDB, error) {
	return nil, ErrTelemetryPruned
}

func (e *EmbeddedTSDB) RetentionDays() int                   { return 0 }
func (e *EmbeddedTSDB) SeriesCount() int                     { return 0 }
func (e *EmbeddedTSDB) DiskUsageBytes() int64                { return 0 }
func (e *EmbeddedTSDB) Close() error                         { return nil }
func (e *EmbeddedTSDB) ImportPrometheusLines(_ string) error { return nil }
func (e *EmbeddedTSDB) QueryRange(_ string, _, _ time.Time, _ int) ([]domain.TimePoint, error) {
	return []domain.TimePoint{}, nil
}
func (e *EmbeddedTSDB) QueryInstantMap(_, _ string) (map[string]float64, error) {
	return map[string]float64{}, nil
}
