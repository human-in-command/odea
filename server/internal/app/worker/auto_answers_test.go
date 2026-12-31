package worker

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type stubAutoAnswers struct {
	facts domain.AutoAnswerFacts
	sends []domain.AutoAnswerSend
}

func (s *stubAutoAnswers) ListAutoAnswerCandidates(context.Context, time.Time, int) ([]int64, error) {
	return []int64{s.facts.RequestID}, nil
}

func (s *stubAutoAnswers) SendAutoAnswerTx(_ context.Context, id int64, decide func(domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool)) (domain.AutoAnswerSent, bool, error) {
	send, ok := decide(s.facts)
	if !ok {
		return domain.AutoAnswerSent{}, false, nil
	}
	s.sends = append(s.sends, send)
	return domain.AutoAnswerSent{RequestID: id, ThreadID: 3, ReplyMessageID: 12, Content: send.Content, AuthorSessionID: s.facts.AuthorSessionID}, true, nil
}

type lineWake struct {
	threadID, sessionID int64
}

type wakeRecorder struct {
	fakeWarmHibernateOrchestrator
	lines []lineWake
}

func (w *wakeRecorder) WakeHibernatedLineOfSession(_ context.Context, threadID, sessionID int64) (int, error) {
	w.lines = append(w.lines, lineWake{threadID: threadID, sessionID: sessionID})
	return 1, nil
}

func TestAutoAnswerTick(t *testing.T) {
	posted := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	zero, session := 0, int64(5)
	store := &stubAutoAnswers{facts: domain.AutoAnswerFacts{
		RequestID: 9, ThreadID: 3, ThreadState: domain.ThreadStateOpen, AskedUserID: 7, CreatedAt: posted,
		Options: []string{"yes", "no"}, Recommended: &zero, Confidences: []int{95, 5},
		Stakes: apiv3.CardStakesNone, Pending: true,
		Global:       domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom90, SetAt: posted.Add(-time.Hour)},
		AuthorUserID: 7, AuthorAgentType: "claude-code", AuthorSessionID: &session,
	}}
	// The server starts hours after the card: it leaves one delay later.
	start := posted.Add(3 * time.Hour)
	clk := &stubClock{now: start}
	repo := &stubWorkerRepo{}
	stores := repo.stores()
	stores.AutoAnswers = store
	bus := &recordingEventBus{}
	waker := &wakeRecorder{}
	svc := newTestService(stubTxManager{}, stores, bus, nil, clk, slog.New(slog.DiscardHandler),
		Config{AutoAnswerNotBefore: start.Add(domain.AutoAnswerDelay)})
	svc.SetWarmHibernateOrchestrator(waker, waker, waker)

	if n, err := svc.RunAutoAnswerTick(context.Background()); n != 0 || err != nil || len(store.sends) != 0 {
		t.Fatalf("at the start: %d, %v", n, err)
	}
	clk.now = start.Add(domain.AutoAnswerDelay)
	if n, err := svc.RunAutoAnswerTick(context.Background()); n != 1 || err != nil {
		t.Fatalf("one delay later: %d, %v", n, err)
	}
	if got := store.sends[0]; got.Option != 0 || !strings.HasPrefix(got.Content, "Automatic answer") || got.Result != got.Content {
		t.Fatalf("send = %+v", got)
	}
	if len(bus.events) == 0 || bus.events[0].Type != "message.created" {
		t.Fatalf("events = %+v", bus.events)
	}
	// Not the person speaking: the line of the asking session wakes, in its thread only.
	if len(waker.lines) != 1 || waker.lines[0] != (lineWake{threadID: 3, sessionID: session}) {
		t.Fatalf("wakes = %+v, want the line of session %d in thread 3", waker.lines, session)
	}
}
