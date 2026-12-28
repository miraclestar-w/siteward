package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"strings"
	"testing"
)

type failedReminderRepository struct {
	RectificationRepository
	recorded, notifications int
}

func (f *failedReminderRepository) GetRectificationActionSummary(context.Context, string) (*domain.RectificationActionSummary, error) {
	return &domain.RectificationActionSummary{ID: "fixture", LocationID: "room", Status: "open"}, nil
}
func (f *failedReminderRepository) RecordRectificationReminder(context.Context, string, string, string, string) error {
	f.recorded++
	return errors.New("synthetic reminder write failure")
}
func (f *failedReminderRepository) RecordAudit(context.Context, string, string, string, string, any) {
}
func (f *failedReminderRepository) DispatchAlertNotificationByActor(context.Context, string, string, string, string, string) (*domain.NotificationDispatchReport, error) {
	f.notifications++
	return &domain.NotificationDispatchReport{TotalSent: 1}, nil
}
func TestFailedReminderNeverReportsOrNotifiesSuccess(t *testing.T) {
	repo := &failedReminderRepository{}
	svc := NewRectificationService(repo, repo, nil)
	result, err := svc.BatchRectifications(context.Background(), "fixture", func(string) bool { return true }, BatchRectificationRequest{IDs: []string{"fixture"}, Action: "remind"})
	if err != nil || result.Succeeded != 0 || result.Skipped != 1 || result.Results[0].OK || !strings.Contains(result.Results[0].Error, "write failure") || result.NotificationSent || repo.notifications != 0 {
		t.Fatalf("failed write reported success: %+v %v", result, err)
	}
}
func TestInvalidRiskWeightsNeverReachRepository(t *testing.T) {
	repo := &operationsFixture{weights: domain.DefaultRiskWeights()}
	svc := NewGovernanceOperationsService(repo)
	var validation *domain.RiskWeightsValidationError
	if err := svc.SaveWeights(context.Background(), "admin", domain.RiskWeightsConfig{HighRisk: -10}); !errors.As(err, &validation) || repo.weights != domain.DefaultRiskWeights() || repo.actor != "" {
		t.Fatal("invalid settings reached repository")
	}
}
