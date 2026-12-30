package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type dueGoalReview struct {
	reviewedAt   time.Time
	reminded     int
	participants []domain.ThreadParticipant
}

func (s *Service) pilotGoalReview(txCtx context.Context, thread domain.Thread, writer domain.ConductAuthor, now time.Time) (*dueGoalReview, error) {
	reviewedAt := domain.GoalReviewedAt(thread.Goal, thread.GoalReviewedAt, thread.CreatedAt)
	if reviewedAt == nil || now.Sub(*reviewedAt) < time.Duration(domain.DefaultGoalStaleDays)*24*time.Hour {
		return nil, nil
	}
	msgsSince, err := s.stores.Conduct.CountNonSystemMessagesSince(txCtx, thread.ID, *reviewedAt)
	if err != nil || !domain.GoalIsStale(thread.Goal, reviewedAt, msgsSince, now) {
		return nil, err
	}
	participants, err := s.stores.ParticipantReads.ListParticipants(txCtx, thread.ID)
	if err != nil || !domain.WritesAsGoalPilot(thread, participants, writer) {
		return nil, err
	}
	reminded, err := s.stores.GoalReminders.CountGoalRemindersSince(txCtx, thread.ID, *reviewedAt)
	if err != nil {
		return nil, err
	}
	return &dueGoalReview{reviewedAt: *reviewedAt, reminded: reminded, participants: participants}, nil
}

func (s *Service) postGoalStaleReminder(txCtx context.Context, thread domain.Thread, writer domain.ConductAuthor, now time.Time) *domain.ConductReminder {
	due, err := s.pilotGoalReview(txCtx, thread, writer, now)
	if err != nil || due == nil {
		return nil
	}
	return domain.GoalOldReminder(thread.ID, true, due.reviewedAt.UTC().Format("2006-01-02"), due.reminded+1)
}

// checkPostGoalReview refuses the pilot's post once too many reminders were
// ignored. Only sessions are held to it, and never for an answer to a person.
func (s *Service) checkPostGoalReview(txCtx context.Context, actor domain.Actor, thread domain.Thread, author resolvedActorIdentity, kind string, replyTo *int64, replyDefaulted bool, now time.Time) error {
	if actor.Kind != domain.ActorSession || s.conduct.GoalReviewRefuseAt <= 0 {
		return nil
	}
	writer := domain.ConductAuthor{AgentID: &author.agentID, SessionID: author.sessionID}
	due, err := s.pilotGoalReview(txCtx, thread, writer, now)
	if err != nil || due == nil || !domain.GoalReviewRefused(due.reminded, s.conduct.GoalReviewRefuseAt) {
		return err
	}
	if replyTo != nil {
		parent, err := s.stores.MessageReads.GetMessage(txCtx, *replyTo)
		if err != nil {
			return err
		}
		if domain.AnswersHuman(due.participants, parent.AuthorAgent, kind, replyDefaulted) {
			return nil
		}
	}
	return domain.GoalReviewRequired(thread.ID, thread.Goal, due.reviewedAt, due.reminded)
}
