//go:build !nodemo

package store

import (
	"context"
	"encoding/json"
	"fmt"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
)

// SeedScalePack5x expands the baseline 61-device demo dataset idempotently to 300+ devices (~52 racks across 6 rooms).
func (s *PGStore) SeedScalePack5x(ctx context.Context) error {
	var totalDevs int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&totalDevs); err != nil {
		return err
	}
	if totalDevs >= 250 {
		return nil
	}

	profiles, err := s.ListProfiles(ctx)
	if err != nil {
		return err
	}
	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.Slug] = p
	}

	ensureLoc := func(parentID *string, typ, code, name string, lat, lng float64, fp, attrs domain.JSONMap) (string, error) {
		var existingID string
		if err := s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE code = $1`, code).Scan(&existingID); err == nil {
			return existingID, nil
		}
		fpJ, _ := json.Marshal(fp)
		atJ, _ := json.Marshal(attrs)
		var id string
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO locations (parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text`,
			parentID, typ, code, name, lat, lng, fpJ, atJ).Scan(&id)
		return id, err
	}

	// Ensure 2 additional regional cities/rooms (total 6 rooms)
	hzCity, err := ensureLoc(nil, "city", "CITY-HZ", "杭州市", 30.2741, 120.1551, domain.JSONMap{}, domain.JSONMap{"region": "华东"})
	if err != nil {
		return err
	}
	cdCity, _ := ensureLoc(nil, "city", "CITY-CD", "成都市", 30.5728, 104.0668, domain.JSONMap{}, domain.JSONMap{"region": "西南"})
	hzBld, _ := ensureLoc(&hzCity, "building", "BLD-HZ-C", "杭州云研发园", 30.28, 120.16, domain.JSONMap{}, domain.JSONMap{"address": "余杭区文一西路 969 号"})
	cdBld, _ := ensureLoc(&cdCity, "building", "BLD-CD-W", "西部智算中心", 30.55, 104.07, domain.JSONMap{}, domain.JSONMap{"address": "高新区天府软件园 E 座"})

	roomHZ5F, _ := ensureLoc(&hzBld, "room", "ROOM-HZ-5F", "5F 研发核心机房", 30.28, 120.16,
		domain.JSONMap{"width_m": 10.0, "height_m": 7.0, "tier": "Tier-3"}, domain.JSONMap{"owner": "周工", "ac_units": 2})
	roomCD3F, _ := ensureLoc(&cdBld, "room", "ROOM-CD-3F", "3F 西部节点机房", 30.55, 104.07,
		domain.JSONMap{"width_m": 8.5, "height_m": 6.5, "tier": "Tier-2"}, domain.JSONMap{"owner": "吴工", "ac_units": 2})

	roomCodeToID := map[string]string{}
	rRows, err := s.Pool.Query(ctx, `SELECT code, id::text FROM locations WHERE type = 'room'`)
	if err != nil {
		return err
	}
	for rRows.Next() {
		var code, id string
		if rRows.Scan(&code, &id) == nil {
			roomCodeToID[code] = id
		}
	}
	rRows.Close()

	// Ensure at least 1 collector per room
	colByRoom := map[string]string{}
	cRows, _ := s.Pool.Query(ctx, `SELECT location_id::text, id::text FROM collectors WHERE ha_role = 'primary'`)
	for cRows.Next() {
		var rid, cid string
		if cRows.Scan(&rid, &cid) == nil {
			colByRoom[rid] = cid
		}
	}
	cRows.Close()
	for _, rc := range []struct{ code, rid, name string }{
		{"COL-HZ-5F", roomHZ5F, "杭州5F边缘采集器"},
		{"COL-CD-3F", roomCD3F, "成都3F边缘采集器"},
	} {
		if _, ok := colByRoom[rc.rid]; !ok && rc.rid != "" {
			var cid string
			_ = s.Pool.QueryRow(ctx, `
				INSERT INTO collectors (location_id, code, name, mode, ha_role, status, version, config_hash)
				VALUES ($1,$2,$3,'simulator','primary','online','1.2.0','sha256:9f2a1c')
				ON CONFLICT (code) DO UPDATE SET status = 'online' RETURNING id::text`,
				rc.rid, rc.code+"-A", rc.name+" (主)").Scan(&cid)
			colByRoom[rc.rid] = cid
		}
	}

	// Ensure existing rooms have clean 2-row aisle layout coordinates for A01..A04 too
	ensureRack := func(roomID, code, name string, power int, x, y, rot float64) (string, error) {
		var id string
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO racks (room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, attrs)
			VALUES ($1,$2,$3,42,800,1200,$4,$5,$6,0,$7,'{"aisle":"cold"}'::jsonb)
			ON CONFLICT (room_id, code) DO UPDATE SET pos_x = EXCLUDED.pos_x, pos_y = EXCLUDED.pos_y, rotation_deg = EXCLUDED.rotation_deg
			RETURNING id::text`,
			roomID, code, name, power, x, y, rot).Scan(&id)
		return id, err
	}

	type slotSpec struct {
		u    int
		face string
		slug string
		role string
	}
	denseComputePattern := []slotSpec{
		{41, "front", "huawei-ce6865-48s8cq-ei", "TOR接入"},
		{39, "front", "cisco-c9300-48p", "带外管理"},
		{35, "front", "dell-poweredge-r750", "计算节点"},
		{32, "front", "dell-poweredge-r750", "计算节点"},
		{29, "front", "huawei-2288h-v6", "容器宿主机"},
		{26, "front", "huawei-2288h-v6", "容器宿主机"},
		{23, "front", "dell-poweredge-r750", "分布式存储"},
		{19, "front", "huawei-2288h-v6", "数据库备库"},
		{1, "front", "huawei-ups2000-g-10krtl", "机柜备电"},
		{0, "side", "apc-ap8953-pdu", "智能PDU"},
	}
	netSecurityPattern := []slotSpec{
		{41, "front", "cisco-n9k-c93180yc-fx3", "骨干汇聚"},
		{39, "front", "huawei-s6730-h48x6c", "万兆核心"},
		{36, "front", "huawei-usg6555e", "边界防火墙"},
		{34, "front", "h3c-s5130s-52s-ei", "办公接入"},
		{32, "front", "huawei-s5735-l48t4x-a1", "冗余接入"},
		{28, "front", "dell-poweredge-r750", "网络控制节点"},
		{15, "front", "apc-srt10krmxli", "核心UPS"},
		{0, "side", "apc-ap8953-pdu", "智能PDU"},
	}
	edgeMixedPattern := []slotSpec{
		{41, "front", "cisco-c9200l-48t-4x", "楼层接入"},
		{39, "front", "h3c-s5130s-52s-ei", "备接入"},
		{35, "front", "huawei-2288h-v6", "边缘网关主机"},
		{31, "front", "dell-poweredge-r750", "缓存与日志"},
		{27, "front", "generic-io-module", "动环IO采集"},
		{3, "front", "vertiv-gxt5-10kirt5uxle", "维谛UPS"},
		{0, "side", "apc-ap8953-pdu", "智能PDU"},
	}

	existingNames := map[string]bool{}
	dRows, _ := s.Pool.Query(ctx, `SELECT name FROM devices`)
	for dRows.Next() {
		var nm string
		if dRows.Scan(&nm) == nil {
			existingNames[nm] = true
		}
	}
	dRows.Close()

	type devInsert struct {
		roomID   string
		rackID   *string
		uPos     *int
		face     string
		rx, ry   float64
		prof     domain.DeviceProfile
		colID    string
		name     string
		asset    string
		ip       string
		status   string
		attrsRaw []byte
	}
	var toInsert []devInsert

	statuses := []string{"online", "online", "online", "online", "online", "online", "warning", "online"}
	ipSeed := 100

	queueDev := func(roomID string, rackID *string, uPos *int, face string, rx, ry float64, slug, name, asset, ip, role string, idx int) {
		if existingNames[name] {
			return
		}
		prof, ok := profMap[slug]
		if !ok {
			return
		}
		existingNames[name] = true
		colID := colByRoom[roomID]
		if colID == "" {
			return
		}
		atJ, _ := json.Marshal(domain.JSONMap{"role": role, "scale_pack": "5x"})
		toInsert = append(toInsert, devInsert{
			roomID: roomID, rackID: rackID, uPos: uPos, face: face, rx: rx, ry: ry,
			prof: prof, colID: colID, name: name, asset: asset, ip: ip,
			status: statuses[idx%len(statuses)], attrsRaw: atJ,
		})
	}

	type roomPlan struct {
		roomCode   string
		prefix     string
		rackStart  int
		rackTotal  int
		subnetB    int
		rowCols    int
	}
	plans := []roomPlan{
		{"ROOM-BJ-A3F", "BJ-A3F", 1, 12, 12, 6},
		{"ROOM-BJ-B1F", "BJ-B1F", 1, 8, 14, 4},
		{"ROOM-SH-2F", "SH-2F", 1, 10, 22, 5},
		{"ROOM-SZ-4F", "SZ-4F", 1, 8, 32, 4},
		{"ROOM-HZ-5F", "HZ-5F", 1, 8, 42, 4},
		{"ROOM-CD-3F", "CD-3F", 1, 6, 52, 3},
	}

	rackPrefixMap := map[string]string{
		"ROOM-BJ-A3F": "A",
		"ROOM-BJ-B1F": "B",
		"ROOM-SH-2F":  "SH",
		"ROOM-SZ-4F":  "SZ",
		"ROOM-HZ-5F":  "HZ",
		"ROOM-CD-3F":  "CD",
	}

	for _, pl := range plans {
		rid := roomCodeToID[pl.roomCode]
		if rid == "" {
			continue
		}
		rPrefix := rackPrefixMap[pl.roomCode]
		for rIdx := pl.rackStart; rIdx <= pl.rackTotal; rIdx++ {
			col := (rIdx - 1) % pl.rowCols
			row := (rIdx - 1) / pl.rowCols
			rkCode := fmt.Sprintf("%s%02d", rPrefix, rIdx)
			roleTitle := "综合业务机柜"
			pattern := denseComputePattern
			if rIdx%3 == 1 {
				roleTitle = "核心网络汇集柜"
				pattern = netSecurityPattern
			} else if rIdx%3 == 2 {
				roleTitle = "边缘混合计算柜"
				pattern = edgeMixedPattern
			}
			rkName := fmt.Sprintf("%s %s", rkCode, roleTitle)
			x := 1.0 + float64(col)*1.25
			y := 1.8 + float64(row)*2.6
			rot := 0.0
			if row > 0 {
				rot = 180.0
			}
			rkID, err := ensureRack(rid, rkCode, rkName, 10000, x, y, rot)
			if err != nil {
				continue
			}

			// Skip filling devices in the original 4 rooms' pre-existing lower rack codes if already populated
			if pl.roomCode == "ROOM-BJ-A3F" && rIdx <= 4 {
				continue
			}
			if pl.roomCode == "ROOM-BJ-B1F" && rIdx <= 2 {
				continue
			}
			if pl.roomCode == "ROOM-SH-2F" && rIdx <= 3 {
				continue
			}
			if pl.roomCode == "ROOM-SZ-4F" && rIdx <= 3 {
				continue
			}

			for sIdx, sp := range pattern {
				ipSeed++
				hostOctet := (ipSeed % 200) + 20
				devName := fmt.Sprintf("%s-%s-D%02d", pl.prefix, rkCode, sIdx+1)
				assetTag := fmt.Sprintf("%s-%s-%03d", rPrefix, rkCode, sIdx+1)
				ipAddr := fmt.Sprintf("10.%d.%d.%d", pl.subnetB, rIdx+10, hostOctet)
				var uP *int
				if sp.u > 0 {
					uVal := sp.u
					uP = &uVal
				}
				rkCopy := rkID
				queueDev(rid, &rkCopy, uP, sp.face, 0, 0, sp.slug, devName, assetTag, ipAddr, sp.role, ipSeed)
			}
		}

		// Add extra room temp/humi + water leak probes so every expanded room has rich perimeter sensors
		queueDev(rid, nil, nil, "room", 2.0, 2.2, "generic-modbus-temp-humi", pl.prefix+"-TH-AISLE-A", pl.prefix+"-ENV-T1", fmt.Sprintf("10.%d.200.11", pl.subnetB), "A列冷通道", 1)
		queueDev(rid, nil, nil, "room", 5.2, 4.0, "generic-modbus-temp-humi", pl.prefix+"-TH-AISLE-B", pl.prefix+"-ENV-T2", fmt.Sprintf("10.%d.200.12", pl.subnetB), "B列热通道", 2)
		queueDev(rid, nil, nil, "room", 1.2, 4.8, "generic-modbus-water-leak", pl.prefix+"-WL-CRAC", pl.prefix+"-ENV-W1", fmt.Sprintf("10.%d.200.21", pl.subnetB), "空调水盘感应", 3)
	}

	if len(toInsert) == 0 {
		return nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	protoDefault, _ := json.Marshal(domain.JSONMap{"protocol": "snmp_v2c", "community": "dcim_ro_secret", "port": 161})
	vlanDefault, _ := json.Marshal(domain.JSONMap{"mode": "trunk", "pvid": 10, "allowed": "10,20,100"})

	batch := &pgx.Batch{}
	insertedIDs := make([]string, len(toInsert))
	for i, dv := range toInsert {
		var devID string
		err := tx.QueryRow(ctx, `
			INSERT INTO devices (room_id, rack_id, u_position, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id::text`,
			dv.roomID, dv.rackID, dv.uPos, dv.face, dv.rx, dv.ry, dv.prof.ID, dv.colID,
			dv.name, dv.asset, "SN-"+dv.asset, dv.ip, protoDefault, dv.status, dv.attrsRaw).Scan(&devID)
		if err != nil {
			return err
		}
		insertedIDs[i] = devID

		ifIdx := 1
		for _, grp := range dv.prof.PortLayout {
			limit := grp.Count
			if limit > 12 {
				limit = 12 // Keep scaled demo interface seeding brisk while covering access + uplinks
			}
			for j := 0; j < limit; j++ {
				portNum := grp.Start + j
				ifName := fmt.Sprintf("%s%d", grp.Prefix, portNum)
				oper := "up"
				peer := fmt.Sprintf("Peer-%02d", portNum)
				if j >= 8 {
					oper = "down"
					peer = "未接线"
				}
				batch.Queue(`
					INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, vlan_info, description, peer_label, cable_type)
					VALUES ($1,$2,$3,$4,$5,'up',$6,$7,$8,$9,$10,'cat6a')
					ON CONFLICT (device_id, name) DO NOTHING`,
					devID, ifName, ifIdx, grp.PortCategory, grp.SpeedMbps, oper,
					fmt.Sprintf("00:1c:22:%02x:%02x:%02x", i%255, ifIdx%255, (portNum*5)%255),
					vlanDefault, grp.Group, peer)
				ifIdx++
			}
		}
	}

	br := tx.SendBatch(ctx, batch)
	if err := br.Close(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_ = s.SyncLocationLtreePaths(ctx)
	return nil
}

// EnsurePeerInterfaceLinks links room switch uplinks bidirectionally to peer core/agg switches and enriches L1/L2 port attrs.
func (s *PGStore) EnsurePeerInterfaceLinks(ctx context.Context) error {
	var linked int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM interfaces WHERE peer_interface_id IS NOT NULL`).Scan(&linked); err == nil && linked >= 240 {
		return nil
	}

	type ifRow struct {
		ifID     string
		ifName   string
		devID    string
		devName  string
		roomID   string
		category string
		portCat  string
		speed    int
		oper     string
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id::text, i.name, d.id::text, d.name, d.room_id::text, p.category, i.port_category, i.speed_mbps, i.oper_status
		FROM interfaces i
		JOIN devices d ON d.id = i.device_id
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE p.category IN ('switch', 'firewall', 'router', 'server')
		ORDER BY d.room_id, d.name, i.if_index`)
	if err != nil {
		return err
	}
	defer rows.Close()

	byRoom := map[string][]ifRow{}
	for rows.Next() {
		var r ifRow
		if rows.Scan(&r.ifID, &r.ifName, &r.devID, &r.devName, &r.roomID, &r.category, &r.portCat, &r.speed, &r.oper) == nil {
			byRoom[r.roomID] = append(byRoom[r.roomID], r)
		}
	}
	rows.Close()

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch := &pgx.Batch{}
	for _, list := range byRoom {
		var corePorts, edgePorts []ifRow
		for _, r := range list {
			if r.oper != "up" {
				continue
			}
			isCore := r.category == "switch" && (len(r.devName) > 0 && (containsAny(r.devName, "CORE", "AGG", "LEAF", "-D01", "SW01")))
			if isCore {
				corePorts = append(corePorts, r)
			} else if r.portCat == "sfp_plus" || r.portCat == "sfp28" || r.portCat == "qsfp28" || r.portCat == "ethernet" {
				edgePorts = append(edgePorts, r)
			}
		}

		usedIf := map[string]bool{}
		// Link edge/server ports onto available core switch ports
		for _, ep := range edgePorts {
			if usedIf[ep.ifID] {
				continue
			}
			for _, cp := range corePorts {
				if usedIf[cp.ifID] || cp.devID == ep.devID {
					continue
				}
				usedIf[ep.ifID] = true
				usedIf[cp.ifID] = true
				lblE := fmt.Sprintf("%s · %s", cp.devName, cp.ifName)
				lblC := fmt.Sprintf("%s · %s", ep.devName, ep.ifName)
				batch.Queue(`UPDATE interfaces SET peer_interface_id = $2, peer_label = $3 WHERE id = $1`, ep.ifID, cp.ifID, lblE)
				batch.Queue(`UPDATE interfaces SET peer_interface_id = $2, peer_label = $3 WHERE id = $1`, cp.ifID, ep.ifID, lblC)
				break
			}
		}

		// Link remaining unused core ports between different core switches (inter-core trunking)
		for i := 0; i < len(corePorts); i++ {
			a := corePorts[i]
			if usedIf[a.ifID] {
				continue
			}
			for j := i + 1; j < len(corePorts); j++ {
				b := corePorts[j]
				if usedIf[b.ifID] || a.devID == b.devID {
					continue
				}
				usedIf[a.ifID] = true
				usedIf[b.ifID] = true
				batch.Queue(`UPDATE interfaces SET peer_interface_id = $2, peer_label = $3 WHERE id = $1`, a.ifID, b.ifID, fmt.Sprintf("%s · %s", b.devName, b.ifName))
				batch.Queue(`UPDATE interfaces SET peer_interface_id = $2, peer_label = $3 WHERE id = $1`, b.ifID, a.ifID, fmt.Sprintf("%s · %s", a.devName, a.ifName))
				break
			}
		}

		// Enrich L1/L2 port diagnostics in attrs (duplex, mtu, sfp optical levels, crc_errors, ref_mbps)
		for idx, r := range list {
			if r.oper != "up" {
				continue
			}
			isOpt := r.portCat == "sfp_plus" || r.portCat == "sfp28" || r.portCat == "qsfp28"
			mtu := 1500
			sfpMod := "1000BASE-T RJ45"
			rxDbm := 0.0
			txDbm := 0.0
			refIn := 180.0 + float64((idx*37)%620)
			refOut := 120.0 + float64((idx*29)%540)
			if isOpt {
				mtu = 9216
				sfpMod = "SFP28-25G-SR / 850nm"
				if r.speed >= 100000 {
					sfpMod = "QSFP28-100G-SR4 / 850nm"
				} else if r.speed == 10000 {
					sfpMod = "SFP+-10G-LR / 1310nm"
				}
				rxDbm = -2.1 - float64(idx%15)*0.1
				txDbm = -1.6 - float64(idx%9)*0.1
				refIn = 1450.0 + float64((idx*113)%4200)
				refOut = 980.0 + float64((idx*97)%3600)
			}
			attrsJ, _ := json.Marshal(domain.JSONMap{
				"duplex":         "full",
				"mtu":            mtu,
				"sfp_module":     sfpMod,
				"optical_rx_dbm": rxDbm,
				"optical_tx_dbm": txDbm,
				"crc_errors":     0,
				"ref_in_mbps":    refIn,
				"ref_out_mbps":   refOut,
			})
			batch.Queue(`UPDATE interfaces SET attrs = COALESCE(attrs, '{}'::jsonb) || $2::jsonb WHERE id = $1 AND NOT (attrs ? 'mtu')`, r.ifID, attrsJ)
		}
	}

	br := tx.SendBatch(ctx, batch)
	if err := br.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}

// EnsureStackTopology seeds realistic Huawei CSS/iStack, Cisco vPC/StackWise, and H3C IRF switch stacks + physical stack ports.
func (s *PGStore) EnsureStackTopology(ctx context.Context) error {
	var stacked int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE attrs ? 'stack_group'`).Scan(&stacked); err == nil && stacked >= 6 {
		return nil
	}

	type stackPair struct {
		group    string
		protocol string
		member1  string
		member2  string
		speedLbl string
	}
	pairs := []stackPair{
		{"BJ-A3F-CORE-CSS", "Huawei CSS", "BJ-A3F-CORE01", "BJ-A3F-CORE02", "100G QSFP28 CSS"},
		{"BJ-A3F-ACC-ISTACK", "Huawei iStack", "BJ-A3F-SW01", "BJ-A3F-SW02", "10G Stack-Port"},
		{"SH-2F-VPC-CORE", "Cisco vPC/Stack", "SH-2F-CORE01", "SH-2F-AGG01", "40G/100G vPC Peer-Link"},
		{"SZ-4F-IRF-01", "H3C IRF", "SZ-4F-SW01", "SZ-4F-SW02", "10G IRF-Port"},
	}

	for _, pr := range pairs {
		var id1, id2 string
		_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM devices WHERE name = $1`, pr.member1).Scan(&id1)
		_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM devices WHERE name = $1`, pr.member2).Scan(&id2)
		if id1 == "" || id2 == "" {
			continue
		}
		a1, _ := json.Marshal(domain.JSONMap{
			"stack_group":     pr.group,
			"stack_member_id": 1,
			"stack_role":      "master",
			"stack_protocol":  pr.protocol,
		})
		a2, _ := json.Marshal(domain.JSONMap{
			"stack_group":     pr.group,
			"stack_member_id": 2,
			"stack_role":      "standby",
			"stack_protocol":  pr.protocol,
		})
		_, _ = s.Pool.Exec(ctx, `UPDATE devices SET attrs = COALESCE(attrs, '{}'::jsonb) || $2::jsonb WHERE id = $1`, id1, a1)
		_, _ = s.Pool.Exec(ctx, `UPDATE devices SET attrs = COALESCE(attrs, '{}'::jsonb) || $2::jsonb WHERE id = $1`, id2, a2)

		// Pick highest-speed up port on each switch and designate as physical Stack Link between Member 1 and Member 2
		var if1, name1, if2, name2 string
		_ = s.Pool.QueryRow(ctx, `
			SELECT id::text, name FROM interfaces
			WHERE device_id = $1 AND port_category IN ('qsfp28','sfp28','sfp_plus')
			ORDER BY speed_mbps DESC, if_index DESC LIMIT 1`, id1).Scan(&if1, &name1)
		_ = s.Pool.QueryRow(ctx, `
			SELECT id::text, name FROM interfaces
			WHERE device_id = $1 AND port_category IN ('qsfp28','sfp28','sfp_plus')
			ORDER BY speed_mbps DESC, if_index DESC LIMIT 1`, id2).Scan(&if2, &name2)
		if if1 != "" && if2 != "" {
			stkAttrs, _ := json.Marshal(domain.JSONMap{
				"is_stack_port": true,
				"stack_link":    pr.speedLbl,
				"duplex":        "full",
				"mtu":           9216,
				"crc_errors":    0,
			})
			_, _ = s.Pool.Exec(ctx, `
				UPDATE interfaces
				SET oper_status = 'up', peer_interface_id = $2, peer_label = $3,
				    description = $4, cable_type = 'om4_stack', attrs = COALESCE(attrs, '{}'::jsonb) || $5::jsonb
				WHERE id = $1`,
				if1, if2, fmt.Sprintf("%s · %s (堆叠口)", pr.member2, name2), pr.speedLbl, stkAttrs)
			_, _ = s.Pool.Exec(ctx, `
				UPDATE interfaces
				SET oper_status = 'up', peer_interface_id = $2, peer_label = $3,
				    description = $4, cable_type = 'om4_stack', attrs = COALESCE(attrs, '{}'::jsonb) || $5::jsonb
				WHERE id = $1`,
				if2, if1, fmt.Sprintf("%s · %s (堆叠口)", pr.member1, name1), pr.speedLbl, stkAttrs)
		}
	}
	return nil
}

