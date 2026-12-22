package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
)

type VMClient struct {
	baseURL string
	http    *http.Client
	tsdb    *EmbeddedTSDB
}

// NewVMClient connects to an external VictoriaMetrics server when baseURL is non-empty.
func NewVMClient(baseURL string) *VMClient {
	if baseURL == "" {
		return nil
	}
	return &VMClient{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 8 * time.Second},
	}
}

// NewMetricsClient returns external VictoriaMetrics if vmURL is set, otherwise opens built-in embedded tstorage TSDB.
func NewMetricsClient(vmURL, tsdbDataDir string) (*VMClient, error) {
	return NewMetricsClientWithConfig(vmURL, tsdbDataDir, 0)
}

func NewMetricsClientWithConfig(vmURL, tsdbDataDir string, retentionDays int) (*VMClient, error) {
	if strings.TrimSpace(vmURL) != "" {
		return NewVMClient(vmURL), nil
	}
	var db *EmbeddedTSDB
	var err error
	if retentionDays > 0 {
		db, err = NewEmbeddedTSDBWithRetention(tsdbDataDir, retentionDays)
	} else {
		db, err = NewEmbeddedTSDB(tsdbDataDir)
	}
	if err != nil {
		return nil, err
	}
	return &VMClient{tsdb: db}, nil
}

func (v *VMClient) IsEmbedded() bool { return v != nil && v.tsdb != nil }

func (v *VMClient) RetentionDays() int {
	if v == nil || v.tsdb == nil {
		return 0
	}
	return v.tsdb.RetentionDays()
}

func (v *VMClient) SeriesCount() int {
	if v == nil || v.tsdb == nil {
		return 0
	}
	return v.tsdb.SeriesCount()
}

func (v *VMClient) DiskUsageBytes() int64 {
	if v == nil || v.tsdb == nil {
		return 0
	}
	return v.tsdb.DiskUsageBytes()
}

func (v *VMClient) Close() error {
	if v != nil && v.tsdb != nil {
		return v.tsdb.Close()
	}
	return nil
}

func (v *VMClient) Enabled() bool { return v != nil && (v.baseURL != "" || v.tsdb != nil) }

func (v *VMClient) Ping(ctx context.Context) error {
	if !v.Enabled() {
		return nil
	}
	if v.tsdb != nil {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.baseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("vm health status %d", resp.StatusCode)
	}
	return nil
}

// ImportPrometheus pushes Prometheus exposition lines into embedded TSDB or remote VictoriaMetrics.
func (v *VMClient) ImportPrometheus(ctx context.Context, lines string) error {
	if !v.Enabled() {
		return nil
	}
	if v.tsdb != nil {
		return v.tsdb.ImportPrometheusLines(lines)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.baseURL+"/api/v1/import/prometheus", bytes.NewBufferString(lines))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := v.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("vm import status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

type vmRangeResp struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Values [][]any           `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

type vmInstantResp struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (v *VMClient) QueryRange(ctx context.Context, promQL string, start, end time.Time, stepSec int) ([]domain.TimePoint, error) {
	if !v.Enabled() {
		return []domain.TimePoint{}, nil
	}
	if v.tsdb != nil {
		return v.tsdb.QueryRange(promQL, start, end, stepSec)
	}
	u := fmt.Sprintf("%s/api/v1/query_range?query=%s&start=%d&end=%d&step=%ds",
		v.baseURL, url.QueryEscape(promQL), start.Unix(), end.Unix(), stepSec)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var parsed vmRangeResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Data.Result) == 0 {
		return []domain.TimePoint{}, nil
	}
	pts := make([]domain.TimePoint, 0, len(parsed.Data.Result[0].Values))
	for _, pair := range parsed.Data.Result[0].Values {
		if len(pair) < 2 {
			continue
		}
		tsF, _ := pair[0].(float64)
		valStr, _ := pair[1].(string)
		val, _ := strconv.ParseFloat(valStr, 64)
		pts = append(pts, domain.TimePoint{Ts: int64(tsF), Value: val})
	}
	return pts, nil
}

func (v *VMClient) QueryInstantMap(ctx context.Context, promQL, labelKey string) (map[string]float64, error) {
	if !v.Enabled() {
		return map[string]float64{}, nil
	}
	if v.tsdb != nil {
		return v.tsdb.QueryInstantMap(promQL, labelKey)
	}
	u := fmt.Sprintf("%s/api/v1/query?query=%s", v.baseURL, url.QueryEscape(promQL))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var parsed vmInstantResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(parsed.Data.Result))
	for _, r := range parsed.Data.Result {
		if len(r.Value) < 2 {
			continue
		}
		key := r.Metric[labelKey]
		valStr, _ := r.Value[1].(string)
		val, _ := strconv.ParseFloat(valStr, 64)
		out[key] = val
	}
	return out, nil
}

func (v *VMClient) QueryScalar(ctx context.Context, promQL string) (float64, bool) {
	m, err := v.QueryInstantMap(ctx, promQL, "__name__")
	if err != nil || len(m) == 0 {
		return 0, false
	}
	for _, val := range m {
		return val, true
	}
	return 0, false
}
