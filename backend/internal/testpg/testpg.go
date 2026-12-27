package testpg

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"os"
	"strings"
	"testing"
)

func allowed(raw string) bool {
	addr, err := url.Parse(raw)
	if err != nil || (addr.Scheme != "postgres" && addr.Scheme != "postgresql") || addr.Hostname() == "" {
		return false
	}
	database := strings.TrimPrefix(addr.Path, "/")
	if !strings.HasSuffix(database, "_test") || strings.Contains(database, "/") {
		return false
	}
	cfg, err := pgxpool.ParseConfig(raw)
	return err == nil && cfg.ConnConfig.Database == database && cfg.ConnConfig.Host == addr.Hostname()
}
func DSN(test testing.TB) string {
	test.Helper()
	raw := strings.TrimSpace(os.Getenv("TEST_PG_DSN"))
	if raw == "" && !strings.EqualFold(os.Getenv("REQUIRE_LIVE_PG"), "true") {
		test.Skip("isolated test database not configured")
	}
	if os.Getenv("TEST_PG_DISPOSABLE") != "true" || !allowed(raw) {
		test.Fatal("requires an explicit disposable TEST_PG_DSN URL with a _test database and TEST_PG_DISPOSABLE=true")
	}
	return raw
}
