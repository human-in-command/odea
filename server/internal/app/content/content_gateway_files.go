package content

import (
	"context"
	"errors"
	"io"
	"slices"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// One refusal for every file the guest may not read, so none tells that a file exists.
var errGuestFileNotFound = domain.NotFound(apiv3.CodeNotFound, "Attachment not found in this thread.", "Verify the attachment ID.")

func (s *Service) OpenGatewayAttachment(ctx context.Context, actor domain.Actor, attID int64) (domain.Attachment, io.ReadCloser, error) {
	gw, err := s.requireGatewayActor(ctx, actor)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	if err := requireGatewayPermission(gw, gw.CanRead(), "reading files"); err != nil {
		return domain.Attachment{}, nil, err
	}
	att, err := s.guestReadableAttachment(ctx, gw, attID)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	rc, err := s.OpenAttachmentObject(ctx, att)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	_ = s.stores.GatewayRuntime.TouchGateway(ctx, gw.ID, s.clock.Now().UTC())
	return att, rc, nil
}

func (s *Service) guestReadableAttachment(ctx context.Context, gw domain.GatewayRecord, attID int64) (domain.Attachment, error) {
	att, found, err := s.liveGatewayAttachment(ctx, gw, attID)
	if err != nil {
		return domain.Attachment{}, err
	}
	if !found {
		return domain.Attachment{}, errGuestFileNotFound
	}
	readable, err := s.stores.GatewayMessages.GatewayFileInReadableMessage(ctx, gw.ThreadID, attID, gw.SinceMessageID)
	if err != nil {
		return domain.Attachment{}, err
	}
	if !readable {
		readable, err = s.guestDocumentHoldsFile(ctx, gw, attID)
		if err != nil {
			return domain.Attachment{}, err
		}
	}
	if !readable {
		return domain.Attachment{}, errGuestFileNotFound
	}
	return att, nil
}

func (s *Service) liveGatewayAttachment(ctx context.Context, gw domain.GatewayRecord, attID int64) (domain.Attachment, bool, error) {
	att, err := s.stores.Attachments.GetAttachment(ctx, gw.ThreadID, attID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Attachment{}, false, nil
	}
	if err != nil || att.ArchivedAt != nil {
		return domain.Attachment{}, false, err
	}
	if err := s.decryptAttachment(&att); err != nil {
		return domain.Attachment{}, false, err
	}
	return att, true, nil
}

func (s *Service) guestDocumentHoldsFile(ctx context.Context, gw domain.GatewayRecord, attID int64) (bool, error) {
	deckIDs, err := s.stores.GatewayMessages.ListGatewayFileDeckIDs(ctx, gw.ThreadID, attID)
	if err != nil {
		return false, err
	}
	for _, deckID := range deckIDs {
		deck, err := s.stores.Decks.GetDeck(ctx, gw.ThreadID, deckID, false)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !deckShowsFile(deck, attID) {
			continue
		}
		number := domain.GuestDeckNumber(deck)
		if deck.LegacyDocumentID != nil {
			number = *deck.LegacyDocumentID
		}
		doc, err := s.guestDocumentByNumber(ctx, gw, number)
		if errors.Is(err, errGuestDocumentNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		if doc.DeckID != nil && *doc.DeckID == deck.ID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) guestDocumentFiles(ctx context.Context, gw domain.GatewayRecord, doc domain.Document) ([]domain.Attachment, error) {
	if doc.DeckID == nil {
		return nil, nil
	}
	deck, err := s.stores.Decks.GetDeck(ctx, gw.ThreadID, *doc.DeckID, false)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []domain.Attachment
	listed := make(map[int64]bool)
	for _, id := range deckFileIDs(deck) {
		if listed[id] {
			continue
		}
		listed[id] = true
		att, found, err := s.liveGatewayAttachment(ctx, gw, id)
		if err != nil {
			return nil, err
		}
		if found {
			files = append(files, att)
		}
	}
	return files, nil
}

func deckFileIDs(deck domain.Deck) []int64 {
	var ids []int64
	for _, b := range deck.Blocks {
		if b.ArchivedAt != nil || b.AttachmentID == nil {
			continue
		}
		if b.Type == "attachment" || b.Type == "file" {
			ids = append(ids, *b.AttachmentID)
		}
	}
	return ids
}

func deckShowsFile(deck domain.Deck, attID int64) bool {
	return slices.Contains(deckFileIDs(deck), attID)
}
