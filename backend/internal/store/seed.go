//go:build !nodemo

package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"dcim/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// SeedDemoData populates a rich multi-city, 12-rack, 60+ device enterprise DCIM dataset if DB is empty.
func (s *PGStore) SeedDemoData(ctx context.Context) error {
	var existing int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM locations`).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}

	// 1. Default RBAC users
	users := []struct{ user, pass, name, role string }{
		{"admin", "admin123", "系统管理员", "admin"},
		{"viewer", "viewer123", "值班巡检员", "viewer"},
	}
	for _, u := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.pass), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash demo user password: %w", err)
		}
		if _, err = s.Pool.Exec(ctx, `
			INSERT INTO users (username, password_hash, display_name, role)
			VALUES ($1,$2,$3,$4) ON CONFLICT (username) DO NOTHING`,
			u.user, string(hash), u.name, u.role); err != nil {
			return fmt.Errorf("insert demo user: %w", err)
		}
	}

	// Map profile slugs -> IDs
	profiles, err := s.ListProfiles(ctx)
	if err != nil {
		return err
	}
	profMap := make(map[string]domain.DeviceProfile, len(profiles))
	for _, p := range profiles {
		profMap[p.Slug] = p
	}

	insertLoc := func(parentID *string, typ, code, name string, lat, lng float64, fp, attrs domain.JSONMap) (string, error) {
		fpJ, _ := json.Marshal(fp)
		atJ, _ := json.Marshal(attrs)
		var id string
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO locations (parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			parentID, typ, code, name, lat, lng, fpJ, atJ).Scan(&id)
		return id, err
	}

	// 2. Cities -> Buildings -> Rooms (3 Cities, 4 Buildings, 4 Rooms)
	bjCity, err := insertLoc(nil, "city", "CITY-BJ", "北京市", 39.9042, 116.4074, domain.JSONMap{}, domain.JSONMap{"region": "华北"})
	if err != nil {
		return err
	}
	shCity, _ := insertLoc(nil, "city", "CITY-SH", "上海市", 31.2304, 121.4737, domain.JSONMap{}, domain.JSONMap{"region": "华东"})
	szCity, _ := insertLoc(nil, "city", "CITY-SZ", "深圳市", 22.5431, 114.0579, domain.JSONMap{}, domain.JSONMap{"region": "华南"})

	bjBldA, _ := insertLoc(&bjCity, "building", "BLD-BJ-A", "总部 A 栋", 39.91, 116.41, domain.JSONMap{}, domain.JSONMap{"address": "海淀区中关村软件园 A 座"})
	bjBldB, _ := insertLoc(&bjCity, "building", "BLD-BJ-B", "数据 B 栋", 39.92, 116.42, domain.JSONMap{}, domain.JSONMap{"address": "海淀区中关村软件园 B 座"})
	shBldR, _ := insertLoc(&shCity, "building", "BLD-SH-R", "张江研发楼", 31.20, 121.59, domain.JSONMap{}, domain.JSONMap{"address": "浦东新区张江高科园 88 号"})
	szBldS, _ := insertLoc(&szCity, "building", "BLD-SZ-S", "华南节点大厦", 22.54, 113.94, domain.JSONMap{}, domain.JSONMap{"address": "南山区科技园南区 16 号"})

	roomBJA3F, _ := insertLoc(&bjBldA, "room", "ROOM-BJ-A3F", "3F 核心机房", 39.91, 116.41,
		domain.JSONMap{"width_m": 8.0, "height_m": 6.0, "tier": "Tier-3"}, domain.JSONMap{"owner": "张工", "ac_units": 2})
	roomBJB1F, _ := insertLoc(&bjBldB, "room", "ROOM-BJ-B1F", "1F 接入机房", 39.92, 116.42,
		domain.JSONMap{"width_m": 6.0, "height_m": 5.0, "tier": "Tier-2"}, domain.JSONMap{"owner": "李工", "ac_units": 1})
	roomSH2F, _ := insertLoc(&shBldR, "room", "ROOM-SH-2F", "2F 汇聚机房", 31.20, 121.59,
		domain.JSONMap{"width_m": 7.5, "height_m": 5.5, "tier": "Tier-3"}, domain.JSONMap{"owner": "王工", "ac_units": 2})
	roomSZ4F, _ := insertLoc(&szBldS, "room", "ROOM-SZ-4F", "4F 边缘机房", 22.54, 113.94,
		domain.JSONMap{"width_m": 7.0, "height_m": 5.5, "tier": "Tier-2"}, domain.JSONMap{"owner": "陈工", "ac_units": 1})

	// 3. HA Edge Collectors (Primary + Standby pair per room = 8 collectors)
	type colPair struct{ primaryID string }
	roomCols := map[string]colPair{}
	for _, rc := range []struct{ roomID, code, name string }{
		{roomBJA3F, "COL-BJ-A3F", "北京总部3F边缘采集器"},
		{roomBJB1F, "COL-BJ-B1F", "北京B栋1F边缘采集器"},
		{roomSH2F, "COL-SH-2F", "上海张江2F边缘采集器"},
		{roomSZ4F, "COL-SZ-4F", "深圳华南4F边缘采集器"},
	} {
		var pid string
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO collectors (location_id, code, name, mode, ha_role, status, version, config_hash)
			VALUES ($1,$2,$3,'simulator','primary','online','1.2.0','sha256:9f2a1c') RETURNING id`,
			rc.roomID, rc.code+"-A", rc.name+" (主)").Scan(&pid)
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO collectors (location_id, code, name, mode, ha_role, status, version, config_hash)
			VALUES ($1,$2,$3,'simulator','standby','online','1.2.0','sha256:9f2a1c')`,
			rc.roomID, rc.code+"-B", rc.name+" (备)")
		roomCols[rc.roomID] = colPair{primaryID: pid}
	}

	insertRack := func(roomID, code, name string, w, d, power int, x, y float64) string {
		var id string
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO racks (room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, attrs)
			VALUES ($1,$2,$3,42,$4,$5,$6,$7,$8,0,0,'{"aisle":"cold"}'::jsonb) RETURNING id`,
			roomID, code, name, w, d, power, x, y).Scan(&id)
		return id
	}

	var firstHuaweiSWID, firstCiscoSWID, firstUplinkIfID, firstWaterLeakID string

	insertDev := func(roomID string, rackID *string, uPos *int, face string, rx, ry float64, slug, name, asset, ip string, attrs domain.JSONMap) string {
		prof, ok := profMap[slug]
		if !ok {
			return ""
		}
		colID := roomCols[roomID].primaryID
		protoCfg, _ := json.Marshal(domain.JSONMap{
			"protocol":  prof.CollectTemplate["primary_protocol"],
			"community": "dcim_ro_secret",
			"port":      161,
		})
		atJ, _ := json.Marshal(attrs)
		var devID string
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO devices (room_id, rack_id, u_position, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'online',$14) RETURNING id`,
			roomID, rackID, uPos, face, rx, ry, prof.ID, colID, name, asset, "SN-"+asset, ip, protoCfg, atJ).Scan(&devID)
		if err != nil {
			return ""
		}

		// Auto-generate interfaces from YAML profile port_layout
		ifIdx := 1
		for _, grp := range prof.PortLayout {
			limit := grp.Count
			if limit > 24 {
				limit = 24
			}
			for i := 0; i < limit; i++ {
				portNum := grp.Start + i
				ifName := fmt.Sprintf("%s%d", grp.Prefix, portNum)
				oper := "up"
				peer := fmt.Sprintf("Node-%02d", portNum)
				desc := fmt.Sprintf("%s #%d", grp.Group, portNum)
				cable := "cat6a"
				if grp.PortCategory == "sfp_plus" || grp.PortCategory == "sfp28" || grp.PortCategory == "qsfp28" {
					cable = "om4_lc"
					peer = fmt.Sprintf("Core-Uplink-%02d", portNum)
					if i >= 2 {
						oper = "down"
						peer = "预留光口"
					}
				} else if grp.PortCategory == "ethernet" {
					if i >= 16 && i != 18 {
						oper = "down"
						peer = "未接线"
					}
				} else if grp.PortCategory == "power_out" {
					cable = "power_c13"
					peer = fmt.Sprintf("PDU-Load-%02d", portNum)
				}
				vlanJ, _ := json.Marshal(domain.JSONMap{"mode": "trunk", "pvid": 10, "allowed": "10,20,100"})
				var ifID string
				_ = s.Pool.QueryRow(ctx, `
					INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, vlan_info, description, peer_label, cable_type)
					VALUES ($1,$2,$3,$4,$5,'up',$6,$7,$8,$9,$10,$11) RETURNING id`,
					devID, ifName, ifIdx, grp.PortCategory, grp.SpeedMbps, oper,
					fmt.Sprintf("00:1b:21:%02x:%02x:%02x", ifIdx%255, (portNum*7)%255, (len(name)*13)%255),
					vlanJ, desc, peer, cable).Scan(&ifID)
				if firstUplinkIfID == "" && slug == "huawei-s5735-l48t4x-a1" && grp.PortCategory == "sfp_plus" {
					firstUplinkIfID = ifID
				}
				ifIdx++
			}
		}

		if firstHuaweiSWID == "" && slug == "huawei-s5735-l48t4x-a1" {
			firstHuaweiSWID = devID
		}
		if firstCiscoSWID == "" && slug == "cisco-c9200l-48t-4x" {
			firstCiscoSWID = devID
		}
		if firstWaterLeakID == "" && slug == "generic-modbus-water-leak" {
			firstWaterLeakID = devID
		}
		return devID
	}

	uPtr := func(v int) *int { return &v }
	rPtr := func(v string) *string { return &v }

	// =========================================================================
	// ROOM 1: 北京总部 A 栋 3F 核心机房 (4 机柜 A01~A04 + 23 台机柜设备 + 4 个动环传感器)
	// =========================================================================
	rkA01 := insertRack(roomBJA3F, "A01", "A01 核心网络柜", 800, 1000, 8000, 1.2, 2.6)
	rkA02 := insertRack(roomBJA3F, "A02", "A02 接入与虚拟化柜", 600, 1200, 10000, 2.4, 2.6)
	rkA03 := insertRack(roomBJA3F, "A03", "A03 高密计算存储柜", 800, 1200, 12000, 3.6, 2.6)
	rkA04 := insertRack(roomBJA3F, "A04", "A04 供配电与动环柜", 800, 1000, 10000, 4.8, 2.6)

	// A01: Core network rack
	insertDev(roomBJA3F, rPtr(rkA01), uPtr(41), "front", 0, 0, "huawei-ce6865-48s8cq-ei", "BJ-A3F-CORE01", "BJ-NET-0001", "10.10.1.1", domain.JSONMap{"role": "核心交换机", "owner": "张工", "warranty_expire": "2029-06-30"})
	insertDev(roomBJA3F, rPtr(rkA01), uPtr(39), "front", 0, 0, "huawei-ce6865-48s8cq-ei", "BJ-A3F-CORE02", "BJ-NET-0002", "10.10.1.2", domain.JSONMap{"role": "核心交换机(备)", "owner": "张工", "warranty_expire": "2029-06-30"})
	insertDev(roomBJA3F, rPtr(rkA01), uPtr(36), "front", 0, 0, "huawei-usg6555e", "BJ-A3F-FW01", "BJ-SEC-0001", "10.10.1.10", domain.JSONMap{"ha_group": "HA-Active", "owner": "安全组"})
	insertDev(roomBJA3F, rPtr(rkA01), uPtr(34), "front", 0, 0, "huawei-s6730-h48x6c", "BJ-A3F-AGG01", "BJ-NET-0003", "10.10.1.11", domain.JSONMap{"role": "万兆汇聚", "owner": "张工"})
	insertDev(roomBJA3F, rPtr(rkA01), uPtr(32), "front", 0, 0, "cisco-n9k-c93180yc-fx3", "BJ-A3F-LEAF01", "BJ-NET-0004", "10.10.1.12", domain.JSONMap{"vpc_domain": "10", "owner": "张工"})
	insertDev(roomBJA3F, rPtr(rkA01), uPtr(1), "front", 0, 0, "huawei-ups2000-g-10krtl", "BJ-A3F-UPS01", "BJ-PWR-0001", "10.10.1.201", domain.JSONMap{"power_circuit": "市电A路", "battery_pack_count": 2})
	insertDev(roomBJA3F, rPtr(rkA01), nil, "side", 0, 0, "apc-ap8953-pdu", "BJ-A01-PDU-A", "BJ-PDU-0001", "10.10.1.211", domain.JSONMap{"power_bus": "A路主供"})

	// A02: Access & virtualization rack (9 devices)
	insertDev(roomBJA3F, rPtr(rkA02), uPtr(41), "front", 0, 0, "huawei-s5735-l48t4x-a1", "BJ-A3F-SW01", "BJ-NET-0041", "10.10.3.1", domain.JSONMap{"role": "接入交换机", "vlan_domain": "VLAN 10/20/100", "owner": "网络组·张工", "warranty_expire": "2028-12-31"})
	insertDev(roomBJA3F, rPtr(rkA02), uPtr(39), "front", 0, 0, "cisco-c9200l-48t-4x", "BJ-A3F-SW02", "BJ-NET-0042", "10.10.3.2", domain.JSONMap{"role": "接入交换机(备)", "stack_member_id": 1, "owner": "网络组·张工", "warranty_expire": "2028-12-31"})
	for i := 0; i < 4; i++ {
		insertDev(roomBJA3F, rPtr(rkA02), uPtr(34-i*3), "front", 0, 0, "dell-poweredge-r750", fmt.Sprintf("BJ-A3F-KVM%02d", i+1), fmt.Sprintf("BJ-SRV-%04d", 101+i), fmt.Sprintf("10.10.3.%d", 21+i), domain.JSONMap{"cluster": "KVM-Prod-A", "os": "Rocky Linux 9", "owner": "计算组"})
	}
	for i := 0; i < 2; i++ {
		insertDev(roomBJA3F, rPtr(rkA02), uPtr(18-i*3), "front", 0, 0, "huawei-2288h-v6", fmt.Sprintf("BJ-A3F-DB%02d", i+1), fmt.Sprintf("BJ-SRV-%04d", 111+i), fmt.Sprintf("10.10.3.%d", 31+i), domain.JSONMap{"cluster": "PG-HA-Cluster", "os": "openEuler 24.03", "owner": "DBA组"})
	}
	insertDev(roomBJA3F, rPtr(rkA02), nil, "side", 0, 0, "apc-ap8953-pdu", "BJ-A02-PDU-A", "BJ-PDU-0002", "10.10.3.212", domain.JSONMap{"power_bus": "A路主供"})

	// A03: Dense compute & storage rack (9 devices)
	insertDev(roomBJA3F, rPtr(rkA03), uPtr(41), "front", 0, 0, "cisco-c9300-48p", "BJ-A3F-SW03", "BJ-NET-0043", "10.10.3.3", domain.JSONMap{"role": "PoE接入/带外", "poe_zone": "3F安防与AP"})
	for i := 0; i < 5; i++ {
		insertDev(roomBJA3F, rPtr(rkA03), uPtr(37-i*3), "front", 0, 0, "huawei-2288h-v6", fmt.Sprintf("BJ-A3F-APP%02d", i+1), fmt.Sprintf("BJ-SRV-%04d", 201+i), fmt.Sprintf("10.10.3.%d", 41+i), domain.JSONMap{"cluster": "K8s-Worker", "os": "Ubuntu 24.04", "owner": "平台组"})
	}
	for i := 0; i < 2; i++ {
		insertDev(roomBJA3F, rPtr(rkA03), uPtr(16-i*3), "front", 0, 0, "dell-poweredge-r750", fmt.Sprintf("BJ-A3F-STO%02d", i+1), fmt.Sprintf("BJ-SRV-%04d", 211+i), fmt.Sprintf("10.10.3.%d", 51+i), domain.JSONMap{"cluster": "Ceph-NVMe", "os": "Rocky Linux 9", "owner": "存储组"})
	}
	insertDev(roomBJA3F, rPtr(rkA03), nil, "side", 0, 0, "apc-ap8953-pdu", "BJ-A03-PDU-A", "BJ-PDU-0003", "10.10.3.213", domain.JSONMap{"power_bus": "B路冗余"})

	// A04: Power & Env rack (4 devices)
	insertDev(roomBJA3F, rPtr(rkA04), uPtr(15), "front", 0, 0, "apc-srt10krmxli", "BJ-A3F-UPS02", "BJ-PWR-0002", "10.10.1.202", domain.JSONMap{"power_circuit": "市电B路", "battery_install_date": "2025-08-01"})
	insertDev(roomBJA3F, rPtr(rkA04), uPtr(3), "front", 0, 0, "vertiv-gxt5-10kirt5uxle", "BJ-A3F-UPS03", "BJ-PWR-0003", "10.10.1.203", domain.JSONMap{"power_circuit": "备份回路"})
	insertDev(roomBJA3F, rPtr(rkA04), uPtr(38), "front", 0, 0, "generic-io-module", "BJ-A3F-IOGW01", "BJ-ENV-0001", "10.10.3.220", domain.JSONMap{"connected_sensors": "门磁×2, 烟感×2, 市电检测"})
	// Room environmental sensors (temp/humi & water leak)
	insertDev(roomBJA3F, nil, nil, "room", 1.8, 1.2, "generic-modbus-temp-humi", "BJ-A3F-TH01 (冷通道前)", "BJ-ENV-0011", "10.10.3.221", domain.JSONMap{"install_zone": "冷通道前门", "modbus_slave_id": 1})
	insertDev(roomBJA3F, nil, nil, "room", 4.6, 4.4, "generic-modbus-temp-humi", "BJ-A3F-TH02 (热通道后)", "BJ-ENV-0012", "10.10.3.221", domain.JSONMap{"install_zone": "热通道后门", "modbus_slave_id": 2})
	insertDev(roomBJA3F, nil, nil, "room", 0.9, 1.1, "generic-modbus-water-leak", "BJ-A3F-WL01 (精密空调下)", "BJ-ENV-0021", "10.10.3.222", domain.JSONMap{"protected_zone": "精密空调下方", "rope_length_m": 25})
	insertDev(roomBJA3F, nil, nil, "room", 5.5, 1.1, "generic-modbus-water-leak", "BJ-A3F-WL02 (机柜列底部)", "BJ-ENV-0022", "10.10.3.222", domain.JSONMap{"protected_zone": "机柜列底部", "rope_length_m": 30})

	// =========================================================================
	// ROOM 2: 北京数据 B 栋 1F 接入机房 (2 机柜 B01~B02)
	// =========================================================================
	rkB01 := insertRack(roomBJB1F, "B01", "B01 汇聚接入柜", 600, 1000, 6000, 1.5, 2.2)
	rkB02 := insertRack(roomBJB1F, "B02", "B02 边缘计算柜", 600, 1000, 6000, 3.0, 2.2)
	insertDev(roomBJB1F, rPtr(rkB01), uPtr(41), "front", 0, 0, "huawei-s5735-l48t4x-a1", "BJ-B1F-SW01", "BJB-NET-001", "10.11.1.1", domain.JSONMap{"role": "楼层接入"})
	insertDev(roomBJB1F, rPtr(rkB01), uPtr(39), "front", 0, 0, "cisco-c9200l-48t-4x", "BJ-B1F-SW02", "BJB-NET-002", "10.11.1.2", domain.JSONMap{"role": "楼层冗余接入"})
	insertDev(roomBJB1F, rPtr(rkB01), uPtr(1), "front", 0, 0, "huawei-ups2000-g-10krtl", "BJ-B1F-UPS01", "BJB-PWR-001", "10.11.1.201", domain.JSONMap{"power_circuit": "市电A路"})
	insertDev(roomBJB1F, rPtr(rkB02), uPtr(36), "front", 0, 0, "dell-poweredge-r750", "BJ-B1F-EDGE01", "BJB-SRV-001", "10.11.1.21", domain.JSONMap{"cluster": "Edge-VDI"})
	insertDev(roomBJB1F, rPtr(rkB02), uPtr(32), "front", 0, 0, "dell-poweredge-r750", "BJ-B1F-EDGE02", "BJB-SRV-002", "10.11.1.22", domain.JSONMap{"cluster": "Edge-VDI"})
	insertDev(roomBJB1F, nil, nil, "room", 2.2, 1.0, "generic-modbus-temp-humi", "BJ-B1F-TH01", "BJB-ENV-001", "10.11.1.221", domain.JSONMap{"install_zone": "冷通道前门"})
	insertDev(roomBJB1F, nil, nil, "room", 1.0, 3.8, "generic-modbus-water-leak", "BJ-B1F-WL01", "BJB-ENV-002", "10.11.1.222", domain.JSONMap{"protected_zone": "精密空调下方"})

	// =========================================================================
	// ROOM 3: 上海张江研发楼 2F 汇聚机房 (3 机柜 SH01~SH03)
	// =========================================================================
	rkSH1 := insertRack(roomSH2F, "SH01", "SH01 华东核心柜", 800, 1000, 8000, 1.2, 2.4)
	rkSH2 := insertRack(roomSH2F, "SH02", "SH02 研发计算柜", 800, 1200, 10000, 2.6, 2.4)
	rkSH3 := insertRack(roomSH2F, "SH03", "SH03 供配电存储柜", 800, 1200, 10000, 4.0, 2.4)
	insertDev(roomSH2F, rPtr(rkSH1), uPtr(41), "front", 0, 0, "cisco-n9k-c93180yc-fx3", "SH-2F-CORE01", "SH-NET-001", "10.20.2.1", domain.JSONMap{"vpc_domain": "20", "owner": "王工"})
	insertDev(roomSH2F, rPtr(rkSH1), uPtr(39), "front", 0, 0, "huawei-s6730-h48x6c", "SH-2F-AGG01", "SH-NET-002", "10.20.2.2", domain.JSONMap{"role": "研发汇聚", "owner": "王工"})
	insertDev(roomSH2F, rPtr(rkSH1), uPtr(36), "front", 0, 0, "huawei-usg6555e", "SH-2F-FW01", "SH-SEC-001", "10.20.2.10", domain.JSONMap{"ha_group": "SH-WAN"})
	for i := 0; i < 4; i++ {
		insertDev(roomSH2F, rPtr(rkSH2), uPtr(38-i*3), "front", 0, 0, "huawei-2288h-v6", fmt.Sprintf("SH-2F-CI%02d", i+1), fmt.Sprintf("SH-SRV-%03d", i+1), fmt.Sprintf("10.20.2.%d", 21+i), domain.JSONMap{"cluster": "CI/CD-Build", "os": "Ubuntu 24.04"})
	}
	insertDev(roomSH2F, rPtr(rkSH2), nil, "side", 0, 0, "apc-ap8953-pdu", "SH-02-PDU-A", "SH-PDU-001", "10.20.2.211", domain.JSONMap{"power_bus": "A路"})
	insertDev(roomSH2F, rPtr(rkSH3), uPtr(36), "front", 0, 0, "dell-poweredge-r750", "SH-2F-NAS01", "SH-SRV-011", "10.20.2.31", domain.JSONMap{"cluster": "Artifact-Storage"})
	insertDev(roomSH2F, rPtr(rkSH3), uPtr(3), "front", 0, 0, "apc-srt10krmxli", "SH-2F-UPS01", "SH-PWR-001", "10.20.2.201", domain.JSONMap{"power_circuit": "市电A路"})
	insertDev(roomSH2F, nil, nil, "room", 2.0, 1.0, "generic-modbus-temp-humi", "SH-2F-TH01", "SH-ENV-001", "10.20.2.221", domain.JSONMap{"install_zone": "冷通道前门"})
	insertDev(roomSH2F, nil, nil, "room", 4.5, 4.0, "generic-modbus-water-leak", "SH-2F-WL01", "SH-ENV-002", "10.20.2.222", domain.JSONMap{"protected_zone": "精密空调下方"})

	// =========================================================================
	// ROOM 4: 深圳华南节点 4F 边缘机房 (3 机柜 SZ01~SZ03 — 体现 H3C/Huawei/Cisco/Vertiv 混搭兼容)
	// =========================================================================
	rkSZ1 := insertRack(roomSZ4F, "SZ01", "SZ01 混合厂商网络柜", 600, 1000, 6000, 1.2, 2.2)
	rkSZ2 := insertRack(roomSZ4F, "SZ02", "SZ02 华南业务柜", 800, 1200, 9000, 2.6, 2.2)
	rkSZ3 := insertRack(roomSZ4F, "SZ03", "SZ03 维谛备电柜", 800, 1000, 8000, 4.0, 2.2)
	insertDev(roomSZ4F, rPtr(rkSZ1), uPtr(41), "front", 0, 0, "h3c-s5130s-52s-ei", "SZ-4F-SW01", "SZ-NET-001", "10.30.4.1", domain.JSONMap{"irf_member": "Member-1"})
	insertDev(roomSZ4F, rPtr(rkSZ1), uPtr(39), "front", 0, 0, "cisco-c9300-48p", "SZ-4F-SW02", "SZ-NET-002", "10.30.4.2", domain.JSONMap{"role": "PoE接入"})
	insertDev(roomSZ4F, rPtr(rkSZ1), uPtr(37), "front", 0, 0, "generic-rfc-switch", "SZ-4F-OOB01", "SZ-NET-003", "10.30.4.3", domain.JSONMap{"vendor_override": "Ruijie RG-S2910 (RFC兜底)"})
	for i := 0; i < 3; i++ {
		insertDev(roomSZ4F, rPtr(rkSZ2), uPtr(38-i*3), "front", 0, 0, "dell-poweredge-r750", fmt.Sprintf("SZ-4F-NODE%02d", i+1), fmt.Sprintf("SZ-SRV-%03d", i+1), fmt.Sprintf("10.30.4.%d", 21+i), domain.JSONMap{"cluster": "South-Edge-K8s"})
	}
	insertDev(roomSZ4F, rPtr(rkSZ3), uPtr(3), "front", 0, 0, "vertiv-gxt5-10kirt5uxle", "SZ-4F-UPS01", "SZ-PWR-001", "10.30.4.201", domain.JSONMap{"power_circuit": "华南市电A路"})
	insertDev(roomSZ4F, nil, nil, "room", 2.0, 1.0, "generic-modbus-temp-humi", "SZ-4F-TH01", "SZ-ENV-001", "10.30.4.221", domain.JSONMap{"install_zone": "冷通道前门"})
	insertDev(roomSZ4F, nil, nil, "room", 4.5, 4.0, "generic-modbus-water-leak", "SZ-4F-WL01", "SZ-ENV-002", "10.30.4.222", domain.JSONMap{"protected_zone": "机柜列底部"})

	// 4. Realistic Config Snapshots (Huawei VRP & Cisco IOS-XE with real version diffs)
	sumHex := func(txt string) string {
		h := sha256.Sum256([]byte(txt))
		return hex.EncodeToString(h[:8])
	}
	if firstHuaweiSWID != "" {
		cfgV1 := `#
