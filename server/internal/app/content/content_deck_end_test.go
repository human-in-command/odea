package content

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type deckEndStub struct {
	*blockStatusStubRepo
	contentports.BreadcrumbRepository
	record domain.Deck
	line   string
}

func (r *deckEndStub) AnsweredDecks(context.Context, []int64) (map[int64]bool, error) {
	return map[int64]bool{}, nil
}

func (r *deckEndStub) GetDeckForRound(context.Context, int64, int64, bool, int) (domain.Deck, []domain.DeckRoundSummary, error) {
	return r.record, nil, nil
}

func (r *deckEndStub) ListAgentThreadSessions(context.Context, int64, int64) ([]*int64, error) {
	return []*int64{nil}, nil
}

func (r *deckEndStub) GetAgentName(context.Context, int64) (string, error) { return "author", nil }

func (r *deckEndStub) InsertDeckBreadcrumb(_ context.Context, _ int64, _ *int64, _, _ int64, line string, _ time.Time) (int64, error) {
	r.line = line
	return 1, nil
}

func TestTheFilingSignalDescribesTheVersionFiledAndNamesTheDraft(t *testing.T) {
	t.Parallel()
	asked := domain.Block{ID: 3, Type: "text", Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}}
	repo := &deckEndStub{
		blockStatusStubRepo: &blockStatusStubRepo{
			thread: domain.ThreadSummary{ID: 10, State: "open"},
			deck: domain.Deck{ID: 5, ThreadID: 10, IsOrigin: true, OwnerAgent: 9, Nature: "decide", Title: "Draft title",
				State: "draft", Round: 2},
		},
		record: domain.Deck{ID: 5, Nature: "decide", Title: "Title read", Blocks: []domain.Block{asked}},
	}
	svc := NewService(blockStatusStubTx{}, Stores{
		Threads: repo, ThreadAgents: repo, Decks: repo, Breadcrumbs: repo, DeckReviews: &deckReviewStubRepo{}, DeckThreadPolicies: repo,
	}, nil, ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})

	if _, err := svc.WarnDeckEnd(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "bob"}, 10, 5, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Title read", "Answered on version 1.", "Version 2 is a draft"} {
		if !strings.Contains(repo.line, want) {
			t.Errorf("signal %q lacks %q", repo.line, want)
		}
	}
}
