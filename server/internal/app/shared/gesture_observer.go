package shared

import (
	"context"
	"fmt"
	"log/slog"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type GestureRule interface {
	ObserveGesture(ctx context.Context, asked domain.AskedGesture)
}

type observationStore interface {
	ReadGestureSurroundings(ctx context.Context, asked domain.AskedGesture) (domain.GestureSurroundings, error)
	ReadCrewWork(ctx context.Context, crewID int64, asked domain.AskedGesture) (domain.CrewWork, bool, error)
	RecordObservations(ctx context.Context, observations []domain.StructureObservation) error
}

type crewThreadReader interface {
	FindCrewThread(ctx context.Context, threadID int64) (domain.CrewThreadOrigin, bool, error)
	ListOpenCrewThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error)
}

type GestureObserver struct {
	txMgr        ports.TxManager
	observations observationStore
	threads      crewThreadReader
	clock        ports.Clock
	logger       *slog.Logger
}

func NewGestureObserver(txMgr ports.TxManager, observations observationStore, clock ports.Clock, logger *slog.Logger) *GestureObserver {
	return &GestureObserver{txMgr: txMgr, observations: observations, clock: clock, logger: logger}
}

func (observer *GestureObserver) SetCrewThreads(threads crewThreadReader) {
	observer.threads = threads
}

func (observer *GestureObserver) ObserveGesture(ctx context.Context, asked domain.AskedGesture) {
	if err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error { return observer.observe(txCtx, asked) }); err != nil {
		observer.logger.ErrorContext(ctx, "the answer of a structure to a gesture is not recorded",
			slog.String("gesture", string(asked.Kind)), slog.Int64("thread_id", asked.Thread), slog.Any("error", err))
	}
}

func (observer *GestureObserver) observe(ctx context.Context, asked domain.AskedGesture) error {
	around, err := observer.observations.ReadGestureSurroundings(ctx, asked)
	if err != nil {
		return err
	}
	if observer.threads != nil && asked.Thread != 0 {
		if around.Origin, _, err = observer.threads.FindCrewThread(ctx, asked.Thread); err != nil {
			return fmt.Errorf("find the plan of thread %d: %w", asked.Thread, err)
		}
	}
	now := observer.clock.Now().UTC()
	for _, crewID := range around.CrewsTouchedBy(asked) {
		work, isWorking, err := observer.observations.ReadCrewWork(ctx, crewID, asked)
		if err != nil {
			return err
		}
		if !isWorking {
			continue
		}
		if observer.threads != nil && asked.NeedsOpenThreads() {
			origins, err := observer.threads.ListOpenCrewThreads(ctx, crewID)
			if err != nil {
				return fmt.Errorf("list the open threads of crew %d: %w", crewID, err)
			}
			work.PlaceOpenThreads(origins, asked.Thread)
		}
		observations := work.Observe(asked, around)
		for index := range observations {
			observations[index].At = now
		}
		if err := observer.observations.RecordObservations(ctx, observations); err != nil {
			return err
		}
	}
	return nil
}
