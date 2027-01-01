package structures

import (
	"context"

	"odea/server/internal/domain"
)

type ObservationRepository interface {
	ReadGestureSurroundings(ctx context.Context, asked domain.AskedGesture) (domain.GestureSurroundings, error)
	ReadCrewWork(ctx context.Context, crewID int64, asked domain.AskedGesture) (domain.CrewWork, bool, error)
	RecordObservations(ctx context.Context, observations []domain.StructureObservation) error
}
