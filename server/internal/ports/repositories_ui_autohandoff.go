package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIAutoHandoffSettingsRow holds the persisted auto-handoff and warm-hibernation preferences of a user.
type UIAutoHandoffSettingsRow struct {
	Active                        bool
	Threshold                     *int
	OnUnavailable                 bool
	WakeupsPaused                 bool
	WarmHibernateEnabled          bool
	WarmHibernateIdleMinutes      int
	WarmHibernateContextMin       int
	WarmHibernateFallbackRequests *int
	WarmHibernateFallbackTokens   *int64
}

// UIAutoHandoffSettingsUpdate holds optional fields to update on a user's auto-handoff settings.
type UIAutoHandoffSettingsUpdate struct {
	Active                        *bool
	Threshold                     *int
	OnUnavailable                 *bool
	WakeupsPaused                 *bool
	WarmHibernateEnabled          *bool
	WarmHibernateIdleMinutes      *int
	WarmHibernateContextMin       *int
	WarmHibernateFallbackRequests *int
	WarmHibernateFallbackTokens   *int64
}

// UIAutoHandoffRepository reads and updates operator auto-handoff and wakeup-pause settings.
type UIAutoHandoffRepository interface {
	GetAutoHandoffSettingsRow(ctx context.Context, userID int64) (UIAutoHandoffSettingsRow, error)
	CountTodayAutoHandoffs(ctx context.Context, userID int64, dayStart time.Time) (int64, error)
	UpdateAutoHandoffSettings(ctx context.Context, userID int64, update UIAutoHandoffSettingsUpdate) error
	UpdateAutoHandoffSettingsWithWakeupResumeTx(
		ctx context.Context,
		userID int64,
		nextPaused bool,
		update UIAutoHandoffSettingsUpdate,
		now time.Time,
		planResume func(overdue []domain.PausedWakeup) []domain.WakeupResumeAction,
	) error
}
