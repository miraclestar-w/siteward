package store

import (
	"context"
	"encoding/json"
	"log/slog"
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
	FailedWrites    int64 `json:"failed_writes"`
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

	failed     atomic.Int64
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
		FailedWrites:    b.failed.Load(),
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
				deduped[idx].Detail = ev.Detail
				if ev.Severity == "critical" {
					deduped[idx].Severity = ev.Severity
				}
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
	if b.pg == nil || b.pg.Pool == nil {
		return
	}
	b.writeEvents(items, 0)
}
func (b *BatchIngestor) writeEvents(items []*domain.Event, attempt int) {
	if len(items) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	batch := &pgx.Batch{}
	persisted := make([]domain.Event, 0, len(items))
	for start := 0; start < len(items); {
		end := start + 1
		for end < len(items) && items[start].Severity != "info" && items[end].Severity != "info" && items[start].DedupKey != "" && items[end].DedupKey == items[start].DedupKey {
			end++
		}
		latest := *items[end-1]
		for _, event := range items[start:end] {
			if event.Severity == "critical" {
				latest.Severity = "critical"
			}
		}
		raw, err := json.Marshal(latest)
		if err != nil {
			b.failed.Add(int64(end - start))
			start = end
			continue
		}
		batch.Queue(ingestEventSQL, raw, end-start)
		persisted = append(persisted, latest)
		start = end
	}
	if len(persisted) == 0 {
		return
	}
	results := b.pg.Pool.SendBatch(ctx, batch)
	var scanErr error
	for index := range persisted {
		if scanErr = scanIngested(results.QueryRow(), &persisted[index]); scanErr != nil {
			break
		}
	}
	closeErr := results.Close()
	if scanErr != nil || closeErr != nil {
		cancel()
		if attempt == 0 && scanErr != nil {
			for _, item := range items {
				b.writeEvents([]*domain.Event{item}, 1)
			}
			return
		}
		b.failed.Add(int64(len(items)))
		slog.Error("event batch not confirmed", "count", len(items))
		return
	}
	b.flushedEv.Add(int64(len(persisted)))
	b.dedupedEv.Add(int64(len(items) - len(persisted)))
	if b.bus != nil {
		for index := range persisted {
			if err := b.bus.Publish("dcim.events.alarm", BusMessage{Type: "event", NodeID: b.nodeID, Payload: &persisted[index]}); err != nil {
				slog.Warn("event publication failed", "event_id", persisted[index].ID)
			}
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
		isAnomaly := EvaluateISPAnomaly(m.AvgMs, m.JitterMs, m.LossPct)
		var rawJSON []byte
		if isAnomaly && len(m.RawSamples) > 0 {
			var marshalErr error
			rawJSON, marshalErr = json.Marshal(m.RawSamples)
			if marshalErr != nil {
				b.failed.Add(1)
				continue
			}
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
	if err := br.Close(); err != nil {
		cancel()
		if len(items) > 1 {
			for _, item := range items {
				b.flushISP([]ispIngestItem{item})
			}
			return
		}
		b.failed.Add(1)
		slog.Error("ISP write not confirmed")
		return
	}
	b.flushedISP.Add(int64(batch.Len()))
}
