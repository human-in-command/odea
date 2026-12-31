package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"odea/server/internal/domain"
)

const questionExpiryBatch = 100

func (s *Service) RunQuestionExpiryTick(ctx context.Context) (int, error) {
	repo := s.stores.QuestionExpiries
	if repo == nil {
		return 0, nil
	}
	now := s.clock.Now().UTC()
	var (
		expired []domain.QuestionExpiry
		errs    []error
	)
	acquired, err := s.withTickLock(ctx, "question_expiry", lockKeyQuestionExpiry, func(lockCtx context.Context) error {
		ids, err := repo.ListDueQuestionExpiries(lockCtx, now, questionExpiryBatch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			var (
				outcome domain.QuestionExpiry
				closed  bool
			)
			err := s.tx.WithinTx(lockCtx, func(txCtx context.Context) error {
				res, ok, err := repo.ExpireQuestion(txCtx, id, now)
				outcome, closed = res, ok
				return err
			})
			if err != nil {
				errs = append(errs, fmt.Errorf("expire question %d: %w", id, err))
				continue
			}
			if closed {
				expired = append(expired, outcome)
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}
	s.announceQuestionExpiries(ctx, expired)
	return len(expired), errors.Join(errs...)
}

func (s *Service) announceQuestionExpiries(ctx context.Context, expired []domain.QuestionExpiry) {
	for _, question := range expired {
		if question.LineMessageID == 0 {
			continue
		}
		s.publishThreadEvents(ctx, []pendingThreadEvent{
			{ThreadID: question.ThreadID, Event: domain.LiveMessagePosted{ThreadID: question.ThreadID, MessageID: question.LineMessageID}},
			{ThreadID: question.ThreadID, Event: domain.LiveQuestionExpired{ThreadID: question.ThreadID, RequestID: question.RequestID}},
		}, s.clock.Now().UTC())
		if s.warmHibernate == nil || question.AuthorSessionID == nil {
			continue
		}
		if _, err := s.warmHibernate.WakeHibernatedLineOfSession(ctx, question.ThreadID, *question.AuthorSessionID); err != nil {
			s.logger.Warn("wake hibernated line on question expiry failed",
				slog.Int64("thread_id", question.ThreadID),
				slog.String("error", err.Error()),
			)
		}
	}
}
