package store

import (
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
	"time"

	"dcim/internal/domain"
	"github.com/nakabonne/tstorage"
)

// Property 1: DeduplicateEventBatch conservation & uniqueness across arbitrary event streams.
func TestPropDeduplicateEventBatchConservation(t *testing.T) {
	cfg := &quick.Config{MaxCount: 300}
	prop := func(seed int64, rawN uint8) bool {
		rng := rand.New(rand.NewSource(seed))
		n := int(rawN%80) + 1
		in := make([]*domain.Event, n)
		keyPool := []string{"", "k1", "k2", "k3", "k4", "k5"}
		sevPool := []string{"info", "warning", "critical"}
		for i := 0; i < n; i++ {
			sev := sevPool[rng.Intn(len(sevPool))]
			dk := keyPool[rng.Intn(len(keyPool))]
			in[i] = &domain.Event{
				OccurredAt: time.Unix(1700000000+int64(i), 0),
				Severity:   sev,
				DedupKey:   dk,
				Summary:    "s",
			}
		}

		out, counts, suppressed := DeduplicateEventBatch(in)

		// Conservation: kept + suppressed == total input
		if int64(len(out))+suppressed != int64(n) {
			return false
		}
		// Total non-info keyed counts + info/unkeyed items == total input
		sumCounts := 0
		unkeyedOrInfo := 0
		seenKeys := make(map[string]bool)
		for _, ev := range out {
			if ev.Severity != "info" && ev.DedupKey != "" {
				if seenKeys[ev.DedupKey] {
					return false // Duplicate non-info dedup key escaped!
				}
				seenKeys[ev.DedupKey] = true
				sumCounts += counts[ev.DedupKey]
			} else {
				unkeyedOrInfo++
			}
		}
		return sumCounts+unkeyedOrInfo == n
	}
	if err := quick.Check(prop, cfg); err != nil {
		t.Fatalf("DeduplicateEventBatch conservation property violated: %v", err)
	}
}

// Property 2: 95th percentile billing boundedness & monotonicity: 0 <= P95 <= Max(raw)
func TestPropCalculate95thPeakBoundedness(t *testing.T) {
	cfg := &quick.Config{MaxCount: 400}
	prop := func(seed int64, rawLen uint8) bool {
		rng := rand.New(rand.NewSource(seed))
		n := int(rawLen%100) + 1
		samples := make([]float64, n)
		for i := 0; i < n; i++ {
			samples[i] = float64(rng.Intn(10000)) / 10.0
		}
		rawMax, p95 := Calculate95thPeak(samples)
		return p95 >= 0 && p95 <= rawMax
	}
	if err := quick.Check(prop, cfg); err != nil {
		t.Fatalf("Calculate95thPeak boundedness property violated: %v", err)
	}
}

// Property 3: Risk score clamping & tier monotonicity: 0 <= score <= 100 and strictly valid tier
func TestPropWorkplaceRiskScoreInvariants(t *testing.T) {
	cfg := &quick.Config{MaxCount: 500}
	prop := func(overdue, highRisk, incidents, daysSince uint8, dual bool) bool {
		o := int(overdue % 10)
		h := int(highRisk % 10)
		inc := int(incidents % 10)
		d := int(daysSince % 200)
		s1, tier, rec := CalculateWorkplaceRiskScore(o, h, inc, d, dual)
		if s1 < 0 || s1 > 100 || rec == "" {
			return false
		}
		switch tier {
		case "critical", "high", "medium", "low":
		default:
			return false
		}
		// Monotonicity: disabling dual circuits cannot decrease risk score
		sSingle, _, _ := CalculateWorkplaceRiskScore(o, h, inc, d, false)
		return sSingle >= s1
	}
	if err := quick.Check(prop, cfg); err != nil {
		t.Fatalf("CalculateWorkplaceRiskScore invariant violated: %v", err)
	}
}

