package api

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"dcim/internal/domain"
	"dcim/internal/profile"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := ClaimsFromContext(ctx)
	allowedRooms, restricted := s.resolveAllowedRooms(ctx, claims)

	// Only unrestricted global callers share the 10s overview cache
	if !restricted {
		s.cacheMu.RLock()
		if s.overviewCache != nil && time.Now().Before(s.overviewExp) {
			cached := *s.overviewCache
			s.cacheMu.RUnlock()
			writeJSON(w, http.StatusOK, cached)
			return
		}
		s.cacheMu.RUnlock()

		// Prevent concurrent overview rebuild stampedes on cold cache
		s.overviewBuildMu.Lock()
		defer s.overviewBuildMu.Unlock()
		s.cacheMu.RLock()
		if s.overviewCache != nil && time.Now().Before(s.overviewExp) {
			cached := *s.overviewCache
			s.cacheMu.RUnlock()
			writeJSON(w, http.StatusOK, cached)
			return
		}
		s.cacheMu.RUnlock()
	}

	counts, err := s.pg.GetDashboardCounts(ctx)
	if err != nil {
		writeInternalError(w, "dashboard.counts", err)
		return
	}
	_, rooms, err := s.pg.ListLocationsTree(ctx)
	if err != nil {
		writeInternalError(w, "dashboard.locations", err)
		return
	}
	devs, _ := s.pg.ListDevices(ctx, "", "")
	events, _ := s.pg.ListEvents(ctx, "", "", "", 20)
	clusterSt, _ := s.pg.GetClusterStatus(ctx, s.cluster.NodeID())

	if restricted {
		filteredRooms := make([]*domain.Location, 0, len(rooms))
		for _, rm := range rooms {
			if rm != nil && allowedRooms[rm.ID] {
				filteredRooms = append(filteredRooms, rm)
			}
		}
		rooms = filteredRooms

		devRoomMap := make(map[string]string, len(devs))
		filteredDevs := make([]domain.Device, 0, len(devs))
		onlineDevs := 0
		ratedPowerW := 0
		for _, d := range devs {
			devRoomMap[d.ID] = d.RoomID
			if allowedRooms[d.RoomID] {
				filteredDevs = append(filteredDevs, d)
				if d.Status == "online" || d.Status == "warning" {
					onlineDevs++
				}
				ratedPowerW += d.RatedPowerW
			}
		}
		devs = filteredDevs

		filteredEvents := make([]domain.Event, 0, len(events))
		activeAlerts, criticalAlerts := 0, 0
		for _, ev := range events {
			evRoom := ""
			if ev.LocationID != nil && *ev.LocationID != "" {
				evRoom = *ev.LocationID
			} else if ev.DeviceID != nil {
				evRoom = devRoomMap[*ev.DeviceID]
			}
			if evRoom != "" && allowedRooms[evRoom] {
				filteredEvents = append(filteredEvents, ev)
				if ev.ResolvedAt == nil {
					activeAlerts++
					if ev.Severity == "critical" {
						criticalAlerts++
					}
				}
			}
		}
		events = filteredEvents

		rackCount, usedU, totalU := 0, 0, 0
		if allRacks, rErr := s.pg.ListRacks(ctx, ""); rErr == nil {
			for _, rk := range allRacks {
				if allowedRooms[rk.RoomID] {
					rackCount++
					usedU += rk.UsedU
					totalU += rk.UHeight
				}
			}
		}
		counts.RoomCount = len(rooms)
		counts.RackCount = rackCount
		counts.TotalDevices = len(devs)
		counts.OnlineDevices = onlineDevs
		roomIDs := make([]string, 0, len(allowedRooms))
		for room := range allowedRooms {
			roomIDs = append(roomIDs, room)
		}
		var countErr error
		activeAlerts, criticalAlerts, countErr = s.pg.CountRoomAlarms(ctx, roomIDs)
		if countErr != nil {
			writeInternalError(w, "dashboard.alarms", countErr)
			return
		}
		counts.ActiveAlerts = activeAlerts
		counts.CriticalAlerts = criticalAlerts
		counts.UsedU = usedU
		counts.TotalU = totalU
		counts.RatedPowerW = ratedPowerW
	}

	// Concurrent VictoriaMetrics queries using 64-bit cumulative counter rates!
	var (
		wg          sync.WaitGroup
		devTempMap  map[string]float64
		devPowerMap map[string]float64
		totalBps    float64
		totalPowerW float64
		avgUPSLoad  float64
		avgUPSBat   float64
		avgTemp     float64
		avgHumi     float64
		leakSum     float64
		inPts       []domain.TimePoint
		outPts      []domain.TimePoint
	)
	end := time.Now()
	start := end.Add(-45 * time.Minute)

	runAsync := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn()
		}()
	}
	runAsync(func() { devTempMap, _ = s.vm.QueryInstantMap(ctx, `dcim_env_temp_c`, profile.LabelDeviceID) })
	runAsync(func() { devPowerMap, _ = s.vm.QueryInstantMap(ctx, `dcim_dev_power_w`, profile.LabelDeviceID) })
	if !restricted {
		runAsync(func() {
			totalBps, _ = s.vm.QueryScalar(ctx, fmt.Sprintf(`sum(rate(%s[2m]) + rate(%s[2m])) * 8`, profile.MetricIfInOctetsTotal, profile.MetricIfOutOctetsTotal))
		})
		runAsync(func() { totalPowerW, _ = s.vm.QueryScalar(ctx, `sum(dcim_dev_power_w)`) })
		runAsync(func() { avgUPSLoad, _ = s.vm.QueryScalar(ctx, `avg(dcim_ups_load_pct)`) })
		runAsync(func() { avgUPSBat, _ = s.vm.QueryScalar(ctx, `avg(dcim_ups_battery_pct)`) })
		runAsync(func() { avgTemp, _ = s.vm.QueryScalar(ctx, `avg(dcim_env_temp_c)`) })
		runAsync(func() { avgHumi, _ = s.vm.QueryScalar(ctx, `avg(dcim_env_humi_pct)`) })
		runAsync(func() { leakSum, _ = s.vm.QueryScalar(ctx, `sum(dcim_env_water_leak)`) })
		stepSec := 60
		if rawStep, _ := strconv.Atoi(r.URL.Query().Get("step")); rawStep == 15 || rawStep == 30 || rawStep == 60 || rawStep == 300 {
			stepSec = rawStep
		}
		rateWin := rateWindowForStep(stepSec)
		runAsync(func() {
			inPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`sum(rate(%s[%s])) * 8 / 1e9`, profile.MetricIfInOctetsTotal, rateWin), start, end, stepSec)
		})
		runAsync(func() {
			outPts, _ = s.vm.QueryRange(ctx, fmt.Sprintf(`sum(rate(%s[%s])) * 8 / 1e9`, profile.MetricIfOutOctetsTotal, rateWin), start, end, stepSec)
		})
	}
	wg.Wait()

	// Aggregate stable device_id metrics into rooms inside BFF (immune to device room moves!)
	roomTempSum := make(map[string]float64)
	roomTempCnt := make(map[string]int)
	roomPowerSum := make(map[string]float64)
	scopedTempSum, scopedTempCnt := 0.0, 0
	scopedPowerSum := 0.0
	for _, d := range devs {
		if t, ok := devTempMap[d.ID]; ok {
			roomTempSum[d.RoomID] += t
			roomTempCnt[d.RoomID]++
			scopedTempSum += t
			scopedTempCnt++
		}
		if pw, ok := devPowerMap[d.ID]; ok {
			roomPowerSum[d.RoomID] += pw
			scopedPowerSum += pw
		}
	}
	if restricted {
		totalPowerW = scopedPowerSum
		if scopedTempCnt > 0 {
			avgTemp = scopedTempSum / float64(scopedTempCnt)
		}
	}
	for _, rm := range rooms {
		if cnt := roomTempCnt[rm.ID]; cnt > 0 {
			avg := roomTempSum[rm.ID] / float64(cnt)
			rm.AvgTempC = &avg
		}
		if pw, ok := roomPowerSum[rm.ID]; ok {
			kw := pw / 1000.0
			rm.TotalPowerKW = &kw
		}
	}

	sum := domain.DashboardSummary{
		CityCount:         counts.CityCount,
		RoomCount:         counts.RoomCount,
		RackCount:         counts.RackCount,
		TotalDevices:      counts.TotalDevices,
		OnlineDevices:     counts.OnlineDevices,
		TotalInterfaces:   counts.TotalInterfaces,
		ActiveAlerts:      counts.ActiveAlerts,
		CriticalAlerts:    counts.CriticalAlerts,
		WaterLeakAlerts:   int(leakSum),
		TotalThroughputGb: totalBps / 1e9,
		TotalPowerKW:      totalPowerW / 1000.0,
		RatedPowerKW:      float64(counts.RatedPowerW) / 1000.0,
		AvgUPSLoadPct:     avgUPSLoad,
		AvgUPSBatteryPct:  avgUPSBat,
		AvgTempC:          avgTemp,
		AvgHumiPct:        avgHumi,
		UsedU:             counts.UsedU,
		TotalU:            counts.TotalU,
		CollectorOnline:   counts.CollectorOnline,
		CollectorTotal:    counts.CollectorTotal,
		ServedByNode:      s.cluster.NodeID(),
		Rooms:             rooms,
		RecentEvents:      events,
		TrafficSeries: []domain.TelemetrySeries{
			{Name: "入方向总流量", Unit: "Gbps", Points: inPts},
			{Name: "出方向总流量", Unit: "Gbps", Points: outPts},
		},
	}
	if clusterSt != nil {
		sum.ClusterTotal = len(clusterSt.Nodes)
		for _, n := range clusterSt.Nodes {
			if n.Status == "healthy" {
				sum.ClusterHealthy++
			}
		}
	}

	if !restricted {
		s.cacheMu.Lock()
		cp := sum
		s.overviewCache = &cp
		s.overviewExp = time.Now().Add(10 * time.Second)
		s.cacheMu.Unlock()
	}

	writeJSON(w, http.StatusOK, sum)
}
