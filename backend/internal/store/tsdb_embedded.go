//go:build !notelemetry

package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dcim/internal/domain"
	"github.com/nakabonne/tstorage"
)

const (
	hotWindowSec      int64 = 3600 // Retain 60m hot samples in flat value slices (zero pointer GC)
	hotMaxSmallSeries int   = 1024
	hotMaxLargeSeries int   = 96
)

type hotPoint struct {
	ts  int64
	val float64
}

type hotSeries struct {
	labels []tstorage.Label
	pts    []hotPoint
}

// EmbeddedTSDB wraps nakabonne/tstorage to store high-frequency time-series metrics inside
// the Go binary with WAL + disk partitions (eliminating external VictoriaMetrics).
type EmbeddedTSDB struct {
	storage       tstorage.Storage
	dataPath      string
	indexPath     string
	retentionDays int

	mu          sync.RWMutex
	series      map[string]map[string]*hotSeries // metric -> canonicalKey -> labels + hot window
	seriesTotal int
	dirty       bool
	indexGen    uint64

	stopOnce sync.Once
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func NewEmbeddedTSDB(dataPath string) (*EmbeddedTSDB, error) {
	days := 7
	if raw := strings.TrimSpace(os.Getenv("TSDB_RETENTION_DAYS")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 1 && v <= 365 {
			days = v
		}
	}
	return NewEmbeddedTSDBWithRetention(dataPath, days)
}

func NewEmbeddedTSDBWithRetention(dataPath string, retentionDays int) (*EmbeddedTSDB, error) {
	if strings.TrimSpace(dataPath) == "" {
		return nil, fmt.Errorf("tsdb dataPath empty")
	}
	if retentionDays < 1 {
		retentionDays = 7
	} else if retentionDays > 365 {
		retentionDays = 365
	}
	if err := os.MkdirAll(dataPath, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir tsdb: %w", err)
	}
	st, err := tstorage.NewStorage(
		tstorage.WithDataPath(dataPath),
		tstorage.WithTimestampPrecision(tstorage.Seconds),
		tstorage.WithPartitionDuration(15*time.Minute),
		tstorage.WithRetention(time.Duration(retentionDays)*24*time.Hour),
		tstorage.WithWALBufferedSize(4096),
	)
	if err != nil {
		return nil, fmt.Errorf("open embedded tstorage: %w", err)
	}
	db := &EmbeddedTSDB{
		storage:       st,
		dataPath:      dataPath,
		indexPath:     filepath.Join(dataPath, "series_index.json"),
		retentionDays: retentionDays,
		series:        make(map[string]map[string]*hotSeries),
		stopCh:        make(chan struct{}),
	}
	db.loadIndex()
	db.wg.Add(1)
	go db.indexFlusher()
	return db, nil
}

func (e *EmbeddedTSDB) RetentionDays() int {
	if e == nil {
		return 0
	}
	return e.retentionDays
}

func (e *EmbeddedTSDB) indexFlusher() {
	defer e.wg.Done()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-e.stopCh:
			return
		case <-t.C:
			e.persistIndexIfDirty()
		}
	}
}

func (e *EmbeddedTSDB) loadIndex() {
	raw, err := os.ReadFile(e.indexPath)
	if err != nil {
		return
	}
	var saved map[string]map[string][]tstorage.Label
	if json.Unmarshal(raw, &saved) == nil && saved != nil {
		total := 0
		for metric, entries := range saved {
			if e.series[metric] == nil {
				e.series[metric] = make(map[string]*hotSeries, len(entries))
			}
			for key, lbls := range entries {
				e.series[metric][key] = &hotSeries{labels: lbls}
				total++
			}
		}
		e.seriesTotal = total
	}
}