sysname BJ-A3F-SW01
vlan batch 10 20
snmp-agent sys-info version v2c v3
snmp-agent trap enable
#
interface XGigabitEthernet0/0/1
 description Uplink-Old-Core-01
 port link-type trunk
 port trunk allow-pass vlan 10 20
 stp edged-port disable
#
interface GigabitEthernet0/0/1
 description BJ-A3F-KVM01-NIC1
 port link-type access
 port default vlan 10
#
return`
		cfgV2 := `#
sysname BJ-A3F-SW01
vlan batch 10 20 100
snmp-agent sys-info version v2c v3
snmp-agent trap enable
snmp-agent target-host trap address udp-domain 10.10.3.250 params securityname ****** v2c
#
interface XGigabitEthernet0/0/1
 description Uplink-Core-CE6865-Port1
 port link-type trunk
 port trunk allow-pass vlan 10 20 100
 stp edged-port disable
#
interface GigabitEthernet0/0/1
 description BJ-A3F-KVM01-NIC1
 port link-type access
 port default vlan 10
#
return`
		_ = s.InsertConfigSnapshot(ctx, domain.ConfigSnapshot{
			DeviceID: firstHuaweiSWID, VersionRef: "rev-a91f3c", CapturedAt: time.Now().Add(-26 * time.Hour),
			Source: "oxidized", Checksum: sumHex(cfgV1), Content: cfgV1, DiffSummary: "基线配置备份",
		})
		_ = s.InsertConfigSnapshot(ctx, domain.ConfigSnapshot{
			DeviceID: firstHuaweiSWID, VersionRef: "rev-d04e8b", CapturedAt: time.Now().Add(-3 * time.Hour),
			Source: "oxidized", Checksum: sumHex(cfgV2), Content: cfgV2, DiffSummary: "新增 VLAN 100 透传并开启 SNMP Trap 目标主机",
		})
	}
	if firstCiscoSWID != "" {
		cV1 := `!
