package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

const (
	LeaderLeaseKey    = "control-plane-leader"
	LeaseTTL          = 6 * time.Second
	RenewInterval     = 2 * time.Second
	LeaseSafetyMargin = 1 * time.Second
	StaleNodeAfter    = 8 * time.Second
)

type PeerHealthPayload = domain.PeerHealthPayload

type Manager struct {
	nodeID       string
	advertiseURL string
	peerURLs     []string
	peerSecret   string
	startedAt    time.Time
	pg           *store.PGStore
	vm           *store.VMClient
	bus          *store.Bus
	httpClient   *http.Client

	isLeader          atomic.Bool
	term              atomic.Int64
	leaseDeadlineNs   atomic.Int64
	leaseMonoDeadline atomic.Int64

	mu          sync.Mutex
	failStreaks map[string]int
}

func NewManager(nodeID, advertiseURL string, peerURLs []string, peerSecret string, pg *store.PGStore, vm *store.VMClient, bus *store.Bus) *Manager {
	cleaned := make([]string, 0, len(peerURLs))
	for _, u := range peerURLs {
		u = strings.TrimSpace(strings.TrimRight(u, "/"))
		if u != "" && u != strings.TrimRight(advertiseURL, "/") {
			cleaned = append(cleaned, u)
		}
	}
	return &Manager{
		nodeID:       nodeID,
		advertiseURL: strings.TrimRight(advertiseURL, "/"),
		peerURLs:     cleaned,
		peerSecret:   peerSecret,
		startedAt:    time.Now(),
		pg:           pg,
		vm:           vm,
		bus:          bus,
		httpClient:   &http.Client{Timeout: 2 * time.Second},
		failStreaks:  make(map[string]int),
	}
}

func (m *Manager) NodeID() string     { return m.nodeID }
func (m *Manager) PeerSecret() string { return m.peerSecret }
func (m *Manager) Term() int64        { return m.term.Load() }

// IsLeader enforces both monotonic local leaseMonoDeadline (immune to NTP jumps) and wall leaseDeadlineNs with safety margin.
func (m *Manager) IsLeader() bool {
	if !m.isLeader.Load() {
		return false
	}
	if mono := m.leaseMonoDeadline.Load(); mono > 0 && !m.startedAt.IsZero() {
		if time.Since(m.startedAt)+LeaseSafetyMargin > time.Duration(mono) {
			m.isLeader.Store(false)
			return false
		}
	}
	if wall := m.leaseDeadlineNs.Load(); wall > 0 {
		if time.Now().Add(LeaseSafetyMargin).After(time.Unix(0, wall)) {
			m.isLeader.Store(false)
			return false
		}
	}
	return m.leaseDeadlineNs.Load() > 0 || m.leaseMonoDeadline.Load() > 0
}

func (m *Manager) SelfHealth(ctx context.Context) PeerHealthPayload {
	pgOK := m.pg.Ping(ctx) == nil
	vmOK := !m.vm.Enabled() || m.vm.Ping(ctx) == nil
	natsOK := m.bus == nil || m.bus.Healthy()
	role := "follower"
	if m.IsLeader() {
		role = "leader"
	}
	return PeerHealthPayload{
		NodeID:       m.nodeID,
		Role:         role,
		Term:         m.Term(),
		ServerTimeMs: time.Now().UnixMilli(),
		PgOK:         pgOK,
		VmOK:         vmOK,
		NatsOK:       natsOK,
	}
}

