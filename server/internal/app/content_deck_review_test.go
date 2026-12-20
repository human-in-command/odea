package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type deckReviewStubTx struct{ calls int }

func (tx *deckReviewStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	tx.calls++
	return fn(ctx)
}

func (tx *deckReviewStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	tx.calls++
	return fn(ctx)
}

type deckReviewStubRepo struct {
	ports.ContentRepository
	threadSummary     domain.ThreadSummary
	participant       bool
	humanAgentIDs     []int64
	seenUserID        int64
	filedComment      string
	filedSignalled    bool
	markedSend        bool
	markedExit        bool
	insertedMessageID int64
	insertedCalls     int
}

func (r *deckReviewStubRepo) GetDeckContextThreadSummary(_ context.Context, _ int64) (domain.ThreadSummary, error) {
	return r.threadSummary, nil
}

func (r *deckReviewStubRepo) HasDeckContextThreadParticipant(_ context.Context, _, _ int64) (bool, error) {
	return r.participant, nil
}

func (r *deckReviewStubRepo) ListOperatorHumanAgentIDs(_ context.Context, _ int64) ([]int64, error) {
	return r.humanAgentIDs, nil
}

func (r *deckReviewStubRepo) UpsertDeckReadSeen(_ context.Context, userID, _ int64, _ time.Time) error {
	r.seenUserID = userID
	return nil
}

func (r *deckReviewStubRepo) UpsertDeckReadFiled(_ context.Context, _, _ int64, comment string, signalled bool, _ time.Time) error {
	r.filedComment = comment
	r.filedSignalled = signalled
	return nil
}

func (r *deckReviewStubRepo) MarkDeckReviewedOnFeedbackSend(_ context.Context, _, _ int64, _ time.Time) error {
	r.markedSend = true
	return nil
}

func (r *deckReviewStubRepo) MarkDeckReviewedOnReviewExit(_ context.Context, _, _ int64, _ time.Time) error {
	r.markedExit = true
	return nil
}

func (r *deckReviewStubRepo) InsertDeckSystemMessage(_ context.Context, _ domain.ThreadSummary, _ int64, _, _ string, _ []byte, _ time.Time) (int64, error) {
	r.insertedCalls++
	return r.insertedMessageID, nil
}

func TestReadDeckContextSessionThreadAndHumanAgentIDs(t *testing.T) {
	t.Parallel()
	repo := &deckReviewStubRepo{
		threadSummary: domain.ThreadSummary{ID: 10, Subject: "Review"},
		participant:   false,
		humanAgentIDs: []int64{7, 8, 9},
	}
	svc := NewContentService(nil, repo, nil, nil, domain.SecretKeyRing{})

	_, err := svc.ReadDeckContextSessionThread(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 4}, 10)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 404 {
		t.Fatalf("expected 404 refusal outside scope, got %v", err)
	}

	repo.participant = true
	ts, err := svc.ReadDeckContextSessionThread(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 4}, 10)
	if err != nil || ts.Subject != "Review" {
		t.Fatalf("unexpected thread summary: %+v (err=%v)", ts, err)
	}

	ids := svc.LoadOperatorHumanAgentIDs(context.Background(), 1, 7)
	if !slices.Equal(ids, []int64{7, 8, 9}) {
		t.Fatalf("unexpected human agent ids: %v", ids)
	}
}

func TestSendDeckFeedbackAndFinalizeReviewExit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	repo := &deckReviewStubRepo{insertedMessageID: 404}
	tx := &deckReviewStubTx{}
	svc := NewContentService(tx, repo, nil, clk, domain.SecretKeyRing{})
	ev := domain.DocumentEvent{Actor: domain.HumanEventActor("Louis"), Deck: true, DocumentID: 5, ThreadID: 10, Title: "Plan"}

	msgID, err := svc.SendDeckFeedback(
		context.Background(),
		2,
		domain.ThreadSummary{ID: 10},
		10,
		domain.Deck{ID: 5, IsOrigin: true, Nature: string(domain.DeckNatureDecide)},
		7,
		"feedback",
		ev,
		domain.DeckAccessModeEdit,
	)
	if err != nil || msgID == nil || *msgID != 404 {
		t.Fatalf("unexpected SendDeckFeedback result: msgID=%v err=%v", msgID, err)
	}
	if !repo.markedSend || repo.seenUserID != 2 || tx.calls != 1 {
		t.Fatalf("unexpected SendDeckFeedback state: marked=%v user=%d tx=%d", repo.markedSend, repo.seenUserID, tx.calls)
	}

	exitMsg, comment, err := svc.FinalizeDeckReviewExit(
		context.Background(),
		2,
		domain.ThreadSummary{ID: 10},
		domain.Deck{ID: 5, IsOrigin: false, Nature: string(domain.DeckNatureRead)},
		7,
		"",
		domain.DocumentEvent{},
		false,
		domain.DeckAccessModeRead,
	)
	if err != nil || exitMsg != nil || comment != string(domain.DeckFeedbackCommentRead) {
		t.Fatalf("unexpected FinalizeDeckReviewExit result: msg=%v comment=%q err=%v", exitMsg, comment, err)
	}
	if repo.markedExit || repo.filedComment != string(domain.DeckFeedbackCommentRead) || !repo.filedSignalled || repo.insertedCalls != 1 {
		t.Fatalf("unexpected FinalizeDeckReviewExit state: markedExit=%v filed=%q sig=%v inserts=%d", repo.markedExit, repo.filedComment, repo.filedSignalled, repo.insertedCalls)
	}
}