func (e *EmbeddedTSDB) persistIndexIfDirty() {
	e.mu.RLock()
	if !e.dirty {
		e.mu.RUnlock()
		return
	}
	snapGen := e.indexGen
	snap := make(map[string]map[string][]tstorage.Label, len(e.series))
	for metric, entries := range e.series {
		m := make(map[string][]tstorage.Label, len(entries))
		for key, hs := range entries {
			m[key] = hs.labels
		}
		snap[metric] = m
	}
	e.mu.RUnlock()
	raw, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmpPath := e.indexPath + ".tmp"
	if writeErr := os.WriteFile(tmpPath, raw, 0o644); writeErr == nil {
		if renameErr := os.Rename(tmpPath, e.indexPath); renameErr == nil {
			e.mu.Lock()
			// Only clear dirty flag if no concurrent InsertRows registered new series during marshal/write
			if e.indexGen == snapGen {
				e.dirty = false
			}
			e.mu.Unlock()
		}
	}
}

func (e *EmbeddedTSDB) Close() error {
	if e == nil {
		return nil
	}
	e.stopOnce.Do(func() { close(e.stopCh) })
	e.wg.Wait()
	e.persistIndexIfDirty()
	if e.storage != nil {
		return e.storage.Close()
	}
	return nil
}

func (e *EmbeddedTSDB) DiskUsageBytes() int64 {
	if e == nil || e.dataPath == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(e.dataPath, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d != nil && !d.IsDir() {
			if info, iErr := d.Info(); iErr == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

func (e *EmbeddedTSDB) SeriesCount() int {
	if e == nil {
		return 0
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	cnt := 0
	for _, m := range e.series {
		cnt += len(m)
	}
	return cnt
}

func canonicalLabelsKey(labels []tstorage.Label) (string, []tstorage.Label) {
	cp := make([]tstorage.Label, 0, len(labels))
	for _, l := range labels {
		if l.Name != "" && l.Value != "" {
			cp = append(cp, l)
		}
	}
	sort.Slice(cp, func(i, j int) bool { return cp[i].Name < cp[j].Name })
	var sb strings.Builder
	for i, l := range cp {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(l.Name)
		sb.WriteByte('=')
		sb.WriteString(l.Value)
	}
	return sb.String(), cp
}

func appendHotPoint(pts []hotPoint, pt hotPoint, maxPts int) []hotPoint {
	n := len(pts)
	if n == 0 || pt.ts > pts[n-1].ts {
		pts = append(pts, pt)
	} else if pt.ts == pts[n-1].ts {
		pts[n-1].val = pt.val
	} else {
		idx := sort.Search(n, func(i int) bool { return pts[i].ts >= pt.ts })
		if idx < n && pts[idx].ts == pt.ts {
			pts[idx].val = pt.val
		} else {
			pts = append(pts, hotPoint{})
			copy(pts[idx+1:], pts[idx:])
			pts[idx] = pt
		}
	}
	if len(pts) == 0 {
		return pts
	}
	cutoff := pts[len(pts)-1].ts - hotWindowSec
	drop := 0
	for drop < len(pts)-1 && pts[drop].ts < cutoff {
		drop++
	}
	if len(pts)-drop > maxPts {
		drop = len(pts) - maxPts
	}
	if drop > 0 {
		rem := len(pts) - drop
		copy(pts[:rem], pts[drop:])
		pts = pts[:rem]
		if cap(pts) > maxPts*2 && cap(pts) > 64 {
			trimmed := make([]hotPoint, rem)
			copy(trimmed, pts)
			pts = trimmed
		}
	}
	return pts
}

// InsertRows ingests structured metric samples into embedded tstorage and registers their label sets.
func (e *EmbeddedTSDB) InsertRows(rows []tstorage.Row) error {
	if e == nil || len(rows) == 0 {
		return nil
	}
	cleanRows := make([]tstorage.Row, 0, len(rows))
	for _, row := range rows {
		if row.Metric == "" {
			continue
		}
		if row.Timestamp == 0 {
			row.Timestamp = time.Now().Unix()
		}
		_, row.Labels = canonicalLabelsKey(row.Labels)
		cleanRows = append(cleanRows, row)
	}
	if len(cleanRows) == 0 {
		return nil
	}
	if err := e.storage.InsertRows(cleanRows); err != nil {
		return err
	}
	rows = cleanRows
	nowSec := time.Now().Unix()
	clean := make([]tstorage.Row, 0, len(rows))

	e.mu.Lock()
	maxPts := hotMaxSmallSeries
	if e.seriesTotal > 2000 {
		maxPts = hotMaxLargeSeries
	}
	for _, r := range rows {
		if r.Metric == "" {
			continue
		}
		if r.Timestamp == 0 {
			r.Timestamp = nowSec
		}
		key, sortedLbls := canonicalLabelsKey(r.Labels)
		r.Labels = sortedLbls
		if e.series[r.Metric] == nil {
			e.series[r.Metric] = make(map[string]*hotSeries)
		}
		hs, exists := e.series[r.Metric][key]
		if !exists {
			hs = &hotSeries{labels: sortedLbls}
			e.series[r.Metric][key] = hs
			e.seriesTotal++
			if e.seriesTotal > 2000 {
				maxPts = hotMaxLargeSeries
			}
			e.dirty = true
			e.indexGen++
		}
		hs.pts = appendHotPoint(hs.pts, hotPoint{ts: r.Timestamp, val: r.Value}, maxPts)
		clean = append(clean, r)
	}
	e.mu.Unlock()

	if len(clean) == 0 {
		return nil
	}
	return nil
}

// ImportPrometheusLines parses Prometheus text format exposition lines and inserts them in one batch.
func (e *EmbeddedTSDB) ImportPrometheusLines(lines string) error {
	if e == nil {
		return nil
	}
	sc := bufio.NewScanner(strings.NewReader(lines))
	var rows []tstorage.Row
	defaultTs := time.Now().Unix()

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		metric, labels, val, ts, ok := parsePromLine(line, defaultTs)
		if !ok {
			continue
		}
		rows = append(rows, tstorage.Row{
			Metric: metric,
			Labels: labels,
			DataPoint: tstorage.DataPoint{
				Timestamp: ts,
				Value:     val,
			},
		})
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("scan prometheus samples: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	return e.InsertRows(rows)
}

func parsePromLine(line string, fallbackTs int64) (string, []tstorage.Label, float64, int64, bool) {
	var metricPart, rest string
	var labels []tstorage.Label

	if idxL := strings.IndexByte(line, '{'); idxL > 0 {
		metricPart = strings.TrimSpace(line[:idxL])
		idxR := strings.LastIndexByte(line, '}')
		if idxR <= idxL {
			return "", nil, 0, 0, false
		}
		lblRaw := line[idxL+1 : idxR]
		labels = parseLabelList(lblRaw)
		rest = strings.TrimSpace(line[idxR+1:])
	} else {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", nil, 0, 0, false
		}
		metricPart = fields[0]
		rest = strings.Join(fields[1:], " ")
	}

	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, 0, 0, false
	}
	val, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return "", nil, 0, 0, false
	}
	ts := fallbackTs
	if len(fields) >= 2 {
		if rawTs, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
			if rawTs > 1e12 { // milliseconds -> seconds
				rawTs /= 1000
			}
			ts = rawTs
		}
	}
	return metricPart, labels, val, ts, true
}

func parseLabelList(raw string) []tstorage.Label {
	var out []tstorage.Label
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(part[:eq])
		v := strings.Trim(strings.TrimSpace(part[eq+1:]), `"`)
		if unq, err := strconv.Unquote(`"` + v + `"`); err == nil {
			v = unq
		}
		if k != "" && v != "" {
			out = append(out, tstorage.Label{Name: k, Value: v})
		}
	}
	return out
}

