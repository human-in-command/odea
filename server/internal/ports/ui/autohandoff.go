package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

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