// Start runs 2s heartbeat, split-brain-safe leader lease renewal (6s TTL), and mutual peer health probing.
func (m *Manager) Start(ctx context.Context) {
	var workers sync.WaitGroup
	for _, job := range []func(context.Context){m.renew, m.heartbeat, m.probeAll} {
		workers.Add(1)
		go func(run func(context.Context)) {
			defer workers.Done()
			ticker := time.NewTicker(RenewInterval)
			defer ticker.Stop()
			for ctx.Err() == nil {
				run(ctx)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}(job)
	}
	workers.Wait()
}
func (m *Manager) renew(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()
	// 1. Leader election / lease renewal with strict step-down on error or expired monotonic deadline
	wasLeader := m.IsLeader()
	attemptStart := time.Now()
	attemptOffset := time.Since(m.startedAt)
	won, term, _, err := m.pg.TryAcquireOrRenewLease(ctx, LeaderLeaseKey, m.nodeID, LeaseTTL)
	if err != nil {
		// Step down immediately if lease cannot be renewed before safety margin
		expiredMono := m.leaseMonoDeadline.Load() > 0 && time.Since(m.startedAt)+LeaseSafetyMargin > time.Duration(m.leaseMonoDeadline.Load())
		expiredWall := time.Now().Add(LeaseSafetyMargin).After(time.Unix(0, m.leaseDeadlineNs.Load()))
		if wasLeader && (expiredMono || expiredWall) {
			slog.Warn("cluster node stepping down from LEADER", "component", "cluster", "node_id", m.nodeID, "error", err)
			m.isLeader.Store(false)
		}
	} else {
		if won {
			m.leaseDeadlineNs.Store(attemptStart.Add(LeaseTTL).UnixNano())
			m.leaseMonoDeadline.Store(int64(attemptOffset + LeaseTTL))
			m.isLeader.Store(true)
		} else {
			m.isLeader.Store(false)
			m.leaseDeadlineNs.Store(0)
			m.leaseMonoDeadline.Store(0)
		}
		prevTerm := m.term.Swap(term)
		if won && !wasLeader {
			slog.Info("cluster node elected LEADER", "component", "cluster", "node_id", m.nodeID, "term", term)
			if prevTerm > 0 || term > 1 {
				ev := &domain.Event{
					EventType: "leader_failover",
					DedupKey:  fmt.Sprintf("leader_failover:%d", term),
					Severity:  "warning",
					Source:    "cluster_ha",
					Summary:   fmt.Sprintf("控制面主节点切换：节点 %s 接管 Leader（任期 Term %d）", m.nodeID, term),
					Detail:    domain.JSONMap{"node_id": m.nodeID, "term": term},
				}
				if err := m.pg.InsertEvent(ctx, ev); err == nil {
					_ = m.bus.Publish("dcim.events.cluster", store.BusMessage{Type: "event", Payload: ev, NodeID: m.nodeID})
				}
			}
		}
	}

}
func (m *Manager) heartbeat(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, RenewInterval)
	defer cancel()
	// 2. Self health & heartbeat registration
	probe, stop := context.WithTimeout(ctx, 750*time.Millisecond)
	self := m.SelfHealth(probe)
	stop()
	status := "healthy"
	if !self.PgOK || !self.VmOK || !self.NatsOK {
		status = "degraded"
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	_ = m.pg.UpsertClusterNode(ctx, domain.ClusterNode{
		NodeID:       m.nodeID,
		AdvertiseURL: m.advertiseURL,
		Role:         self.Role,
		Status:       status,
		Version:      "1.1.0",
		StartedAt:    m.startedAt,
		PgOK:         self.PgOK,
		VmOK:         self.VmOK,
		NatsOK:       self.NatsOK,
		Goroutines:   runtime.NumGoroutine(),
		MemAllocMB:   float64(ms.Alloc) / (1024 * 1024),
		Attrs:        domain.JSONMap{"peer_count": len(m.peerURLs), "term": m.Term()},
	})

	// 3. Leader marks stale nodes unreachable (>8s no heartbeat)
	if m.IsLeader() {
		if dead, err := m.pg.MarkStaleNodesUnreachable(ctx, StaleNodeAfter); err == nil {
			for _, deadID := range dead {
				if deadID == m.nodeID {
					continue
				}
				ev := &domain.Event{
					EventType: "node_offline",
					DedupKey:  "node_offline:" + deadID,
					Severity:  "critical",
					Source:    "cluster_ha",
					Summary:   fmt.Sprintf("集群互检告警：控制面节点 %s 心跳超时已失联", deadID),
					Detail:    domain.JSONMap{"failed_node": deadID, "detected_by": m.nodeID, "term": m.Term()},
				}
				if err := m.pg.InsertEvent(ctx, ev); err == nil {
					_ = m.bus.Publish("dcim.events.cluster", store.BusMessage{Type: "event", Payload: ev, NodeID: m.nodeID})
				}
			}
		}
	}

}
func (m *Manager) probeAll(ctx context.Context) {
	targets := m.discoverPeerTargets(ctx)
	slots := make(chan struct{}, 8)
	var workers sync.WaitGroup
	for target, addr := range targets {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-slots }()
			probe, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			m.probePeer(probe, target, addr)
		}()
	}
	workers.Wait()
}

