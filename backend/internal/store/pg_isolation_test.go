package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"dcim/internal/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDisposableDatabaseConfiguration(t *testing.T) {
	const marker = "fixture-identity-1234"
	for _, dsn := range []string{"", "postgres:///siteward_test", "postgres://localhost/siteward", "postgres://localhost/siteward_test?dbname=siteward"} {
		if _, err := disposableDatabaseName(dsn, marker); err == nil {
			t.Error("accepted an implicit or non-test database")
		}
	}
	const dsn = "postgres://localhost/siteward_test"
	if _, err := disposableDatabaseName(dsn, ""); err == nil {
		t.Error("accepted a missing marker")
	}
	if name, err := disposableDatabaseName(dsn, marker); err != nil || name != "siteward_test" {
		t.Fatal("rejected the explicit disposable fixture")
	}
}

func TestLivePostgresPurposeMismatch(t *testing.T) {
	dsn := testpg.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pg, err := NewPGStore(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	pg.Close()
	for _, purpose := range []string{"production", "demo", "development"} {
		wrong, err := NewPGStoreForPurpose(ctx, dsn, purpose)
		if err == nil {
			wrong.Close()
		}
		if !errors.Is(err, errDatabasePurpose) {
			t.Fatalf("test database was not rejected by %s", purpose)
		}
	}
	t.Setenv("TEST_PG_MARKER", os.Getenv("TEST_PG_MARKER")+"-wrong")
	if wrong, err := NewPGStore(ctx, dsn); err == nil {
		wrong.Close()
		t.Fatal("accepted the wrong disposable marker")
	}
}

func TestLiveLegacyOperatorMigration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	var schema string
	if err := pg.Pool.QueryRow(ctx, `SELECT 'legacy_' || replace(gen_random_uuid()::text, '-', '')`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := pg.Pool.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pg.Pool.Exec(cleanup, "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Error("could not remove the isolated migration fixture schema")
		}
	}()
	config := pg.Pool.Config()
	config.ConnConfig.RuntimeParams["search_path"] = quotedSchema + ", public"
	config.ConnConfig.RuntimeParams["siteward.legacy_operator_policy"] = "pending"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("could not open migration fixture pool")
	}
	defer pool.Close()
	legacy := &PGStore{Pool: pool}
	const migrations = "../../migrations"
	if err := legacy.RunMigrations(ctx, migrations, DefaultMigrationFiles[:1]); err != nil {
		t.Fatal(err)
	}
	var operatorID string
	if _, err := pool.Exec(ctx, `INSERT INTO users (username, password_hash, display_name, role, is_active) VALUES
		('fixture_admin', 'unused', 'Fixture', 'admin', true),
		('fixture_viewer', 'unused', 'Fixture', 'viewer', false),
		('fixture_disabled_operator', 'unused', 'Fixture', 'operator', false)`); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, password_hash, display_name, role)
		VALUES ('fixture_operator', 'unused', 'Fixture', 'operator') RETURNING id::text`).Scan(&operatorID); err != nil {
		t.Fatal(err)
	}
	if err := legacy.RunMigrations(ctx, migrations, DefaultMigrationFiles[:2]); err == nil {
		t.Fatal("upgraded operators without explicit confirmation")
	}
	var unchanged bool
	if err := pool.QueryRow(ctx, `SELECT role = 'operator' AND is_active AND NOT EXISTS
		(SELECT FROM schema_migrations WHERE version = '002_governance.sql') AND EXISTS
		(SELECT FROM pg_catalog.pg_constraint WHERE conrelid = users.tableoid AND conname = 'users_role_check'
		AND pg_catalog.pg_get_constraintdef(oid) LIKE '%operator%') FROM users WHERE id = $1`, operatorID).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("failed migration left unexpected changes: %v", err)
	}
	config.ConnConfig.RuntimeParams["siteward.legacy_operator_policy"] = "disable"
	confirmed, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("could not open confirmed migration fixture pool")
	}
	defer confirmed.Close()
	legacy = &PGStore{Pool: confirmed}
	for range 2 {
		if err := legacy.RunMigrations(ctx, migrations, DefaultMigrationFiles); err != nil {
			t.Fatal(err)
		}
	}
	var converted, otherAccounts int
	if err := confirmed.QueryRow(ctx, `SELECT count(*) FROM users JOIN legacy_operator_migration AS migration ON users.id = migration.user_id
		WHERE role = 'viewer' AND NOT is_active AND (users.id = $1) = migration.was_active`, operatorID).Scan(&converted); err != nil || converted != 2 {
		t.Fatalf("expected the same operator IDs, disabled, with their original states: %v", err)
	}
	if err := confirmed.QueryRow(ctx, `SELECT count(*) FROM users WHERE (username, role, is_active) IN
		(('fixture_admin', 'admin', true), ('fixture_viewer', 'viewer', false))`).Scan(&otherAccounts); err != nil || otherAccounts != 2 {
		t.Fatalf("expected existing admin and viewer to remain unchanged: %v", err)
	}
	var finalConstraint, finalColumns bool
	if err := confirmed.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_catalog.pg_constraint
		WHERE conrelid = 'users'::regclass AND conname = 'users_role_check' AND pg_catalog.pg_get_constraintdef(oid) NOT LIKE '%operator%'),
		(SELECT count(*) = 2 FROM information_schema.columns WHERE table_schema = current_schema() AND
		(table_name, column_name) IN (('device_profiles', 'form_factor'), ('racks', 'max_load_kg')))`).Scan(&finalConstraint, &finalColumns); err != nil || !finalConstraint || !finalColumns {
		t.Fatalf("expected the current role constraint and migration 019 columns: %v", err)
	}
}
