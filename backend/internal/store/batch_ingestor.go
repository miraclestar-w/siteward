package store

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
)

type ispIngestItem struct {
	LocationID string
	CircuitID  *string
	Target     string
	Bucket     time.Time
	AvgMs      float64
	MaxMs      float64
	JitterMs   float64
	LossPct    float64
	RawSamples []any
}

type BatchIngestStats struct {
	QueuedEvents    int   `json:"queued_events"`
	FlushedEvents   int64 `json:"flushed_events"`
	DedupedInBatch  int64 `json:"deduped_in_batch"`
	DroppedOverload int64 `json:"dropped_overload"`
	FlushedISP      int64 `json:"flushed_isp"`
	MaxPoolConns    int32 `json:"max_pool_conns"`
}

// BatchIngestor protects PostgreSQL from high-concurrency alert storms by buffering
// incoming events and ISP summaries in memory, deduplicating repeats inside each 250ms window,
// and writing via pgx.Batch in single database roundtrips.
type BatchIngestor struct {
	pg     *PGStore
	bus    *Bus
	nodeID string

	evCh  chan *domain.Event
	ispCh chan ispIngestItem

	flushedEv  atomic.Int64
	dedupedEv  atomic.Int64
	dropped    atomic.Int64
	flushedISP atomic.Int64

	stopOnce sync.Once
	doneCh   chan struct{}
	wg       sync.WaitGroup
}

func NewBatchIngestor(pg *PGStore, bus *Bus, nodeID string) *BatchIngestor {
	b := &BatchIngestor{
		pg:     pg,
		bus:    bus,
		nodeID: nodeID,
		evCh:   make(chan *domain.Event, 8192),
		ispCh:  make(chan ispIngestItem, 4096),
		doneCh: make(chan struct{}),
	}
	b.wg.Add(1)
	go b.loop()
	return b
}

func (b *BatchIngestor) Stats() BatchIngestStats {
	var maxConns int32
	if b.pg != nil && b.pg.Pool != nil {
		maxConns = b.pg.Pool.Config().MaxConns
	}
	return BatchIngestStats{
		QueuedEvents:    len(b.evCh),
		FlushedEvents:   b.flushedEv.Load(),
		DedupedInBatch:  b.dedupedEv.Load(),
		DroppedOverload: b.dropped.Load(),
		FlushedISP:      b.flushedISP.Load(),
		MaxPoolConns:    maxConns,
	}
}

func (b *BatchIngestor) EnqueueEvent(ev *domain.Event) bool {
	if b == nil || ev == nil {
		return false
	}
	select {
	case b.evCh <- ev:
		return true
	default:
		b.dropped.Add(1)
		return false
	}
}

func (b *BatchIngestor) EnqueueISPMinute(item ispIngestItem) bool {
	if b == nil {
		return false
	}
	select {
	case b.ispCh <- item:
		return true
	default:
		b.dropped.Add(1)
		return false
	}
}

func (b *BatchIngestor) EnqueueISP(locationID string, circuitID *string, target string, bucket time.Time, avgMs, maxMs, jitterMs, lossPct float64, rawSamples []any) bool {
	return b.EnqueueISPMinute(ispIngestItem{
		LocationID: locationID,
		CircuitID:  circuitID,
		Target:     target,
		Bucket:     bucket,
		AvgMs:      avgMs,
		MaxMs:      maxMs,
		JitterMs:   jitterMs,
		LossPct:    lossPct,
		RawSamples: rawSamples,
	})
}

func (b *BatchIngestor) Close() {
	if b == nil {
		return
	}
	b.stopOnce.Do(func() {
		close(b.doneCh)
	})
	b.wg.Wait()
}

func (b *BatchIngestor) loop() {
	defer b.wg.Done()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	evBuf := make([]*domain.Event, 0, 256)
	ispBuf := make([]ispIngestItem, 0, 128)

	flushAll := func() {
		if len(evBuf) > 0 {
			b.flushEvents(evBuf)
			evBuf = evBuf[:0]
		}
		if len(ispBuf) > 0 {
			b.flushISP(ispBuf)
			ispBuf = ispBuf[:0]
		}
	}

	for {
		select {
		case ev := <-b.evCh:
			evBuf = append(evBuf, ev)
			if len(evBuf) >= 200 {
				b.flushEvents(evBuf)
				evBuf = evBuf[:0]
			}
		case isp := <-b.ispCh:
			ispBuf = append(ispBuf, isp)
			if len(ispBuf) >= 128 {
				b.flushISP(ispBuf)
				ispBuf = ispBuf[:0]
			}
		case <-ticker.C:
			flushAll()
		case <-b.doneCh:
			for {
				select {
				case ev := <-b.evCh:
					evBuf = append(evBuf, ev)
				case isp := <-b.ispCh:
					ispBuf = append(ispBuf, isp)
				default:
					flushAll()
					return
				}
			}
		}
	}
}

