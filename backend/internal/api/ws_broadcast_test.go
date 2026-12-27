package api

import (
	"context"
	"testing"
	"time"
)

func TestBroadcastAuthorizerCanChangeClients(test *testing.T) {
	client := &wsClient{claims: &Claims{Role: "site_owner"}, send: make(chan []byte, 1)}
	hub := &WSHub{clients: map[*wsClient]struct{}{client: {}}}
	hub.roomAuthorizer = func(context.Context, *Claims, string) bool { hub.removeClient(client); return true }
	done := make(chan struct{})
	go func() { hub.BroadcastEvent("room", nil); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		test.Fatal("authorization held the client registry lock")
	}
}
