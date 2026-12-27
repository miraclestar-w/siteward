package store

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"dcim/internal/profile"
	"dcim/internal/testpg"
)

var (
	liveBootstrapOnce sync.Once
	liveBootstrapErr  error
)

func openLiveTestPG(t *testing.T, ctx context.Context) *PGStore {
	t.Helper()
	pg, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}

	liveBootstrapOnce.Do(func() {
		bootCtx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()

		migDir := filepath.Join("..", "..", "migrations")
		if err := pg.RunMigrations(bootCtx, migDir, DefaultMigrationFiles); err != nil {
			liveBootstrapErr = err
			return
		}
		if _, _, err := pg.RunScaleMaintenance(bootCtx); err != nil {
			liveBootstrapErr = err
			return
		}

		var devCnt int
		if err := pg.Pool.QueryRow(bootCtx, `SELECT count(*) FROM devices`).Scan(&devCnt); err != nil {
			liveBootstrapErr = err
			return
		}
		if devCnt == 0 {
			profilesDir := filepath.Join("..", "..", "..", "catalog", "profiles")
			reg, err := profile.LoadDir(profilesDir)
			if err != nil {
				liveBootstrapErr = err
				return
			}
			if err := pg.SyncProfiles(bootCtx, reg.All()); err != nil {
				liveBootstrapErr = err
				return
			}
			if err := pg.SeedDemoData(bootCtx); err != nil {
				liveBootstrapErr = err
				return
			}
			if err := pg.SeedGovernanceDemoData(bootCtx); err != nil {
				liveBootstrapErr = err
				return
			}
			if err := pg.SeedEnhancementDemoData(bootCtx); err != nil {
				liveBootstrapErr = err
				return
			}
			if err := pg.SeedWikiDemoData(bootCtx); err != nil {
				liveBootstrapErr = err
				return
			}
		}
	})
	if liveBootstrapErr != nil {
		pg.Close()
		t.Fatalf("live PG test bootstrap failed: %v", liveBootstrapErr)
	}
	return pg
}

func TestLivePollerRawVsMaskedAndListUsers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pg := openLiveTestPG(t, ctx)
	defer pg.Close()

	// Verify ListUsers single-query JOIN loads users and their SiteScopes without N+1 errors
	users, err := pg.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers failed: %v", err)
	}
	if len(users) == 0 {
		t.Fatalf("expected seeded users in live PG")
	}

	// Verify ListDevices masks community while ListDevicesRawForPoller preserves raw secret for SNMP polling
	var devID string
	var origCfg []byte
	if err := pg.Pool.QueryRow(ctx, `SELECT id::text, protocol_cfg FROM devices ORDER BY name LIMIT 1`).Scan(&devID, &origCfg); err != nil {
		t.Fatalf("pick device failed: %v", err)
	}
	const testSecret = "SiteWardLiveTestRO#99"
	_, err = pg.Pool.Exec(ctx, `UPDATE devices SET protocol_cfg = COALESCE(protocol_cfg,'{}'::jsonb) || '{"community":"SiteWardLiveTestRO#99"}'::jsonb WHERE id = $1`, devID)
	if err != nil {
		t.Fatalf("inject test community failed: %v", err)
	}
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pg.Pool.Exec(cleanCtx, `UPDATE devices SET protocol_cfg = $2 WHERE id = $1`, devID, origCfg)
	}()

	maskedDevs, err := pg.ListDevices(ctx, "", "")
	if err != nil {
		t.Fatalf("ListDevices failed: %v", err)
	}
	rawDevs, err := pg.ListDevicesRawForPoller(ctx)
	if err != nil {
		t.Fatalf("ListDevicesRawForPoller failed: %v", err)
	}

	foundMasked, foundRaw := false, false
	for _, d := range maskedDevs {
		if d.ID == devID {
			foundMasked = true
			if got, _ := d.ProtocolCfg["community"].(string); got != "******" {
				t.Fatalf("ListDevices must mask community to ******, got %q", got)
			}
		}
	}
	for _, d := range rawDevs {
		if d.ID == devID {
			foundRaw = true
			if got, _ := d.ProtocolCfg["community"].(string); got != testSecret {
				t.Fatalf("ListDevicesRawForPoller must preserve raw community %q, got %q", testSecret, got)
			}
		}
	}
	if !foundMasked || !foundRaw {
		t.Fatalf("device %s missing in results (masked=%v raw=%v)", devID, foundMasked, foundRaw)
	}
}
