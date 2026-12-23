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

// BackupRun records one manual, scheduled, off-site S3, or restore-drill execution.
type BackupRun struct {
	ID           string    `json:"id"`
	Mode         string    `json:"mode"` // manual_zip | manual_json | scheduled_local | scheduled_s3 | restore_drill
	Encrypted    bool      `json:"encrypted"`
	SizeBytes    int64     `json:"size_bytes"`
	FilePath     string    `json:"file_path,omitempty"`
	Actor        string    `json:"actor"`
	Status       string    `json:"status"` // success | failed
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// BackupHealthSummary surfaces backup freshness, off-site S3 readiness, and latest restore drill status.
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
	OffsiteS3Enabled        bool       `json:"offsite_s3_enabled"`
	LastDrillAt             *time.Time `json:"last_drill_at,omitempty"`
	LastDrillStatus         string     `json:"last_drill_status,omitempty"`
}

// BackupVerifyResult reports the non-destructive restore drill validation summary.
type BackupVerifyResult struct {
	Verified      bool           `json:"verified"`
	Source        string         `json:"source"`
	Encrypted     bool           `json:"encrypted"`
	SchemaVersion string         `json:"schema_version"`
	ExportedAt    string         `json:"exported_at"`
	ExportedBy    string         `json:"exported_by"`
	SHA256        string         `json:"sha256"`
	TableCounts   map[string]int `json:"table_counts"`
	TotalRecords  int            `json:"total_records"`
	SizeBytes     int64          `json:"size_bytes"`
	VerifiedAt    string         `json:"verified_at"`
}

// SSOProviderConfig stores an enterprise OIDC / WeCom / Feishu OAuth2 SSO integration.
type SSOProviderConfig struct {
	Provider        string            `json:"provider"`
	Label           string            `json:"label"`
	Enabled         bool              `json:"enabled"`
	IssuerURL       string            `json:"issuer_url"`
	AuthorizeURL    string            `json:"authorize_url"`
	TokenURL        string            `json:"token_url"`
	UserInfoURL     string            `json:"userinfo_url"`
	ClientID        string            `json:"client_id"`
	ClientSecret    string            `json:"client_secret,omitempty"`
	RedirectURI     string            `json:"redirect_uri"`
	Scopes          string            `json:"scopes"`
	DefaultRole     string            `json:"default_role"`
	AutoProvision   bool              `json:"auto_provision"`
	RoleClaim       string            `json:"role_claim"`
	RoleMapping     map[string]string `json:"role_mapping"`
	SyncRoleOnLogin bool              `json:"sync_role_on_login"`
	UpdatedBy       string            `json:"updated_by,omitempty"`
	UpdatedAt       time.Time         `json:"updated_at,omitempty"`
}

// SSOProviderPublic exposes only non-sensitive metadata for rendering login buttons.
type SSOProviderPublic struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
}

// APIToken represents a revocable, role- and site-scoped machine/integration API key.
// The raw secret is never stored; only token_hash (SHA-256) is persisted in PostgreSQL.
type APIToken struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	Role        string     `json:"role"`
	SiteScopes  []string   `json:"site_scopes"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

// APITokenCreateResult returns the newly minted token metadata alongside the one-time plain secret.
type APITokenCreateResult struct {
	Token      APIToken `json:"token"`
	PlainToken string   `json:"plain_token"`
}
