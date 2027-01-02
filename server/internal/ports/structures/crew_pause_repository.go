package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CrewPauseRepository interface {
	SetCrewManualPause(ctx context.Context, crewID int64, pausedAt *time.Time, bySeat domain.SeatKey) error
	ClearCrewPause(ctx context.Context, crewID int64) error
	LiftCrewAbsences(ctx context.Context, crewID int64, now time.Time) (bool, error)
	ApplyCrewAbsenceDiff(ctx context.Context, crewID int64, diff domain.CrewPauseDiff) ([]domain.SeatKey, bool, error)
	PostCrewPauseAlert(ctx context.Context, ownerUserID, crewID int64, seats []domain.SeatKey, now time.Time) (int64, error)
	ResumeCrewOverdueWakeups(ctx context.Context, crewID int64, now time.Time, loc *time.Location) ([]domain.MissedWakeupNotice, error)
}
