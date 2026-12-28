package domain

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrChecklistNotFound             = errors.New("checklist template not found")
	ErrChecklistIncomplete           = errors.New("发布前请补齐通过条件")
	ErrChecklistNotDraft             = errors.New("only draft checklist templates can be approved")
	ErrInspectionTemplateUnavailable = errors.New("请选择已批准且未归档的验收模板")
)

// ValidateChecklistPublication keeps draft placeholders out of approved standards.
// Old templates without an explicit criteria requirement remain compatible.
func ValidateChecklistPublication(items []ChecklistItemSpec) error {
	if len(items) == 0 {
		return fmt.Errorf("%w（至少需要一条检查项）", ErrChecklistIncomplete)
	}
	for _, item := range items {
		if strings.Contains(item.PassCriteria, "【待填") || (item.RequireCriteria && strings.TrimSpace(item.PassCriteria) == "") {
			return fmt.Errorf("%w（%s）", ErrChecklistIncomplete, item.Key)
		}
	}
	return nil
}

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
