package content

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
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
	humanAgentIDs     []int64
	seenUserID        int64
	filedComment      string
	filedSignalled    bool
	markedSend        bool
	markedExit        bool
	sendState         string
	exitState         string
	insertedMessageID int64
	insertedCalls     int
	insertedContent   string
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

func (r *deckReviewStubRepo) SetDeckStateOnFeedbackSend(_ context.Context, _ int64, state string, _ time.Time) error {
	r.markedSend = true
	r.sendState = state
	return nil
}

func (r *deckReviewStubRepo) SetDeckStateOnReviewExit(_ context.Context, _ int64, state string, _ bool, _ time.Time) error {
	r.markedExit = true
	r.exitState = state
	return nil
}

func (r *deckReviewStubRepo) InsertDeckSystemMessage(_ context.Context, _ domain.ThreadSummary, _ int64, content, _ string, _ []byte, _ time.Time) (int64, error) {
	r.insertedContent = content
	r.insertedCalls++
	return r.insertedMessageID, nil
}

func TestLoadOperatorHumanAgentIDs(t *testing.T) {
	t.Parallel()
	repo := &deckReviewStubRepo{humanAgentIDs: []int64{7, 8, 9}}
	svc := NewService(nil, Stores{DeckReviews: repo}, nil, nil, domain.SecretKeyRing{})

	ids := svc.LoadOperatorHumanAgentIDs(context.Background(), 1, 7)
	if !slices.Equal(ids, []int64{7, 8, 9}) {
		t.Fatalf("unexpected human agent ids: %v", ids)
	}
}

// #1900: a feedback or a review exit on a deck in draft at a later round keeps it a
// draft; a delivered deck is marked reviewed, as before.
func TestDeckFeedbackAndReviewExitStateAfterClose(t *testing.T) {
	cases := []struct {
		name  string
		state string
		round int
		want  string
	}{
		{"draft at a later round", "draft", 3, "draft"},
		{"first draft", "draft", 1, "reviewed"},
		{"ready round", "ready", 3, "reviewed"},
	}
	for _, c := range cases {
		now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
		clk := ports.NewFakeClock(now)
		repo := &deckReviewStubRepo{insertedMessageID: 405}
		svc := NewService(&deckReviewStubTx{}, Stores{DeckReviews: repo, DeckLifecycle: reviewVersionStub{state: domain.DeckState(c.state), round: c.round}}, nil, clk, domain.SecretKeyRing{})
		ev := domain.DocumentEvent{Actor: domain.HumanEventActor("Louis"), Deck: true, DocumentID: 5, ThreadID: 10, Title: "Plan"}
		deck := domain.Deck{ID: 5, IsOrigin: true, Nature: string(domain.DeckNatureDecide), State: c.state, Round: c.round}

		if _, err := svc.SendDeckFeedback(context.Background(), 2, domain.ThreadSummary{ID: 10}, 10, deck, 7, "feedback", ev, domain.DeckAccessModeEdit); err != nil {
			t.Fatalf("%s: unexpected SendDeckFeedback error: %v", c.name, err)
		}
		if repo.sendState != c.want {
			t.Fatalf("%s: feedback state = %q, want %q", c.name, repo.sendState, c.want)
		}
		if _, _, err := svc.FinalizeDeckReviewExit(context.Background(), 2, domain.ThreadSummary{ID: 10}, deck, 7, "", ev, false, domain.DeckAccessModeEdit); err != nil {
			t.Fatalf("%s: unexpected FinalizeDeckReviewExit error: %v", c.name, err)
		}
		if repo.exitState != c.want {
			t.Fatalf("%s: review exit state = %q, want %q", c.name, repo.exitState, c.want)
		}
	}
}

func TestSendDeckFeedbackAndFinalizeReviewExit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	repo := &deckReviewStubRepo{insertedMessageID: 404}
	tx := &deckReviewStubTx{}
	svc := NewService(tx, Stores{DeckReviews: repo, DeckLifecycle: reviewVersionStub{}}, nil, clk, domain.SecretKeyRing{})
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

