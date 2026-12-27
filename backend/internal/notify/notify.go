package notify

import (
	"bytes"
	"context"
	"dcim/internal/domain"
	"dcim/internal/store"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Leader interface{ IsLeader() bool }
type Engine struct {
	pg         *store.PGStore
	leader     Leader
	webhookURL string
	client     *http.Client
}

func New(pg *store.PGStore, leader Leader, url string) *Engine {
	return &Engine{pg: pg, leader: leader, webhookURL: url, client: store.OutboundHTTPClient()}
}

func (e *Engine) Start(ctx context.Context) {
	if e.webhookURL == "" || store.ValidateOutboundURL(e.webhookURL) != nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for count := 0; count < 20 && e.leader.IsLeader() && ctx.Err() == nil; count++ {
			pending, err := e.pg.ClaimUnnotifiedEvents(ctx, 1)
			if err != nil || len(pending) == 0 {
				break
			}
			event := &pending[0]
			if !e.leader.IsLeader() {
				break
			}
			valid, err := e.pg.DeliveryStillValid(ctx, event)
			if err != nil || !valid {
				continue
			}
			if e.dispatchWebhook(ctx, event) {
				if err := e.pg.ConfirmDelivery(ctx, event); err != nil {
					slog.Warn("delivery confirmation failed", "event_id", event.ID)
				}
			} else {
				slog.Warn("event notification deferred", "event_id", event.ID)
			}
		}
	}
}
func (e *Engine) dispatchWebhook(parent context.Context, ev *domain.Event) bool {
	payload, _ := json.Marshal(map[string]any{
		"msgtype": "text",
		"text":    map[string]string{"content": fmt.Sprintf("[DCIM %s] %s", strings.ToUpper(ev.Severity), ev.Summary)},
		"event":   ev,
	})
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.webhookURL, bytes.NewReader(payload))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("event-%d-%s", ev.ID, ev.Severity))
	resp, err := e.client.Do(req)
	if err != nil {
		return false
	}
	store.DrainAndClose(resp)
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
