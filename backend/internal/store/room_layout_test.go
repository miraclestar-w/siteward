package store

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/testpg"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestLiveRoomLayoutAtomicityAndEntityAttributeDeletion(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	id := func(query string, args ...any) string {
		t.Helper()
		var value string
		if err := pg.Pool.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	room := id(`INSERT INTO locations(type,code,name,attrs) VALUES('room',gen_random_uuid()::text,'Layout Fixture','{"keep":1,"remove":2}') RETURNING id::text`)
	other := id(`INSERT INTO locations(type,code,name) VALUES('room',gen_random_uuid()::text,'Other Layout Fixture') RETURNING id::text`)
	defer func() {
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM locations WHERE id=ANY($1::uuid[])`, []string{room, other})
	}()
	profile := id(`INSERT INTO device_profiles(slug,category,vendor,model) VALUES(gen_random_uuid()::text,'temp_humi','Fixture','Fixture') RETURNING id::text`)
	defer func() {
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM devices WHERE profile_id=$1`, profile)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM device_profiles WHERE id=$1`, profile)
	}()
	rack := id(`INSERT INTO racks(room_id,code,name,attrs) VALUES($1,'FIXTURE','Fixture','{"keep":1,"remove":2}') RETURNING id::text`, room)
	wrong := id(`INSERT INTO racks(room_id,code,name) VALUES($1,'FIXTURE','Other Fixture') RETURNING id::text`, other)
	device := id(`INSERT INTO devices(room_id,profile_id,name,attrs) VALUES($1,$2,'Fixture','{"keep":1,"remove":2}') RETURNING id::text`, room, profile)
	port := id(`INSERT INTO interfaces(device_id,name,port_category,attrs) VALUES($1,'fixture','sensor_io','{"keep":1,"remove":2}') RETURNING id::text`, device)
	attrs := domain.JSONMap{"keep": "new", "remove": nil}

	for _, err := range []error{pg.UpdateLocation(ctx, room, "fixture", domain.LocationPatch{Attrs: attrs}), pg.UpdateRack(ctx, rack, "fixture", domain.RackPatch{Attrs: attrs}), pg.UpdateDevice(ctx, device, "fixture", domain.DevicePatch{Attrs: attrs}), pg.UpdateInterface(ctx, port, "fixture", domain.InterfacePatch{Attrs: attrs})} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for table, entity := range map[string]string{"locations": room, "racks": rack, "devices": device, "interfaces": port} {
		var valid bool
		if err := pg.Pool.QueryRow(ctx, fmt.Sprintf(`SELECT NOT(attrs ? 'remove') AND attrs->>'keep'='new' FROM %s WHERE id=$1`, table), entity).Scan(&valid); err != nil || !valid {
			t.Fatalf("attribute deletion failed for %s", table)
		}
	}
	makePatch := func(racks []map[string]any, deviceVersion int) RoomLayoutPatch {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"floorplan_cfg": map[string]any{"use_custom_coords": true}, "racks": racks, "devices": []map[string]any{{"id": device, "room_pos_x": 7, "room_pos_y": 8, "version": deviceVersion}}})
		var patch RoomLayoutPatch
		if err := json.Unmarshal(body, &patch); err != nil {
			t.Fatal(err)
		}
		return patch
	}
	poses := []map[string]any{{"id": rack, "pos_x": 4, "pos_y": 5, "rotation_deg": 90}, {"id": wrong, "pos_x": 6, "pos_y": 6, "rotation_deg": 0}}
	if err := pg.SaveRoomLayout(ctx, room, "fixture", makePatch(poses, 2)); !errors.Is(err, ErrRoomLayoutConflict) {
		t.Fatal("accepted cross-room layout")
	}
	var valid bool
	if err := pg.Pool.QueryRow(ctx, `SELECT pos_x=0 FROM racks WHERE id=$1`, rack).Scan(&valid); err != nil || !valid {
		t.Fatal("failed layout partially saved rack")
	}
	if err := pg.SaveRoomLayout(ctx, room, "fixture", makePatch(poses[:1], 2)); err != nil {
		t.Fatal(err)
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT r.pos_x=4 AND d.room_pos_x=7 AND d.version=3 AND l.floorplan_cfg->>'use_custom_coords'='true'
 FROM racks r JOIN locations l ON l.id=r.room_id JOIN devices d ON d.room_id=l.id WHERE r.id=$1 AND d.id=$2`, rack, device).Scan(&valid); err != nil || !valid {
		t.Fatal("successful layout failed readback")
	}
	poses[0]["pos_x"] = 99
	if err := pg.SaveRoomLayout(ctx, room, "fixture", makePatch(poses[:1], 2)); !errors.Is(err, ErrRoomLayoutConflict) {
		t.Fatal("accepted stale device version")
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT pos_x=4 FROM racks WHERE id=$1`, rack).Scan(&valid); err != nil || !valid {
		t.Fatal("stale update partially saved rack")
	}
}
