package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CrewDocumentRepository interface {
	ListCrewDocuments(ctx context.Context, crewID int64) (map[domain.PlanDocumentKey]int64, error)
	SaveCrewDocuments(ctx context.Context, crewID int64, documents map[domain.PlanDocumentKey]int64) error
}