func matchFilterLabels(seriesLabels []tstorage.Label, filter map[string]string) bool {
	if len(filter) == 0 {
		return true
	}
	matched := 0
	for _, l := range seriesLabels {
		if want, ok := filter[l.Name]; ok && want == l.Value {
			matched++
		}
	}
	return matched == len(filter)
}

func labelValue(labels []tstorage.Label, name string) string {
	for _, l := range labels {
		if l.Name == name {
			return l.Value
		}
	}
	return ""
}

type parsedPromExpr struct {
	agg     string // "" | "sum" | "avg"
	isRate  bool
	metric  string
	metricB string // for sum(rate(A) + rate(B))
	filters map[string]string
	winSec  int64
	mult    float64
}

var promSelectorRe = regexp.MustCompile(`([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{([^}]*)\})?`)
var promWinRe = regexp.MustCompile(`\[(\d+)([smh])\]`)

func parsePromExpr(expr string) parsedPromExpr {
	s := strings.TrimSpace(expr)
	out := parsedPromExpr{filters: make(map[string]string), winSec: 120, mult: 1}
	if wm := promWinRe.FindStringSubmatch(s); len(wm) == 3 {
		if n, err := strconv.ParseInt(wm[1], 10, 64); err == nil && n > 0 {
			switch wm[2] {
			case "s":
				out.winSec = n
			case "m":
				out.winSec = n * 60
			case "h":
				out.winSec = n * 3600
			}
		}
	}

	if strings.HasPrefix(s, "sum(") {
		out.agg = "sum"
	} else if strings.HasPrefix(s, "avg(") {
		out.agg = "avg"
	}
	if strings.Contains(s, "rate(") {
		out.isRate = true
	}
	if strings.Contains(s, "* 8 / 1e9") {
		out.mult = 8.0 / 1e9
	} else if strings.Contains(s, "* 8 / 1e6") {
		out.mult = 8.0 / 1e6
	} else if strings.Contains(s, "* 8") {
		out.mult = 8.0
	}

	// Strip outer agg & trailing arithmetic before parsing metric selectors
	clean := s
	for _, wrap := range []string{"sum(", "avg("} {
		if strings.HasPrefix(clean, wrap) {
			if idx := strings.LastIndexByte(clean, ')'); idx > len(wrap) {
				clean = clean[len(wrap):idx]
			}
		}
	}
	if idx := strings.Index(clean, ") *"); idx > 0 {
		clean = clean[:idx+1]
	}

	// Support A + B pattern inside sum(rate(A[2m]) + rate(B[2m]))
	parts := strings.Split(clean, "+")
	extractSelector := func(sub string) (string, map[string]string) {
		sub = strings.TrimSpace(sub)
		sub = strings.TrimPrefix(sub, "rate(")
		sub = strings.TrimSuffix(sub, ")")
		if bIdx := strings.IndexByte(sub, '['); bIdx > 0 {
			sub = sub[:bIdx]
		}
		m := promSelectorRe.FindStringSubmatch(sub)
		if len(m) < 2 {
			return "", nil
		}
		f := make(map[string]string)
		if len(m) >= 3 && m[2] != "" {
			for _, l := range parseLabelList(m[2]) {
				f[l.Name] = l.Value
			}
		}
		return m[1], f
	}

	mA, fA := extractSelector(parts[0])
	out.metric = mA
	if fA != nil {
		out.filters = fA
	}
	if len(parts) > 1 {
		mB, _ := extractSelector(parts[1])
		out.metricB = mB
	}
	return out
}