// EnsureMultiFloorTopology organizes existing rooms under explicit building floors and seeds additional multi-floor & multi-room demo sites.
func (s *PGStore) EnsureMultiFloorTopology(ctx context.Context) error {
	var floorCount int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM locations WHERE type = 'floor'`).Scan(&floorCount); err == nil && floorCount >= 10 {
		return nil
	}

	bldIDs := map[string]string{}
	rows, err := s.Pool.Query(ctx, `SELECT code, id::text FROM locations WHERE type = 'building'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var code, id string
		if rows.Scan(&code, &id) == nil {
			bldIDs[code] = id
		}
	}
	rows.Close()

	ensureFloor := func(bldCode, code, name string, lat, lng float64) string {
		pid := bldIDs[bldCode]
		if pid == "" {
			return ""
		}
		var id string
		if err := s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE code = $1`, code).Scan(&id); err == nil {
			return id
		}
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO locations (parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs)
			VALUES ($1,'floor',$2,$3,$4,$5,'{}'::jsonb,'{}'::jsonb) RETURNING id::text`,
			pid, code, name, lat, lng).Scan(&id)
		return id
	}

	floorDefs := []struct {
		bldCode, code, name string
		lat, lng            float64
	}{
		{"BLD-BJ-A", "FL-BJ-A-1F", "1F 弱电与安防层", 39.91, 116.41},
		{"BLD-BJ-A", "FL-BJ-A-3F", "3F 核心数据层", 39.91, 116.41},
		{"BLD-BJ-A", "FL-BJ-A-5F", "5F 研发测试层", 39.91, 116.41},
		{"BLD-BJ-B", "FL-BJ-B-1F", "1F 基础接入层", 39.92, 116.42},
		{"BLD-BJ-B", "FL-BJ-B-2F", "2F 办公汇聚层", 39.92, 116.42},
		{"BLD-SH-R", "FL-SH-R-2F", "2F 汇聚与实验层", 31.20, 121.59},
		{"BLD-SH-R", "FL-SH-R-6F", "6F 业务核心层", 31.20, 121.59},
		{"BLD-SZ-S", "FL-SZ-S-3F", "3F 办公接入层", 22.54, 113.94},
		{"BLD-SZ-S", "FL-SZ-S-4F", "4F 边缘计算层", 22.54, 113.94},
		{"BLD-HZ-C", "FL-HZ-C-4F", "4F 办公接入层", 30.28, 120.16},
		{"BLD-HZ-C", "FL-HZ-C-5F", "5F 核心研发层", 30.28, 120.16},
		{"BLD-CD-W", "FL-CD-W-2F", "2F 客服保障层", 30.55, 104.07},
		{"BLD-CD-W", "FL-CD-W-3F", "3F 西部节点层", 30.55, 104.07},
	}
	floorIDs := map[string]string{}
	for _, fd := range floorDefs {
		if id := ensureFloor(fd.bldCode, fd.code, fd.name, fd.lat, fd.lng); id != "" {
			floorIDs[fd.code] = id
		}
	}

	// Attach existing rooms under their respective floor node
	reparent := map[string]string{
		"ROOM-BJ-A3F": "FL-BJ-A-3F",
		"ROOM-BJ-B1F": "FL-BJ-B-1F",
		"ROOM-SH-2F":  "FL-SH-R-2F",
		"ROOM-SZ-4F":  "FL-SZ-S-4F",
		"ROOM-HZ-5F":  "FL-HZ-C-5F",
		"ROOM-CD-3F":  "FL-CD-W-3F",
	}
	for rmCode, flCode := range reparent {
		if flID := floorIDs[flCode]; flID != "" {
			_, _ = s.Pool.Exec(ctx, `UPDATE locations SET parent_id = $1 WHERE code = $2`, flID, rmCode)
		}
	}

	profiles, err := s.ListProfiles(ctx)
	if err != nil {
		return err
	}
	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.Slug] = p
	}

	newRooms := []struct {
		floorCode, roomCode, roomName, prefix, owner string
		subnetB                                      int
		lat, lng                                     float64
	}{
		{"FL-BJ-A-1F", "ROOM-BJ-A1F-IDF", "1F 弱电汇聚间", "BJ-A1F-IDF", "赵工", 11, 39.91, 116.41},
		{"FL-BJ-A-1F", "ROOM-BJ-A1F-SEC", "1F 监控与门禁间", "BJ-A1F-SEC", "孙工", 13, 39.91, 116.41},
		{"FL-BJ-A-3F", "ROOM-BJ-A3F-BAK", "3F 容灾备机房", "BJ-A3F-BAK", "张工", 15, 39.91, 116.41},
		{"FL-BJ-A-5F", "ROOM-BJ-A5F", "5F 研发测试机房", "BJ-A5F", "周工", 17, 39.91, 116.41},
		{"FL-BJ-B-2F", "ROOM-BJ-B2F", "2F 办公汇聚间", "BJ-B2F", "李工", 18, 39.92, 116.42},
		{"FL-SH-R-2F", "ROOM-SH-2F-LAB", "2F 网络实验室", "SH-2F-LAB", "王工", 23, 31.20, 121.59},
		{"FL-SH-R-6F", "ROOM-SH-6F", "6F 研发核心间", "SH-6F", "钱工", 25, 31.20, 121.59},
		{"FL-SZ-S-3F", "ROOM-SZ-3F", "3F 办公弱电间", "SZ-3F", "陈工", 33, 22.54, 113.94},
		{"FL-HZ-C-4F", "ROOM-HZ-4F", "4F 办公接入间", "HZ-4F", "周工", 43, 30.28, 120.16},
		{"FL-CD-W-2F", "ROOM-CD-2F", "2F 客服保障间", "CD-2F", "吴工", 53, 30.55, 104.07},
	}

	protoDefault, _ := json.Marshal(domain.JSONMap{"protocol": "snmp_v2c", "community": "dcim_ro_secret", "port": 161})
	vlanDefault, _ := json.Marshal(domain.JSONMap{"mode": "trunk", "pvid": 10, "allowed": "10,20,100"})

	for rSeq, nr := range newRooms {
		flID := floorIDs[nr.floorCode]
		if flID == "" {
			continue
		}
		var roomID string
		if err := s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE code = $1`, nr.roomCode).Scan(&roomID); err != nil {
			fpJ, _ := json.Marshal(domain.JSONMap{"width_m": 8.0, "height_m": 5.5, "tier": "Tier-2"})
			atJ, _ := json.Marshal(domain.JSONMap{"owner": nr.owner, "ac_units": 1})
			if err := s.Pool.QueryRow(ctx, `
				INSERT INTO locations (parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs)
				VALUES ($1,'room',$2,$3,$4,$5,$6,$7) RETURNING id::text`,
				flID, nr.roomCode, nr.roomName, nr.lat, nr.lng, fpJ, atJ).Scan(&roomID); err != nil {
				continue
			}
		}

		// Ensure primary collector
		var colID string
		colCode := "COL-" + nr.prefix + "-A"
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO collectors (location_id, code, name, mode, ha_role, status, version, config_hash)
			VALUES ($1,$2,$3,'simulator','primary','online','1.2.0','sha256:9f2a1c')
			ON CONFLICT (code) DO UPDATE SET status = 'online' RETURNING id::text`,
			roomID, colCode, nr.roomName+"采集器 (主)").Scan(&colID)
		if colID == "" {
			continue
		}

		// Seed 4 racks per additional floor room with stacked switches, server, UPS, PDU & probes
		stackGrp := nr.prefix + "-STACK"
		for rkIdx := 1; rkIdx <= 4; rkIdx++ {
			rkCode := fmt.Sprintf("R%02d", rkIdx)
			rkName := fmt.Sprintf("%s %s 机柜", nr.prefix, rkCode)
			x := 1.0 + float64((rkIdx-1)%2)*1.5
			y := 1.8 + float64((rkIdx-1)/2)*2.6
			rot := 0.0
			if rkIdx > 2 {
				rot = 180.0
			}
			var rkID string
			if err := s.Pool.QueryRow(ctx, `
				INSERT INTO racks (room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, attrs)
				VALUES ($1,$2,$3,42,800,1200,8000,$4,$5,0,$6,'{"aisle":"cold"}'::jsonb)
				ON CONFLICT (room_id, code) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`,
				roomID, rkCode, rkName, x, y, rot).Scan(&rkID); err != nil {
				continue
			}

			type slotSpec struct {
				u      int
				face   string
				slug   string
				suffix string
				attrs  domain.JSONMap
			}
			slots := []slotSpec{
				{41, "front", "huawei-s5735-l48t4x-a1", "SW-A", domain.JSONMap{"role": "主接入交换"}},
				{39, "front", "cisco-c9200l-48t-4x", "SW-B", domain.JSONMap{"role": "备接入交换"}},
				{34, "front", "dell-poweredge-r750", "SRV-01", domain.JSONMap{"role": "应用主机"}},
				{1, "front", "huawei-ups2000-g-10krtl", "UPS-01", domain.JSONMap{"role": "机柜备电"}},
				{0, "side", "apc-ap8953-pdu", "PDU-01", domain.JSONMap{"role": "智能PDU"}},
			}
			if rkIdx == 1 {
				slots[0] = slotSpec{41, "front", "huawei-ce6865-48s8cq-ei", "CORE-M1", domain.JSONMap{
					"role": "核心堆叠主", "stack_group": stackGrp, "stack_member_id": 1, "stack_role": "master", "stack_protocol": "Huawei CSS",
				}}
				slots[1] = slotSpec{39, "front", "huawei-ce6865-48s8cq-ei", "CORE-M2", domain.JSONMap{
					"role": "核心堆叠备", "stack_group": stackGrp, "stack_member_id": 2, "stack_role": "standby", "stack_protocol": "Huawei CSS",
				}}
			}

			var m1ID, m2ID string
			for sIdx, sp := range slots {
				prof, ok := profMap[sp.slug]
				if !ok {
					continue
				}
				devName := fmt.Sprintf("%s-%s-%s", nr.prefix, rkCode, sp.suffix)
				assetTag := fmt.Sprintf("MF-%s-%02d-%02d", nr.prefix, rkIdx, sIdx+1)
				ipAddr := fmt.Sprintf("10.%d.%d.%d", nr.subnetB, 10+rkIdx, 20+sIdx)
				atJ, _ := json.Marshal(sp.attrs)
				var uP *int
				if sp.u > 0 {
					v := sp.u
					uP = &v
				}
				var devID string
				if err := s.Pool.QueryRow(ctx, `
					INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'online',$12)
					ON CONFLICT DO NOTHING RETURNING id::text`,
					roomID, rkID, uP, sp.face, prof.ID, colID, devName, assetTag, "SN-"+assetTag, ipAddr, protoDefault, atJ).Scan(&devID); err != nil || devID == "" {
					continue
				}
				if rkIdx == 1 && sp.suffix == "CORE-M1" {
					m1ID = devID
				} else if rkIdx == 1 && sp.suffix == "CORE-M2" {
					m2ID = devID
				}
				ifIdx := 1
				for _, grp := range prof.PortLayout {
					limit := grp.Count
					if limit > 12 {
						limit = 12
					}
					for j := 0; j < limit; j++ {
						portNum := grp.Start + j
						ifName := fmt.Sprintf("%s%d", grp.Prefix, portNum)
						oper := "up"
						peer := fmt.Sprintf("Peer-%02d", portNum)
						if j >= 9 {
							oper = "down"
							peer = "未接线"
						}
						_, _ = s.Pool.Exec(ctx, `
							INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, vlan_info, description, peer_label, cable_type)
							VALUES ($1,$2,$3,$4,$5,'up',$6,$7,$8,$9,$10,'cat6a')
							ON CONFLICT (device_id, name) DO NOTHING`,
							devID, ifName, ifIdx, grp.PortCategory, grp.SpeedMbps, oper,
							fmt.Sprintf("00:1e:44:%02x:%02x:%02x", rSeq%255, rkIdx, ifIdx),
							vlanDefault, grp.Group, peer)
						ifIdx++
					}
				}
			}
			if m1ID != "" && m2ID != "" {
				var if1, name1, if2, name2 string
				_ = s.Pool.QueryRow(ctx, `SELECT id::text, name FROM interfaces WHERE device_id = $1 ORDER BY speed_mbps DESC, if_index DESC LIMIT 1`, m1ID).Scan(&if1, &name1)
				_ = s.Pool.QueryRow(ctx, `SELECT id::text, name FROM interfaces WHERE device_id = $1 ORDER BY speed_mbps DESC, if_index DESC LIMIT 1`, m2ID).Scan(&if2, &name2)
				if if1 != "" && if2 != "" {
					stkA, _ := json.Marshal(domain.JSONMap{"is_stack_port": true, "stack_link": "100G QSFP28 CSS", "duplex": "full", "mtu": 9216, "crc_errors": 0})
					_, _ = s.Pool.Exec(ctx, `UPDATE interfaces SET oper_status='up', peer_interface_id=$2, peer_label=$3, description='100G QSFP28 CSS', cable_type='om4_stack', attrs=COALESCE(attrs,'{}'::jsonb)||$4::jsonb WHERE id=$1`,
						if1, if2, fmt.Sprintf("%s-%s-CORE-M2 · %s (堆叠口)", nr.prefix, rkCode, name2), stkA)
					_, _ = s.Pool.Exec(ctx, `UPDATE interfaces SET oper_status='up', peer_interface_id=$2, peer_label=$3, description='100G QSFP28 CSS', cable_type='om4_stack', attrs=COALESCE(attrs,'{}'::jsonb)||$4::jsonb WHERE id=$1`,
						if2, if1, fmt.Sprintf("%s-%s-CORE-M1 · %s (堆叠口)", nr.prefix, rkCode, name1), stkA)
				}
			}
		}

		// Room temp/humi & water-leak probes
		for _, env := range []struct {
			slug, suffix, role string
			rx, ry             float64
			lastOctet          int
		}{
			{"generic-modbus-temp-humi", "TH-01", "冷通道温湿度", 2.2, 2.5, 11},
			{"generic-modbus-water-leak", "WL-01", "空调水浸检测", 1.2, 4.4, 21},
		} {
			prof, ok := profMap[env.slug]
			if !ok {
				continue
			}
			atJ, _ := json.Marshal(domain.JSONMap{"role": env.role})
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO devices (room_id, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,'room',$2,$3,$4,$5,$6,$7,$8,$9,'online',$10) ON CONFLICT DO NOTHING`,
				roomID, env.rx, env.ry, prof.ID, colID, nr.prefix+"-"+env.suffix, "ENV-"+nr.prefix+"-"+env.suffix,
				fmt.Sprintf("10.%d.200.%d", nr.subnetB, env.lastOctet), protoDefault, atJ)
		}
	}

	_ = s.SyncLocationLtreePaths(ctx)
	return nil
}

// EnsureSecurityDevices seeds NVR storage servers, door access controllers, and PoE surveillance cameras across all rooms.
func (s *PGStore) EnsureSecurityDevices(ctx context.Context) error {
	var secCnt int
	if err := s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM devices d
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE p.category IN ('access_control', 'camera', 'nvr')`).Scan(&secCnt); err == nil && secCnt >= 20 {
		return nil
	}

	profiles, err := s.ListProfiles(ctx)
	if err != nil {
		return err
	}
	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.Slug] = p
	}

	nvrProf, okNVR := profMap["hikvision-ds-7732nxi-nvr"]
	camProf, okCam := profMap["hikvision-ds-2cd3t46-camera"]
	accRoomProf, okAccRoom := profMap["dahua-asc1204c-access"]
	accRackProf, okAccRack := profMap["hikvision-ds-k2604t-access"]
	if !okNVR || !okCam || !okAccRoom {
		return nil
	}

	type roomMeta struct {
		id, code, name, colID string
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id::text, l.code, l.name,
		       COALESCE((SELECT c.id::text FROM collectors c WHERE c.location_id = l.id ORDER BY c.ha_role LIMIT 1), '')
		FROM locations l WHERE l.type = 'room' ORDER BY l.code`)
	if err != nil {
		return err
	}
	var rooms []roomMeta
	for rows.Next() {
		var r roomMeta
		if rows.Scan(&r.id, &r.code, &r.name, &r.colID) == nil {
			rooms = append(rooms, r)
		}
	}
	rows.Close()

	protoSNMP, _ := json.Marshal(domain.JSONMap{"protocol": "snmp_v2c", "community": "dcim_ro_secret", "port": 161})
	vlanSec, _ := json.Marshal(domain.JSONMap{"mode": "access", "pvid": 120, "allowed": "120"})

	for idx, rm := range rooms {
		shortCode := rm.code
		if len(shortCode) > 5 && shortCode[:5] == "ROOM-" {
			shortCode = shortCode[5:]
		}

		// Pick first rack in the room and find an unused U slot for 2U NVR (fallback room mount if dense)
		var firstRackID string
		_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM racks WHERE room_id = $1 ORDER BY code LIMIT 1`, rm.id).Scan(&firstRackID)

		findFreeSlot := func(rackID string, span int) *int {
			if rackID == "" {
				return nil
			}
			occ := map[int]bool{}
			uRows, _ := s.Pool.Query(ctx, `
				SELECT COALESCE(d.u_position, 0), GREATEST(1, ROUND(p.u_size)::int)
				FROM devices d JOIN device_profiles p ON p.id = d.profile_id
				WHERE d.rack_id = $1 AND d.u_position IS NOT NULL`, rackID)
			for uRows.Next() {
				var su, sp int
				if uRows.Scan(&su, &sp) == nil {
					for u := su; u < su+sp; u++ {
						occ[u] = true
					}
				}
			}
			uRows.Close()
			for _, cand := range []int{7, 9, 11, 5, 13, 17} {
				free := true
				for u := cand; u < cand+span; u++ {
					if occ[u] {
						free = false
						break
					}
				}
				if free {
					v := cand
					return &v
				}
			}
			return nil
		}

		var colArg *string
		if rm.colID != "" {
			c := rm.colID
			colArg = &c
		}

		// 1. NVR (2U Rack Storage Recorder)
		nvrName := shortCode + "-NVR-01"
		nvrIP := fmt.Sprintf("10.120.%d.10", 10+idx)
		nvrAttrs, _ := json.Marshal(domain.JSONMap{
			"role":            "视频监控录像主存储",
			"retention_days":  90,
			"raid_level":      "RAID5 (4×12TB)",
			"active_channels": 16,
		})
		var nvrRack *string
		var nvrU *int
		nvrFace := "room"
		if slot := findFreeSlot(firstRackID, 2); slot != nil {
			nvrRack = &firstRackID
			nvrU = slot
			nvrFace = "front"
		}
		var nvrID string
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'online',$12)
			ON CONFLICT DO NOTHING RETURNING id::text`,
			rm.id, nvrRack, nvrU, nvrFace, nvrProf.ID, colArg, nvrName,
			"SEC-NVR-"+shortCode, "SN-NVR-"+shortCode, nvrIP, protoSNMP, nvrAttrs).Scan(&nvrID)

		if nvrID != "" {
			for pIdx := 1; pIdx <= 4; pIdx++ {
				ifName := fmt.Sprintf("PoE-Cam-%d", pIdx)
				peerLbl := "预留 PoE 通道"
				oper := "down"
				if pIdx == 1 {
					peerLbl = shortCode + "-CAM-DOOR · PoE-GE-1"
					oper = "up"
				} else if pIdx == 2 {
					peerLbl = shortCode + "-CAM-AISLE · PoE-GE-1"
					oper = "up"
				}
				_, _ = s.Pool.Exec(ctx, `
					INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, vlan_info, description, peer_label, cable_type)
					VALUES ($1,$2,$3,'ethernet',1000,'up',$4,$5,$6,'PoE 监控接入',$7,'cat6a')
					ON CONFLICT (device_id, name) DO NOTHING`,
					nvrID, ifName, pIdx, oper, fmt.Sprintf("00:50:c2:%02x:01:%02x", idx%255, pIdx), vlanSec, peerLbl)
			}
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, vlan_info, description, peer_label, cable_type)
				VALUES ($1,'TenGE-1',17,'sfp_plus',10000,'up','up',$2,$3,'监控存储归档上联','安防汇聚交换机','om3')
				ON CONFLICT (device_id, name) DO NOTHING`,
				nvrID, fmt.Sprintf("00:50:c2:%02x:01:ff", idx%255), vlanSec)
		}

		// 2. Door Access Controller (Wall/Door Mount + optional 1U Rack Host in key security rooms)
		accStatus := "online"
		lockState := "closed"
		if rm.code == "ROOM-SZ-4F" {
			accStatus = "warning"
			lockState = "alarm"
		}
		accName := shortCode + "-DOOR-ACC01"
		accAttrs, _ := json.Marshal(domain.JSONMap{
			"role":               "门禁主机与电锁联动",
			"door_zone":          "主入口双开安全门",
			"lock_state":         lockState,
			"log_retention_days": 180,
		})
		var accID string
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO devices (room_id, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
			VALUES ($1,'room',0.8,5.2,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT DO NOTHING RETURNING id::text`,
			rm.id, accRoomProf.ID, colArg, accName, "SEC-ACC-"+shortCode, "SN-ACC-"+shortCode,
			fmt.Sprintf("10.120.%d.20", 10+idx), protoSNMP, accStatus, accAttrs).Scan(&accID)
		if accID != "" {
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, vlan_info, description, peer_label, cable_type)
				VALUES ($1,'LAN-1',1,'mgmt',1000,'up','up',$2,'门禁主机管理口','接入交换机 VLAN120','cat6')
				ON CONFLICT (device_id, name) DO NOTHING`, accID, vlanSec)
		}

		if okAccRack && (rm.code == "ROOM-BJ-A3F" || rm.code == "ROOM-BJ-A1F-SEC") {
			if slot := findFreeSlot(firstRackID, 1); slot != nil {
				rAccName := shortCode + "-K2604T-HOST"
				rAccAttrs, _ := json.Marshal(domain.JSONMap{
					"role":               "机柜门锁与消防联动主机",
					"door_zone":          "全机房四门主控",
					"lock_state":         "closed",
					"log_retention_days": 180,
				})
				_, _ = s.Pool.Exec(ctx, `
					INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
					VALUES ($1,$2,$3,'front',$4,$5,$6,$7,$8,$9,$10,'online',$11)
					ON CONFLICT DO NOTHING`,
					rm.id, firstRackID, *slot, accRackProf.ID, colArg, rAccName, "SEC-HOST-"+shortCode, "SN-HOST-"+shortCode,
					fmt.Sprintf("10.120.%d.25", 10+idx), protoSNMP, rAccAttrs)
			}
		}

		// 3. 2x PoE Surveillance Cameras per Room (Door Entrance + Rack Aisle Coverage)
		cams := []struct {
			suffix, zone string
			rx, ry       float64
			lastOctet    int
			nvrIfName    string
		}{
			{"CAM-DOOR", "入口门禁通道全景", 1.2, 5.1, 31, "PoE-Cam-1"},
			{"CAM-AISLE", "冷通道与机柜正门全景", 6.8, 2.2, 32, "PoE-Cam-2"},
		}
		for _, cm := range cams {
			cName := shortCode + "-" + cm.suffix
			cAttrs, _ := json.Marshal(domain.JSONMap{
				"role":          "视频监控摄像机",
				"watch_zone":    cm.zone,
				"stream_res":    "2560×1440 @25fps H.265+",
				"record_status": "recording",
			})
			var camID string
			_ = s.Pool.QueryRow(ctx, `
				INSERT INTO devices (room_id, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,'room',$2,$3,$4,$5,$6,$7,$8,$9,$10,'online',$11)
				ON CONFLICT DO NOTHING RETURNING id::text`,
				rm.id, cm.rx, cm.ry, camProf.ID, colArg, cName, "SEC-"+cName, "SN-"+cName,
				fmt.Sprintf("10.120.%d.%d", 10+idx, cm.lastOctet), protoSNMP, cAttrs).Scan(&camID)
			if camID != "" && nvrID != "" {
				var camIfID, nvrIfID string
				_ = s.Pool.QueryRow(ctx, `
					INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, vlan_info, description, peer_label, cable_type)
					VALUES ($1,'PoE-GE-1',1,'ethernet',1000,'up','up',$2,'PoE 上联 NVR',$3,'cat6a')
					ON CONFLICT (device_id, name) DO UPDATE SET peer_label = EXCLUDED.peer_label RETURNING id::text`,
					camID, vlanSec, nvrName+" · "+cm.nvrIfName).Scan(&camIfID)
				_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM interfaces WHERE device_id = $1 AND name = $2`, nvrID, cm.nvrIfName).Scan(&nvrIfID)
				if camIfID != "" && nvrIfID != "" {
					_, _ = s.Pool.Exec(ctx, `UPDATE interfaces SET peer_interface_id = $2 WHERE id = $1`, camIfID, nvrIfID)
					_, _ = s.Pool.Exec(ctx, `UPDATE interfaces SET peer_interface_id = $2 WHERE id = $1`, nvrIfID, camIfID)
				}
			}
		}

		if rm.code == "ROOM-SZ-4F" && accID != "" {
			var evCnt int
			_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE device_id = $1 AND event_type = 'access_door_alarm'`, accID).Scan(&evCnt)
			if evCnt == 0 {
				_, _ = s.Pool.Exec(ctx, `
					INSERT INTO events (location_id, device_id, device_name, event_type, severity, source, summary, detail)
					VALUES ($1,$2,$3,'access_door_alarm','warning','access_controller','检测到主入口门磁未正常闭锁超时（已触发声光提醒）','{"door_zone":"主入口双开安全门","open_sec":48}'::jsonb)`,
					rm.id, accID, accName)
			}
		}
	}

	return nil
}

