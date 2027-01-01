package worker

import "context"

type CrewChangeRunner interface {
	RunWaitingChanges(ctx context.Context) (int, error)
}

func (s *Service) SetCrewChangeRunner(runner CrewChangeRunner) {
	if s == nil {
		return
	}
	s.crewChanges = runner
}

func (s *Service) RunCrewChangesTick(ctx context.Context) (int, error) {
	if s.crewChanges == nil {
		return 0, nil
	}
	var moved int
	acquired, err := s.withTickLock(ctx, "crew_changes", lockKeyCrewChanges, func(lockCtx context.Context) error {
		var runErr error
		moved, runErr = s.crewChanges.RunWaitingChanges(lockCtx)
		return runErr
	})
	if err != nil || !acquired {
		return 0, err
	}
	return moved, nil
}
