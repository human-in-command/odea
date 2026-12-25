package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type draftLifecycleStub struct {
	contentports.DeckLifecycleRepository
}

func (draftLifecycleStub) LockDeckVersion(context.Context, int64) (contentports.DeckVersion, error) {
	return contentports.DeckVersion{State: domain.DeckStateDraft, Round: 2}, nil
}

type pastVerdictStub struct {
	*blockStatusStubRepo
	seen  domain.Block
	saved []domain.DeckRoundAnswer
}

func (r *pastVerdictStub) GetDeckForRound(context.Context, int64, int64, bool, int) (domain.Deck, []domain.DeckRoundSummary, error) {
	return domain.Deck{ID: 5, Blocks: []domain.Block{r.seen}}, nil, nil
}

func (r *pastVerdictStub) SaveRoundAnswer(_ context.Context, a domain.DeckRoundAnswer) error {
	r.saved = append(r.saved, a)
	return nil
}

func TestAChoiceReachesTheVersionOnScreenWhileTheNextIsADraft(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	kept := "kept"
	choices := []domain.DeckChoice{{Key: kept, Label: "Kept"}}
	panel := func(version int) domain.Block {
		return domain.Block{ID: 3, DeckID: 5, Type: "text", Version: version, Choices: choices}
	}
	archived := panel(3)
	archived.ArchivedAt = &now
	for _, c := range []struct {
		name    string
		current domain.Block
		both    bool
	}{
		{"panel unchanged since: the current one takes it too", panel(1), true},
		{"panel edited in the draft: the version read only", panel(2), false},
		{"panel archived in the draft: the version read only", archived, false},
	} {
		repo := &pastVerdictStub{
			blockStatusStubRepo: &blockStatusStubRepo{
				thread: domain.ThreadSummary{ID: 10, State: "open"},
				block:  c.current,
				deck:   domain.Deck{ID: 5, ThreadID: 10, OriginThreadID: 10, IsOrigin: true},
			},
			seen: panel(1),
		}
		svc := NewService(blockStatusStubTx{}, Stores{
			Threads: repo, ThreadAgents: repo, Blocks: repo, Decks: repo, DeckThreadPolicies: repo,
			DeckLifecycle: draftLifecycleStub{}, RoundAnswers: repo,
		}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
		got, err := svc.SetBlockStatus(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 3,
			SetBlockStatusInput{Status: &kept, Version: 1})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(repo.saved) != 1 || repo.saved[0].Round != 1 || got.Status == nil || *got.Status != kept {
			t.Errorf("%s: saved %+v, returned %v", c.name, repo.saved, got.Status)
		}
		if repo.updated != c.both {
			t.Errorf("%s: current panel written=%v", c.name, repo.updated)
		}
	}
}