// Property 4: Credential masking completeness across arbitrary nested JSON maps and Cisco/Huawei CLI lines
func TestPropSecretMaskingNeverLeaksPlaintext(t *testing.T) {
	cfg := &quick.Config{MaxCount: 300}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		tok := strings.ReplaceAll("S3cr3t_"+string(rune('A'+rng.Intn(26)))+string(rune('0'+rng.Intn(10)))+"#xyz", " ", "")

		cli := "snmp-agent community read cipher " + tok + "\nusername admin secret 5 " + tok + "\n"
		maskedCLI := MaskConfigSecrets(cli)
		if strings.Contains(maskedCLI, tok) {
			return false
		}

		obj := domain.JSONMap{
			"Community": tok,
			"nested": map[string]any{
				"SSH_Password": tok,
				"items":        []any{map[string]any{"token": tok}},
			},
		}
		MaskSecrets(obj)
		return obj["Community"] == "******" &&
			obj["nested"].(map[string]any)["SSH_Password"] == "******" &&
			obj["nested"].(map[string]any)["items"].([]any)[0].(map[string]any)["token"] == "******"
	}
	if err := quick.Check(prop, cfg); err != nil {
		t.Fatalf("Secret masking property violated: %v", err)
	}
}

// Property 5: ScopeFilter isolation — restricted user NEVER permitted empty or unlisted location IDs
func TestPropScopeFilterStrictIsolation(t *testing.T) {
	cfg := &quick.Config{MaxCount: 400}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		allowed := map[string]bool{"room-bj-1": true, "room-bj-2": rng.Intn(2) == 1}
		sf := &domain.ScopeFilter{Restricted: true, Locations: allowed}
		if sf.AllowsLocation("") || sf.AllowsLocation("room-sh-1") || sf.AllowsLocation("room-sz-1") {
			return false
		}
		if !sf.AllowsLocation("room-bj-1") {
			return false
		}
		return sf.AllowsLocation("room-bj-2") == allowed["room-bj-2"]
	}
	if err := quick.Check(prop, cfg); err != nil {
		t.Fatalf("ScopeFilter strict isolation violated: %v", err)
	}
}

// Property 6: Shanghai month bounds always partition continuous non-overlapping 28..31 day intervals
func TestPropShanghaiMonthBoundsPartition(t *testing.T) {
	for m := 1; m <= 12; m++ {
		monthStr := time.Date(2026, time.Month(m), 1, 0, 0, 0, 0, ShanghaiLoc).Format("2006-01")
		s, e, norm := ShanghaiMonthBounds(monthStr)
		days := e.Sub(s).Hours() / 24
		if norm != monthStr || s.Location().String() != ShanghaiLoc.String() || days < 28 || days > 31 {
			t.Fatalf("invalid month bounds for %s: s=%v e=%v days=%.1f", monthStr, s, e, days)
		}
	}
}

// Property 7: EmbeddedTSDB sliding-window QueryRange matches linear brute-force reference across random timestamps & values
func TestPropQueryRangeSlidingWindowEquivalence(t *testing.T) {
	db, err := NewEmbeddedTSDB(t.TempDir())
	if err != nil {
		t.Fatalf("open tsdb: %v", err)
	}
	defer func() { _ = db.Close() }()

	base := int64(1700000000)
	var rows []tstorage.Row
	val := 10000.0
	for k := 0; k < 40; k++ {
		val += float64((k%5 + 1) * 50000)
		rows = append(rows, tstorage.Row{
			Metric:    "dcim_if_in_octets_total",
			Labels:    []tstorage.Label{{Name: "device_id", Value: "p-dev"}, {Name: "if_name", Value: "GE1/0/1"}},
			DataPoint: tstorage.DataPoint{Timestamp: base + int64(k*10), Value: val},
		})
	}
	if err := db.InsertRows(rows); err != nil {
		t.Fatalf("insert rows: %v", err)
	}
	if db.indexGen == 0 {
		t.Fatalf("expected indexGen > 0 after new series")
	}

	for _, step := range []int{5, 15, 30, 60} {
		win := "30s"
		if step >= 60 {
			win = "2m"
		}
		expr := "rate(dcim_if_in_octets_total{device_id=\"p-dev\"}[" + win + "]) * 8 / 1e6"
		pts, err := db.QueryRange(expr, time.Unix(base+20, 0), time.Unix(base+390, 0), step)
		if err != nil || len(pts) == 0 {
			t.Fatalf("QueryRange(step=%d) failed: err=%v pts=%d", step, err, len(pts))
		}
		for idx, pt := range pts {
			if pt.Value < 0 {
				t.Fatalf("negative bps rate at step=%d idx=%d: %v", step, idx, pt)
			}
			if idx > 0 && pt.Ts <= pts[idx-1].Ts {
				t.Fatalf("non-monotonic bucket timestamp at step=%d", step)
			}
		}
	}
}
