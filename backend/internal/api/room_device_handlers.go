package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"dcim/internal/domain"
	"dcim/internal/profile"
)

// BFF View: GET /api/v1/views/room/{id} — single request for Room Floorplan + Racks + Env Sensors + Live Readings
func (s *Server) handleRoomView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	roomID := r.PathValue("id")
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机房资产"})
		return
	}
	racks, err := s.pg.ListRacks(ctx, roomID)
	if err != nil {
		writeInternalError(w, "room_device", err)
		return
	}
	allDevs, err := s.pg.ListDevices(ctx, roomID, "")
	if err != nil {
		writeInternalError(w, "room_device", err)
		return
	}
	sensors := make([]domain.Device, 0)
	unracked := make([]domain.Device, 0)
	for _, d := range allDevs {
		if d.RackID == nil {
			if d.MountFace == "room" || d.Category == "temp_humi" || d.Category == "water_leak" || d.Category == "access_control" || d.Category == "camera" || d.Category == "ap" {
				sensors = append(sensors, d)
			} else {
				unracked = append(unracked, d)
			}
		}
	}

	var (
		wg      sync.WaitGroup
		tempMap map[string]float64
		humiMap map[string]float64
		leakMap map[string]float64
		pwrMap  map[string]float64
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		tempMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_temp_c`, profile.LabelDeviceID)
	}()
	go func() {
		defer wg.Done()
		humiMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_humi_pct`, profile.LabelDeviceID)
	}()
	go func() {
		defer wg.Done()
		leakMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_water_leak`, profile.LabelDeviceID)
	}()
	go func() {
		defer wg.Done()
		pwrMap, _ = s.vm.QueryInstantMap(ctx, `dcim_dev_power_w`, profile.LabelDeviceID)
	}()
	wg.Wait()
	powerFeeds, _ := s.pg.ListRoomPowerFeeds(ctx, roomID)

	writeJSON(w, http.StatusOK, map[string]any{
		"room_id":      roomID,
		"racks":        racks,
		"sensors":      sensors,
		"unracked":     unracked,
		"power_feeds":  powerFeeds,
		"temp_by_dev":  tempMap,
		"humi_by_dev":  humiMap,
		"leak_by_dev":  leakMap,
		"power_by_dev": pwrMap,
		"served_by":    s.cluster.NodeID(),
	})
}

// BFF View: GET /api/v1/views/device/{id} — single request for Device Inspector Drawer (Device + Live Interfaces + Configs + Recent Events)
func (s *Server) handleDeviceView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	dev, err := s.enrichDeviceWithLiveVM(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备所属机房"})
		return
	}
	configs, _ := s.pg.ListConfigSnapshots(ctx, id)
	events, _ := s.pg.ListEvents(ctx, id, "", "", 30)
	var stackMembers []domain.Device
	if sg, ok := dev.Attrs["stack_group"].(string); ok && sg != "" {
		stackMembers, _ = s.pg.ListStackMembers(ctx, sg)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device":        dev,
		"configs":       configs,
		"events":        events,
		"stack_members": stackMembers,
		"served_by":     s.cluster.NodeID(),
	})
}

func (s *Server) enrichDeviceWithLiveVM(ctx context.Context, id string) (*domain.Device, error) {
	dev, err := s.pg.GetDeviceDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	var (
		wg     sync.WaitGroup
		inMap  map[string]float64
		outMap map[string]float64
		optMap map[string]float64
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		inMap, _ = s.vm.QueryInstantMap(ctx, fmt.Sprintf(`rate(%s{%s=%q}[2m]) * 8`, profile.MetricIfInOctetsTotal, profile.LabelDeviceID, id), profile.LabelIfName)
	}()
	go func() {
		defer wg.Done()
		outMap, _ = s.vm.QueryInstantMap(ctx, fmt.Sprintf(`rate(%s{%s=%q}[2m]) * 8`, profile.MetricIfOutOctetsTotal, profile.LabelDeviceID, id), profile.LabelIfName)
	}()
	go func() {
		defer wg.Done()
		optMap, _ = s.vm.QueryInstantMap(ctx, fmt.Sprintf(`%s{%s=%q}`, profile.MetricIfOpticalRxDbm, profile.LabelDeviceID, id), profile.LabelIfName)
	}()
	wg.Wait()

	for idx := range dev.Interfaces {
		ifName := dev.Interfaces[idx].Name
		dev.Interfaces[idx].InBps = inMap[ifName]
		dev.Interfaces[idx].OutBps = outMap[ifName]
		if v, ok := optMap[ifName]; ok {
			val := v
			dev.Interfaces[idx].OpticalRxDbm = &val
		}
	}
	return dev, nil
}

func (s *Server) handleLocationsTree(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	roots, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeInternalError(w, "room_device", err)
		return
	}
	if allowed, restricted := s.resolveAllowedRooms(ctx, ClaimsFromContext(ctx)); restricted {
		roots = filterLocationTree(roots, allowed)
		filteredRooms := make([]*domain.Location, 0)
		for _, rm := range rooms {
			if rm != nil && allowed[rm.ID] {
				filteredRooms = append(filteredRooms, rm)
			}
		}
		rooms = filteredRooms
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": roots, "rooms": rooms})
}

func (s *Server) handleRacks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomID := r.URL.Query().Get("room_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted && roomID != "" && !allowed[roomID] {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机房机柜"})
		return
	}
	racks, err := s.pg.ListRacks(ctx, roomID)
	if err != nil {
		writeInternalError(w, "room_device", err)
		return
	}
	if restricted && roomID == "" {
		filtered := make([]domain.Rack, 0)
		for _, rk := range racks {
			if allowed[rk.RoomID] {
				filtered = append(filtered, rk)
			}
		}
		racks = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": racks})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	roomID := r.URL.Query().Get("room_id")
	rackID := r.URL.Query().Get("rack_id")
	allowed, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted {
		if roomID != "" && !allowed[roomID] {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机房设备"})
			return
		}
		if rackID != "" {
			if rkRoom, err := s.pg.GetRackRoomID(ctx, rackID); err == nil && !allowed[rkRoom] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该机柜设备"})
				return
			}
		}
	}
	devs, err := s.pg.ListDevices(ctx, roomID, rackID)
	if err != nil {
		writeInternalError(w, "room_device", err)
		return
	}
	if restricted {
		filtered := make([]domain.Device, 0)
		for _, d := range devs {
			if allowed[d.RoomID] {
				filtered = append(filtered, d)
			}
		}
		devs = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": devs})
}

func (s *Server) handleDeviceDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dev, err := s.enrichDeviceWithLiveVM(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备"})
		return
	}
	writeJSON(w, http.StatusOK, dev)
}

func (s *Server) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	c := ClaimsFromContext(ctx)
	roomID, err := s.pg.GetDeviceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改该机房设备"})
		return
	}
	var patch domain.DevicePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := "unknown"
	if c != nil {
		actor = c.Username
	}
	if err := s.pg.UpdateDevice(ctx, id, actor, patch); err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "conflict") {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	s.invalidateOverviewCache()
	dev, _ := s.enrichDeviceWithLiveVM(ctx, id)
	writeJSON(w, http.StatusOK, dev)
}

func (s *Server) handleDeviceConfigs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if roomID, err := s.pg.GetDeviceRoomID(ctx, id); err == nil && !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问该设备配置"})
		return
	}
	snaps, err := s.pg.ListConfigSnapshots(ctx, id)
	if err != nil {
		writeInternalError(w, "room_device", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": snaps})
}

func (s *Server) handleDeviceTelegrafConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dev, err := s.pg.GetDeviceDetail(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权导出该机房采集配置"})
		return
	}
	devs, _ := s.pg.ListDevices(ctx, dev.RoomID, "")
	profs, _ := s.pg.ListProfiles(ctx)
	profMap := make(map[string]domain.DeviceProfile, len(profs))
	for _, p := range profs {
		profMap[p.Slug] = p
	}
	toml := profile.CompileTelegrafConfig(dev.RoomID[:8], "http://127.0.0.1:8429/api/v1/import/prometheus", devs, profMap)
	if strings.Contains(toml, "# Unsupported collection protocol") {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "room contains a profile with a collection protocol unsupported by this edge compiler", "telegraf_toml": toml})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"telegraf_toml": toml})
}

func (s *Server) handleUpdateInterface(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id := r.PathValue("id")
	roomID, err := s.pg.GetInterfaceRoomID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "interface not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改该机房设备接口"})
		return
	}
	var patch domain.InterfacePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := "unknown"
	if c != nil {
		actor = c.Username
	}
	if err := s.pg.UpdateInterface(ctx, id, actor, patch); err != nil {
		writeInternalError(w, "interface.update", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleInterfaceTrace(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ifID := r.PathValue("id")
	ifc, err := s.pg.GetInterfaceByID(ctx, ifID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "interface not found"})
		return
	}
	if roomID, rErr := s.pg.GetDeviceRoomID(ctx, ifc.DeviceID); rErr != nil || !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看该机房链路追踪"})
		return
	}
	maxHops, _ := strconv.Atoi(r.URL.Query().Get("max_hops"))
	res, err := s.pg.TraceInterfacePath(ctx, ifID, maxHops)
	if err != nil {
		writeInternalError(w, "interface.trace", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleInterfaceTelemetry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ifID := r.PathValue("id")
	ifc, err := s.pg.GetInterfaceByID(ctx, ifID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "interface not found"})
		return
	}
	if roomID, rErr := s.pg.GetDeviceRoomID(ctx, ifc.DeviceID); rErr != nil || !s.canAccessRoom(ctx, ClaimsFromContext(ctx), roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看该机房接口遥测"})
		return
	}
	mins, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	if mins <= 0 || mins > 1440 {
		mins = 45
	}
	stepSec := 60
	if rawStep, _ := strconv.Atoi(r.URL.Query().Get("step")); rawStep == 5 || rawStep == 10 || rawStep == 15 || rawStep == 30 || rawStep == 60 || rawStep == 300 {
		stepSec = rawStep
	}
	// Guard chart payload density to <= 720 points regardless of long range + fine step combination
	for (mins*60)/stepSec > 720 && stepSec < 300 {
		switch {
		case stepSec < 15:
			stepSec = 15
		case stepSec < 30:
			stepSec = 30
		case stepSec < 60:
			stepSec = 60
		default:
			stepSec = 300
		}
	}
	rateWin := rateWindowForStep(stepSec)

	end := time.Now()
	start := end.Add(-time.Duration(mins) * time.Minute)
	var (
		wg     sync.WaitGroup
		inPts  []domain.TimePoint
		outPts []domain.TimePoint
		events []domain.Event
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		inPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`rate(%s{%s=%q,%s=%q}[%s]) * 8 / 1e6`,
			profile.MetricIfInOctetsTotal, profile.LabelDeviceID, ifc.DeviceID, profile.LabelIfName, ifc.Name, rateWin), start, end, stepSec)
	}()
	go func() {
		defer wg.Done()
		outPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`rate(%s{%s=%q,%s=%q}[%s]) * 8 / 1e6`,
			profile.MetricIfOutOctetsTotal, profile.LabelDeviceID, ifc.DeviceID, profile.LabelIfName, ifc.Name, rateWin), start, end, stepSec)
	}()
	go func() {
		defer wg.Done()
		events, _ = s.pg.ListEvents(ctx, "", ifID, "", 20)
	}()
	wg.Wait()

	writeJSON(w, http.StatusOK, map[string]any{
		"granularity_sec": stepSec,
		"minutes":         mins,
		"series": []domain.TelemetrySeries{
			{Name: "入方向速率", Unit: "Mbps", Points: inPts},
			{Name: "出方向速率", Unit: "Mbps", Points: outPts},
		},
		"events": events,
	})
}

func rateWindowForStep(stepSec int) string {
	switch {
	case stepSec <= 10:
		return "30s"
	case stepSec <= 30:
		return "1m"
	case stepSec >= 300:
		return "5m"
	default:
		return "2m"
	}
}
