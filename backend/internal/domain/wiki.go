package domain

import "time"

type KnowledgeQA struct {
	ID               string    `json:"id"`
	Code             string    `json:"code"`
	Category         string    `json:"category"`
	Question         string    `json:"question"`
	AnswerMD         string    `json:"answer_md"`
	Tags             []string  `json:"tags"`
	DeviceModel      string    `json:"device_model"`
	Carrier          string    `json:"carrier"`
	SourceIncidentID *string   `json:"source_incident_id,omitempty"`
	WikiURL          string    `json:"wiki_url"`
	CreatedBy        string    `json:"created_by"`
	UpdatedBy        string    `json:"updated_by"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type WikiSyncConfig struct {
	Provider        string    `json:"provider"`
	BaseURL         string    `json:"base_url"`
	SpaceKey        string    `json:"space_key"`
	APIToken        string    `json:"api_token,omitempty"`
	AutoSyncOnClose bool      `json:"auto_sync_on_close"`
	Enabled         bool      `json:"enabled"`
	UpdatedBy       string    `json:"updated_by"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type WikiSyncPage struct {
	DocKey         string    `json:"doc_key"`
	Section        string    `json:"section"`
	Title          string    `json:"title"`
	ContentHash    string    `json:"content_hash"`
	CurrentVersion int       `json:"current_version"`
	ManualOverride bool      `json:"manual_override"`
	Markdown       string    `json:"markdown"`
	ExternalURL    string    `json:"external_url"`
	LastSyncedAt   time.Time `json:"last_synced_at"`
	SyncedBy       string    `json:"synced_by"`
}

type WikiPageVersion struct {
	ID            string    `json:"id"`
	DocKey        string    `json:"doc_key"`
	Version       int       `json:"version"`
	Section       string    `json:"section"`
	Title         string    `json:"title"`
	ContentHash   string    `json:"content_hash"`
	Markdown      string    `json:"markdown"`
	SyncedBy      string    `json:"synced_by"`
	ChangeSummary string    `json:"change_summary"`
	CreatedAt     time.Time `json:"created_at"`
}

type WikiSyncRun struct {
	ID           string    `json:"id"`
	Provider     string    `json:"provider"`
	TriggerMode  string    `json:"trigger_mode"`
	PagesTotal   int       `json:"pages_total"`
	PagesUpdated int       `json:"pages_updated"`
	PagesSkipped int       `json:"pages_skipped"`
	Status       string    `json:"status"`
	Summary      string    `json:"summary"`
	TriggeredBy  string    `json:"triggered_by"`
	CreatedAt    time.Time `json:"created_at"`
}

type WikiOverviewPayload struct {
	SharedAccess bool           `json:"shared_access"`
	Pages        []WikiSyncPage `json:"pages"`
	QAs          []KnowledgeQA  `json:"qas"`
	Runs         []WikiSyncRun  `json:"runs"`
}
