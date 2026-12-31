package worker

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type stubQuestionExpiries struct {
	outcomes map[int64]domain.QuestionExpiry
}

func (s stubQuestionExpiries) ListDueQuestionExpiries(context.Context, time.Time, int) ([]int64, error) {
	return []int64{9, 10}, nil
}

func (s stubQuestionExpiries) ExpireQuestion(_ context.Context, id int64, _ time.Time) (domain.QuestionExpiry, bool, error) {
	outcome, found := s.outcomes[id]
	return outcome, found, nil
}

func TestQuestionExpiryTickPublishesAndWakesTheAskingLine(t *testing.T) {
	session := int64(5)
	repo := &stubWorkerRepo{}
	stores := repo.stores()
	stores.QuestionExpiries = stubQuestionExpiries{outcomes: map[int64]domain.QuestionExpiry{
		9:  {ThreadID: 3, RequestID: 9, LineMessageID: 12, AuthorSessionID: &session},
		10: {ThreadID: 4, RequestID: 10, AuthorSessionID: &session},
	}}
	bus := &recordingEventBus{}
	waker := &wakeRecorder{}
	clk := &stubClock{now: time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)}
	svc := newTestService(stubTxManager{}, stores, bus, nil, clk, slog.New(slog.DiscardHandler), Config{})
	svc.SetWarmHibernateOrchestrator(waker, waker, waker)

	if count, err := svc.RunQuestionExpiryTick(context.Background()); count != 2 || err != nil {
		t.Fatalf("tick: %d, %v", count, err)
	}
	if !slices.Equal(waker.lines, []lineWake{{threadID: 3, sessionID: session}}) {
		t.Fatalf("woken lines = %+v, want only the thread that got a line", waker.lines)
	}
}
