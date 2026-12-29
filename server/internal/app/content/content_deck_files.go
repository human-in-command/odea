package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// deckFileGroupingWindow is how long after the last file a new file still joins
// the same thread message.
const deckFileGroupingWindow = 5 * time.Minute

// DepositDeckFileInput carries everything required to place an uploaded
// attachment block into a review deck within a transaction.
type DepositDeckFileInput struct {
	Actor         domain.Actor
	Thread        domain.ThreadSummary
	ThreadID      int64
	Deck          domain.Deck
	AgentID       int64
	SessionID     *int64
	WhoName       string
	AttachmentID  int64
	Choices       []domain.DeckChoice
	StoredChoices []byte
	After         *int64
	Beside        bool
	PanelID       *int64
	Caption       *string
	Keep          bool
	OnOtherWriter func(panel domain.Block)
}

// DepositDeckFileResult reports where the deposited file landed and which
// thread system message, if any, reported it.
type DepositDeckFileResult struct {
	BlockID int64
	Round   int
	MsgID   int64
	Grouped bool
}

// DeckFileGroupInput describes a file addition for folding into a prior thread
// message.
type DeckFileGroupInput struct {
	By       string
	WhoName  string
	Title    string
	DeckID   int64
	ThreadID int64
	BlockID  int64
}

// DepositDeckFile locks the deck, advances a reviewed deck to the next round,
// shifts blocks below the target position, inserts the attachment block and its
// initial version, and posts or folds the thread notification when not draft.
func (s *Service) DepositDeckFile(ctx context.Context, in DepositDeckFileInput) (DepositDeckFileResult, error) {
	now := s.clock.Now().UTC()
	var placed DepositDeckFileResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		placed, txErr = s.insertDeckFileInTx(txCtx, in, now)
		return txErr
	})
	if err != nil {
		return DepositDeckFileResult{}, err
	}
	return placed, nil
}

func (s *Service) lockDeckForFile(ctx context.Context, actor domain.Actor, deckID, threadID int64) (string, int, error) {
	lock, err := s.stores.DeckFileInserts.LockDeckAttachmentForFile(ctx, deckID, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", 0, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the deck ID.")
		}
		return "", 0, err
	}
	if err := s.checkLockedDeckEditableInThread(ctx, actor, threadID, lock); err != nil {
		return "", 0, err
	}
	deckState, deckRound, err := s.stores.DeckFileInserts.LockDeckForFile(ctx, deckID)
	if err != nil {
		return "", 0, err
	}
	if deckRound <= 0 {
		deckRound = 1
	}
	round, err := s.openNextVersion(ctx, actor, deckID)
	if err != nil {
		return "", 0, err
	}
	if round > deckRound {
		deckRound, deckState = round, string(domain.DeckStateDraft)
	}
	return deckState, deckRound, nil
}

func (s *Service) insertDeckFileInTx(ctx context.Context, in DepositDeckFileInput, now time.Time) (DepositDeckFileResult, error) {
	deckState, deckRound, err := s.lockDeckForFile(ctx, in.Actor, in.Deck.ID, in.ThreadID)
	if err != nil {
		return DepositDeckFileResult{}, err
	}
	pos, err := s.computeDeckInsertPosition(ctx, in.Deck.ID, in.After)
	if err != nil {
		return DepositDeckFileResult{}, err
	}
	if err := s.stores.DeckFileInserts.ShiftDeckBlocksForFile(ctx, in.Deck.ID, pos); err != nil {
		return DepositDeckFileResult{}, err
	}
	originThreadID := in.Deck.OriginThreadID
	if originThreadID <= 0 {
		originThreadID = in.Deck.ThreadID
	}
	status := domain.UndecidedBlockStatus(in.Choices)
	blockID, err := s.stores.DeckFileInserts.InsertAttachmentBlock(ctx, contentports.InsertAttachmentBlockParams{
		DeckID:         in.Deck.ID,
		OriginThreadID: originThreadID,
		Position:       pos,
		Round:          deckRound,
		AttachmentID:   in.AttachmentID,
		Caption:        in.Caption,
		Status:         status,
		AgentID:        in.AgentID,
		SessionID:      in.SessionID,
		Now:            now,
		StoredChoices:  in.StoredChoices,
		Beside:         in.Beside,
		PanelID:        in.PanelID,
	})
	if err != nil {
		return DepositDeckFileResult{}, err
	}
	if err := s.stores.DeckFileInserts.InsertAttachmentBlockVersion(ctx, contentports.InsertAttachmentBlockVersionParams{
		BlockID:      blockID,
		Round:        deckRound,
		AttachmentID: in.AttachmentID,
		Caption:      in.Caption,
		Position:     pos,
		Status:       status,
		AgentID:      in.AgentID,
		SessionID:    in.SessionID,
		Now:          now,
	}); err != nil {
		return DepositDeckFileResult{}, err
	}
	if in.PanelID != nil {
		if err := s.settlePanelWrite(ctx, panelWrite{blockID: blockID, sessionID: in.SessionID, keep: in.Keep, onOtherWriter: in.OnOtherWriter}); err != nil {
			return DepositDeckFileResult{}, err
		}
		if err := s.askPanelAgainForAuthor(ctx, in.Actor, in.Deck.ID, blockID, in.AgentID, in.SessionID, now); err != nil {
			return DepositDeckFileResult{}, err
		}
	}
	placed := DepositDeckFileResult{BlockID: blockID, Round: deckRound}
	if domain.DeckState(deckState) != domain.DeckStateDraft {
		by := string(domain.EventActorAgent)
		if in.Actor.Kind == domain.ActorOperator {
			by = string(domain.EventActorHuman)
		}
		placed.MsgID, placed.Grouped, err = s.upsertDeckFileAdditionMessage(
			ctx, in.Thread, in.Deck.ID, in.Deck.Title, blockID, in.AgentID, by, in.WhoName, now,
		)
		if err != nil {
			return DepositDeckFileResult{}, err
		}
	}
	return placed, nil
}

