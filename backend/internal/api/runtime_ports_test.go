package api

import (
	"context"
	"dcim/internal/domain"
	"testing"
)

type fakeClusterRuntime struct{}

func (fakeClusterRuntime) NodeID() string { return "fixture-node" }
func (fakeClusterRuntime) IsLeader() bool { return true }
func (fakeClusterRuntime) SelfHealth(context.Context) domain.PeerHealthPayload {
	return domain.PeerHealthPayload{NodeID: "fixture-node", PgOK: true}
}

type fakeCollectorRuntime struct{}

func (fakeCollectorRuntime) Stats() domain.CollectorStats {
	return domain.CollectorStats{CyclesTotal: 7, SamplesWritten: 12}
}

type fakeSchedulerRuntime struct{}

func (fakeSchedulerRuntime) Stats() domain.SchedulerStats {
	return domain.SchedulerStats{RectScansTotal: 3, ConfigBackupsTotal: 5}
}

func TestRuntimeSnapshotWithIndependentPorts(t *testing.T) {
	s := &Server{cluster: fakeClusterRuntime{}}
	s.SetRuntimeEngines(nil, fakeCollectorRuntime{})
	s.SetScheduler(fakeSchedulerRuntime{})
	snapshot := s.collectRuntimeSnapshot()
	if snapshot.NodeID != "fixture-node" || !snapshot.IsLeader || !snapshot.HasPoller || snapshot.PollerCyclesTotal != 7 || snapshot.PollerSamplesWritten != 12 || !snapshot.HasScheduler || snapshot.SchedRectScans != 3 || snapshot.SchedConfigBackups != 5 {
		t.Fatalf("runtime port snapshot: %+v", snapshot)
	}
	s.SetRuntimeEngines(nil, nil)
	s.SetScheduler(nil)
	snapshot = s.collectRuntimeSnapshot()
	if snapshot.HasPoller || snapshot.HasScheduler {
		t.Fatalf("disabled engines still present: %+v", snapshot)
	}
}
