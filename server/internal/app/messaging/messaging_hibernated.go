package messaging

import (
	"context"
	"errors"
	"log/slog"

	"odea/server/internal/domain"
)

// wakeHibernatedForOpenThread wakes hibernated handoffs after a creation or invite.
func (s *Service) wakeHibernatedForOpenThread(
	ctx context.Context,
	thread domain.Thread,
	excludeSessionID *int64,
	trigger string,
	refID int64,
) {
	if s.hibernatedWaker == nil || thread.State != domain.ThreadStateOpen || thread.ArchivedAt != nil {
		return
	}
	if _, wakeErr := s.hibernatedWaker.WakeHibernatedHandoffsForThread(ctx, thread.ID, excludeSessionID); wakeErr != nil {
		s.logWakeFailure(trigger, thread.ID, refID, wakeErr)
	}
}

// wakeHibernatedForMessage wakes the hibernated handoffs of a thread after a
// message (all on a human or untargeted agent message; only addressed/mentioned
// ones on a targeted agent message, see domain.MessageWakesHibernatedSession).
// It returns the notice naming those an agent message left asleep.
func (s *Service) wakeHibernatedForMessage(
	ctx context.Context,
	thread domain.Thread,
	excludeSessionID *int64,
	msg domain.Message,
	humanAuthor bool,
) string {
	if s.hibernatedWaker == nil || thread.State != domain.ThreadStateOpen || thread.ArchivedAt != nil {
		return ""
	}
	var replyParent *int64
	if msg.ReplyTo != nil && !msg.ReplyToDefaulted && !humanAuthor {
		parent, err := s.stores.MessageReads.GetMessage(ctx, *msg.ReplyTo)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			s.logWakeFailure("message", thread.ID, msg.ID, err)
		}
		if err == nil {
			replyParent = parent.AuthorSession
		}
	}
	_, asleep, wakeErr := s.hibernatedWaker.WakeHibernatedHandoffsForMessage(ctx, thread.ID, excludeSessionID, msg, replyParent, humanAuthor)
	if wakeErr != nil {
		s.logWakeFailure("message", thread.ID, msg.ID, wakeErr)
	}
	return domain.UnwokenNotice(asleep)
}

func (s *Service) logWakeFailure(trigger string, threadID, refID int64, wakeErr error) {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn("wake hibernated handoffs failed",
		slog.String("trigger", trigger),
		slog.Int64("thread_id", threadID),
		slog.Int64("ref_id", refID),
		slog.String("error", wakeErr.Error()),
	)
}
