package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"odea/server/internal/domain"
)

// autoAnswerBatchLimit bounds the cards one tick reads.
const autoAnswerBatchLimit = 500

// RunAutoAnswerTick sends the automatic answer of every card whose departure
// has passed. One card failing does not stop the others.
func (s *Service) RunAutoAnswerTick(ctx context.Context) (int, error) {
	if s.stores.AutoAnswers == nil {
		return 0, nil
	}
	now := s.clock.Now().UTC()
	var (
		sent     []domain.AutoAnswerSent
		failures []error
	)
	acquired, err := s.withTickLock(ctx, "auto_answers", lockKeyAutoAnswers, func(lockCtx context.Context) error {
		ids, err := s.stores.AutoAnswers.ListAutoAnswerCandidates(lockCtx, now.Add(-domain.AutoAnswerDelay), autoAnswerBatchLimit)
		if err != nil {
			return err
		}
		for _, id := range ids {
			var encodeErr error
			res, ok, err := s.stores.AutoAnswers.SendAutoAnswerTx(lockCtx, id, func(f domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool) {
				departAt, planned := domain.PlanAutoAnswerSend(f, s.cfg.AutoAnswerNotBefore, now)
				if !planned || departAt.After(now) {
					return domain.AutoAnswerSend{}, false
				}
				_, data, err := domain.EncodeEventFields(domain.AnswerAutomaticEvent{RequestID: f.RequestID})
				if err != nil {
					encodeErr = err
					return domain.AutoAnswerSend{}, false
				}
				// The rule only plans a card that recommends its first option.
				content := domain.AutomaticAnswerText(f.Options[0])
				return domain.AutoAnswerSend{
					Content:   content,
					Result:    domain.TruncateRunes(content, 300),
					Option:    0,
					PlannedAt: departAt,
					Now:       now,
					EventData: data,
				}, true
			})
			if err = errors.Join(err, encodeErr); err != nil {
				failures = append(failures, fmt.Errorf("card %d: %w", id, err))
				continue
			}
			if ok {
				sent = append(sent, res)
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}
	s.announceAutoAnswers(ctx, sent)
	return len(sent), errors.Join(failures...)
}

// announceAutoAnswers publishes each answer and wakes the asking session. An
// automatic answer is not the person speaking: it wakes only the session it
// answers, never every session of the thread.
func (s *Service) announceAutoAnswers(ctx context.Context, sent []domain.AutoAnswerSent) {
	for _, a := range sent {
		s.publishThreadEvents(ctx, []pendingThreadEvent{{
			ThreadID: a.ThreadID,
			Event:    domain.LiveMessagePosted{ThreadID: a.ThreadID, MessageID: a.ReplyMessageID},
		}}, s.clock.Now().UTC())
		if s.warmHibernate == nil {
			continue
		}
		requestID := a.RequestID
		msg := domain.Message{ID: a.ReplyMessageID, ThreadID: a.ThreadID, Content: a.Content, ReplyTo: &requestID}
		if _, _, err := s.warmHibernate.WakeHibernatedHandoffsForMessage(ctx, a.ThreadID, nil, msg, a.AuthorSessionID, false); err != nil {
			s.logger.Warn("wake hibernated handoffs on automatic answer failed",
				slog.Int64("thread_id", a.ThreadID),
				slog.String("error", err.Error()),
			)
		}
	}
}
