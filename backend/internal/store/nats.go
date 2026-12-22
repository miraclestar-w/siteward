package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

type localSub struct {
	prefix string
	exact  string
	fn     func(raw []byte)
}

type BusSubscription struct {
	natsSub *nats.Subscription
}

// Bus provides unified PubSub messaging backed either by external NATS or an embedded in-process Go broker.
type Bus struct {
	conn     *nats.Conn
	embedded bool
	mu       sync.RWMutex
	subs     []localSub
}

type BusMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
	NodeID  string `json:"node_id"`
	Ts      int64  `json:"ts"`
}

func NewBus(natsURL string) (*Bus, error) {
	if strings.TrimSpace(natsURL) == "" {
		return NewLocalBus(), nil
	}
	nc, err := nats.Connect(natsURL,
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
		nats.Timeout(5*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}
	return &Bus{conn: nc}, nil
}

// NewLocalBus starts an in-process non-blocking PubSub hub requiring zero external NATS daemon.
func NewLocalBus() *Bus {
	return &Bus{embedded: true}
}

func (b *Bus) IsEmbedded() bool {
	return b != nil && b.embedded
}

func (b *Bus) Close() {
	if b == nil {
		return
	}
	if b.conn != nil {
		b.conn.Close()
	}
	b.mu.Lock()
	b.subs = nil
	b.mu.Unlock()
}

func (b *Bus) Healthy() bool {
	if b == nil {
		return false
	}
	if b.embedded {
		return true
	}
	return b.conn != nil && b.conn.IsConnected()
}

func (b *Bus) Publish(subject string, msg BusMessage) error {
	if b == nil {
		return nil
	}
	if msg.Ts == 0 {
		msg.Ts = time.Now().UnixMilli()
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if b.conn != nil {
		return b.conn.Publish(subject, raw)
	}
	if !b.embedded {
		return nil
	}

	b.mu.RLock()
	targets := make([]func([]byte), 0, len(b.subs))
	for _, s := range b.subs {
		if (s.prefix != "" && strings.HasPrefix(subject, s.prefix)) || s.exact == subject || s.exact == ">" {
			targets = append(targets, s.fn)
		}
	}
	b.mu.RUnlock()

	for _, fn := range targets {
		fn(raw)
	}
	return nil
}

func (b *Bus) Subscribe(subject string, handler func(raw []byte)) (*BusSubscription, error) {
	if b == nil {
		return nil, fmt.Errorf("bus nil")
	}
	if b.conn != nil {
		ns, err := b.conn.Subscribe(subject, func(m *nats.Msg) {
			handler(m.Data)
		})
		if err != nil {
			return nil, err
		}
		return &BusSubscription{natsSub: ns}, nil
	}
	if !b.embedded {
		return nil, fmt.Errorf("bus disabled")
	}
	sub := localSub{fn: handler}
	if strings.HasSuffix(subject, ".>") {
		sub.prefix = strings.TrimSuffix(subject, ">")
	} else if strings.HasSuffix(subject, ">") {
		sub.prefix = strings.TrimSuffix(subject, ">")
	} else {
		sub.exact = subject
	}
	b.mu.Lock()
	b.subs = append(b.subs, sub)
	b.mu.Unlock()
	return &BusSubscription{}, nil
}
