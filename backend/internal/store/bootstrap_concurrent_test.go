package store

import (
	"context"
	"dcim/internal/testpg"
	"testing"
	"time"
)

func TestLiveConcurrentBootstrapCreatesExactlyOneAdmin(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	pg := newBackupFixtureDatabase(t, admin, ctx)
	type result struct {
		created bool
		err     error
	}
	results := make(chan result, 2)
	for _, name := range []string{"fixture_admin_a", "fixture_admin_b"} {
		go func(name string) {
			created, err := pg.EnsureBootstrapAdmin(ctx, name, "FixturePassword2026")
			results <- result{created, err}
		}(name)
	}
	count := 0
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.created {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("created %d bootstrap administrators", count)
	}
	var users int
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatal("bootstrap left multiple users")
	}
}
