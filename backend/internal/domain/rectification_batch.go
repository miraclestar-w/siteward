package domain

type BatchRectificationItemResult struct {
	ID     string `json:"id"`
	Code   string `json:"code,omitempty"`
	OK     bool   `json:"ok"`
	Status string `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}

type BatchRectificationResponse struct {
	Action             string                         `json:"action"`
	Total              int                            `json:"total"`
	Succeeded          int                            `json:"succeeded"`
	Skipped            int                            `json:"skipped"`
	NotificationSent   bool                           `json:"notification_sent"`
	NotificationDetail string                         `json:"notification_detail"`
	Results            []BatchRectificationItemResult `json:"results"`
}