// EnsureInfraAndPowerTopology seeds AP, Wireless AC, Firewall, ODF Fiber Patch Panels, UPS Battery Banks, and Room A/B Power Routing Feeds.
func (s *PGStore) EnsureInfraAndPowerTopology(ctx context.Context) error {
	var cnt int
	if err := s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM devices d
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE p.category IN ('ap','ac','odf','ups_battery')`).Scan(&cnt); err == nil && cnt >= 30 {
		return nil
	}

	profiles, err := s.ListProfiles(ctx)
	if err != nil {
		return err
	}
	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.Slug] = p
	}

	apProf, okAP := profMap["huawei-airengine-ap"]
	acProf, okAC := profMap["huawei-ac6508-ac"]
	odfProf, okODF := profMap["generic-odf-48lc"]
	fwProf, okFW := profMap["sangfor-ngaf-fw"]
	if !okFW {
		fwProf, okFW = profMap["huawei-usg6555e"]
	}
	batHW, okBatHW := profMap["huawei-ebm72v-battery"]
	batAPC, okBatAPC := profMap["apc-srt192bp-battery"]
	if !okAP || !okAC || !okODF {
		return nil
	}

	type roomRow struct{ id, code, name, colID string }
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id::text, l.code, l.name,
		       COALESCE((SELECT c.id::text FROM collectors c WHERE c.location_id = l.id ORDER BY c.ha_role LIMIT 1), '')
		FROM locations l WHERE l.type = 'room' ORDER BY l.code`)
	if err != nil {
		return err
	}
	var rooms []roomRow
	for rows.Next() {
		var r roomRow
		if rows.Scan(&r.id, &r.code, &r.name, &r.colID) == nil {
			rooms = append(rooms, r)
		}
	}
	rows.Close()

	protoSNMP, _ := json.Marshal(domain.JSONMap{"protocol": "snmp_v2c", "community": "dcim_ro_secret", "port": 161})
	vlanCorp, _ := json.Marshal(domain.JSONMap{"mode": "trunk", "pvid": 20, "allowed": "10,20,30"})

	for idx, rm := range rooms {
		shortCode := rm.code
		if len(shortCode) > 5 && shortCode[:5] == "ROOM-" {
			shortCode = shortCode[5:]
		}
		var colArg *string
		if rm.colID != "" {
			c := rm.colID
			colArg = &c
		}

		// Collect racks in room for smart non-overlapping placement
		var rackIDs []string
		rkRows, _ := s.Pool.Query(ctx, `SELECT id::text FROM racks WHERE room_id = $1 ORDER BY code`, rm.id)
		for rkRows.Next() {
			var rid string
			if rkRows.Scan(&rid) == nil {
				rackIDs = append(rackIDs, rid)
			}
		}
		rkRows.Close()

		findFreeInRoom := func(span int, preferredIdx int) (string, *int) {
			if len(rackIDs) == 0 {
				return "", nil
			}
			order := []int{preferredIdx % len(rackIDs)}
			for i := range rackIDs {
				if i != order[0] {
					order = append(order, i)
				}
			}
			for _, ri := range order {
				rkID := rackIDs[ri]
				occ := map[int]bool{}
				uRows, _ := s.Pool.Query(ctx, `
					SELECT COALESCE(d.u_position, 0), GREATEST(1, ROUND(p.u_size)::int)
					FROM devices d JOIN device_profiles p ON p.id = d.profile_id
					WHERE d.rack_id = $1 AND d.u_position IS NOT NULL`, rkID)
				for uRows.Next() {
					var su, sp int
					if uRows.Scan(&su, &sp) == nil {
						for u := su; u < su+sp; u++ {
							occ[u] = true
						}
					}
				}
				uRows.Close()
				for _, cand := range []int{37, 38, 36, 40, 21, 18, 13, 11, 5, 4, 3} {
					free := true
					for u := cand; u < cand+span; u++ {
						if u > 42 || occ[u] {
							free = false
							break
						}
					}
					if free {
						v := cand
						return rkID, &v
					}
				}
			}
			return "", nil
		}

		// 1. ODF Fiber Patch Panel (1U in primary network rack)
		if rkID, uPos := findFreeInRoom(1, 0); uPos != nil {
			odfName := shortCode + "-ODF-01"
			odfAttrs, _ := json.Marshal(domain.JSONMap{
				"role":        "主干光纤配线架",
				"trunk_cable": fmt.Sprintf("CAB-%s-TRK01", shortCode),
				"destination": "大楼弱电井 / 运营商汇聚点",
				"used_cores":  24,
			})
			var odfID string
			_ = s.Pool.QueryRow(ctx, `
				INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,$2,$3,'front',$4,$5,$6,$7,$8,'','{}'::jsonb,'online',$9)
				ON CONFLICT DO NOTHING RETURNING id::text`,
				rm.id, rkID, *uPos, odfProf.ID, colArg, odfName, "ODF-"+shortCode, "SN-ODF-"+shortCode, odfAttrs).Scan(&odfID)
			if odfID != "" {
				for c := 1; c <= 8; c++ {
					st := "up"
					peer := fmt.Sprintf("大楼骨干光缆 #%d-%d", c*2-1, c*2)
					if c > 6 {
						st = "down"
						peer = "预留备用纤芯"
					}
					_, _ = s.Pool.Exec(ctx, `
						INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, description, peer_label, cable_type)
						VALUES ($1,$2,$3,'sfp',10000,'up',$4,'LC/UPC 双工光纤',$5,'fiber_sm') ON CONFLICT (device_id, name) DO NOTHING`,
						odfID, fmt.Sprintf("LC-Core-%d", c), c, st, peer)
				}
			}
		}

		// 2. Wireless Controller (AC)
		acName := shortCode + "-AC-01"
		if rkID, uPos := findFreeInRoom(1, 0); uPos != nil {
			acAttrs, _ := json.Marshal(domain.JSONMap{
				"role":        "无线控制器 (AC)",
				"managed_aps": 12,
				"online_aps":  12,
				"ha_mode":     "主备 VRRP",
			})
			var acID string
			_ = s.Pool.QueryRow(ctx, `
				INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,$2,$3,'front',$4,$5,$6,$7,$8,$9,$10,'online',$11)
				ON CONFLICT DO NOTHING RETURNING id::text`,
				rm.id, rkID, *uPos, acProf.ID, colArg, acName, "AC-"+shortCode, "SN-AC-"+shortCode,
				fmt.Sprintf("10.200.%d.5", 10+idx), protoSNMP, acAttrs).Scan(&acID)
			if acID != "" {
				_, _ = s.Pool.Exec(ctx, `
					INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, vlan_info, description, peer_label, cable_type)
					VALUES ($1,'XGigabitEthernet0/0/1',1,'sfp_plus',10000,'up','up',$2,'CAPWAP 汇聚上联','核心交换机群','om3')
					ON CONFLICT (device_id, name) DO NOTHING`, acID, vlanCorp)
			}
		}

		// 3. Ensure Firewall exists in room
		var fwCnt int
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM devices d JOIN device_profiles p ON p.id = d.profile_id WHERE d.room_id = $1 AND p.category = 'firewall'`, rm.id).Scan(&fwCnt)
		if fwCnt == 0 && okFW {
			if rkID, uPos := findFreeInRoom(1, 0); uPos != nil {
				fwAttrs, _ := json.Marshal(domain.JSONMap{
					"role":     "边界下一代防火墙",
					"ha_group": "FW-HA-" + shortCode,
					"owner":    "安全运维组",
				})
				var fwID string
				_ = s.Pool.QueryRow(ctx, `
					INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
					VALUES ($1,$2,$3,'front',$4,$5,$6,$7,$8,$9,$10,'online',$11)
					ON CONFLICT DO NOTHING RETURNING id::text`,
					rm.id, rkID, *uPos, fwProf.ID, colArg, shortCode+"-FW-01", "FW-"+shortCode, "SN-FW-"+shortCode,
					fmt.Sprintf("10.200.%d.2", 10+idx), protoSNMP, fwAttrs).Scan(&fwID)
				if fwID != "" {
					_, _ = s.Pool.Exec(ctx, `
						INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, vlan_info, description, peer_label, cable_type)
						VALUES ($1,'xg1',1,'sfp_plus',10000,'up','up',$2,'外网/专线安全上联','核心交换机 -> ODF','om3')
						ON CONFLICT (device_id, name) DO NOTHING`, fwID, vlanCorp)
				}
			}
		}

		// 4. Wireless Ceiling APs (2x per room)
		for apIdx, apSpec := range []struct {
			suffix, zone, ch string
			rx, ry           float64
			clients          int
		}{
			{"AP-01", "办公与值班区吸顶", "CH 149 (80MHz)", 2.8, 1.5, 24},
			{"AP-02", "机房冷通道口覆盖", "CH 36 (80MHz)", 5.8, 5.0, 11},
		} {
			apName := shortCode + "-" + apSpec.suffix
			apAttrs, _ := json.Marshal(domain.JSONMap{
				"role":              "Wi-Fi 6 无线接入点",
				"watch_zone":        apSpec.zone,
				"ssid":              "SiteWard-Corp-5G",
				"channel":           apSpec.ch,
				"connected_clients": apSpec.clients + idx%7,
				"ac_controller":     acName,
			})
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO devices (room_id, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,'room',$2,$3,$4,$5,$6,$7,$8,$9,$10,'online',$11) ON CONFLICT DO NOTHING`,
				rm.id, apSpec.rx, apSpec.ry, apProf.ID, colArg, apName, "AP-"+shortCode+"-"+fmt.Sprintf("%02d", apIdx+1),
				"SN-AP-"+shortCode+fmt.Sprintf("%02d", apIdx+1), fmt.Sprintf("10.200.%d.%d", 10+idx, 41+apIdx), protoSNMP, apAttrs)
		}

		// 5. Pair UPS Host + UPS Battery Bank (ups_battery)
		type upsItem struct{ id, name, slug, vendor string }
		var upsList []upsItem
		uRows, _ := s.Pool.Query(ctx, `
			SELECT d.id::text, d.name, p.slug, p.vendor
			FROM devices d
			JOIN device_profiles p ON p.id = d.profile_id
			LEFT JOIN racks rk ON rk.id = d.rack_id
			WHERE d.room_id = $1 AND p.category = 'ups'
			ORDER BY COALESCE(rk.code, 'ZZZ') ASC, d.name ASC`, rm.id)
		for uRows.Next() {
			var u upsItem
			if uRows.Scan(&u.id, &u.name, &u.slug, &u.vendor) == nil {
				upsList = append(upsList, u)
			}
		}
		uRows.Close()

		for uIdx, u := range upsList {
			if uIdx >= 2 {
				break
			}
			batProf := batHW
			okBat := okBatHW
			volt := 72
			if u.vendor == "APC" && okBatAPC {
				batProf = batAPC
				okBat = okBatAPC
				volt = 192
			}
			if !okBat {
				continue
			}
			batName := u.name + "-BAT"
			hostPatch, _ := json.Marshal(domain.JSONMap{
				"ups_role":            "host",
				"capacity_kva":        10,
				"input_phase":         "A/B 双路市电输入",
				"paired_battery_name": batName,
			})
			_, _ = s.Pool.Exec(ctx, `UPDATE devices SET attrs = COALESCE(attrs,'{}'::jsonb) || $2::jsonb WHERE id = $1`, u.id, hostPatch)

			rkID, uPos := findFreeInRoom(int(batProf.USize), uIdx)
			batAttrs, _ := json.Marshal(domain.JSONMap{
				"role":              "UPS 外置蓄电池扩展柜",
				"ups_role":          "battery_bank",
				"paired_ups_name":   u.name,
				"battery_voltage_v": volt,
				"battery_soh_pct":   98 - (idx%4),
				"autonomy_min":      45,
			})
			var rkArg *string
			face := "room"
			if rkID != "" && uPos != nil {
				rkArg = &rkID
				face = "front"
			}
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO devices (room_id, rack_id, u_position, mount_face, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'','{}'::jsonb,'online',$10) ON CONFLICT DO NOTHING`,
				rm.id, rkArg, uPos, face, batProf.ID, colArg, batName, "BAT-"+shortCode+"-"+fmt.Sprintf("%02d", uIdx+1), "SN-BAT-"+batName, batAttrs)
		}

		// 6. Ensure Power Routing Feeds (power_feeds) for Core Switches / Firewall / AC / NVR
		if len(upsList) > 0 {
			upsA := upsList[0].id
			upsB := upsList[0].id
			if len(upsList) > 1 {
				upsB = upsList[1].id
			}
			// Pick first PDU in room for optional metadata
			var pduID string
			_ = s.Pool.QueryRow(ctx, `
				SELECT d.id::text FROM devices d JOIN device_profiles p ON p.id = d.profile_id
				WHERE d.room_id = $1 AND p.category = 'pdu' LIMIT 1`, rm.id).Scan(&pduID)
			var pduArg *string
			if pduID != "" {
				pduArg = &pduID
			}

			critRows, _ := s.Pool.Query(ctx, `
				SELECT d.id::text FROM devices d
				JOIN device_profiles p ON p.id = d.profile_id
				WHERE d.room_id = $1 AND p.category IN ('switch','firewall','ac','nvr','server')
				ORDER BY d.u_position DESC NULLS LAST, d.name LIMIT 8`, rm.id)
			var critIDs []string
			for critRows.Next() {
				var did string
				if critRows.Scan(&did) == nil {
					critIDs = append(critIDs, did)
				}
			}
			critRows.Close()

			for dIdx, did := range critIDs {
				_, _ = s.Pool.Exec(ctx, `
					INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, upstream_pdu_id, circuit_breaker)
					VALUES ($1,'A',$2,$3,$4) ON CONFLICT (device_id, feed_slot) DO NOTHING`,
					did, upsA, pduArg, fmt.Sprintf("QF-A%02d", dIdx+1))
				// Seed dual B-feed on switches, firewalls, AC & NVR
				if dIdx < 5 {
					_, _ = s.Pool.Exec(ctx, `
						INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, upstream_pdu_id, circuit_breaker)
						VALUES ($1,'B',$2,$3,$4) ON CONFLICT (device_id, feed_slot) DO NOTHING`,
						did, upsB, pduArg, fmt.Sprintf("QF-B%02d", dIdx+1))
				}
			}
		}
	}

	return nil
}

// EnsurePrimaryUPSBatteries idempotently guarantees the primary UPS hosts (UPS01/UPS02) in every room
// are paired with explicit ups_battery banks and cross-referenced attrs, even on previously seeded databases.
func (s *PGStore) EnsurePrimaryUPSBatteries(ctx context.Context) error {
	profiles, err := s.ListProfiles(ctx)
	if err != nil {
		return err
	}
	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.Slug] = p
	}
	batHW, okBatHW := profMap["huawei-ebm72v-battery"]
	batAPC, okBatAPC := profMap["apc-srt192bp-battery"]
	if !okBatHW && !okBatAPC {
		return nil
	}

	rRows, err := s.Pool.Query(ctx, `SELECT id::text FROM locations WHERE type = 'room' ORDER BY code`)
	if err != nil {
		return err
	}
	var roomIDs []string
	for rRows.Next() {
		var rid string
		if rRows.Scan(&rid) == nil {
			roomIDs = append(roomIDs, rid)
		}
	}
	rRows.Close()

	for roomIdx, rid := range roomIDs {
		var colID string
		_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM collectors WHERE location_id = $1 LIMIT 1`, rid).Scan(&colID)
		var colArg *string
		if colID != "" {
			colArg = &colID
		}

		// Load primary UPS hosts (RK-01 / shortest code first)
		uRows, err := s.Pool.Query(ctx, `
			SELECT d.id::text, d.name, p.vendor, COALESCE(d.rack_id::text, ''), COALESCE(d.u_position, 0)
			FROM devices d
			JOIN device_profiles p ON p.id = d.profile_id
			LEFT JOIN racks rk ON rk.id = d.rack_id
			WHERE d.room_id = $1 AND p.category = 'ups'
			ORDER BY COALESCE(rk.code, 'ZZZ') ASC, d.name ASC
			LIMIT 2`, rid)
		if err != nil {
			continue
		}
		type primaryUPS struct {
			id, name, vendor, rackID string
			uPos                     int
		}
		var primaries []primaryUPS
		for uRows.Next() {
			var u primaryUPS
			if uRows.Scan(&u.id, &u.name, &u.vendor, &u.rackID, &u.uPos) == nil {
				primaries = append(primaries, u)
			}
		}
		uRows.Close()

		for uIdx, u := range primaries {
			batProf := batHW
			okBat := okBatHW
			volt := 72
			if u.vendor == "APC" && okBatAPC {
				batProf = batAPC
				okBat = okBatAPC
				volt = 192
			}
			if !okBat {
				continue
			}

			batName := u.name + "-BAT"
			hostPatch, _ := json.Marshal(domain.JSONMap{
				"ups_role":            "host",
				"capacity_kva":        10,
				"input_phase":         "A/B 双路市电输入",
				"paired_battery_name": batName,
			})
			_, _ = s.Pool.Exec(ctx, `UPDATE devices SET attrs = COALESCE(attrs,'{}'::jsonb) || $2::jsonb WHERE id = $1`, u.id, hostPatch)

			var existingBatID string
			_ = s.Pool.QueryRow(ctx, `SELECT id::text FROM devices WHERE room_id = $1 AND name = $2 LIMIT 1`, rid, batName).Scan(&existingBatID)
			if existingBatID != "" {
				continue
			}

			// Place battery cabinet inside UPS rack if free, or beside rack on room floor
			var rkArg *string
			var uPosArg *int
			face := "room"
			if u.rackID != "" {
				var rackHeight int
				_ = s.Pool.QueryRow(ctx, `SELECT u_height FROM racks WHERE id = $1`, u.rackID).Scan(&rackHeight)
				used := map[int]bool{}
				oRows, _ := s.Pool.Query(ctx, `
					SELECT COALESCE(d.u_position,0), p.u_size
					FROM devices d JOIN device_profiles p ON p.id = d.profile_id
					WHERE d.rack_id = $1 AND d.u_position IS NOT NULL`, u.rackID)
				for oRows.Next() {
					var pos int
					var sz float64
					if oRows.Scan(&pos, &sz) == nil {
						for k := 0; k < int(sz+0.9); k++ {
							used[pos+k] = true
						}
					}
				}
				oRows.Close()
				need := int(batProf.USize + 0.9)
				if need < 1 {
					need = 2
				}
				for cand := 1; cand <= rackHeight-need+1; cand++ {
					free := true
					for k := 0; k < need; k++ {
						if used[cand+k] {
							free = false
							break
						}
					}
					if free {
						cPos := cand
						rkID := u.rackID
						rkArg = &rkID
						uPosArg = &cPos
						face = "front"
						break
					}
				}
			}

			batAttrs, _ := json.Marshal(domain.JSONMap{
				"role":              "UPS 外置蓄电池扩展柜",
				"ups_role":          "battery_bank",
				"paired_ups_name":   u.name,
				"battery_voltage_v": volt,
				"battery_soh_pct":   98 - (roomIdx % 4),
				"autonomy_min":      45,
			})
			rx := 140.0 + float64(uIdx)*90.0
			ry := 340.0
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO devices (room_id, rack_id, u_position, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'','{}'::jsonb,'online',$12)
				ON CONFLICT DO NOTHING`,
				rid, rkArg, uPosArg, face, rx, ry, batProf.ID, colArg, batName, "BAT-"+u.name, "SN-BAT-"+u.name, batAttrs)
		}

		// Clean up old alphabetically-picked scale-pack filler battery banks & align primary A/B bus power_feeds
		if len(primaries) > 0 {
			upsA := primaries[0].id
			upsB := upsA
			if len(primaries) > 1 {
				upsB = primaries[1].id
			}
			_, _ = s.Pool.Exec(ctx, `
				DELETE FROM devices d USING device_profiles p
				WHERE d.profile_id = p.id AND d.room_id = $1 AND p.category = 'ups_battery'
				  AND d.name ~ '-D[0-9]+-BAT$'`, rid)
			if upsA != upsB {
				// Re-point feed_slot A/B from filler -D0* UPS hosts to primary UPS01/UPS02, preserving intentional pseudo-redundant pairs
				_, _ = s.Pool.Exec(ctx, `
					UPDATE power_feeds pf
					SET upstream_ups_id = CASE WHEN pf.feed_slot = 'A' THEN $2::uuid ELSE $3::uuid END
					FROM devices dev, devices up
					WHERE pf.device_id = dev.id AND dev.room_id = $1
					  AND pf.upstream_ups_id = up.id
					  AND up.name ~ '-D[0-9]+$'
					  AND NOT EXISTS (
						  SELECT 1 FROM power_feeds pf2
						  WHERE pf2.device_id = pf.device_id AND pf2.feed_slot <> pf.feed_slot
						    AND pf2.upstream_ups_id = pf.upstream_ups_id
					  )`, rid, upsA, upsB)
			}
		}
	}
	return nil
}
