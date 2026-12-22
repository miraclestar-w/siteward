package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestEmbeddedTSDBAndLocalBus(t *testing.T) {
	dir := t.TempDir()
	vm, err := NewMetricsClient("", dir)
	if err != nil {
		t.Fatalf("NewMetricsClient embedded error: %v", err)
	}
	defer func() { _ = vm.Close() }()

	if !vm.IsEmbedded() || !vm.Enabled() {
		t.Fatalf("expected embedded TSDB to be enabled")
	}

	now := time.Now().Unix()
	t1 := now - 60
	t2 := now
	// 125_000_000 bytes delta over 60s => ~16.67 Mbps
	lines := fmt.Sprintf(`
dcim_env_temp_c{device_id="dev-1"} 24.5 %d
dcim_env_temp_c{device_id="dev-2"} 26.5 %d
dcim_if_in_octets_total{device_id="dev-1",if_name="Gi0/0/1"} 1000000000 %d
dcim_if_in_octets_total{device_id="dev-1",if_name="Gi0/0/1"} 1125000000 %d
`, t1, t1, t1, t2)

	ctx := context.Background()
	if err := vm.ImportPrometheus(ctx, lines); err != nil {
		t.Fatalf("ImportPrometheus failed: %v", err)
	}

	temps, err := vm.QueryInstantMap(ctx, "dcim_env_temp_c", "device_id")
	if err != nil || temps["dev-1"] != 24.5 || temps["dev-2"] != 26.5 {
		t.Fatalf("unexpected temp map: %+v err=%v", temps, err)
	}

	avgTemp, ok := vm.QueryScalar(ctx, "avg(dcim_env_temp_c)")
	if !ok || avgTemp != 25.5 {
		t.Fatalf("expected avg(dcim_env_temp_c) = 25.5, got %v ok=%v", avgTemp, ok)
	}

	bpsMap, err := vm.QueryInstantMap(ctx, `rate(dcim_if_in_octets_total{device_id="dev-1"}[2m]) * 8`, "if_name")
	if err != nil || bpsMap["Gi0/0/1"] <= 16_000_000 || bpsMap["Gi0/0/1"] >= 17_000_000 {
		t.Fatalf("unexpected counter rate bps map: %+v err=%v", bpsMap, err)
	}

	pts, err := vm.QueryRange(ctx, `rate(dcim_if_in_octets_total{device_id="dev-1",if_name="Gi0/0/1"}[2m]) * 8 / 1e6`, time.Unix(t1, 0), time.Unix(t2, 0), 30)
	if err != nil || len(pts) == 0 {
		t.Fatalf("expected non-empty range points, got %+v err=%v", pts, err)
	}

	// Verify built-in local PubSub Bus wildcard routing
	bus := NewLocalBus()
	if !bus.Healthy() || !bus.IsEmbedded() {
		t.Fatalf("expected local bus healthy & embedded")
	}
	gotCh := make(chan []byte, 1)
	if _, err := bus.Subscribe("dcim.events.>", func(raw []byte) { gotCh <- raw }); err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	if err := bus.Publish("dcim.events.alarm", BusMessage{Type: "event", Payload: "ok"}); err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	select {
	case <-gotCh:
	case <-time.After(time.Second):
		t.Fatalf("local bus did not deliver message")
	}

	// Verify fine-grained PromQL window parser & custom retention days
	p30 := parsePromExpr(`rate(dcim_if_in_octets_total{device_id="d1"}[30s]) * 8 / 1e6`)
	if p30.winSec != 30 || !p30.isRate || p30.metric != "dcim_if_in_octets_total" {
		t.Fatalf("expected winSec=30 parsed from [30s], got %+v", p30)
	}
	vm30, err := NewMetricsClientWithConfig("", t.TempDir(), 30)
	if err != nil {
		t.Fatalf("NewMetricsClientWithConfig 30d error: %v", err)
	}
	defer func() { _ = vm30.Close() }()
	if vm30.RetentionDays() != 30 {
		t.Fatalf("expected RetentionDays()=30, got %d", vm30.RetentionDays())
	}
}
