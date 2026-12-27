package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/store"
	"dcim/internal/testpg"
)

func openProfileTestStore(t *testing.T) *store.PGStore {
	t.Helper()
	ctx := context.Background()
	pg, err := store.NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pg.Close() })
	migDir := filepath.Join("..", "..", "migrations")
	if err := pg.RunMigrations(ctx, migDir, store.DefaultMigrationFiles); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	return pg
}

func TestProfileLifecycle_CustomizationConflictGuardAndAdditivePortSync(t *testing.T) {
	pg := openProfileTestStore(t)
	ctx := context.Background()

	var suffix string
	if err := pg.Pool.QueryRow(ctx, `SELECT replace(gen_random_uuid()::text,'-','')`).Scan(&suffix); err != nil {
		t.Fatal(err)
	}
	// 1. Sync a unique builtin fixture so repeated runs do not reuse customized records.
	builtin := domain.DeviceProfile{
		Slug:        "test-builtin-sw-24-" + suffix,
		Category:    "switch",
		Vendor:      "TestVendor",
		Model:       "SW-24G",
		USize:       1,
		IsFullDepth: false,
		RatedPowerW: 80,
		WeightKG:    3.5,
		Airflow:     "front_to_rear",
		PowerInputs: 1,
		PortLayout: []domain.PortGroupSpec{
			{Group: "1G GE", Prefix: "GE1/0/", Start: 1, Count: 4, Rows: 1, PortCategory: "ethernet", SpeedMbps: 1000},
		},
	}
	if err := pg.SyncProfiles(ctx, []domain.DeviceProfile{builtin}); err != nil {
		t.Fatalf("SyncProfiles: %v", err)
	}
	p, err := pg.GetProfileBySlug(ctx, builtin.Slug)
	if err != nil {
		t.Fatalf("GetProfileBySlug: %v", err)
	}
	if p.Source != "builtin" || p.IsCustomized {
		t.Fatalf("expected builtin non-customized, got source=%s customized=%v", p.Source, p.IsCustomized)
	}

	// 2. Customize builtin profile in place -> is_customized=true, survives subsequent SyncProfiles!
	edited := p
	edited.RatedPowerW = 95
	edited.PowerInputs = 2
	edited.PortLayout = append(edited.PortLayout, domain.PortGroupSpec{
		Group: "10G SFP+", Prefix: "XGE1/0/", Start: 1, Count: 2, Rows: 1, PortCategory: "sfp_plus", SpeedMbps: 10000,
	})
	updated, err := pg.UpdateProfile(ctx, p.ID, "admin", &edited)
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if !updated.IsCustomized || updated.RatedPowerW != 95 {
		t.Fatalf("expected customized rated_power_w=95, got %+v", updated)
	}
	// Re-run SyncProfiles simulating image upgrade -> MUST NOT overwrite user customization!
	if err := pg.SyncProfiles(ctx, []domain.DeviceProfile{builtin}); err != nil {
		t.Fatalf("second SyncProfiles: %v", err)
	}
	afterSync, err := pg.GetProfileByID(ctx, p.ID)
	if err != nil {
		t.Fatalf("GetProfileByID: %v", err)
	}
	if afterSync.RatedPowerW != 95 || !afterSync.IsCustomized {
		t.Fatalf("SyncProfiles overwrote customized builtin profile! got %+v", afterSync)
	}

	// 3. Create room, rack, and two adjacent devices to test U-size collision guard
	room := &domain.Location{
		Code: "PROF-TEST-RM-" + suffix, Name: "Profile Test Room", Type: "room",
	}
	if err := pg.CreateLocation(ctx, "admin", room); err != nil {
		t.Fatalf("CreateLocation: %v", err)
	}
	roomID := room.ID
	t.Cleanup(func() {
		if _, err := pg.Pool.Exec(context.Background(), `DELETE FROM locations WHERE id=$1`, roomID); err != nil {
			t.Error(err)
		}
	})
	rack := &domain.Rack{
		RoomID: roomID, Code: "R-01", Name: "Rack 01", UHeight: 42, RatedPowerW: 6000,
	}
	if err := pg.CreateRack(ctx, "admin", rack); err != nil {
		t.Fatalf("CreateRack: %v", err)
	}
	rackID := rack.ID

	// Reset builtin first to 1U + 4 ports, mount devA at U10 and devB at U11
	if _, err := pg.ResetBuiltinProfile(ctx, p.ID, "admin", builtin); err != nil {
		t.Fatalf("ResetBuiltinProfile: %v", err)
	}
	u10, u11 := 10, 11
	devA := &domain.Device{
		RoomID: roomID, RackID: &rackID, UPosition: &u10, MountFace: "front",
		ProfileID: p.ID, Name: "SW-U10", Status: "online",
	}
	if err := pg.CreateDevice(ctx, "admin", devA); err != nil {
		t.Fatalf("CreateDevice A: %v", err)
	}
	devB := &domain.Device{
		RoomID: roomID, RackID: &rackID, UPosition: &u11, MountFace: "front",
		ProfileID: p.ID, Name: "SW-U11", Status: "online",
	}
	if err := pg.CreateDevice(ctx, "admin", devB); err != nil {
		t.Fatalf("CreateDevice B: %v", err)
	}

	// Try expanding profile from 1U -> 2U: MUST return ProfileConflictError!
	grow := builtin
	grow.USize = 2
	_, err = pg.UpdateProfile(ctx, p.ID, "admin", &grow)
	var conflictErr *store.ProfileConflictError
	if !errors.As(err, &conflictErr) {
		t.Fatalf("expected ProfileConflictError when expanding U size into occupied U11, got: %v", err)
	}
	if len(conflictErr.Conflicts) == 0 {
		t.Fatalf("expected conflict details in ProfileConflictError")
	}

	// 4. Add 2 uplink ports to profile & run additive-only SyncMissingInterfaces
	addPorts := builtin
	addPorts.PortLayout = append(addPorts.PortLayout, domain.PortGroupSpec{
		Group: "10G SFP+", Prefix: "XGE1/0/", Start: 1, Count: 2, Rows: 1, PortCategory: "sfp_plus", SpeedMbps: 10000,
	})
	if _, err := pg.UpdateProfile(ctx, p.ID, "admin", &addPorts); err != nil {
		t.Fatalf("UpdateProfile addPorts: %v", err)
	}
	// Existing interfaces should still be untouched (4 ports) before explicit sync
	ifacesBefore, _ := pg.ListInterfaces(ctx, devA.ID)
	if len(ifacesBefore) != 4 {
		t.Fatalf("expected 4 existing ports before sync, got %d", len(ifacesBefore))
	}
	syncRes, err := pg.SyncMissingInterfaces(ctx, p.ID, "", "admin")
	if err != nil {
		t.Fatalf("SyncMissingInterfaces: %v", err)
	}
	if syncRes.DevicesChecked != 2 || syncRes.DevicesUpdated != 2 || syncRes.PortsAdded != 4 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}
	ifacesAfter, _ := pg.ListInterfaces(ctx, devA.ID)
	if len(ifacesAfter) != 6 {
		t.Fatalf("expected 6 ports after additive sync, got %d", len(ifacesAfter))
	}

	// 5. Clone profile + archive + delete protection
	cloned, err := pg.CloneProfile(ctx, p.ID, "admin", "", "", "SW-24G-Branch-"+suffix)
	if err != nil {
		t.Fatalf("CloneProfile: %v", err)
	}
	if cloned.Source != "custom" || cloned.IsCustomized {
		t.Fatalf("expected custom clone, got %+v", cloned)
	}
	// Builtin cannot be hard-deleted
	if err := pg.DeleteProfile(ctx, p.ID, "admin"); err == nil {
		t.Fatal("expected builtin profile hard delete to fail")
	}
	// Unused custom clone can be archived and deleted
	archived, err := pg.SetProfileArchived(ctx, cloned.ID, "admin", true)
	if err != nil || !archived.IsArchived {
		t.Fatalf("SetProfileArchived failed: %+v %v", archived, err)
	}
	if err := pg.DeleteProfile(ctx, cloned.ID, "admin"); err != nil {
		t.Fatalf("DeleteProfile unused custom clone failed: %v", err)
	}

	// 6. NetBox upsert persists to DB
	nbProf, _, err := profile.ConvertNetBoxToProfile([]byte("manufacturer: Aruba\nmodel: 2930F-24G\nu_height: 1\ninterfaces:\n  - name: 1\n    type: 1000base-t\n  - name: 2\n    type: 1000base-t\n"), "switch")
	if err != nil {
		t.Fatalf("ConvertNetBoxToProfile: %v", err)
	}
	nbProf.Slug += "-" + suffix
	savedNB, created, err := pg.UpsertImportedProfile(ctx, "admin", &nbProf)
	if err != nil || !created || savedNB.Source != "netbox" {
		t.Fatalf("UpsertImportedProfile failed: created=%v prof=%+v err=%v", created, savedNB, err)
	}
}
