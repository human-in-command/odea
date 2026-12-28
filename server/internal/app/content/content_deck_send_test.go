package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type sendReads struct {
	contentports.ThreadScopeRepository
	contentports.DeckThreadPolicyRepository
	contentports.DeckThreadLinkRepository
	contentports.RemarkReadRepository
	contentports.SupportRepository

	deck    domain.Deck
	remarks []domain.BlockRemark
	sends   []domain.DeckSend

	unanswered bool
}

type sendDecks struct {
	contentports.DeckReadRepository
	reads *sendReads
}

func (s sendDecks) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return s.reads.deck, nil
}

func (s sendDecks) AnsweredDecks(context.Context, []int64) (map[int64]bool, error) {
	return map[int64]bool{s.reads.deck.ID: !s.reads.unanswered}, nil
}

func (s sendDecks) GetDeckForRound(_ context.Context, _, _ int64, _ bool, round int) (domain.Deck, []domain.DeckRoundSummary, error) {
	past := s.reads.deck
	past.State, past.Round = string(domain.DeckStateReady), round
	return past, nil, nil
}

func (r *sendReads) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, State: "open"}, nil
}

func (r *sendReads) IsUserThreadMember(context.Context, int64, int64) (bool, error) { return true, nil }

func (r *sendReads) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func (r *sendReads) ResolveLegacyDocumentDeckID(context.Context, int64) (int64, error) {
	return 0, domain.ErrNotFound
}

func (r *sendReads) GetDeckThreadLink(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{}, domain.ErrNotFound
}

func (r *sendReads) ListDeckFeedbackSends(context.Context, int64, []int64) ([]domain.DeckSend, error) {
	return r.sends, nil
}

func (r *sendReads) ListOpenHumanDeckRemarks(context.Context, int64, int64, []int64) ([]domain.BlockRemark, error) {
	return r.remarks, nil
}

func newSendService(tx ports.TxManager, repo *deckReviewStubRepo, deck domain.Deck, clk ports.Clock) (*Service, *sendReads) {
	reads := &sendReads{deck: deck}
	round := deck.Round
	return NewService(tx, Stores{
		DeckReviews: repo, DeckLifecycle: reviewVersionStub{state: domain.DeckState(deck.State), round: round},
		Decks: sendDecks{reads: reads}, Threads: reads, DeckThreadPolicies: reads, DeckThreadLinks: reads,
		RemarkReads: reads, Support: reads,
	}, nil, clk, domain.SecretKeyRing{}), reads
}

func stubSend(threadID int64, event domain.DocumentEvent, round *int) DeckFeedbackSend {
	return DeckFeedbackSend{
		Actor:  domain.Actor{Kind: domain.ActorOperator, UserID: 2},
		Thread: domain.ThreadSummary{ID: threadID}, DeckID: 5, HumanAgentID: 7, Round: round,
		Compose: func(domain.Deck, []domain.BlockRemark, string) (string, domain.DocumentEvent) {
			return "feedback", event
		},
	}
}

// #2815: a send with nothing new writes nothing, and each kind of news posts again.
func TestSendDeckFeedbackPostsOnlyNews(t *testing.T) {
	t.Parallel()
	before := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	sentAt, after := before.Add(time.Hour), before.Add(2*time.Hour)
	kept := "kept"
	choice := func(at time.Time) []domain.Block {
		return []domain.Block{{ID: 1, Type: "text", Status: &kept, UpdatedBy: 7, UpdatedAt: at}}
	}
	for _, c := range []struct {
		name  string
		news  func(*sendReads)
		posts bool
	}{
		{"first send, no choice and no remark", func(r *sendReads) { r.sends = nil }, true},
		{"same answer again", func(*sendReads) {}, false},
		{"a changed choice", func(r *sendReads) { r.deck.Blocks = choice(after) }, true},
		{"a new remark", func(r *sendReads) { r.remarks = []domain.BlockRemark{{Round: 1, At: after}} }, true},
		{"a new delivery", func(r *sendReads) { r.deck.ReadyAt = &after }, true},
		{"no recorded answer yet", func(r *sendReads) { r.unanswered = true }, true},
		{"no recorded answer, read-only thread", func(r *sendReads) {
			r.unanswered, r.deck.AccessMode, r.deck.IsOrigin = true, domain.DeckAccessModeRead, false
		}, false},
	} {
		repo := &deckReviewStubRepo{insertedMessageID: 1}
		svc, reads := newSendService(&deckReviewStubTx{}, repo,
			domain.Deck{ID: 5, IsOrigin: true, State: "ready", Round: 1, ReadyAt: &before, Blocks: choice(before)},
			ports.NewFakeClock(after.Add(time.Hour)))
		reads.sends = []domain.DeckSend{{Round: 1, At: sentAt}}
		c.news(reads)

		_, messageID, _, err := svc.SendDeckFeedback(context.Background(), 2, stubSend(10, domain.DocumentEvent{Actor: domain.HumanEventActor("owner"), Deck: true, DocumentID: 5, ThreadID: 10, Title: "Plan"}, nil))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if (messageID != nil) != c.posts || (repo.insertedCalls == 1) != c.posts {
			t.Errorf("%s: message %v, %d inserts, want posted=%v", c.name, messageID, repo.insertedCalls, c.posts)
		}
		if !c.posts && (repo.seenUserID != 0 || repo.markedSend || len(repo.answeredBy) != 0) {
			t.Errorf("%s: wrote seen=%d closed=%v answered=%v", c.name, repo.seenUserID, repo.markedSend, repo.answeredBy)
		}
	}
}

func TestDeckUnsentIsFalseWhereASendCannotPost(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for name, tc := range map[string]struct {
		state      string
		unanswered bool
		archived   bool
		want       bool
	}{
		"never answered":            {state: "open", unanswered: true, want: true},
		"answered, nothing changed": {state: "open"},
		"closed thread":             {state: "closed", unanswered: true},
		"archived deck":             {state: "open", unanswered: true, archived: true},
	} {
		t.Run(name, func(t *testing.T) {
			deck := domain.Deck{ID: 5, ThreadID: 1, IsOrigin: true, State: "ready", Round: 1, Audience: "human"}
			if tc.archived {
				deck.ArchivedAt = &now
			}
			clk := ports.NewFakeClock(now)
			svc, reads := newSendService(&deckReviewStubTx{}, &deckReviewStubRepo{}, deck, clk)
			reads.unanswered = tc.unanswered
			reads.sends = []domain.DeckSend{{Round: 1, At: now}}
			send := stubSend(1, domain.DocumentEvent{}, nil)
			send.Thread.State = tc.state
			unsent, earlier, err := svc.DeckUnsent(context.Background(), send)
			if err != nil || unsent != tc.want || earlier != nil {
				t.Fatalf("unsent %t, earlier %v, err %v, want %t", unsent, earlier, err, tc.want)
			}
		})
	}
}