func DeduplicateEventBatch(raw []*domain.Event) ([]*domain.Event, map[string]int, int64) {
	deduped := make([]*domain.Event, 0, len(raw))
	byKey := make(map[string]int)
	counts := make(map[string]int)
	var suppressed int64

	for _, ev := range raw {
		if ev.Severity != "info" && ev.DedupKey != "" {
			if idx, exists := byKey[ev.DedupKey]; exists {
				deduped[idx].Summary = ev.Summary
				if !ev.OccurredAt.IsZero() {
					deduped[idx].OccurredAt = ev.OccurredAt
				}
				counts[ev.DedupKey]++
				suppressed++
				continue
			}
			byKey[ev.DedupKey] = len(deduped)
			counts[ev.DedupKey] = 1
		}
		deduped = append(deduped, ev)
	}
	return deduped, counts, suppressed
}

func (b *BatchIngestor) flushEvents(items []*domain.Event) {
	if b.pg == nil || b.pg.Pool == nil || len(items) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	unique, counts, suppressed := DeduplicateEventBatch(items)
	if suppressed > 0 {
		b.dedupedEv.Add(suppressed)
	}

	batch := &pgx.Batch{}
	for _, ev := range unique {
		detailJSON, _ := json.Marshal(ev.Detail)
		inc := counts[ev.DedupKey]
		if inc <= 0 {
			inc = 1
		}
		if ev.Severity != "info" && ev.DedupKey != "" {
			batch.Queue(`
				UPDATE events
				SET hit_count = hit_count + $2, summary = $3, occurred_at = now(), suppressed = $4
				WHERE id = (SELECT id FROM events WHERE dedup_key = $1 AND resolved_at IS NULL ORDER BY occurred_at DESC LIMIT 1)`,
				ev.DedupKey, inc, ev.Summary, ev.Suppressed)
			batch.Queue(`
				INSERT INTO events (occurred_at, location_id, device_id, device_name, interface_id, if_name, event_type, severity, source, summary, detail, dedup_key, hit_count, suppressed)
				SELECT COALESCE(NULLIF($1, '0001-01-01T00:00:00Z'::timestamptz), now()), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
				WHERE NOT EXISTS (
					SELECT 1 FROM events WHERE dedup_key = $12 AND resolved_at IS NULL
				)`,
				ev.OccurredAt, ev.LocationID, ev.DeviceID, ev.DeviceName, ev.InterfaceID, ev.IfName,
				ev.EventType, ev.Severity, ev.Source, ev.Summary, detailJSON, ev.DedupKey, inc, ev.Suppressed)
		} else {
			batch.Queue(`
				INSERT INTO events (occurred_at, location_id, device_id, device_name, interface_id, if_name, event_type, severity, source, summary, detail, dedup_key, suppressed)
				VALUES (COALESCE(NULLIF($1, '0001-01-01T00:00:00Z'::timestamptz), now()), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
				ev.OccurredAt, ev.LocationID, ev.DeviceID, ev.DeviceName, ev.InterfaceID, ev.IfName,
				ev.EventType, ev.Severity, ev.Source, ev.Summary, detailJSON, ev.DedupKey, ev.Suppressed)
		}
	}

	br := b.pg.Pool.SendBatch(ctx, batch)
	_ = br.Close()
	b.flushedEv.Add(int64(len(unique)))

	if b.bus != nil {
		for _, ev := range unique {
			_ = b.bus.Publish("dcim.events.alarm", BusMessage{Type: "event", NodeID: b.nodeID, Payload: ev})
		}
	}
}

func (b *BatchIngestor) flushISP(items []ispIngestItem) {
	if b.pg == nil || b.pg.Pool == nil || len(items) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, m := range items {
		isAnomaly := m.LossPct > 0 || m.MaxMs > 120 || m.JitterMs > 20
		var rawJSON []byte
		if isAnomaly && len(m.RawSamples) > 0 {
			rawJSON, _ = json.Marshal(m.RawSamples)
		} else {
			rawJSON = []byte("[]")
		}
		bucket := m.Bucket.In(ShanghaiLoc).Truncate(time.Minute)
		batch.Queue(`
			INSERT INTO isp_minute_summaries (location_id, circuit_id, target, bucket_minute, avg_latency_ms, max_latency_ms, jitter_std_ms, loss_pct, is_anomaly, raw_samples)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (location_id, target, bucket_minute) DO UPDATE SET
				avg_latency_ms = EXCLUDED.avg_latency_ms,
				max_latency_ms = GREATEST(isp_minute_summaries.max_latency_ms, EXCLUDED.max_latency_ms),
				jitter_std_ms = EXCLUDED.jitter_std_ms,
				loss_pct = EXCLUDED.loss_pct,
				is_anomaly = isp_minute_summaries.is_anomaly OR EXCLUDED.is_anomaly,
				raw_samples = CASE WHEN EXCLUDED.is_anomaly THEN EXCLUDED.raw_samples ELSE isp_minute_summaries.raw_samples END`,
			m.LocationID, m.CircuitID, m.Target, bucket, m.AvgMs, m.MaxMs, m.JitterMs, m.LossPct, isAnomaly, rawJSON)
	}
	br := b.pg.Pool.SendBatch(ctx, batch)
	_ = br.Close()
	b.flushedISP.Add(int64(len(items)))
}
