package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/domain"
)

var errUnreadEnding = errors.New("the end of the thread could not be read")

func (s *Service) keepAwaitedThread(ctx context.Context, threadID int64, now time.Time) (bool, error) {
	ending, found, err := s.stores.ThreadEndings.FindThreadEnding(ctx, threadID)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errUnreadEnding, err)
	}
	if !found || !ending.IsAwaited() {
		return false, nil
	}
	if ending.IsTold {
		return true, nil
	}
	marked, err := s.stores.ThreadEndings.MarkQuietThreadTold(ctx, threadID, now)
	if err != nil || !marked {
		return true, err
	}
	if above, isHeld := ending.FirstHeldAbove(); isHeld {
		if ending.IsForOutside {
			if err := s.stores.ThreadEndings.EnterForRequest(ctx, threadID, above.SessionID, now); err != nil {
				return true, err
			}
		}
		return true, s.stores.ThreadEndings.TellSession(ctx, above.SessionID, ending.LineToSessionAbove(), now)
	}
	event, eventData, err := domain.EncodeEventFields(ending.AnswerMissing())
	if err != nil {
		return true, err
	}
	_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(ctx, threadID, ending.LineInThread(), event, eventData, nil, nil, now)
	return true, err
}

func (s *Service) skipsUnreadEnding(threadID int64, err error) bool {
	if !errors.Is(err, errUnreadEnding) {
		return false
	}
	s.logger.Warn("thread left open until its end can be read", slog.Int64("thread_id", threadID), slog.String("error", err.Error()))
	return true
}
