package gestures

import (
	"context"
	"fmt"
	"log/slog"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

var _ ports.GestureObserver = (*Service)(nil)

type Service struct {
	txMgr        ports.TxManager
	observations structuresports.ObservationRepository
	threads      structuresports.CrewThreadRepository
	clock        ports.Clock
	logger       *slog.Logger
}

func NewService(txMgr ports.TxManager, observations structuresports.ObservationRepository, clock ports.Clock, logger *slog.Logger) *Service {
	return &Service{txMgr: txMgr, observations: observations, clock: clock, logger: logger}
}

func (s *Service) SetCrewThreads(threads structuresports.CrewThreadRepository) { s.threads = threads }

func (s *Service) ObserveGesture(ctx context.Context, asked domain.AskedGesture) {
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error { return s.observe(txCtx, asked) }); err != nil {
		s.logger.ErrorContext(ctx, "the answer of a structure to a gesture is not recorded",
			slog.String("gesture", string(asked.Kind)), slog.Int64("thread_id", asked.Thread), slog.Any("error", err))
	}
}

func (s *Service) observe(ctx context.Context, asked domain.AskedGesture) error {
	around, err := s.observations.ReadGestureSurroundings(ctx, asked)
	if err != nil {
		return err
	}
	if s.threads != nil && asked.Thread != 0 {
		if around.Origin, _, err = s.threads.FindCrewThread(ctx, asked.Thread); err != nil {
			return fmt.Errorf("find the plan of thread %d: %w", asked.Thread, err)
		}
	}
	now := s.clock.Now().UTC()
	for _, crewID := range around.CrewsTouchedBy(asked) {
		work, isWorking, err := s.observations.ReadCrewWork(ctx, crewID, asked)
		if err != nil {
			return err
		}
		if !isWorking {
			continue
		}
		if s.threads != nil && asked.NeedsOpenThreads() {
			origins, err := s.threads.ListOpenCrewThreads(ctx, crewID)
			if err != nil {
				return fmt.Errorf("list the open threads of crew %d: %w", crewID, err)
			}
			work.PlaceOpenThreads(origins, asked.Thread)
		}
		observations := work.Observe(asked, around)
		for index := range observations {
			observations[index].At = now
		}
		if err := s.observations.RecordObservations(ctx, observations); err != nil {
			return err
		}
	}
	return nil
}
