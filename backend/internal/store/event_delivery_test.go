package store

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/testpg"
	"testing"
	"time"
)

func TestLiveEventDeliveryLeaseRejectsStaleAttemptsAndInvalidAlarms(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	pg := newBackupFixtureDatabase(t, admin, ctx)
	if err := pg.RunMigrations(ctx, "../../migrations", DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	event := &domain.Event{EventType: "fixture_alarm", Source: "fixture", Severity: "warning", Summary: "Fixture"}
	if err := pg.InsertEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	claimed, err := pg.ClaimUnnotifiedEvents(ctx, 1)
	if err != nil || len(claimed) != 1 || claimed[0].ID != event.ID {
		t.Fatal("alarm was not claimed")
	}
	old := claimed[0]
	if valid, err := pg.DeliveryStillValid(ctx, &old); err != nil || !valid {
		t.Fatal("new delivery lease is invalid")
	}
	if _, err := pg.Pool.Exec(ctx, `UPDATE event_delivery_leases SET retry_at=now()-interval '1 second' WHERE event_id=$1`, event.ID); err != nil {
		t.Fatal(err)
	}
	retry, err := pg.ClaimUnnotifiedEvents(ctx, 1)
	if err != nil || len(retry) != 1 || retry[0].DeliveryAttempt == old.DeliveryAttempt {
		t.Fatal("retry did not change delivery identity")
	}
	if err := pg.ConfirmDelivery(ctx, &old); err != nil {
		t.Fatal(err)
	}
	var notified bool
	if err := pg.Pool.QueryRow(ctx, `SELECT notified_at IS NOT NULL FROM events WHERE id=$1`, event.ID).Scan(&notified); err != nil || notified {
		t.Fatal("stale attempt confirmed a newer lease")
	}
	if _, err := pg.Pool.Exec(ctx, `UPDATE events SET suppressed=true WHERE id=$1`, event.ID); err != nil {
		t.Fatal(err)
	}
	if valid, err := pg.DeliveryStillValid(ctx, &retry[0]); err != nil || valid {
		t.Fatal("suppressed alarm remained deliverable")
	}
	if _, err := pg.Pool.Exec(ctx, `UPDATE events SET suppressed=false,resolved_at=now() WHERE id=$1`, event.ID); err != nil {
		t.Fatal(err)
	}
	if valid, err := pg.DeliveryStillValid(ctx, &retry[0]); err != nil || valid {
		t.Fatal("resolved alarm remained deliverable")
	}
}
