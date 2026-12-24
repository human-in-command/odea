package content

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type roundOpenerStub struct {
	contentports.DeckLifecycleRepository
	opened []int64
}

func (r *roundOpenerStub) OpenNextRoundIfReviewed(_ context.Context, deckID int64) (bool, error) {
	r.opened = append(r.opened, deckID)
	return false, nil
}

func TestOnlyTheAuthorOpensTheNextRound(t *testing.T) {
	t.Parallel()
	for kind, want := range map[domain.ActorKind]int{domain.ActorOperator: 0, domain.ActorSession: 1} {
		lifecycle := &roundOpenerStub{}
		svc := NewService(nil, Stores{DeckLifecycle: lifecycle}, nil, nil, domain.SecretKeyRing{})
		if err := svc.openRoundForAuthor(context.Background(), domain.Actor{Kind: kind}, 4); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(lifecycle.opened) != want {
			t.Errorf("%s opened %d rounds, want %d", kind, len(lifecycle.opened), want)
		}
	}
}
