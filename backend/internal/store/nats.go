package store

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

type Bus struct {
	conn *nats.Conn
}

type BusMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
	NodeID  string `json:"node_id"`
	Ts      int64  `json:"ts"`
}

func NewBus(natsURL string) (*Bus, error) {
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

func (b *Bus) Close() {
	if b != nil && b.conn != nil {
		b.conn.Close()
	}
}

func (b *Bus) Healthy() bool {
	return b != nil && b.conn != nil && b.conn.IsConnected()
}

func (b *Bus) Publish(subject string, msg BusMessage) error {
	if b == nil || b.conn == nil {
		return nil
	}
	if msg.Ts == 0 {
		msg.Ts = time.Now().UnixMilli()
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return b.conn.Publish(subject, raw)
}

func (b *Bus) Subscribe(subject string, handler func(raw []byte)) (*nats.Subscription, error) {
	if b == nil || b.conn == nil {
		return nil, fmt.Errorf("nats not connected")
	}
	return b.conn.Subscribe(subject, func(m *nats.Msg) {
		handler(m.Data)
	})
}
