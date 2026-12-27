package notify

import (
	"context"
	"dcim/internal/domain"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestDispatchConfirmsOnlySuccessfulHTTPDelivery(t *testing.T) {
	for _, status := range []int{200, 503} {
		engine := &Engine{webhookURL: "https://example.invalid/notify", client: &http.Client{Transport: testTransport(func(request *http.Request) (*http.Response, error) {
			if request.Header.Get("Idempotency-Key") != "event-42-critical" {
				t.Fatal("missing stable delivery identity")
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("fixture"))}, nil
		})}}
		got := engine.dispatchWebhook(context.Background(), &domain.Event{ID: 42, Severity: "critical", Summary: "Fixture"})
		if got != (status == 200) {
			t.Fatalf("unexpected delivery result for HTTP %d", status)
		}
	}
}
