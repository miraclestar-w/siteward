package api

import (
	"dcim/internal/domain"
	"dcim/internal/service"
)

func normalizeAndValidateChecklist(tpl *domain.ChecklistTemplate) error {
	return service.NormalizeAndValidateChecklist(tpl)
}
func dedupeNonEmptyIDs(ids []string, limit int) []string {
	return service.DedupeNonEmptyIDs(ids, limit)
}
