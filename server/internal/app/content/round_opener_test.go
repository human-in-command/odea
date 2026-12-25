package content

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type roundOpenerStub struct {
	contentports.DeckLifecycleRepository
	version  contentports.DeckVersion
	advanced int
}

func (r *roundOpenerStub) LockDeckVersion(context.Context, int64) (contentports.DeckVersion, error) {
	return r.version, nil
}

func (r *roundOpenerStub) AdvanceDeckToNextRound(context.Context, int64) (int, error) {
	r.advanced++
	return r.version.Round + 1, nil
}

func TestOnlyTheAuthorOpensTheNextRound(t *testing.T) {
	t.Parallel()
	inHand := contentports.DeckVersion{State: domain.DeckStateReady, Round: 1, Seen: domain.DeckVersionOpened{Read: true}}
	for kind, want := range map[domain.ActorKind]int{domain.ActorOperator: 0, domain.ActorSession: 1} {
		lifecycle := &roundOpenerStub{version: inHand}
		svc := NewService(nil, Stores{DeckLifecycle: lifecycle}, nil, nil, domain.SecretKeyRing{})
		if err := svc.openRoundForAuthor(context.Background(), domain.Actor{Kind: kind}, 4); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if lifecycle.advanced != want {
			t.Errorf("%s opened %d versions, want %d", kind, lifecycle.advanced, want)
		}
	}
}
