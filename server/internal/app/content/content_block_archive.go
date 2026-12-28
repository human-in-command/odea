package content

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// ToggleBlockArchive archives or restores a block in one transaction, then
// refreshes the nature of its deck.
func (s *Service) ToggleBlockArchive(ctx context.Context, actor domain.Actor, threadID, blockID int64, archive bool, version int, agentID int64, sessionID *int64) error {
	now := s.clock.Now().UTC()
	var deckID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		lock, lockErr := s.stores.BlockArchives.LockArchivedBlockDeck(txCtx, threadID, blockID)
		var err error
		deckID, err = s.lockedBlockDeckEditable(txCtx, actor, threadID, lock, lockErr, blockNotFound())
		if err != nil {
			return err
		}
		if err := s.openRoundForAuthor(txCtx, actor, deckID); err != nil {
			return err
		}
		st, err := s.stores.BlockArchives.LoadBlockArchiveState(txCtx, blockID)
		if err != nil {
			return mapBlockNotFound(err)
		}
		if st.DeckRound <= 0 {
			st.DeckRound = 1
		}
		if err := checkBlockArchive(st, archive, version); err != nil {
			return err
		}
		if err := s.writeBlockArchive(txCtx, st, archive, blockID, agentID, sessionID, now); err != nil {
			return err
		}
		return s.askPanelAgainForAuthor(txCtx, actor, deckID, blockID, agentID, sessionID, now)
	})
	if err != nil {
		return err
	}
	return s.RefreshDeckNature(ctx, deckID)
}

func (s *Service) openRoundForAuthor(ctx context.Context, actor domain.Actor, deckID int64) error {
	if actor.Kind == domain.ActorOperator {
		return nil
	}
	_, err := s.openNextVersion(ctx, actor, deckID)
	return err
}

// The reader's own change opens a version only after their answer (#2407).
func (s *Service) openNextVersion(ctx context.Context, actor domain.Actor, deckID int64) (int, error) {
	v, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, deckID)
	if err != nil {
		return 0, err
	}
	if actor.Kind == domain.ActorOperator {
		v.Seen = domain.DeckVersionOpened{}
	}
	if !domain.AuthorChangeOpensVersion(v.State, v.Seen.Opened()) {
		return max(v.Round, 1), nil
	}
	return s.stores.DeckLifecycle.AdvanceDeckToNextRound(ctx, deckID)
}

// checkBlockArchive refuses an archive or restore the locked state does not allow.
func checkBlockArchive(st contentports.BlockArchiveState, archive bool, version int) error {
	if st.DeckArchived != nil {
		return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if version > 0 && version != st.Version {
		return domain.Conflict(apiv3.CodeStaleVersion, "Block version mismatch.", "Reload the deck and retry.")
	}
	if !archive && st.PanelArchived {
		return domain.Conflict(apiv3.CodeBlockArchived, "The panel of this block is archived.", "Restore the block that opens the panel: its contents come back with it.")
	}
	return nil
}

// writeBlockArchive sets the archive state, records the version, and moves the
// contents of the panel the block opens along with it.
func (s *Service) writeBlockArchive(ctx context.Context, st contentports.BlockArchiveState, archive bool, blockID, agentID int64, sessionID *int64, now time.Time) error {
	newVer := st.Version + 1
	op := "archive"
	var archAt *time.Time
	var archBy *int64
	if archive {
		archAt = &now
		archBy = &agentID
	} else {
		op = "restore"
	}
	if err := s.stores.BlockArchives.UpdateBlockArchiveState(ctx, blockID, archAt, archBy, newVer, agentID, sessionID, now); err != nil {
		return err
	}
	if err := s.stores.BlockArchives.InsertBlockArchiveVersion(ctx, blockID, newVer, st.DeckRound, op, st, archive, agentID, sessionID, now); err != nil {
		return err
	}
	// the contents of a panel leave and come back with the block that opens it
	if archive {
		return s.stores.BlockPanels.ArchivePanelContents(ctx, blockID, agentID, sessionID, now)
	}
	if st.Archived != nil {
		return s.stores.BlockPanels.RestorePanelContents(ctx, blockID, agentID, sessionID, *st.Archived, now)
	}
	return nil
}

// mapBlockNotFound turns the repository's not-found sentinel into the refusal
// the caller sees; any other error passes through.
func mapBlockNotFound(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return blockNotFound()
	}
	return err
}
