package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type DocumentPin struct {
	Document domain.Document
	PinnedAt *time.Time
	PinnedBy *string
}

func (s *Service) SetDocumentPin(ctx context.Context, actor domain.Actor, threadID, documentID int64, pinnedByName string, pin bool) (DocumentPin, error) {
	doc, err := s.GetDocument(ctx, actor, threadID, documentID)
	if err != nil {
		return DocumentPin{}, err
	}
	if err := s.CanEditDeck(ctx, actor, threadID, doc.CreatedBy); err != nil {
		return DocumentPin{}, err
	}
	out := DocumentPin{Document: doc}
	if doc.DeckID == nil {
		out.PinnedAt = doc.PinnedAt
		if doc.PinnedBy != "" {
			out.PinnedBy = &doc.PinnedBy
		}
		return out, nil
	}
	if pin {
		now := s.clock.Now().UTC()
		out.PinnedAt, out.PinnedBy = &now, &pinnedByName
	}
	if err := s.PinDocument(ctx, *doc.DeckID, threadID, out.PinnedAt, out.PinnedBy); err != nil {
		return DocumentPin{}, err
	}
	return out, nil
}