func computeCounterRate(pts []*tstorage.DataPoint, nowTs, winSec int64) (float64, bool) {
	if len(pts) < 2 {
		return 0, false
	}
	cutoff := nowTs - winSec
	var first, last *tstorage.DataPoint
	for _, p := range pts {
		if p.Timestamp >= cutoff {
			if first == nil {
				first = p
			}
			last = p
		}
	}
	if first == nil || last == nil || last == first {
		first = pts[len(pts)-2]
		last = pts[len(pts)-1]
	}
	dt := float64(last.Timestamp - first.Timestamp)
	if dt <= 0 {
		return 0, false
	}
	dv := last.Value - first.Value
	if dv < 0 { // Counter reset fallback to last delta segment
		prev := pts[len(pts)-2]
		dt2 := float64(last.Timestamp - prev.Timestamp)
		if dt2 > 0 && last.Value >= prev.Value {
			return (last.Value - prev.Value) / dt2, true
		}
		return 0, true
	}
	return dv / dt, true
}

func computeCounterRateHot(pts []hotPoint, nowTs, winSec int64) (float64, bool) {
	if len(pts) < 2 {
		return 0, false
	}
	cutoff := nowTs - winSec
	firstIdx := -1
	lastIdx := -1
	for i := range pts {
		if pts[i].ts >= cutoff {
			if firstIdx == -1 {
				firstIdx = i
			}
			lastIdx = i
		}
	}
	if firstIdx == -1 || lastIdx == -1 || lastIdx == firstIdx {
		firstIdx = len(pts) - 2
		lastIdx = len(pts) - 1
	}
	first := pts[firstIdx]
	last := pts[lastIdx]
	dt := float64(last.ts - first.ts)
	if dt <= 0 {
		return 0, false
	}
	dv := last.val - first.val
	if dv < 0 {
		prev := pts[len(pts)-2]
		dt2 := float64(last.ts - prev.ts)
		if dt2 > 0 && last.val >= prev.val {
			return (last.val - prev.val) / dt2, true
		}
		return 0, true
	}
	return dv / dt, true
}

