package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type answeredLifecycleStub struct {
	contentports.DeckLifecycleRepository
	version             contentports.DeckVersion
	opened, redelivered int
}

func (r *answeredLifecycleStub) LockDeckVersion(context.Context, int64) (contentports.DeckVersion, error) {
	return r.version, nil
}

func (r *answeredLifecycleStub) AdvanceDeckToNextRound(context.Context, int64) (int, error) {
	r.opened++
	return r.version.Round + 1, nil
}

func (r *answeredLifecycleStub) RedeliverDeck(context.Context, int64, int64, *int64, time.Time) error {
	r.redelivered++
	return nil
}

type documentWriteStub struct {
	contentports.DocumentRepository
}

func (documentWriteStub) UpdateDocumentVersion(_ context.Context, _, _ int64, _, _ string, _ *bool, _ int64, _ *int64, _ string, _ time.Time) (domain.Document, error) {
	return domain.Document{}, nil
}

func TestAnsweredDocumentVersionIsTheNextRound(t *testing.T) {
	t.Parallel()
	deckID := int64(4)
	cur := domain.Document{ID: 7, DeckID: &deckID, Title: "Plan", Content: "One"}
	answered := contentports.DeckVersion{State: domain.DeckStateReviewed, Round: 1}
	unopened := contentports.DeckVersion{State: domain.DeckStateReady, Round: 1}
	inHand := contentports.DeckVersion{State: domain.DeckStateReady, Round: 1, Seen: domain.DeckVersionOpened{Read: true}}
	for _, c := range []struct {
		name, content string
		version       contentports.DeckVersion
		next          int
	}{
		{"new text, answered", "Two", answered, 1},
		{"new text, in the reader's hand", "Two", inHand, 1},
		{"new text, never opened", "Two", unopened, 0},
		{"same text", "One", answered, 0},
	} {
		lifecycle := &answeredLifecycleStub{version: c.version}
		svc := NewService(nil, Stores{DeckLifecycle: lifecycle, Documents: documentWriteStub{}}, nil, nil, domain.SecretKeyRing{})
		if _, err := svc.writeDocumentVersion(context.Background(), cur, 1, cur.Title, c.content, nil, 2, 3, "author", time.Now()); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if lifecycle.opened != c.next || lifecycle.redelivered != c.next {
			t.Errorf("%s: opened %d, delivered %d", c.name, lifecycle.opened, lifecycle.redelivered)
		}
	}
}
