package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// UIAutoHandoffSettings describes the resolved auto-handoff and warm-hibernation settings.
type UIAutoHandoffSettings struct {
	Active                        bool
	Threshold                     int
	OnUnavailable                 bool
	WakeupsPaused                 bool
	WarmHibernateEnabled          bool
	WarmHibernateIdleMinutes      int
	WarmHibernateContextMin       int
	WarmHibernateFallbackRequests *int
	WarmHibernateFallbackTokens   *int64
	Today                         int64
	Unread                        []apiv3.UnreadPart
}

// GetAutoHandoffSettings returns resolved auto-handoff settings and today's auto-handoff count for userID.
func (s *Service) GetAutoHandoffSettings(ctx context.Context, userID int64) (UIAutoHandoffSettings, error) {
	out := UIAutoHandoffSettings{
		Threshold:                domain.DefaultAutoSuccessorThreshold,
		WakeupsPaused:            domain.DefaultWakeupsPaused,
		WarmHibernateEnabled:     domain.WarmHibernateDefaultEnabled,
		WarmHibernateIdleMinutes: domain.WarmHibernateDefaultIdleMinutes,
		WarmHibernateContextMin:  domain.WarmHibernateDefaultContextMin,
	}
	row, err := s.stores.AutoHandoff.GetAutoHandoffSettingsRow(ctx, userID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return UIAutoHandoffSettings{}, err
	}
	if err == nil {
		out.Active = row.Active
		if row.Threshold != nil && *row.Threshold > 0 {
			out.Threshold = *row.Threshold
		}
		out.OnUnavailable = row.OnUnavailable
		out.WakeupsPaused = row.WakeupsPaused
		out.WarmHibernateEnabled = row.WarmHibernateEnabled
		if row.WarmHibernateIdleMinutes > 0 {
			out.WarmHibernateIdleMinutes = row.WarmHibernateIdleMinutes
		}
		if row.WarmHibernateContextMin > 0 {
			out.WarmHibernateContextMin = row.WarmHibernateContextMin
		}
		out.WarmHibernateFallbackRequests = row.WarmHibernateFallbackRequests
		out.WarmHibernateFallbackTokens = row.WarmHibernateFallbackTokens
	}
	dayStart := s.clock.Now().UTC().Truncate(24 * time.Hour)
	unread := shared.NewUnreadParts(nil)
	count, countErr := s.stores.AutoHandoff.CountTodayAutoHandoffs(ctx, userID, dayStart)
	if unread.Read(ctx, apiv3.UnreadPartAutoHandoffCount, countErr) {
		out.Today = count
	}
	out.Unread = unread.List()
	return out, nil
}

func isAutoHandoffUpdateEmpty(u uiports.UIAutoHandoffSettingsUpdate) bool {
	return u.Active == nil && u.Threshold == nil && u.OnUnavailable == nil &&
		u.WakeupsPaused == nil && u.WarmHibernateEnabled == nil &&
		u.WarmHibernateIdleMinutes == nil && u.WarmHibernateContextMin == nil &&
		u.WarmHibernateFallbackRequests == nil && u.WarmHibernateFallbackTokens == nil
}

// UpdateAutoHandoffSettings validates and persists partial updates to the operator's auto-handoff settings,
// rescheduling or stopping overdue wakeups atomically when leaving wakeups_paused.
func (s *Service) UpdateAutoHandoffSettings(
	ctx context.Context,
	actor domain.Actor,
	update uiports.UIAutoHandoffSettingsUpdate,
	loc *time.Location,
) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	if isAutoHandoffUpdateEmpty(update) {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"At least one setting field must be provided.",
			"Send active, threshold, on_unavailable, wakeups_paused, or a warm_hibernate_* setting.",
		)
	}
	if update.Threshold != nil && (*update.Threshold < domain.MinAutoSuccessorThreshold || *update.Threshold > domain.MaxAutoSuccessorThreshold) {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("threshold must be between %d and %d.", domain.MinAutoSuccessorThreshold, domain.MaxAutoSuccessorThreshold),
			"Choose a context threshold between 150000 and 900000 tokens.",
			apiv3.FieldProblem{Name: "threshold", Problem: "out of range"},
		)
	}
	if err := domain.ValidateWarmHibernateSettingsUpdate(
		update.WarmHibernateIdleMinutes,
		update.WarmHibernateContextMin,
		update.WarmHibernateFallbackRequests,
		update.WarmHibernateFallbackTokens,
	); err != nil {
		return err
	}
	if update.WakeupsPaused == nil {
		return s.stores.AutoHandoff.UpdateAutoHandoffSettings(ctx, userID, update)
	}
	now := s.clock.Now().UTC()
	return s.stores.AutoHandoff.UpdateAutoHandoffSettingsWithWakeupResumeTx(
		ctx,
		userID,
		*update.WakeupsPaused,
		update,
		now,
		func(overdue []domain.PausedWakeup) []domain.WakeupResumeAction {
			return domain.PlanWakeupsResume(overdue, now, loc)
		},
	)
}
