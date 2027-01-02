package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type SeatAddressRepository interface {
	FindCrewOwner(ctx context.Context, crewID int64) (int64, bool, error)
	ListSharingTeams(ctx context.Context, writerUserID, ownerUserID int64) ([]int64, error)
	FindAddressedCrew(ctx context.Context, crewID, ownerUserID, writerSessionID int64) (domain.SeatedOpener, bool, error)
}
