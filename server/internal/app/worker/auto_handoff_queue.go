package worker

import "context"

func (s *Service) RunAutoHandoffQueueTick(ctx context.Context) (int, error) {
	if s.autoHandoffDrainer == nil {
		return 0, nil
	}
	var drained int
	acquired, err := s.withTickLock(ctx, "auto_handoff_queue", lockKeyAutoHandoffQueue, func(lockCtx context.Context) error {
		n, err := s.autoHandoffDrainer.DrainAutoHandoffQueue(lockCtx)
		drained = n
		return err
	})
	if err != nil || !acquired {
		return 0, err
	}
	return drained, nil
}
