package launch

import (
	"context"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) LaunchSession(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (LaunchSessionResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallLaunchSession, Reason: in.Because}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeLaunch)
}

func (s *Service) RepeatKeptGesture(ctx context.Context, kept domain.KeptGesture) (domain.MadeGesture, error) {
	var opensThread bool
	launched, err := shared.RepeatGesture(ctx, s.gestures, kept, func(ctx context.Context, actor domain.Actor, input LaunchSessionInput) (LaunchSessionResult, error) {
		opensThread = input.ThreadID == 0 && input.NewThread != nil
		if err := s.checkThreadsStillRead(ctx, actor, input.ThreadID, input.OriginThreadID); err != nil {
			return LaunchSessionResult{}, err
		}
		return s.makeLaunch(ctx, actor, input)
	})
	if err != nil || !opensThread {
		return domain.MadeGesture{}, err
	}
	return domain.MadeGesture{ThreadID: launched.ThreadID}, nil
}

func (s *Service) checkThreadsStillRead(ctx context.Context, actor domain.Actor, threadIDs ...int64) error {
	for _, threadID := range threadIDs {
		if threadID == 0 || s.messaging == nil {
			continue
		}
		if err := s.messaging.AuthorizeThreadRead(ctx, actor, threadID); err != nil {
			return err
		}
	}
	return nil
}
