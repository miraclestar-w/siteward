package service

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"reflect"
	"testing"
)

type operationsFixture struct {
	GovernanceOperationsRepository
	actor    string
	location *string
	result   domain.AccessAuditResult
	weights  domain.RiskWeightsConfig
	err      error
}

func (f *operationsFixture) SaveAccessAuditRecord(_ context.Context, location *string, actor string, result domain.AccessAuditResult) {
	f.location = location
	f.actor = actor
	f.result = result
}
func (f *operationsFixture) GetGovernanceRiskWeights(context.Context) domain.RiskWeightsConfig {
	return f.weights
}
func (f *operationsFixture) SaveGovernanceRiskWeights(_ context.Context, actor string, weights domain.RiskWeightsConfig) error {
	f.actor = actor
	f.weights = weights
	return f.err
}
func TestOperationsAuditRecordAndWeightSemantics(t *testing.T) {
	repo := &operationsFixture{}
	svc := NewGovernanceOperationsService(repo)
	location := "room"
	result := svc.Audit(context.Background(), &location, "owner", "ExampleOne,Ops,E1\nExampleTwo,Ops,E2\nExampleThree,Ops,E3\n", "e1,Detached\nEXAMPLETWO\n")
	if result.ViolationCount != 2 || result.TotalBadgeHolders != 3 || result.TotalDeparted != 2 || repo.actor != "owner" || repo.location != &location || !reflect.DeepEqual(result, repo.result) {
		t.Fatalf("audit: %+v", result)
	}
	weights := domain.RiskWeightsConfig{Overdue: 1, HighRisk: 0, Incident: 12}
	if err := svc.SaveWeights(context.Background(), "admin", weights); err != nil || svc.GetWeights(context.Background()) != weights || repo.actor != "admin" {
		t.Fatal("weight overwrite semantics changed")
	}
	sentinel := errors.New("save failed")
	repo.err = sentinel
	if err := svc.SaveWeights(context.Background(), "admin", weights); !errors.Is(err, sentinel) {
		t.Fatal("settings persistence error lost")
	}
}

type netboxConverterFixture struct {
	err      error
	calls    int
	category string
}

func (f *netboxConverterFixture) Convert(raw []byte, category string) (domain.DeviceProfile, string, error) {
	f.calls++
	f.category = category
	return domain.DeviceProfile{Slug: "sample", Model: "converted"}, "canonical YAML", f.err
}

type importedProfileFixture struct {
	err     error
	writes  int
	actor   string
	created bool
}

func (f *importedProfileFixture) UpsertImportedProfile(_ context.Context, actor string, p *domain.DeviceProfile) (domain.DeviceProfile, bool, error) {
	f.writes++
	f.actor = actor
	copy := *p
	copy.ID = "saved"
	copy.Model = "persisted"
	return copy, f.created, f.err
}
func TestNetBoxPreviewPersistenceAndErrorStages(t *testing.T) {
	converter := &netboxConverterFixture{}
	repo := &importedProfileFixture{created: true}
	svc := NewNetBoxImportService(repo, converter)
	preview, err := svc.Import(context.Background(), "actor", "input", "switch", true)
	if err != nil || repo.writes != 0 || preview.Profile.Model != "converted" || preview.YAML != "canonical YAML" || converter.category != "switch" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	saved, err := svc.Import(context.Background(), "actor", "input", "switch", false)
	if err != nil || !saved.Created || saved.Profile.ID != "saved" || saved.Profile.Model != "persisted" || repo.actor != "actor" || repo.writes != 1 {
		t.Fatalf("persistence: %+v %v", saved, err)
	}
	conflict := &domain.ProfileConflictError{Message: "rack conflict"}
	repo.err = conflict
	if _, err := svc.Import(context.Background(), "actor", "input", "switch", false); !errors.Is(err, conflict) {
		t.Fatal("persistence conflict lost")
	}
	converter.err = conflict
	writes := repo.writes
	var conversion *NetBoxConversionError
	if _, err := svc.Import(context.Background(), "actor", "input", "switch", false); !errors.As(err, &conversion) || repo.writes != writes {
		t.Fatal("conversion failure reached persistence or lost stage")
	}
}
