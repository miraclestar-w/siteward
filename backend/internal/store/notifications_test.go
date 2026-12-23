package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"dcim/internal/domain"
)

func TestBuildMultiChannelPayloads(t *testing.T) {
	wecomRaw := BuildWeComMarkdownPayload("L2 督办", "- RECT-01 超期 10 天", []string{"13800138000"})
	var wecom map[string]any
	if err := json.Unmarshal(wecomRaw, &wecom); err != nil {
		t.Fatalf("invalid wecom json: %v", err)
	}
	if wecom["msgtype"] != "markdown" {
		t.Fatalf("expected wecom msgtype=markdown, got %v", wecom["msgtype"])
	}
	md := wecom["markdown"].(map[string]any)["content"].(string)
	if !strings.Contains(md, "### L2 督办") || !strings.Contains(md, "13800138000") {
		t.Fatalf("unexpected wecom markdown content: %s", md)
	}

	feishuRaw := BuildFeishuInteractivePayload("SiteWard 整改升级", "- RECT-01", "critical")
	var feishu map[string]any
	if err := json.Unmarshal(feishuRaw, &feishu); err != nil {
		t.Fatalf("invalid feishu json: %v", err)
	}
	if feishu["msg_type"] != "interactive" {
		t.Fatalf("expected feishu msg_type=interactive, got %v", feishu["msg_type"])
	}
	card := feishu["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if header["template"] != "red" {
		t.Fatalf("expected critical feishu card header template=red, got %v", header["template"])
	}

	feishuWarnRaw := BuildFeishuInteractivePayload("SiteWard L1 催办", "- RECT-02", "warning")
	if !strings.Contains(string(feishuWarnRaw), `"template":"orange"`) {
		t.Fatalf("expected warning feishu card header template=orange, got %s", string(feishuWarnRaw))
	}
}

func TestDispatchAlertNotificationMultiChannel(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_WEBHOOKS", "true")

	var mu sync.Mutex
	received := map[string]string{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		received[r.URL.Path] = string(body)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := &domain.AlertRulesConfig{
		DingTalkWebhook: srv.URL + "/dingtalk",
		DingTalkEnabled: true,
		WeComWebhook:    srv.URL + "/wecom",
		WeComEnabled:    true,
		FeishuWebhook:   srv.URL + "/feishu",
		FeishuEnabled:   true,
	}

	rep, err := DispatchAlertNotificationWithConfig(
		context.Background(),
		cfg,
		[]string{"13900001111"},
		"SiteWard 整改分级督办",
		"- [L2] RECT-2026-099 逾期 12 天",
		"critical",
		"all",
	)
	if err != nil {
		t.Fatalf("expected multi-channel dispatch success, got err: %v", err)
	}
	if rep.TotalSent != 3 || len(rep.Results) != 3 {
		t.Fatalf("expected 3 sent channels, got total=%d results=%+v", rep.TotalSent, rep.Results)
	}
	for _, path := range []string{"/dingtalk", "/wecom", "/feishu"} {
		if _, ok := received[path]; !ok {
			t.Fatalf("missing webhook delivery for %s", path)
		}
	}
	if !strings.Contains(received["/feishu"], `"msg_type":"interactive"`) {
		t.Fatalf("unexpected feishu payload: %s", received["/feishu"])
	}
	if !strings.Contains(received["/wecom"], `"msgtype":"markdown"`) {
		t.Fatalf("unexpected wecom payload: %s", received["/wecom"])
	}

	// Single-channel filter test
	repOne, err := DispatchAlertNotificationWithConfig(context.Background(), cfg, nil, "Ping", "Body", "warning", "feishu")
	if err != nil || repOne.TotalSent != 1 || repOne.Results[0].Channel != "feishu" {
		t.Fatalf("single channel filter failed: rep=%+v err=%v", repOne, err)
	}

	// No enabled channel returns ErrNoNotificationChannelEnabled
	_, err = DispatchAlertNotificationWithConfig(context.Background(), &domain.AlertRulesConfig{}, nil, "Ping", "Body", "warning", "")
	if !errors.Is(err, ErrNoNotificationChannelEnabled) {
		t.Fatalf("expected ErrNoNotificationChannelEnabled, got %v", err)
	}
}
