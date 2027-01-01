package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type SleepingParticipationRepository interface {
	ReadSleepingParticipation(ctx context.Context, threadID, handoffID int64) (domain.SleepingParticipation, error)
}
