package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// postGoalStaleReminder builds the stale goal reminder when it is due and the
// writer pilots the thread. Its number follows the reminders already recorded
// since the last review of the goal.
func (s *Service) postGoalStaleReminder(txCtx context.Context, th domain.Thread, writer domain.ConductAuthor, now time.Time) *domain.ConductReminder {
	reviewedAt := domain.GoalReviewedAt(th.Goal, th.GoalReviewedAt, th.CreatedAt)
	if reviewedAt == nil || now.Sub(*reviewedAt) < time.Duration(domain.DefaultGoalStaleDays)*24*time.Hour {
		return nil
	}
	msgsSince, err := s.stores.Conduct.CountNonSystemMessagesSince(txCtx, th.ID, *reviewedAt)
	if err != nil || !domain.GoalIsStale(th.Goal, reviewedAt, msgsSince, now) {
		return nil
	}
	participants, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
	if err != nil || !domain.WritesAsGoalPilot(th, participants, writer) {
		return nil
	}
	reminded, err := s.stores.GoalReminders.CountGoalRemindersSince(txCtx, th.ID, *reviewedAt)
	if err != nil {
		return nil
	}
	return domain.GoalOldReminder(th.ID, true, reviewedAt.UTC().Format("2006-01-02"), reminded+1)
}
