package cluster

import (
	"testing"
	"time"
)

func TestComputeQuorum(t *testing.T) {
	cases := []struct {
		total, healthy int
		want           bool
	}{
		{0, 0, false},
		{1, 1, true},
		{2, 2, true},
		{2, 1, false},
		{3, 2, true},
		{3, 1, false},
	}
	for _, tc := range cases {
		if got := ComputeQuorum(tc.total, tc.healthy); got != tc.want {
			t.Fatalf("ComputeQuorum(%d,%d) = %v, want %v", tc.total, tc.healthy, got, tc.want)
		}
	}
}

func TestLeaderAutoStepsDownBeforeLeaseExpiry(t *testing.T) {
	m := &Manager{}
	m.isLeader.Store(true)
	// Valid deadline well beyond safety margin -> still leader
	m.leaseDeadlineNs.Store(time.Now().Add(4 * time.Second).UnixNano())
	if !m.IsLeader() {
		t.Fatal("expected IsLeader=true when deadline is 4s away")
	}

	// Deadline within safety margin (500ms < 1s) -> must step down immediately to prevent split-brain
	m.leaseDeadlineNs.Store(time.Now().Add(500 * time.Millisecond).UnixNano())
	if m.IsLeader() {
		t.Fatal("expected IsLeader=false when inside safety margin before expiry")
	}

	// Monotonic deadline step-down MUST fire even if wall-clock deadline appears 10s in future (simulating NTP backward jump)
	m2 := &Manager{startedAt: time.Now().Add(-10 * time.Second)}
	m2.isLeader.Store(true)
	m2.leaseDeadlineNs.Store(time.Now().Add(10 * time.Second).UnixNano())
	m2.leaseMonoDeadline.Store(int64(10*time.Second + 500*time.Millisecond))
	if m2.IsLeader() {
		t.Fatal("expected monotonic lease deadline to force step-down even when wall clock stepped backward")
	}
}
