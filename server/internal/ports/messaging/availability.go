package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type AvailabilityRepository interface {
	HasActiveAvailability(ctx context.Context, agentID, teamID int64) (bool, error)
	HasActiveLiaisonAvailability(ctx context.Context, agentID, teamID int64, sessionID *int64, direction string) (bool, error)
	GetActiveListeningLiaison(ctx context.Context, agentID, teamID int64) (sessionID *int64, sessionCode, sessionRole string, ended, found bool, err error)
	ResolveTeamAvailabilityByID(ctx context.Context, availabilityID, teamID int64) (domain.Agent, string, *int64, string, string, bool, error)
	UpsertTeamAvailability(ctx context.Context, agentID, teamID int64, direction string, grantedBy int64, liaisonSessionID *int64, at time.Time) error
}
