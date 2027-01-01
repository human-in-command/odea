package shared

import (
	"context"
	"fmt"
	"log/slog"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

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

func (observer *GestureObserver) ObserveGesture(ctx context.Context, asked domain.AskedGesture) error {
	var refusal *domain.Refusal
	err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		around, err := observer.surroundings(txCtx, asked)
		if err != nil {
			return err
		}
		for _, crewID := range around.CrewsTouchedBy(asked) {
			if refusal, err = observer.judge(txCtx, crewID, asked, around); err != nil || refusal != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("judge a %s in thread %d: %w", asked.Kind, asked.Thread, err)
	}
	if refusal != nil {
		return refusal
	}
	return nil
}

func (observer *GestureObserver) surroundings(ctx context.Context, asked domain.AskedGesture) (domain.GestureSurroundings, error) {
	around, err := observer.observations.ReadGestureSurroundings(ctx, asked)
	if err != nil || observer.threads == nil || asked.Thread == 0 {
		return around, err
	}
	if around.Origin, _, err = observer.threads.FindCrewThread(ctx, asked.Thread); err != nil {
		return around, fmt.Errorf("find the plan of thread %d: %w", asked.Thread, err)
	}
	return around, nil
}

func (observer *GestureObserver) judge(ctx context.Context, crewID int64, asked domain.AskedGesture, around domain.GestureSurroundings) (*domain.Refusal, error) {
	var work domain.CrewWork
	var isWorking bool
	err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		work, isWorking, err = observer.readWork(txCtx, crewID, asked)
		return err
	})
	if err != nil && work.Mode != domain.CrewObserves {
		return nil, err
	}
	if err != nil || !isWorking {
		observer.logFailure(ctx, asked, err)
		return nil, nil
	}
	observer.logFailure(ctx, asked, observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		observations := work.Observe(asked, around)
		for index := range observations {
			observations[index].At = observer.clock.Now().UTC()
		}
		return observer.observations.RecordObservations(txCtx, observations)
	}))
	return work.Judge(asked, around).GestureRefusal(), nil
}

func (observer *GestureObserver) readWork(ctx context.Context, crewID int64, asked domain.AskedGesture) (domain.CrewWork, bool, error) {
	work, isWorking, err := observer.observations.ReadCrewWork(ctx, crewID, asked)
	if err != nil || !isWorking || observer.threads == nil || !asked.NeedsOpenThreads() {
		return work, isWorking, err
	}
	origins, err := observer.threads.ListOpenCrewThreads(ctx, crewID)
	if err != nil {
		return work, false, fmt.Errorf("list the open threads of crew %d: %w", crewID, err)
	}
	work.PlaceOpenThreads(origins, asked.Thread)
	return work, true, nil
}

func (observer *GestureObserver) logFailure(ctx context.Context, asked domain.AskedGesture, err error) {
	if err == nil {
		return
	}
	observer.logger.ErrorContext(ctx, "the answer of a structure to a gesture is not recorded",
		slog.String("gesture", string(asked.Kind)), slog.Int64("thread_id", asked.Thread), slog.Any("error", err))
}