func (s *Service) upsertDeckFileAdditionMessage(
	ctx context.Context,
	th domain.ThreadSummary,
	deckID int64,
	deckTitle string,
	blockID int64,
	causedByAgent int64,
	by string,
	whoName string,
	now time.Time,
) (int64, bool, error) {
	candidateID, rawEventData, createdAt, found, err := s.stores.DeckFileMessages.LockLastDeckFileMessage(ctx, th.ID, causedByAgent, deckID)
	if err != nil {
		return 0, false, err
	}
	if found {
		hasIntervening, err := s.stores.DeckFileMessages.HasInterveningThreadMessage(ctx, th.ID, candidateID)
		if err != nil {
			return 0, false, err
		}
		if !hasIntervening {
			updatedRaw, newCount, ok, err := GroupDeckFileEvent(rawEventData, createdAt, now, DeckFileGroupInput{
				By: by, WhoName: whoName, Title: deckTitle, DeckID: deckID, ThreadID: th.ID, BlockID: blockID,
			})
			if err != nil {
				return 0, false, err
			}
			if ok {
				content := formatDeckFileAdditionContent(whoName, newCount, deckTitle)
				if err := s.stores.DeckFileMessages.UpdateGroupedDeckFileMessage(ctx, candidateID, content, updatedRaw); err != nil {
					return 0, false, err
				}
				return candidateID, true, nil
			}
		}
	}

	ev := DeckFilesEvent(DeckFileGroupInput{
		By: by, WhoName: whoName, Title: deckTitle, DeckID: deckID, ThreadID: th.ID, BlockID: blockID,
	}, []int64{blockID}, 1, now)
	event, rawEventData, err := domain.EncodeEventFields(ev)
	if err != nil {
		return 0, false, fmt.Errorf("encode event_data: %w", err)
	}
	content := formatDeckFileAdditionContent(whoName, 1, deckTitle)
	msgID, err := s.stores.ThreadMessages.AppendThreadSystemMessage(ctx, th, &causedByAgent, nil, content, event, rawEventData, now)
	if err != nil {
		return 0, false, err
	}
	return msgID, false, nil
}

func formatDeckFileAdditionContent(whoName string, count int, deckTitle string) string {
	if count == 1 {
		return fmt.Sprintf("%s added 1 file to %q", whoName, deckTitle)
	}
	return fmt.Sprintf("%s added %d files to %q", whoName, count, deckTitle)
}

func DeckFilesEvent(in DeckFileGroupInput, blocks []int64, count int, now time.Time) domain.DocumentEvent {
	return domain.DocumentEvent{
		Actor:      domain.NamedEventActor(in.By, in.WhoName),
		Blocks:     blocks,
		Deck:       true,
		DocumentID: in.DeckID,
		Files:      count,
		LastAt:     now.Format(time.RFC3339Nano),
		ThreadID:   in.ThreadID,
		Title:      in.Title,
	}
}

// GroupDeckFileEvent folds one more file into the event data of the previous
// file message when that message holds a file count, was last touched within
// the grouping window, and is not in the future.
func GroupDeckFileEvent(rawEventData []byte, createdAt, now time.Time, in DeckFileGroupInput) ([]byte, int, bool, error) {
	if len(rawEventData) == 0 {
		return nil, 0, false, nil
	}
	decoded, err := domain.DecodeThreadEvent(string(domain.EventKindDocument), rawEventData, "", "")
	prev, isDocument := decoded.(domain.DocumentEvent)
	if !isDocument || (err != nil && !errors.Is(err, domain.ErrIncompleteEvent)) {
		return nil, 0, false, nil
	}
	prevCount := prev.Files
	gap := now.Sub(lastDeckFileAt(prev.LastAt, createdAt))
	if prevCount < 1 || gap < 0 || gap > deckFileGroupingWindow {
		return nil, 0, false, nil
	}
	newCount := prevCount + 1
	var blocks []int64
	for _, b := range prev.Blocks {
		if b > 0 {
			blocks = append(blocks, b)
		}
	}
	blocks = append(blocks, in.BlockID)
	_, updatedRaw, err := domain.EncodeEventFields(DeckFilesEvent(in, blocks, newCount, now))
	if err != nil {
		return nil, 0, false, fmt.Errorf("encode grouped deck event: %w", err)
	}
	return updatedRaw, newCount, true, nil
}

func lastDeckFileAt(lastAt string, createdAt time.Time) time.Time {
	if lastAt == "" {
		return createdAt.UTC()
	}
	if parsed, err := time.Parse(time.RFC3339Nano, lastAt); err == nil {
		return parsed.UTC()
	}
	if parsed, err := time.Parse(time.RFC3339, lastAt); err == nil {
		return parsed.UTC()
	}
	return createdAt.UTC()
}
