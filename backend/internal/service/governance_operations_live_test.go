package service_test

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/service"
	"dcim/internal/store"
	"dcim/internal/testpg"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLiveOperationsAuditSettingsAndNetBoxImport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg, err := store.NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", store.DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	actor := "ops-fixture-" + suffix
	slug := "ops-" + suffix
	var room, profileID, deviceID string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Synthetic operations fixture','room') RETURNING id::text`, slug).Scan(&room); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, statement := range []struct {
			sql   string
			value any
		}{{`DELETE FROM access_audit_records WHERE location_id::text=$1`, room}, {`DELETE FROM devices WHERE id::text=$1`, deviceID}, {`DELETE FROM device_profiles WHERE id::text=$1`, profileID}, {`DELETE FROM locations WHERE id::text=$1`, room}, {`DELETE FROM audit_logs WHERE actor=$1`, actor}} {
			if _, err := pg.Pool.Exec(cleanup, statement.sql, statement.value); err != nil {
				t.Errorf("cleanup fixture: %v", err)
			}
		}
	}()
	operations := service.NewGovernanceOperationsService(pg)
	result := operations.Audit(ctx, &room, actor, "ExampleOne,Ops,E1", "e1")
	var violations int
	if err := pg.Pool.QueryRow(ctx, `SELECT violation_count FROM access_audit_records WHERE location_id::text=$1 AND audited_by=$2`, room, actor).Scan(&violations); err != nil || result.ViolationCount != 1 || violations != 1 {
		t.Fatalf("audit persistence: %d %v", violations, err)
	}
	weights := operations.GetWeights(ctx)
	if err := operations.SaveWeights(ctx, actor, weights); err != nil || operations.GetWeights(ctx) != weights {
		t.Fatal("settings roundtrip failed")
	}
	var updatedBy string
	if err := pg.Pool.QueryRow(ctx, `SELECT updated_by FROM governance_settings WHERE id='default'`).Scan(&updatedBy); err != nil || updatedBy != actor {
		t.Fatalf("settings writer: %q %v", updatedBy, err)
	}
	importer := service.NewNetBoxImportService(pg, profile.NetBoxConverter{})
	raw := fmt.Sprintf("manufacturer: Synthetic\nmodel: Example Switch\nslug: %s\nu_height: 1\ninterfaces:\n  - name: eth1\n    type: 1000base-t\n", slug)
	preview, err := importer.Import(ctx, actor, raw, "switch", true)
	if err != nil || preview.Profile.Slug != slug || preview.YAML == "" {
		t.Fatalf("real preview: %+v %v", preview, err)
	}
	var count int
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM device_profiles WHERE slug=$1`, slug).Scan(&count); err != nil || count != 0 {
		t.Fatal("preview persisted a profile")
	}
	created, err := importer.Import(ctx, actor, raw, "switch", false)
	if err != nil || !created.Created || created.Profile.ID == "" {
		t.Fatalf("real import: %+v %v", created, err)
	}
	profileID = created.Profile.ID
	device := &domain.Device{RoomID: room, ProfileID: profileID, Name: "Synthetic imported device"}
	if err := pg.CreateDevice(ctx, actor, device); err != nil {
		t.Fatal(err)
	}
	deviceID = device.ID
	updatedRaw := strings.Replace(raw, "Example Switch", "Example Switch Updated", 1) + "  - name: eth2\n    type: 1000base-t\n"
	updated, err := importer.Import(ctx, actor, updatedRaw, "switch", false)
	if err != nil || updated.Created || updated.Profile.ID != profileID || updated.Profile.Model != "Example Switch Updated" {
		t.Fatalf("real update: %+v %v", updated, err)
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM interfaces WHERE device_id::text=$1`, deviceID).Scan(&count); err != nil || count != 1 {
		t.Fatal("import changed existing explicit port-sync behavior")
	}
	synced, err := pg.SyncMissingInterfaces(ctx, profileID, deviceID, actor)
	if err != nil || synced.PortsAdded != 1 {
		t.Fatalf("explicit port sync: %+v %v", synced, err)
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM interfaces WHERE device_id::text=$1`, deviceID).Scan(&count); err != nil || count != 2 {
		t.Fatal("explicit port sync readback failed")
	}
}
