package store

import (
	"context"
	"dcim/internal/testpg"
	"testing"
	"time"
)

func TestLiveRackPlacementGuardsAllWritesAndConcurrentInserts(t *testing.T) {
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
		var result string
		if err := pg.Pool.QueryRow(ctx, query, args...).Scan(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	room := id(`INSERT INTO locations(type,code,name) VALUES('room',gen_random_uuid()::text,'Placement Fixture') RETURNING id::text`)
	profile := id(`INSERT INTO device_profiles(slug,category,vendor,model,u_size) VALUES(gen_random_uuid()::text,'switch','Fixture','Fixture',1) RETURNING id::text`)
	full := id(`INSERT INTO device_profiles(slug,category,vendor,model,u_size,is_full_depth) VALUES(gen_random_uuid()::text,'server','Fixture','Fixture',1,true) RETURNING id::text`)
	rack := id(`INSERT INTO racks(room_id,code,name,u_height) VALUES($1,'FIXTURE','Fixture',20) RETURNING id::text`, room)
	defer func() {
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM locations WHERE id=$1`, room)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM device_profiles WHERE id=ANY($1::uuid[])`, []string{profile, full})
	}()
	insert := func(profileID, face string, u int) error {
		_, err := pg.Pool.Exec(ctx, `INSERT INTO devices(room_id,rack_id,profile_id,name,mount_face,u_position) VALUES($1,$2,$3,'Fixture',$4,$5)`, room, rack, profileID, face, u)
		return err
	}
	if err := insert(profile, "front", 1); err != nil {
		t.Fatal(err)
	}
	if err := insert(profile, "rear", 1); err != nil {
		t.Fatal("opposite shallow faces should share a U slot")
	}
	if err := insert(full, "front", 1); err == nil {
		t.Fatal("full-depth overlap was accepted")
	}
	if err := insert(profile, "front", 21); err == nil {
		t.Fatal("out-of-bounds placement was accepted")
	}
	outcomes := make(chan error, 2)
	for range 2 {
		go func() { outcomes <- insert(profile, "front", 10) }()
	}
	accepted := 0
	for range 2 {
		if <-outcomes == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("concurrent placement accepted %d writes", accepted)
	}
	racks, err := pg.ListRacks(ctx, room)
	if err != nil || len(racks) != 1 || racks[0].UsedU != 2 {
		t.Fatal("two faces counted the same U slot twice")
	}
}
