package shared

import (
	"cmp"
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
	ListThreadAnswers(ctx context.Context, crewID, threadID int64) ([]domain.CrewAnswer, error)
}

type GestureObserver struct {
	txMgr        ports.TxManager
	observations observationStore
	threads      crewThreadReader
	desk         AgreementDesk
	clock        ports.Clock
	logger       *slog.Logger
}

func NewGestureObserver(txMgr ports.TxManager, observations observationStore, clock ports.Clock, logger *slog.Logger) *GestureObserver {
	return &GestureObserver{txMgr: txMgr, observations: observations, clock: clock, logger: logger}
}

func (observer *GestureObserver) SetCrewThreads(threads crewThreadReader) {
	observer.threads = threads
}

func (observer *GestureObserver) SetAgreementDesk(desk AgreementDesk) {
	observer.desk = desk
}

func (observer *GestureObserver) ObserveGesture(ctx context.Context, asked domain.AskedGesture) error {
	asked.Given = append(asked.Given, agreementsGivenTo(ctx)...)
	var around domain.GestureSurroundings
	if err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		around, err = observer.surroundings(txCtx, asked)
		return err
	}); err != nil {
		observer.logFailure(ctx, asked, err)
		return nil
	}
	var observed []domain.StructureObservation
	var refused, unforeseen *domain.StoppedGesture
	for _, crewID := range around.CrewsTouchedBy(asked) {
		work, err := observer.work(ctx, crewID, asked, around.Origin)
		if err != nil {
			observer.logFailure(ctx, asked, err)
			if work.StopsUnread(asked) {
				return domain.Unavailable(err)
			}
			continue
		}
		if work.CrewID == 0 {
			continue
		}
		stopped := work.Settle(asked, around)
		switch {
		case stopped == nil:
			observed = append(observed, observer.dated(work.Observe(asked, around))...)
		case stopped.Needed == nil:
			refused = cmp.Or(refused, stopped)
			observed = append(observed, observer.dated(stopped.Observed)...)
		default:
			unforeseen = cmp.Or(unforeseen, stopped)
		}
	}
	switch {
	case refused != nil:
		refused.Observed = observed
		return refused
	case unforeseen != nil && !IsObservationDeferred(ctx):
		unforeseen.Observed = observer.dated(unforeseen.Observed)
		return unforeseen
	}
	if !IsObservationDeferred(ctx) {
		observer.record(ctx, asked, observed)
	}
	return nil
}

func (observer *GestureObserver) StopGesture(ctx context.Context, stopped *domain.StoppedGesture, kept domain.KeptGesture) error {
	if len(stopped.Observed) > 0 {
		asked := domain.AskedGesture{Kind: stopped.Observed[0].Gesture, Thread: stopped.Observed[0].ThreadID}
		observer.record(context.WithoutCancel(ctx), asked, stopped.Observed)
	}
	if kept.Asker.Kind == domain.ActorMachine && kept.Asker.SessionID == 0 {
		return stopped.WithoutSession()
	}
	if stopped.Needed == nil || kept.Call == "" || kept.Asker.SessionID == 0 || observer.desk == nil {
		return stopped.WithoutAgreement()
	}
	return observer.desk.AskAgreement(ctx, *stopped.Needed, kept)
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

func (observer *GestureObserver) work(ctx context.Context, crewID int64, asked domain.AskedGesture, origin domain.CrewThreadOrigin) (domain.CrewWork, error) {
	var work domain.CrewWork
	var isWorking bool
	err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		work, isWorking, err = observer.readWork(txCtx, crewID, asked, origin)
		return err
	})
	if err == nil && !isWorking {
		return domain.CrewWork{}, nil
	}
	return work, err
}

func (observer *GestureObserver) dated(observations []domain.StructureObservation) []domain.StructureObservation {
	for index := range observations {
		observations[index].At = observer.clock.Now().UTC()
	}
	return observations
}

func (observer *GestureObserver) record(ctx context.Context, asked domain.AskedGesture, observations []domain.StructureObservation) {
	if len(observations) == 0 {
		return
	}
	observer.logFailure(ctx, asked, observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		return observer.observations.RecordObservations(txCtx, observations)
	}))
}

func (observer *GestureObserver) readWork(ctx context.Context, crewID int64, asked domain.AskedGesture, origin domain.CrewThreadOrigin) (domain.CrewWork, bool, error) {
	work, isWorking, err := observer.observations.ReadCrewWork(ctx, crewID, asked)
	if err != nil || !isWorking || observer.threads == nil {
		return work, isWorking, err
	}
	if asked.NeedsAnswersFor(crewID, origin) {
		if work.Answers, err = observer.threads.ListThreadAnswers(ctx, crewID, asked.Thread); err != nil {
			return work, false, fmt.Errorf("list the answers given in thread %d: %w", asked.Thread, err)
		}
	}
	if !asked.NeedsOpenThreads() {
		return work, true, nil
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
	observer.logger.ErrorContext(ctx, "the rule of a structure could not follow a gesture",
		slog.String("gesture", string(asked.Kind)), slog.Int64("thread_id", asked.Thread), slog.Any("error", err))
}