func (e *EmbeddedTSDB) QueryInstantMap(expr, labelKey string) (map[string]float64, error) {
	if e == nil {
		return map[string]float64{}, nil
	}
	p := parsePromExpr(expr)
	now := time.Now().Unix() + 1
	start := now - 600 // Look back up to 10m to tolerate jittered collectors

	evalMetric := func(metric string) map[string]float64 {
		res := make(map[string]float64)
		var missLabels [][]tstorage.Label

		e.mu.RLock()
		m := e.series[metric]
		idx := 0
		for canonKey, hs := range m {
			if !matchFilterLabels(hs.labels, p.filters) {
				continue
			}
			pts := hs.pts
			if len(pts) > 0 && pts[len(pts)-1].ts >= start {
				var val float64
				var ok bool
				if p.isRate {
					var r float64
					r, ok = computeCounterRateHot(pts, now-1, p.winSec)
					val = r * p.mult
				} else {
					val = pts[len(pts)-1].val * p.mult
					ok = true
				}
				if ok {
					if p.agg == "avg" || p.agg == "sum" {
						if canonKey == "" {
							canonKey = fmt.Sprintf("_s_%d", idx)
						}
						res[canonKey] = val
					} else {
						res[labelValue(hs.labels, labelKey)] += val
					}
				}
				idx++
				continue
			}
			missLabels = append(missLabels, hs.labels)
			idx++
		}
		e.mu.RUnlock()

		for mIdx, lbls := range missLabels {
			pts, err := e.storage.Select(metric, lbls, start, now)
			if err != nil || len(pts) == 0 {
				continue
			}
			var val float64
			if p.isRate {
				r, ok := computeCounterRate(pts, now-1, p.winSec)
				if !ok {
					continue
				}
				val = r * p.mult
			} else {
				val = pts[len(pts)-1].Value * p.mult
			}
			if p.agg == "avg" || p.agg == "sum" {
				canonKey, _ := canonicalLabelsKey(lbls)
				if canonKey == "" {
					canonKey = fmt.Sprintf("_m_%d", mIdx)
				}
				res[canonKey] = val
			} else {
				res[labelValue(lbls, labelKey)] += val
			}
		}
		return res
	}

	if p.agg == "sum" || p.agg == "avg" {
		mA := evalMetric(p.metric)
		var mB map[string]float64
		if p.metricB != "" {
			mB = evalMetric(p.metricB)
		}
		sum, cnt := 0.0, 0
		for _, v := range mA {
			sum += v
			cnt++
		}
		for _, v := range mB {
			sum += v
			cnt++
		}
		if cnt == 0 {
			return map[string]float64{}, nil
		}
		if p.agg == "avg" {
			return map[string]float64{"__avg__": sum / float64(cnt)}, nil
		}
		return map[string]float64{"__sum__": sum}, nil
	}

	return evalMetric(p.metric), nil
}

