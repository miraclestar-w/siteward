package store

import (
	"context"
	"dcim/internal/domain"
	"encoding/json"
	"errors"
	"math"
)

var ErrRoomLayoutConflict = errors.New("room layout changed or contains an asset outside this room")

type RoomLayoutPatch struct {
	Floorplan domain.JSONMap `json:"floorplan_cfg"`
	Attrs     domain.JSONMap `json:"attrs"`
	Racks     []struct {
		ID       string  `json:"id"`
		X        float64 `json:"pos_x"`
		Y        float64 `json:"pos_y"`
		Rotation float64 `json:"rotation_deg"`
	} `json:"racks"`
	Devices []struct {
		ID      string  `json:"id"`
		X       float64 `json:"room_pos_x"`
		Y       float64 `json:"room_pos_y"`
		Version int     `json:"version"`
	} `json:"devices"`
}

func (s *PGStore) SaveRoomLayout(ctx context.Context, room, actor string, patch RoomLayoutPatch) error {
	if patch.Floorplan == nil || len(patch.Racks)+len(patch.Devices) > 1000 {
		return ErrRoomLayoutConflict
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM locations WHERE id=$1 AND type='room' FOR UPDATE`, room).Scan(&locked); err != nil {
		return ErrRoomLayoutConflict
	}
	finite := func(values ...float64) bool {
		for _, value := range values {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return false
			}
		}
		return true
	}
	for _, rack := range patch.Racks {
		if !finite(rack.X, rack.Y, rack.Rotation) {
			return ErrRoomLayoutConflict
		}
		tag, err := tx.Exec(ctx, `UPDATE racks SET pos_x=$3,pos_y=$4,rotation_deg=$5 WHERE id=$1 AND room_id=$2`, rack.ID, room, rack.X, rack.Y, rack.Rotation)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrRoomLayoutConflict
		}
	}
	for _, device := range patch.Devices {
		if device.Version < 1 || !finite(device.X, device.Y) {
			return ErrRoomLayoutConflict
		}
		tag, err := tx.Exec(ctx, `UPDATE devices SET room_pos_x=$3,room_pos_y=$4,version=version+1,updated_at=now() WHERE id=$1 AND room_id=$2 AND version=$5`, device.ID, room, device.X, device.Y, device.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrRoomLayoutConflict
		}
	}
	config, err := json.Marshal(patch.Floorplan)
	if err != nil {
		return err
	}
	attrs, err := json.Marshal(patch.Attrs)
	if err != nil {
		return err
	}
	if patch.Attrs == nil {
		attrs = []byte(`{}`)
	}
	if _, err := tx.Exec(ctx, `UPDATE locations SET floorplan_cfg=$2,attrs=attrs||$3::jsonb,updated_at=now() WHERE id=$1`, room, config, attrs); err != nil {
		return err
	}
	diff, _ := json.Marshal(map[string]int{"racks": len(patch.Racks), "devices": len(patch.Devices)})
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor,action,entity_type,entity_id,diff) VALUES($1,'room_layout','location',$2,$3)`, actor, room, diff); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
