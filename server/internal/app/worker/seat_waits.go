package worker

import "context"

type SeatWaitFollower interface {
	FollowSeatWaits(ctx context.Context) (int, error)
}

func (s *Service) SetSeatWaitFollower(follower SeatWaitFollower) {
	if s == nil {
		return
	}
	s.seatWaits = follower
}

func (s *Service) RunSeatWaitsTick(ctx context.Context) (int, error) {
	if s.seatWaits == nil {
		return 0, nil
	}
	followed := 0
	acquired, err := s.withTickLock(ctx, "seat_waits", lockKeySeatWaits, func(lockCtx context.Context) error {
		var err error
		followed, err = s.seatWaits.FollowSeatWaits(lockCtx)
		return err
	})
	if err != nil || !acquired {
		return 0, err
	}
	return followed, nil
}
