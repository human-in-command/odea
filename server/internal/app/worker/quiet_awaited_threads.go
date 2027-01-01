package worker

import (
	"context"
	"time"
)

func (s *Service) isThreadAwaited(ctx context.Context, threadID int64) (bool, error) {
	ending, found, err := s.stores.ThreadEndings.FindThreadEnding(ctx, threadID)
	return found && ending.IsAwaited(), err
}

func (s *Service) keepAwaitedThread(ctx context.Context, threadID int64, now time.Time) (bool, error) {
	ending, found, err := s.stores.ThreadEndings.FindThreadEnding(ctx, threadID)
	if err != nil || !found || !ending.IsAwaited() {
		return false, err
	}
	if ending.IsTold {
		return true, nil
	}
	marked, err := s.stores.ThreadEndings.MarkQuietThreadTold(ctx, threadID, now)
	if err != nil || !marked {
		return true, err
	}
	if above, isHeld := ending.FirstHeldAbove(); isHeld {
		return true, s.stores.ThreadEndings.TellSession(ctx, above.SessionID, ending.AwaitedLine(), now)
	}
	_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(ctx, threadID, ending.AwaitedLine(), "", nil, nil, nil, now)
	return true, err
}