func (m *Manager) discoverPeerTargets(ctx context.Context) map[string]string {
	targets := make(map[string]string)
	if st, err := m.pg.GetClusterStatus(ctx, m.nodeID); err == nil {
		for _, n := range st.Nodes {
			if n.NodeID != m.nodeID && n.AdvertiseURL != "" {
				targets[n.NodeID] = strings.TrimRight(n.AdvertiseURL, "/")
			}
		}
	}
	for _, u := range m.peerURLs {
		found := false
		for _, existing := range targets {
			if existing == u {
				found = true
				break
			}
		}
		if !found {
			targets[u] = u
		}
	}
	return targets
}

func (m *Manager) probePeer(ctx context.Context, targetID, baseURL string) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/internal/peer-health", nil)
	if err != nil {
		return
	}
	if m.peerSecret != "" {
		req.Header.Set("X-Cluster-Secret", m.peerSecret)
	}
	resp, err := m.httpClient.Do(req)
	rttMs := float64(time.Since(start).Microseconds()) / 1000.0

	chk := domain.PeerCheck{
		FromNode: m.nodeID,
		ToNode:   targetID,
		RTTMs:    rttMs,
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err != nil {
		m.failStreaks[targetID]++
		chk.Status = "unreachable"
		chk.FailStreak = m.failStreaks[targetID]
		chk.ErrorMessage = err.Error()
		_ = m.pg.UpsertPeerCheck(ctx, chk)
		if chk.FailStreak == 3 {
			ev := &domain.Event{
				EventType: "peer_probe_failed",
				DedupKey:  "peer_probe_failed:" + m.nodeID + ":" + targetID,
				Severity:  "critical",
				Source:    "peer_health_check",
				Summary:   fmt.Sprintf("节点互检失败：%s 连续 3 次探测 %s 不可达", m.nodeID, targetID),
				Detail:    domain.JSONMap{"from": m.nodeID, "to": targetID, "error": err.Error()},
			}
			if err := m.pg.InsertEvent(ctx, ev); err == nil {
				_ = m.bus.Publish("dcim.events.cluster", store.BusMessage{Type: "event", Payload: ev, NodeID: m.nodeID})
			}
		}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		m.failStreaks[targetID]++
		chk.Status = "degraded"
		chk.FailStreak = m.failStreaks[targetID]
		chk.ErrorMessage = fmt.Sprintf("peer auth failed (%d)", resp.StatusCode)
		_ = m.pg.UpsertPeerCheck(ctx, chk)
		return
	}

	var payload PeerHealthPayload
	if decErr := json.NewDecoder(resp.Body).Decode(&payload); decErr != nil {
		m.failStreaks[targetID]++
		chk.Status = "degraded"
		chk.FailStreak = m.failStreaks[targetID]
		chk.ErrorMessage = "invalid peer health payload"
		_ = m.pg.UpsertPeerCheck(ctx, chk)
		return
	}
	if payload.NodeID != "" {
		chk.ToNode = payload.NodeID
	}
	m.failStreaks[targetID] = 0
	chk.FailStreak = 0
	chk.ClockSkewMs = float64(time.Now().UnixMilli() - payload.ServerTimeMs)
	if payload.PgOK && payload.VmOK && payload.NatsOK && resp.StatusCode == http.StatusOK {
		chk.Status = "healthy"
	} else {
		chk.Status = "degraded"
		chk.ErrorMessage = fmt.Sprintf("pg=%v vm=%v nats=%v", payload.PgOK, payload.VmOK, payload.NatsOK)
	}
	_ = m.pg.UpsertPeerCheck(ctx, chk)
}

func ComputeQuorum(totalNodes, healthyNodes int) bool {
	if totalNodes <= 0 {
		return false
	}
	return healthyNodes*2 > totalNodes
}
