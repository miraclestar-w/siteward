package domain

import "time"

// NotificationDelivery records one outbound alert webhook delivery (and any retries) for auditability.
type NotificationDelivery struct {
	ID            string    `json:"id"`
	Channel       string    `json:"channel"`
	WebhookTarget string    `json:"webhook_target"`
	Title         string    `json:"title"`
	Markdown      string    `json:"markdown"`
	Severity      string    `json:"severity"`
	Status        string    `json:"status"` // sent | failed
	HTTPStatus    int       `json:"http_status"`
	ErrorMessage  string    `json:"error_message"`
	AttemptCount  int       `json:"attempt_count"`
	TriggeredBy   string    `json:"triggered_by"`
	CreatedAt     time.Time `json:"created_at"`
	LastAttemptAt time.Time `json:"last_attempt_at"`
}

// BackupRun records one manual or scheduled configuration/governance backup execution.
type BackupRun struct {
	ID           string    `json:"id"`
	Mode         string    `json:"mode"` // manual_zip | manual_json | scheduled_local
	Encrypted    bool      `json:"encrypted"`
	SizeBytes    int64     `json:"size_bytes"`
	FilePath     string    `json:"file_path,omitempty"`
	Actor        string    `json:"actor"`
	Status       string    `json:"status"` // success | failed
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// BackupHealthSummary surfaces backup freshness for executive and operator oversight.
type BackupHealthSummary struct {
	LastBackupAt            *time.Time `json:"last_backup_at,omitempty"`
	LastBackupBy            string     `json:"last_backup_by,omitempty"`
	LastBackupSizeBytes     int64      `json:"last_backup_size_bytes,omitempty"`
	LastBackupEncrypted     bool       `json:"last_backup_encrypted"`
	LastBackupMode          string     `json:"last_backup_mode,omitempty"`
	DaysSinceBackup         int        `json:"days_since_backup"`
	Status                  string     `json:"status"` // healthy | warning | overdue | never
	AutoBackupEnabled       bool       `json:"auto_backup_enabled"`
	AutoBackupIntervalHours int        `json:"auto_backup_interval_hours,omitempty"`
}

// SSOProviderConfig stores an enterprise OIDC / WeCom / Feishu OAuth2 SSO integration.
type SSOProviderConfig struct {
	Provider      string    `json:"provider"`
	Label         string    `json:"label"`
	Enabled       bool      `json:"enabled"`
	IssuerURL     string    `json:"issuer_url"`
	AuthorizeURL  string    `json:"authorize_url"`
	TokenURL      string    `json:"token_url"`
	UserInfoURL   string    `json:"userinfo_url"`
	ClientID      string    `json:"client_id"`
	ClientSecret  string    `json:"client_secret,omitempty"`
	RedirectURI   string    `json:"redirect_uri"`
	Scopes        string    `json:"scopes"`
	DefaultRole   string    `json:"default_role"`
	AutoProvision bool      `json:"auto_provision"`
	UpdatedBy     string    `json:"updated_by,omitempty"`
	UpdatedAt     time.Time `json:"updated_at,omitempty"`
}

// SSOProviderPublic exposes only non-sensitive metadata for rendering login buttons.
type SSOProviderPublic struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
}