func TestDeckFeedbackClosesTheRoundFromAnAttachedThread(t *testing.T) {
	cases := []struct {
		name          string
		isOrigin      bool
		effectiveMode string
		wantClosed    bool
	}{
		{"origin, editable", true, domain.DeckAccessModeEdit, true},
		{"attached, editable", false, domain.DeckAccessModeEdit, true},
		{"attached, read-only", false, domain.DeckAccessModeRead, false},
	}
	for _, c := range cases {
		now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
		clk := ports.NewFakeClock(now)
		repo := &deckReviewStubRepo{insertedMessageID: 405}
		svc := NewService(&deckReviewStubTx{}, Stores{DeckReviews: repo, DeckLifecycle: reviewVersionStub{state: "ready", round: 2}}, nil, clk, domain.SecretKeyRing{})
		ev := domain.DocumentEvent{Actor: domain.HumanEventActor("Louis"), Deck: true, DocumentID: 5, ThreadID: 11, Title: "Plan"}
		deck := domain.Deck{ID: 5, ThreadID: 10, IsOrigin: c.isOrigin, Nature: string(domain.DeckNatureDecide), State: "ready", Round: 2}

		if _, err := svc.SendDeckFeedback(context.Background(), 2, domain.ThreadSummary{ID: 11}, 11, deck, 7, "feedback", ev, c.effectiveMode); err != nil {
			t.Fatalf("%s: unexpected SendDeckFeedback error: %v", c.name, err)
		}
		if repo.markedSend != c.wantClosed {
			t.Fatalf("%s: round closed = %v, want %v", c.name, repo.markedSend, c.wantClosed)
		}
		if c.wantClosed && repo.sendState != "reviewed" {
			t.Fatalf("%s: state = %q, want reviewed", c.name, repo.sendState)
		}
		if repo.insertedCalls != 1 {
			t.Fatalf("%s: the answer is posted %d times, want once", c.name, repo.insertedCalls)
		}

		exitRepo := &deckReviewStubRepo{}
		exitSvc := NewService(&deckReviewStubTx{}, Stores{DeckReviews: exitRepo, DeckLifecycle: reviewVersionStub{state: "ready", round: 2}}, nil, clk, domain.SecretKeyRing{})
		if _, _, err := exitSvc.FinalizeDeckReviewExit(context.Background(), 2, domain.ThreadSummary{ID: 11}, deck, 7, "", ev, false, c.effectiveMode); err != nil {
			t.Fatalf("%s: unexpected FinalizeDeckReviewExit error: %v", c.name, err)
		}
		if exitRepo.markedExit != c.wantClosed {
			t.Fatalf("%s: review exit closed = %v, want %v", c.name, exitRepo.markedExit, c.wantClosed)
		}
		if c.wantClosed && exitRepo.exitState != "reviewed" {
			t.Fatalf("%s: review exit state = %q, want reviewed", c.name, exitRepo.exitState)
		}
	}
}

type reviewVersionStub struct {
	contentports.DeckLifecycleRepository
	state domain.DeckState
	round int
}

func (s reviewVersionStub) LockDeckVersion(context.Context, int64) (contentports.DeckVersion, error) {
	return contentports.DeckVersion{State: s.state, Round: s.round}, nil
}

// An answer to version 1, arriving once version 2 is out, leaves version 2 new.
func TestAnswerToAReplacedVersionLeavesTheNextOneAlone(t *testing.T) {
	t.Parallel()
	ev := domain.DocumentEvent{Actor: domain.HumanEventActor("Louis"), Deck: true, DocumentID: 5, ThreadID: 10, Title: "Plan"}
	sent := domain.Deck{ID: 5, IsOrigin: true, State: "ready", Round: 1}
	for _, c := range []struct {
		state domain.DeckState
		round int
		moves bool
		note  string
	}{
		{domain.DeckStateReady, 1, true, ""},
		{domain.DeckStateDraft, 2, true, "Version 2 is a draft not sent yet"},
		{domain.DeckStateReady, 2, false, "Version 2 has been delivered since"},
	} {
		repo := &deckReviewStubRepo{insertedMessageID: 1}
		svc := NewService(&deckReviewStubTx{}, Stores{DeckReviews: repo, DeckLifecycle: reviewVersionStub{state: c.state, round: c.round}},
			nil, ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
		if _, err := svc.SendDeckFeedback(context.Background(), 2, domain.ThreadSummary{ID: 10}, 10, sent, 7, "feedback", ev, domain.DeckAccessModeEdit); err != nil {
			t.Fatalf("send: %v", err)
		}
		if _, _, err := svc.FinalizeDeckReviewExit(context.Background(), 2, domain.ThreadSummary{ID: 10}, sent, 7, "", ev, false, domain.DeckAccessModeEdit); err != nil {
			t.Fatalf("file: %v", err)
		}
		if (repo.seenUserID != 0) != c.moves || repo.markedSend != c.moves || repo.markedExit != c.moves || (repo.filedSignalled) != c.moves {
			t.Errorf("round %d: seen=%d send=%v exit=%v filed=%v", c.round, repo.seenUserID, repo.markedSend, repo.markedExit, repo.filedSignalled)
		}
		if repo.insertedCalls != 1 || !strings.Contains(repo.insertedContent, c.note) {
			t.Errorf("round %d: message %q", c.round, repo.insertedContent)
		}
	}
}
