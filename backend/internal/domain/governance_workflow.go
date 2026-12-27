package domain

import "errors"

var (
	ErrChecklistNotFound             = errors.New("checklist template not found")
	ErrChecklistNotDraft             = errors.New("only draft checklist templates can be approved")
	ErrInspectionTemplateUnavailable = errors.New("请选择已批准且未归档的验收模板")
)

type RectificationActionSummary struct {
	ID           string
	Code         string
	Title        string
	LocationID   string
	LocationName string
	OwnerName    string
	Status       string
	DueDate      string
}

type NotificationChannelResult struct {
	Channel    string `json:"channel"`
	Sent       bool   `json:"sent"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Target     string `json:"-"`
	Error      string `json:"error,omitempty"`
}

type NotificationDispatchReport struct {
	TotalSent int                         `json:"total_sent"`
	Results   []NotificationChannelResult `json:"results"`
}
