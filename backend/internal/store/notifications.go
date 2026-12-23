package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dcim/internal/domain"
)

// MaskWebhookURL redacts sensitive query tokens or webhook path keys before persisting to audit logs.
func MaskWebhookURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "***"
	}
	path := u.Path
	if len(path) > 24 {
		path = path[:18] + "...***"
	}
	if u.RawQuery != "" {
		return u.Scheme + "://" + u.Host + path + "?***"
	}
	return u.Scheme + "://" + u.Host + path
}

// ErrNoNotificationChannelEnabled is returned when no webhook channel (DingTalk/WeCom/Feishu) is enabled.
var ErrNoNotificationChannelEnabled = errors.New("未启用任何通知通道（钉钉/企业微信/飞书）或 Webhook 地址为空")

// NotificationChannelResult describes delivery status for one webhook channel.
type NotificationChannelResult struct {
	Channel    string `json:"channel"`
	Sent       bool   `json:"sent"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Target     string `json:"-"`
	Error      string `json:"error,omitempty"`
}

// NotificationDispatchReport summarizes a multi-channel notification dispatch attempt.
type NotificationDispatchReport struct {
	TotalSent int                         `json:"total_sent"`
	Results   []NotificationChannelResult `json:"results"`
}

func cleanAtPhones(atPhones []string) []string {
	var clean []string
	for _, p := range atPhones {
		p = strings.TrimSpace(p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	return clean
}

// BuildDingTalkMarkdownPayload builds a DingTalk custom robot Markdown payload with optional @mobiles.
func BuildDingTalkMarkdownPayload(title, body string, atPhones []string) []byte {
	clean := cleanAtPhones(atPhones)
	atLine := ""
	if len(clean) > 0 {
		atLine = "\n\n@" + strings.Join(clean, " @")
	}
	b, _ := json.Marshal(map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": title,
			"text":  "### " + title + "\n\n" + body + atLine,
		},
		"at": map[string]any{
			"atMobiles": clean,
			"isAtAll":   false,
		},
	})
	return b
}

// BuildWeComMarkdownPayload builds an Enterprise WeChat (WeCom / 企业微信) group robot Markdown payload.
func BuildWeComMarkdownPayload(title, body string, atPhones []string) []byte {
	clean := cleanAtPhones(atPhones)
	footer := ""
	if len(clean) > 0 {
		footer = "\n\n> 通知责任手机号：" + strings.Join(clean, "、")
	}
	content := "### " + title + "\n" + body + footer
	b, _ := json.Marshal(map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": content,
		},
	})
	return b
}

// BuildFeishuInteractivePayload builds a Feishu (飞书) custom robot interactive card payload with severity header color.
func BuildFeishuInteractivePayload(title, body, severity string) []byte {
	template := "blue"
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "l2", "high":
		template = "red"
	case "warning", "l1", "medium":
		template = "orange"
	case "ok", "resolved":
		template = "green"
	}
	b, _ := json.Marshal(map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"config": map[string]any{
				"wide_screen_mode": true,
			},
			"header": map[string]any{
				"template": template,
				"title": map[string]string{
					"tag":     "plain_text",
					"content": title,
				},
			},
			"elements": []map[string]any{
				{
					"tag":     "markdown",
					"content": body,
				},
			},
		},
	})
	return b
}

func postJSONWebhook(ctx context.Context, webhookURL string, payload []byte) (int, error) {
	if err := ValidateOutboundURL(webhookURL); err != nil {
		return 0, fmt.Errorf("webhook 地址不合法或被安全策略拦截: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := OutboundHTTPClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer DrainAndClose(resp)
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("webhook HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// DispatchAlertNotificationWithConfig sends a Markdown alert/escalation message across enabled
// DingTalk, WeCom, and Feishu channels (or a single named channel when filterChannel != "" / "all").
func DispatchAlertNotificationWithConfig(
	ctx context.Context,
	cfg *domain.AlertRulesConfig,
	phones []string,
	title, body, severity, filterChannel string,
) (*NotificationDispatchReport, error) {
	if cfg == nil {
		return nil, ErrNoNotificationChannelEnabled
	}
	target := strings.ToLower(strings.TrimSpace(filterChannel))
	if target == "all" {
		target = ""
	}

	type chanTask struct {
		name    string
		enabled bool
		url     string
		payload []byte
	}
	tasks := []chanTask{
		{
			name:    "dingtalk",
			enabled: cfg.DingTalkEnabled && strings.TrimSpace(cfg.DingTalkWebhook) != "",
			url:     strings.TrimSpace(cfg.DingTalkWebhook),
			payload: BuildDingTalkMarkdownPayload(title, body, phones),
		},
		{
			name:    "wecom",
			enabled: cfg.WeComEnabled && strings.TrimSpace(cfg.WeComWebhook) != "",
			url:     strings.TrimSpace(cfg.WeComWebhook),
			payload: BuildWeComMarkdownPayload(title, body, phones),
		},
		{
			name:    "feishu",
			enabled: cfg.FeishuEnabled && strings.TrimSpace(cfg.FeishuWebhook) != "",
			url:     strings.TrimSpace(cfg.FeishuWebhook),
			payload: BuildFeishuInteractivePayload(title, body, severity),
		},
	}

	rep := &NotificationDispatchReport{}
	var errs []string
	attempted := 0
	for _, t := range tasks {
		if target != "" && t.name != target {
			continue
		}
		if !t.enabled {
			if target == t.name {
				return rep, fmt.Errorf("通道 %s 未启用或 Webhook 为空", t.name)
			}
			continue
		}
		attempted++
		if statusCode, err := postJSONWebhook(ctx, t.url, t.payload); err != nil {
			rep.Results = append(rep.Results, NotificationChannelResult{
				Channel:    t.name,
				Sent:       false,
				HTTPStatus: statusCode,
				Target:     MaskWebhookURL(t.url),
				Error:      err.Error(),
			})
			errs = append(errs, fmt.Sprintf("%s: %v", t.name, err))
		} else {
			rep.TotalSent++
			rep.Results = append(rep.Results, NotificationChannelResult{
				Channel:    t.name,
				Sent:       true,
				HTTPStatus: statusCode,
				Target:     MaskWebhookURL(t.url),
			})
		}
	}

	if attempted == 0 {
		return rep, ErrNoNotificationChannelEnabled
	}
	if len(errs) > 0 {
		return rep, errors.New(strings.Join(errs, "; "))
	}
	return rep, nil
}

// DispatchAlertNotification loads global AlertRulesConfig and active user phones from PG and dispatches across enabled channels.
func (s *PGStore) DispatchAlertNotification(ctx context.Context, title, body, severity, filterChannel string) (*NotificationDispatchReport, error) {
	return s.DispatchAlertNotificationByActor(ctx, title, body, severity, filterChannel, "system")
}

// DispatchAlertNotificationByActor dispatches alert notifications and records every channel delivery into notification_deliveries.
func (s *PGStore) DispatchAlertNotificationByActor(ctx context.Context, title, body, severity, filterChannel, actor string) (*NotificationDispatchReport, error) {
	cfg, err := s.GetAlertRulesConfig(ctx)
	if err != nil {
		return nil, err
	}
	phones := s.listActiveNotifyPhones(ctx)
	rep, dispatchErr := DispatchAlertNotificationWithConfig(ctx, cfg, phones, title, body, severity, filterChannel)
	if actor == "" {
		actor = "system"
	}
	if sev := strings.TrimSpace(severity); sev == "" {
		severity = "warning"
	}
	if rep != nil && s.Pool != nil {
		for _, res := range rep.Results {
			status := "failed"
			if res.Sent {
				status = "sent"
			}
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO notification_deliveries
					(channel, webhook_target, title, markdown, severity, status, http_status, error_message, attempt_count, triggered_by, last_attempt_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,1,$9,now())`,
				res.Channel, res.Target, title, body, severity, status, res.HTTPStatus, res.Error, actor)
		}
	}
	return rep, dispatchErr
}

