CREATE OR REPLACE FUNCTION guard_device_rack_placement() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE target_room uuid; height integer; span integer; full_depth boolean;
BEGIN
    IF TG_OP='UPDATE' AND NEW.rack_id IS NOT DISTINCT FROM OLD.rack_id
       AND NEW.u_position IS NOT DISTINCT FROM OLD.u_position AND NEW.mount_face=OLD.mount_face
       AND NEW.profile_id=OLD.profile_id THEN RETURN NEW; END IF;
    IF NEW.rack_id IS NULL THEN RETURN NEW; END IF;
    SELECT room_id,u_height INTO target_room,height FROM racks WHERE id=NEW.rack_id FOR UPDATE;
    IF target_room IS DISTINCT FROM NEW.room_id THEN
        RAISE EXCEPTION 'rack belongs to a different room' USING ERRCODE='23514';
    END IF;
    IF NEW.mount_face='side' THEN RETURN NEW; END IF;
    SELECT ceil(u_size)::integer,is_full_depth INTO span,full_depth FROM device_profiles WHERE id=NEW.profile_id;
    IF span<=0 THEN RETURN NEW; END IF;
    IF NEW.mount_face NOT IN ('front','rear') OR NEW.u_position IS NULL OR NEW.u_position<1 OR NEW.u_position+span-1>height THEN
        RAISE EXCEPTION 'device placement exceeds rack bounds' USING ERRCODE='23514';
    END IF;
    IF EXISTS (SELECT FROM devices d JOIN device_profiles p ON p.id=d.profile_id
        WHERE d.rack_id=NEW.rack_id AND d.id IS DISTINCT FROM NEW.id AND d.mount_face IN ('front','rear')
        AND ceil(p.u_size)>0 AND (full_depth OR p.is_full_depth OR d.mount_face=NEW.mount_face)
        AND d.u_position<NEW.u_position+span AND NEW.u_position<d.u_position+ceil(p.u_size)) THEN
        RAISE EXCEPTION 'rack face and U positions overlap' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS device_rack_placement_guard ON devices;
CREATE TRIGGER device_rack_placement_guard BEFORE INSERT OR UPDATE ON devices
FOR EACH ROW EXECUTE FUNCTION guard_device_rack_placement();
