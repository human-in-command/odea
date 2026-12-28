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
	kept  []int
	later bool
}

func (r *pastVerdictStub) HasLaterHumanChoice(context.Context, int64, int) (bool, error) {
	return r.later, nil
}

func (r *pastVerdictStub) KeepStatusOnRound(_ context.Context, _ int64, _, round int) error {
	r.kept = append(r.kept, round)
	return nil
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
	recorded := func(served, firstEdit int, revised bool) domain.Block {
		b := panel(served)
		b.RecordedAt, b.FirstEdit, b.Revised = 1, firstEdit, revised
		return b
	}
	archived := panel(3)
	archived.ArchivedAt = &now
	for _, c := range []struct {
		name          string
		current, seen domain.Block
		named         int
		refused, both bool
		later         bool
	}{
		{"panel unchanged since: the current one takes it too", panel(1), recorded(1, 0, false), 1, false, true, false},
		{"panel edited: the version read only", panel(2), recorded(1, 2, true), 1, false, false, false},
		{"a content changed, the number did not: the version read only", panel(1), recorded(1, 0, true), 1, false, false, false},
		{"panel archived: the version read only", archived, recorded(1, 0, false), 1, false, false, false},
		{"the reader changes a choice of theirs, edited since", panel(3), recorded(1, 3, true), 2, false, false, false},
		{"a screen showing the edit of the next version", panel(3), recorded(1, 3, true), 3, true, false, false},
		{"chosen since on the next version, delivered", panel(1), recorded(1, 0, false), 1, false, false, true},
	} {
		repo := &pastVerdictStub{
			blockStatusStubRepo: &blockStatusStubRepo{
				thread: domain.ThreadSummary{ID: 10, State: "open"},
				block:  c.current,
				deck:   domain.Deck{ID: 5, ThreadID: 10, OriginThreadID: 10, IsOrigin: true},
			},
			seen: c.seen, later: c.later,
		}
		svc := NewService(blockStatusStubTx{}, Stores{
			Threads: repo, ThreadAgents: repo, Blocks: repo, Decks: repo, DeckThreadPolicies: repo,
			DeckLifecycle: draftLifecycleStub{}, RoundAnswers: repo,
		}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
		got, _, err := svc.SetBlockStatus(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 3,
			SetBlockStatusInput{Status: &kept, Version: c.named})
		if c.refused {
			if err == nil || len(repo.saved) != 0 || repo.updated {
				t.Errorf("%s: err %v, saved %+v", c.name, err, repo.saved)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(repo.saved) != 1 || repo.saved[0].Round != 1 || got.Status == nil || *got.Status != kept {
			t.Errorf("%s: saved %+v, returned %v", c.name, repo.saved, got.Status)
		}
		if repo.updated != c.both || (c.both && (len(repo.kept) != 1 || repo.kept[0] != 1)) {
			t.Errorf("%s: current panel written=%v on version %v", c.name, repo.updated, repo.kept)
		}
	}
}