hostname BJ-A3F-SW02
vlan 10,20
!
interface TenGigabitEthernet1/1/1
 description Uplink-Core-Secondary
 switchport mode trunk
 switchport trunk allowed vlan 10,20
!
end`
		cV2 := `!
hostname BJ-A3F-SW02
vlan 10,20,100
snmp-server enable traps snmp linkdown linkup
!
interface TenGigabitEthernet1/1/1
 description Uplink-Core-CE6865-B
 switchport mode trunk
 switchport trunk allowed vlan 10,20,100
!
end`
		_ = s.InsertConfigSnapshot(ctx, domain.ConfigSnapshot{
			DeviceID: firstCiscoSWID, VersionRef: "rev-71bc20", CapturedAt: time.Now().Add(-48 * time.Hour),
			Source: "oxidized", Checksum: sumHex(cV1), Content: cV1, DiffSummary: "基线归档",
		})
		_ = s.InsertConfigSnapshot(ctx, domain.ConfigSnapshot{
			DeviceID: firstCiscoSWID, VersionRef: "rev-98ea12", CapturedAt: time.Now().Add(-4 * time.Hour),
			Source: "oxidized", Checksum: sumHex(cV2), Content: cV2, DiffSummary: "同步放行 VLAN 100 并启用 linkDown/linkUp Trap",
		})
	}

	// 5. Realistic Initial Fluctuation & Audit Events
	seedEvents := []domain.Event{
		{
			OccurredAt: time.Now().Add(-42 * time.Minute), LocationID: &roomBJA3F, DeviceID: &firstHuaweiSWID, InterfaceID: &firstUplinkIfID,
			EventType: "traffic_spike", Severity: "warning", Source: "vmalert",
			Summary: "BJ-A3F-SW01 XGigabitEthernet0/0/1 入方向流量突增至 6.8 Gbps（超过滑窗基线 +140%）",
			Detail:  domain.JSONMap{"peak_gbps": 6.8, "baseline_gbps": 2.8, "duration_sec": 180},
		},
		{
			OccurredAt: time.Now().Add(-3 * time.Hour), LocationID: &roomBJA3F, DeviceID: &firstHuaweiSWID, InterfaceID: &firstUplinkIfID,
			EventType: "config_diff", Severity: "info", Source: "oxidized",
			Summary: "Oxidized 捕获配置变更 (rev-a91f3c -> rev-d04e8b)：新增 VLAN 100 透传",
			Detail:  domain.JSONMap{"from": "rev-a91f3c", "to": "rev-d04e8b"},
		},
		{
			OccurredAt: time.Now().Add(-5 * time.Hour), LocationID: &roomBJA3F, DeviceID: &firstHuaweiSWID,
			EventType: "link_flap", Severity: "warning", Source: "snmp_trap",
			Summary: "BJ-A3F-SW01 GigabitEthernet0/0/7 收到 SNMP Trap linkDown，3 秒后自动恢复 linkUp",
			Detail:  domain.JSONMap{"flaps_15m": 2, "interface": "GigabitEthernet0/0/7"},
		},
		{
			OccurredAt: time.Now().Add(-90 * time.Minute), LocationID: &roomSH2F,
			EventType: "temp_high", Severity: "warning", Source: "modbus_poll",
			Summary: "上海张江研发楼 2F 汇聚机房冷通道温度偏高（27.6°C > 27.0°C 阈值）",
			Detail:  domain.JSONMap{"temp_c": 27.6, "threshold_c": 27.0},
		},
	}
	for i := range seedEvents {
		if seedEvents[i].DeviceID != nil && *seedEvents[i].DeviceID == "" {
			seedEvents[i].DeviceID = nil
		}
		if seedEvents[i].InterfaceID != nil && *seedEvents[i].InterfaceID == "" {
			seedEvents[i].InterfaceID = nil
		}
		_ = s.InsertEvent(ctx, &seedEvents[i])
	}
	_ = firstWaterLeakID
	return nil
}
