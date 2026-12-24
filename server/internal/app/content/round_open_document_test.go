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
	answered            bool
	opened, redelivered int
}

func (r *answeredLifecycleStub) OpenNextRoundIfReviewed(context.Context, int64) (bool, error) {
	r.opened++
	return r.answered, nil
}

func (r *answeredLifecycleStub) MarkDeckReady(context.Context, int64, int64, int64, *int64, time.Time) (domain.Deck, int, int, error) {
	r.redelivered++
	return domain.Deck{}, 0, 0, nil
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
	for _, c := range []struct {
		name, content string
		answered      bool
		opened, ready int
	}{
		{"new text, answered", "Two", true, 1, 1},
		{"new text, not answered", "Two", false, 1, 0},
		{"same text", "One", true, 0, 0},
	} {
		lifecycle := &answeredLifecycleStub{answered: c.answered}
		svc := NewService(nil, Stores{DeckLifecycle: lifecycle, Documents: documentWriteStub{}}, nil, nil, domain.SecretKeyRing{})
		if _, err := svc.writeDocumentVersion(context.Background(), cur, 1, cur.Title, c.content, nil, 2, 3, "author", time.Now()); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if lifecycle.opened != c.opened || lifecycle.redelivered != c.ready {
			t.Errorf("%s: opened %d, delivered %d", c.name, lifecycle.opened, lifecycle.redelivered)
		}
	}
}