func (s *PGStore) listActiveNotifyPhones(ctx context.Context) []string {
	if s.Pool == nil {
		return nil
	}
	rows, _ := s.Pool.Query(ctx, `SELECT notify_phone FROM users WHERE is_active = true AND notify_phone <> ''`)
	var phones []string
	if rows != nil {
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil {
				phones = append(phones, p)
			}
		}
		rows.Close()
	}
	return phones
}

// ListNotificationDeliveries returns the most recent webhook delivery audit records.
func (s *PGStore) ListNotificationDeliveries(ctx context.Context, limit int) ([]domain.NotificationDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, channel, webhook_target, title, markdown, severity, status,
		       http_status, error_message, attempt_count, triggered_by, created_at, last_attempt_at
		FROM notification_deliveries
		ORDER BY last_attempt_at DESC, created_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.NotificationDelivery, 0)
	for rows.Next() {
		var d domain.NotificationDelivery
		if err := rows.Scan(&d.ID, &d.Channel, &d.WebhookTarget, &d.Title, &d.Markdown, &d.Severity,
			&d.Status, &d.HTTPStatus, &d.ErrorMessage, &d.AttemptCount, &d.TriggeredBy, &d.CreatedAt, &d.LastAttemptAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RetryNotificationDelivery re-dispatches a recorded delivery to its channel using current AlertRulesConfig and updates its audit row.
func (s *PGStore) RetryNotificationDelivery(ctx context.Context, id, actor string) (*domain.NotificationDelivery, error) {
	var d domain.NotificationDelivery
	err := s.Pool.QueryRow(ctx, `
		SELECT id::text, channel, webhook_target, title, markdown, severity, status,
		       http_status, error_message, attempt_count, triggered_by, created_at, last_attempt_at
		FROM notification_deliveries
		WHERE id = $1`, id).Scan(
		&d.ID, &d.Channel, &d.WebhookTarget, &d.Title, &d.Markdown, &d.Severity,
		&d.Status, &d.HTTPStatus, &d.ErrorMessage, &d.AttemptCount, &d.TriggeredBy, &d.CreatedAt, &d.LastAttemptAt,
	)
	if err != nil {
		return nil, err
	}
	cfg, err := s.GetAlertRulesConfig(ctx)
	if err != nil {
		return nil, err
	}
	phones := s.listActiveNotifyPhones(ctx)
	rep, dispatchErr := DispatchAlertNotificationWithConfig(ctx, cfg, phones, d.Title, d.Markdown, d.Severity, d.Channel)

	d.AttemptCount++
	d.LastAttemptAt = time.Now()
	if actor != "" {
		d.TriggeredBy = actor
	}
	if rep != nil && len(rep.Results) > 0 {
		res := rep.Results[0]
		d.HTTPStatus = res.HTTPStatus
		if res.Target != "" {
			d.WebhookTarget = res.Target
		}
		if res.Sent {
			d.Status = "sent"
			d.ErrorMessage = ""
		} else {
			d.Status = "failed"
			d.ErrorMessage = res.Error
		}
	} else if dispatchErr != nil {
		d.Status = "failed"
		d.HTTPStatus = 0
		d.ErrorMessage = dispatchErr.Error()
	}

	_, _ = s.Pool.Exec(ctx, `
		UPDATE notification_deliveries
		SET webhook_target = $2, status = $3, http_status = $4, error_message = $5,
		    attempt_count = $6, triggered_by = $7, last_attempt_at = now()
		WHERE id = $1`,
		d.ID, d.WebhookTarget, d.Status, d.HTTPStatus, d.ErrorMessage, d.AttemptCount, d.TriggeredBy)

	return &d, dispatchErr
}

// SendDingTalkTest preserves backward compatibility while dispatching across enabled channels.
func (s *PGStore) SendDingTalkTest(ctx context.Context, title, body string) error {
	_, err := s.DispatchAlertNotification(ctx, title, body, "warning", "")
	return err
}
