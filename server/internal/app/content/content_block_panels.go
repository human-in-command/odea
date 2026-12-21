package content

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// blockNotFound is the refusal for a block that does not exist or is not attached to the thread.
func blockNotFound() error {
	return domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
}

// lockedBlockDeckEditable turns the result of a deck attachment lock into the
// refusal for `missing` when nothing was found, and checks the deck is
// editable from the thread otherwise.
func (s *Service) lockedBlockDeckEditable(ctx context.Context, actor domain.Actor, lock contentports.LockedBlockDeck, err error, missing error) (int64, error) {
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, missing
		}
		return 0, err
	}
	if err := s.checkLockedDeckEditableInThread(ctx, actor, lock); err != nil {
		return 0, err
	}
	return lock.DeckID, nil
}

// requeuedBlockStatus is the status a block sent back for rework takes again once
// its content changed: the legacy French key is read as the same verdict.
func requeuedBlockStatus(status *string) *string {
	if status != nil && domain.NormalizeDeckChoiceKey(*status) == string(domain.BlockDecisionToRedo) {
		reviewed := string(domain.BlockDecisionToReview)
		return &reviewed
	}
	return status
}

// askPanelAgain asks the decision of a panel again once one of its contents changed, when
// `reopens` says the verdict it received no longer holds. The former verdict stays in
// block_versions. Nothing happens for a block that opens its own panel.
func (s *Service) askPanelAgain(ctx context.Context, contentID, agentID int64, sessionID *int64, now time.Time, reopens func(status string, choices []domain.DeckChoice) bool) error {
	panel, err := s.stores.BlockPanels.LockBlockPanel(ctx, contentID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	choices := domain.ParseDeckChoices(panel.ChoicesRaw)
	if !domain.IsBlockDecided(panel.Status) || !reopens(*panel.Status, choices) {
		return nil
	}
	return s.stores.BlockPanels.ReopenBlockPanel(ctx, panel.ID, domain.UndecidedBlockStatus(choices), agentID, sessionID, now)
}

// sentBack: a verdict that sent the panel back to its author.
func sentBack(status string, choices []domain.DeckChoice) bool {
	return domain.ChoiceResumes(status, choices)
}
