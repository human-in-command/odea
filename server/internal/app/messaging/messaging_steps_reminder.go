package messaging

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) withStepsReminder(ctx context.Context, actor domain.Actor, thread domain.Thread, reminders []domain.ConductReminder, now time.Time) []domain.ConductReminder {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 || s.stores.StepsReminders == nil || s.conductRepo == nil {
		return reminders
	}
	reminder, err := s.dueStepsReminder(ctx, thread.ID, actor.SessionID, now)
	if err == nil && reminder != nil {
		err = s.conductRepo.RecordConductEvent(ctx, domain.ConductEventRecord{
			At:          now,
			Rule:        reminder.Rule,
			Outcome:     domain.ConductOutcomeReminded,
			AgentID:     shared.OptionalPositiveInt64(actor.AgentID),
			SessionID:   shared.OptionalPositiveInt64(actor.SessionID),
			ThreadID:    shared.OptionalPositiveInt64(thread.ID),
			OwnerUserID: shared.ResolveOwnerID(thread.OwnerUserID, actor.UserID),
		})
	}
	if err != nil {
		s.stepsLogger().WarnContext(ctx, "steps reminder skipped",
			slog.Int64("thread", thread.ID), slog.Any("error", err))
		return reminders
	}
	if reminder == nil {
		return reminders
	}
	return append(reminders, *reminder)
}

func (s *Service) dueStepsReminder(ctx context.Context, threadID, sessionID int64, now time.Time) (*domain.ConductReminder, error) {
	store := s.stores.StepsReminders
	last, err := store.LastThreadStepsUpdate(ctx, threadID)
	if err != nil || last == nil {
		return nil, err
	}
	ended, err := store.HasDelegatedSessionEndedSince(ctx, threadID, *last)
	if err != nil {
		return nil, err
	}
	reminder := domain.StepsReminder(threadID, domain.ThreadStepsStaleAt(*last, now), ended)
	if reminder == nil {
		return nil, nil
	}
	reminded, err := store.HasStepsReminderSince(ctx, threadID, sessionID, *last)
	if err != nil || reminded {
		return nil, err
	}
	return reminder, nil
}

func (s *Service) resolveStepsReminders(ctx context.Context, actor domain.Actor, thread domain.Thread, now time.Time) {
	if s.conductRepo == nil {
		return
	}
	err := s.conductRepo.ResolveThreadReminders(ctx, thread.ID, domain.ConductRuleStepsStale,
		now.Add(-domain.ConductFollowWindowMessage), domain.ConductEventRecord{
			At:          now,
			AgentID:     shared.OptionalPositiveInt64(actor.AgentID),
			SessionID:   shared.OptionalPositiveInt64(actor.SessionID),
			ThreadID:    shared.OptionalPositiveInt64(thread.ID),
			OwnerUserID: shared.ResolveOwnerID(thread.OwnerUserID, actor.UserID),
		})
	if err != nil {
		s.stepsLogger().WarnContext(ctx, "steps reminders not resolved",
			slog.Int64("thread", thread.ID), slog.Any("error", err))
	}
}

func (s *Service) stepsLogger() *slog.Logger {
	if s.logger != nil {
		return s.logger
	}
	return slog.Default()
}
