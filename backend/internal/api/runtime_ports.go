package api

import (
	"context"
	"dcim/internal/domain"
)

// Runtime ports expose only the capabilities used by HTTP adapters.
// cmd/server composes the concrete engines and owns their lifecycle.
type ClusterRuntime interface {
	NodeID() string
	IsLeader() bool
	SelfHealth(context.Context) domain.PeerHealthPayload
}
type CollectorRuntime interface{ Stats() domain.CollectorStats }
type SchedulerRuntime interface{ Stats() domain.SchedulerStats }

// ReadOnlyConfigFetcher performs only capture; device authorization stays in HTTP.
type ReadOnlyConfigFetcher func(context.Context, domain.Device, string, string) (*domain.ConfigSnapshot, bool, error)

func (s *Server) SetReadOnlyConfigFetcher(fetch ReadOnlyConfigFetcher) { s.fetchReadOnlyConfig = fetch }
