package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type DepositDocumentInput struct {
	Title    string
	Content  string
	Audience string
	Display  string
	Pinned   bool
}

type ReplaceDocumentInput struct {
	Title   *string
	Content string
	Pinned  *bool
}

type ReplaceDocumentResult struct {
	Document  domain.Document
	Unchanged bool
	MessageID *int64
}

// Passed next to the write it documents so both share one transaction.
type DocumentSystemEvent struct {
	CausedByAgent int64
	Content       string
	EventData     json.RawMessage
	Now           time.Time
}

// A nil archivedAt restores it. The markers and the system message share one transaction.
func (s *Service) ArchiveDocument(
	ctx context.Context,
	threadID, docID int64,
	archivedAt *time.Time,
	archivedBy *string,
	msg DocumentSystemEvent,
) (int64, error) {
	var msgID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.Documents.SetDocumentArchived(txCtx, threadID, docID, archivedAt, archivedBy); err != nil {
			return err
		}
		thread, err := s.stores.Threads.GetThreadSummary(txCtx, threadID)
		if err != nil {
			return err
		}
		causedByAgent := msg.CausedByAgent
		id, err := s.stores.ThreadMessages.AppendThreadSystemMessage(txCtx, thread, &causedByAgent, nil, msg.Content, "document", msg.EventData, msg.Now)
		if err != nil {
			return err
		}
		msgID = id
		return nil
	})
	if err != nil {
		return 0, err
	}
	return msgID, nil
}

// The deck and its thread link move in one transaction; an error never answers a success.
func (s *Service) PinDocument(ctx context.Context, deckID, threadID int64, pinnedAt *time.Time, pinnedBy *string) error {
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.stores.DeckMetadata.SetDeckPinnedForThread(txCtx, deckID, threadID, pinnedAt, pinnedBy)
	})
}

func (s *Service) DepositDocument(ctx context.Context, actor domain.Actor, threadID int64, in DepositDocumentInput) (domain.Document, error) {
	thread, err := s.requireThreadWritableSession(ctx, actor, threadID)
	if err != nil {
		return domain.Document{}, err
	}
	title, ref := domain.ValidateDocumentTitle(in.Title)
	if ref != nil {
		return domain.Document{}, ref
	}
	content, ref := domain.ValidateDocumentContent(in.Content)
	if ref != nil {
		return domain.Document{}, ref
	}
	audience, ref := domain.NormalizeAudience(in.Audience)
	if ref != nil {
		return domain.Document{}, ref
	}

	now := s.clock.Now().UTC()
	sessID := actor.SessionID
	agentID := actor.AgentID

	var doc domain.Document
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		created, err := s.stores.Documents.CreateDocument(txCtx, domain.Document{
			ThreadID:       threadID,
			Title:          title,
			Content:        content,
			CreatedBy:      agentID,
			CreatedSession: &sessID,
			Audience:       audience,
		}, in.Pinned, actor.Handle(), now)
		if err != nil {
			return err
		}
		docID := created.ID
		msgText := fmt.Sprintf("Document %q deposited by %s", title, actor.Handle())
		ev, evData, err := domain.EncodeEventFields(domain.DocumentEvent{
			Actor:      domain.AgentEventActor(actor.Handle()),
			DocumentID: docID,
			ThreadID:   threadID,
			Title:      title,
		})
		if err != nil {
			return err
		}
		if _, err := s.stores.ThreadMessages.AppendThreadMessage(
			txCtx, thread, "system", nil, nil, &agentID, &sessID, msgText, &docID, &ev, evData, now,
		); err != nil {
			return err
		}
		doc = created
		return nil
	})
	if err != nil {
		return domain.Document{}, err
	}
	return doc, nil
}

func (s *Service) ReplaceDocumentVersion(ctx context.Context, actor domain.Actor, threadID, docID int64, in ReplaceDocumentInput) (ReplaceDocumentResult, error) {
	thread, err := s.requireThreadWritableSession(ctx, actor, threadID)
	if err != nil {
		return ReplaceDocumentResult{}, err
	}
	content, ref := domain.ValidateDocumentContent(in.Content)
	if ref != nil {
		return ReplaceDocumentResult{}, ref
	}
	var nextTitle string
	if in.Title != nil {
		t, ref := domain.ValidateDocumentTitle(*in.Title)
		if ref != nil {
			return ReplaceDocumentResult{}, ref
		}
		nextTitle = t
	}

	now := s.clock.Now().UTC()
	sessID := actor.SessionID
	agentID := actor.AgentID

	var res ReplaceDocumentResult
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		cur, err := s.replaceDocumentCurrent(txCtx, actor, threadID, docID, in)
		if err != nil {
			return err
		}
		title := cur.Title
		if nextTitle != "" {
			title = nextTitle
		}
		if title == cur.Title && content == cur.Content && in.Pinned == nil {
			res = ReplaceDocumentResult{Document: cur, Unchanged: true}
			return nil
		}
		updated, err := s.writeDocumentVersion(txCtx, cur, threadID, title, content, in.Pinned, actor, now)
		if err != nil {
			return err
		}
		msgID, err := s.appendDocumentVersionMessage(txCtx, thread, actor, agentID, sessID, updated, now)
		if err != nil {
			return err
		}
		res = ReplaceDocumentResult{
			Document:  updated,
			Unchanged: false,
			MessageID: &msgID,
		}
		return nil
	})
	if err != nil {
		return ReplaceDocumentResult{}, shared.TraceStoppedGesture(ctx, s.gestures, err)
	}
	return res, nil
}