func ensureSortedPoints(pts []*tstorage.DataPoint) {
	for i := 1; i < len(pts); i++ {
		if pts[i].Timestamp < pts[i-1].Timestamp {
			sort.Slice(pts, func(a, b int) bool { return pts[a].Timestamp < pts[b].Timestamp })
			return
		}
	}
}

func (e *EmbeddedTSDB) QueryRange(expr string, start, end time.Time, stepSec int) ([]domain.TimePoint, error) {
	if e == nil {
		return []domain.TimePoint{}, nil
	}
	if stepSec <= 0 {
		stepSec = 60
	}
	sTs := start.Unix()
	eTs := end.Unix()
	if eTs < sTs {
		return []domain.TimePoint{}, nil
	}
	nSteps := int((eTs-sTs)/int64(stepSec)) + 1

	p := parsePromExpr(expr)
	sUnix := sTs - p.winSec - int64(stepSec)
	eUnix := eTs + 1

	// Pre-allocated flat accumulator arrays eliminate per-step map hashing and slice allocations: O(T + N).
	bucketSums := make([]float64, nSteps)
	bucketCnts := make([]int, nSteps)
	var missLabels [][]tstorage.Label
	matched := 0

	e.mu.RLock()
	for _, hs := range e.series[p.metric] {
		if !matchFilterLabels(hs.labels, p.filters) {
			continue
		}
		matched++
		pts := hs.pts
		if len(pts) > 0 && (pts[0].ts <= sUnix || (pts[0].ts <= sTs+int64(stepSec) && eTs-sTs <= hotWindowSec)) {
			left, right := 0, 0
			nPts := len(pts)
			for idx := 0; idx < nSteps; idx++ {
				t := sTs + int64(idx)*int64(stepSec)
				for right < nPts && pts[right].ts <= t {
					right++
				}
				var val float64
				var ok bool
				if p.isRate {
					winFloor := t - p.winSec - int64(stepSec)
					for left < right && pts[left].ts < winFloor {
						left++
					}
					val, ok = computeCounterRateHot(pts[left:right], t, p.winSec)
					val *= p.mult
				} else if right > 0 {
					val = pts[right-1].val * p.mult
					ok = true
				}
				if ok {
					bucketSums[idx] += val
					bucketCnts[idx]++
				}
			}
			continue
		}
		missLabels = append(missLabels, hs.labels)
	}
	e.mu.RUnlock()

	if matched == 0 {
		return []domain.TimePoint{}, nil
	}

	for _, lbls := range missLabels {
		pts, err := e.storage.Select(p.metric, lbls, sUnix, eUnix)
		if err != nil || len(pts) == 0 {
			continue
		}
		ensureSortedPoints(pts)
		left, right := 0, 0
		nPts := len(pts)

		for idx := 0; idx < nSteps; idx++ {
			t := sTs + int64(idx)*int64(stepSec)
			for right < nPts && pts[right].Timestamp <= t {
				right++
			}
			var val float64
			var ok bool
			if p.isRate {
				winFloor := t - p.winSec - int64(stepSec)
				for left < right && pts[left].Timestamp < winFloor {
					left++
				}
				val, ok = computeCounterRate(pts[left:right], t, p.winSec)
				val *= p.mult
			} else if right > 0 {
				val = pts[right-1].Value * p.mult
				ok = true
			}
			if ok {
				bucketSums[idx] += val
				bucketCnts[idx]++
			}
		}
	}

	out := make([]domain.TimePoint, 0, nSteps)
	for idx := 0; idx < nSteps; idx++ {
		cnt := bucketCnts[idx]
		if cnt == 0 {
			continue
		}
		val := bucketSums[idx]
		if p.agg == "avg" {
			val /= float64(cnt)
		}
		out = append(out, domain.TimePoint{Ts: sTs + int64(idx)*int64(stepSec), Value: val})
	}
	return out, nil
}