func (s *Service) writeDocumentVersion(ctx context.Context, cur domain.Document, threadID int64, title, content string, pinned *bool, actor domain.Actor, now time.Time) (domain.Document, error) {
	opened := false
	if cur.DeckID != nil && (title != cur.Title || content != cur.Content) {
		v, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, *cur.DeckID)
		if err != nil {
			return domain.Document{}, err
		}
		// no `ready` step for a replaced document
		if opened = domain.AuthorChangeOpensVersion(v.State, v.Seen.Opened()); opened {
			if _, err := s.stores.DeckLifecycle.AdvanceDeckToNextRound(ctx, *cur.DeckID); err != nil {
				return domain.Document{}, err
			}
		}
	}
	updated, err := s.stores.Documents.UpdateDocumentVersion(ctx, threadID, cur.ID, title, content, pinned, actor.AgentID, &actor.SessionID, actor.Handle(), now)
	if err != nil || !opened {
		return updated, err
	}
	if err := s.stores.DeckLifecycle.RedeliverDeck(ctx, *cur.DeckID, actor.AgentID, &actor.SessionID, now); err != nil {
		return domain.Document{}, err
	}
	return updated, s.observeRedelivery(ctx, actor, threadID, *cur.DeckID)
}

func (s *Service) replaceDocumentCurrent(ctx context.Context, actor domain.Actor, threadID, docID int64, in ReplaceDocumentInput) (domain.Document, error) {
	cur, err := s.stores.Documents.GetDocument(ctx, threadID, docID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Document{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID and thread ID.")
		}
		return domain.Document{}, err
	}
	if cur.DeckID != nil {
		if err := s.checkDeckEditableInThreadTx(ctx, actor, threadID, *cur.DeckID, in.Pinned != nil); err != nil {
			return domain.Document{}, err
		}
	} else if err := s.CanEditDeck(ctx, actor, threadID, cur.CreatedBy); err != nil {
		return domain.Document{}, err
	}
	if cur.ArchivedAt != nil {
		return domain.Document{}, domain.Conflict(
			apiv3.CodeDocumentArchived,
			"Cannot version an archived document.",
			"Restore the document before publishing a new version.",
		)
	}
	return cur, nil
}

func (s *Service) appendDocumentVersionMessage(ctx context.Context, thread domain.ThreadSummary, actor domain.Actor, agentID, sessID int64, updated domain.Document, now time.Time) (int64, error) {
	dID := updated.ID
	msgText := fmt.Sprintf("%s updated %q (v%d)", actor.Handle(), updated.Title, updated.Version)
	version := updated.Version
	ev, evData, err := domain.EncodeEventFields(domain.DocumentEvent{
		Actor:      domain.AgentEventActor(actor.Handle()),
		DocumentID: dID,
		ThreadID:   thread.ID,
		Title:      updated.Title,
		Version:    &version,
	})
	if err != nil {
		return 0, err
	}
	return s.stores.ThreadMessages.AppendThreadMessage(
		ctx, thread, "system", nil, nil, &agentID, &sessID, msgText, &dID, &ev, evData, now,
	)
}

func (s *Service) ListDocuments(ctx context.Context, actor domain.Actor, threadID int64, includeArchived bool, limit int) ([]domain.Document, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return nil, err
	}
	docs, err := s.stores.Documents.ListDocuments(ctx, threadID, includeArchived, clampLimit(limit))
	if err != nil {
		return nil, err
	}
	hidden, err := s.hiddenItems(ctx, actor, threadID, domain.ThreadItemDocument, documentIDsOf(docs))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(docs, func(doc domain.Document) bool { return isHiddenItem(hidden, doc.ID) }), nil
}

func (s *Service) GetDocument(ctx context.Context, actor domain.Actor, threadID, docID int64) (domain.Document, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return domain.Document{}, err
	}
	doc, err := s.stores.Documents.GetDocument(ctx, threadID, docID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Document{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return domain.Document{}, err
	}
	return doc, nil
}
