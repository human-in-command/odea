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

// MoveBlockInput carries parameters for repositioning a block inside a deck.
type MoveBlockInput struct {
	Version    int
	After      *int64
	WithBlocks bool
}

// MoveBlock repositions blockID (and optionally its section or panel contents)
// inside a single database transaction.
func (s *Service) MoveBlock(
	ctx context.Context,
	actor domain.Actor,
	threadID, blockID, actorAgentID int64,
	actorSessionID *int64,
	in MoveBlockInput,
) error {
	now := s.clock.Now().UTC()
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		lock, err := s.stores.BlockMoves.LockBlockDeckAttachment(txCtx, threadID, blockID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
			}
			return err
		}
		if err := s.checkLockedDeckEditableInThread(txCtx, actor, lock); err != nil {
			return err
		}
		if _, err := s.stores.DeckLifecycle.OpenNextRoundIfReviewed(txCtx, lock.DeckID); err != nil {
			return err
		}
		target, err := s.stores.BlockMoves.LoadBlockForMove(txCtx, blockID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
			}
			return err
		}
		if err := checkMoveTarget(target, in); err != nil {
			return err
		}
		ordered, err := s.stores.BlockMoves.ListDeckBlockOrder(txCtx, lock.DeckID)
		if err != nil {
			return err
		}
		reordered, err := planBlockMove(ordered, blockID, in)
		if err != nil {
			return err
		}
		return s.persistBlockMove(txCtx, reordered, blockID, target, actorAgentID, actorSessionID, now)
	})
}

func (s *Service) checkLockedDeckEditableInThread(ctx context.Context, actor domain.Actor, lock contentports.LockedBlockDeck) error {
	if err := s.CanEditDeck(ctx, actor, lock.OwnerAgent); err != nil {
		return err
	}
	return s.checkAttachedDeckEditableInThread(ctx, lock)
}

func (s *Service) checkAttachedDeckEditableInThread(ctx context.Context, lock contentports.LockedBlockDeck) error {
	var originHasActiveGW bool
	if !lock.IsOrigin && lock.OriginID > 0 {
		gw, err := s.ThreadHasActiveGateway(ctx, lock.OriginID)
		if err != nil {
			return err
		}
		originHasActiveGW = gw
	}
	if ref := domain.CanEditAttachedDeck(domain.EditAttachedDeckInput{
		IsOrigin:               lock.IsOrigin,
		AccessMode:             lock.AccessMode,
		OriginThreadID:         lock.OriginID,
		OriginHasActiveGateway: originHasActiveGW,
	}); ref != nil {
		return ref
	}
	return nil
}

func checkMoveTarget(target contentports.BlockMoveTarget, in MoveBlockInput) error {
	if target.DeckArchived != nil {
		return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if target.BlkArchived != nil {
		return domain.Conflict(apiv3.CodeBlockArchived, "Cannot move an archived block.", "Restore the block first.")
	}
	if in.WithBlocks && target.BlkType != string(domain.BlockTypeSection) {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"with_blocks is only valid for a section block.",
			"Move this block without with_blocks, or target a live section block.",
			apiv3.FieldProblem{Name: "with_blocks", Problem: "block is not a section"},
		)
	}
	if in.After != nil && *in.After < 0 {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Block 'after' reference must be 0 or a positive block ID.",
			"Pass 0 to move to the top, or an existing block ID.",
			apiv3.FieldProblem{Name: "after", Problem: "must be >= 0"},
		)
	}
	if in.Version > 0 && in.Version != target.BlkVer {
		return domain.Conflict(apiv3.CodeStaleVersion, fmt.Sprintf("Block version mismatch: expected %d, current is %d.", in.Version, target.BlkVer), "Reload the deck and retry.")
	}
	return nil
}

func planBlockMove(ordered []contentports.BlockOrderRow, blockID int64, in MoveBlockInput) ([]contentports.BlockOrderRow, error) {
	startIdx := -1
	for i, row := range ordered {
		if row.ID == blockID {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return nil, domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
	}
	moving, err := collectMovingBlocks(ordered, startIdx, blockID, in)
	if err != nil {
		return nil, err
	}
	movingSet := make(map[int64]bool, len(moving))
	for _, m := range moving {
		movingSet[m.ID] = true
	}
	if err := checkMoveNotInsideItself(movingSet, in); err != nil {
		return nil, err
	}
	remaining := make([]contentports.BlockOrderRow, 0, len(ordered)-len(moving))
	for _, row := range ordered {
		if !movingSet[row.ID] {
			remaining = append(remaining, row)
		}
	}
	insertAt, err := insertPosition(ordered, remaining, startIdx, blockID, in)
	if err != nil {
		return nil, err
	}
	reordered := make([]contentports.BlockOrderRow, 0, len(ordered))
	reordered = append(reordered, remaining[:insertAt]...)
	reordered = append(reordered, moving...)
	reordered = append(reordered, remaining[insertAt:]...)
	return reordered, nil
}

func collectMovingBlocks(ordered []contentports.BlockOrderRow, startIdx int, blockID int64, in MoveBlockInput) ([]contentports.BlockOrderRow, error) {
	endIdx := startIdx + 1
	if in.WithBlocks {
		for endIdx < len(ordered) && !isLiveSectionOrderRow(ordered[endIdx]) {
			endIdx++
		}
	}
	moving := make([]contentports.BlockOrderRow, endIdx-startIdx)
	copy(moving, ordered[startIdx:endIdx])
	panelID := ordered[startIdx].PanelID
	if panelID != blockID {
		var target int64
		for _, row := range ordered {
			if in.After != nil && row.ID == *in.After {
				target = row.PanelID
			}
		}
		if ref := domain.CheckMoveInPanel(panelID, target); ref != nil {
			return nil, ref
		}
		return moving, nil
	}
	if !in.WithBlocks {
		for _, row := range ordered {
			if row.PanelID == blockID && row.ID != blockID {
				moving = append(moving, row)
			}
		}
	}
	return moving, nil
}

func checkMoveNotInsideItself(movingSet map[int64]bool, in MoveBlockInput) error {
	if in.After == nil || *in.After <= 0 || !movingSet[*in.After] {
		return nil
	}
	msg := "Cannot move a block after itself."
	if in.WithBlocks {
		msg = "A section cannot be placed inside itself."
	}
	return domain.InvalidInput(apiv3.CodeInvalidField, msg, "Choose another target position.", apiv3.FieldProblem{Name: "after", Problem: "invalid target"})
}

func insertPosition(ordered, remaining []contentports.BlockOrderRow, startIdx int, blockID int64, in MoveBlockInput) (int, error) {
	if in.WithBlocks {
		return insertPositionForSection(remaining, in)
	}
	return insertPositionForBlock(ordered, remaining, startIdx, blockID, in)
}

func insertPositionForSection(remaining []contentports.BlockOrderRow, in MoveBlockInput) (int, error) {
	if in.After == nil {
		return len(remaining), nil
	}
	if *in.After == 0 {
		for i, row := range remaining {
			if isLiveSectionOrderRow(row) {
				return i, nil
			}
		}
		return len(remaining), nil
	}
	targetIdx := -1
	for i, row := range remaining {
		if row.ID == *in.After {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 || !isLiveSectionOrderRow(remaining[targetIdx]) {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"When moving a section with its blocks, 'after' must be another live section or 0.",
			"Pass the ID of another live section in this deck, or 0 to move before the first section.",
			apiv3.FieldProblem{Name: "after", Problem: "must be another live section or 0"},
		)
	}
	for j := targetIdx + 1; j < len(remaining); j++ {
		if isLiveSectionOrderRow(remaining[j]) {
			return j, nil
		}
	}
	return len(remaining), nil
}

func insertPositionForBlock(ordered, remaining []contentports.BlockOrderRow, startIdx int, blockID int64, in MoveBlockInput) (int, error) {
	if in.After == nil {
		return len(remaining), nil
	}
	if *in.After == 0 {
		return 0, nil
	}
	insertAt := 0
	found := false
	var target contentports.BlockOrderRow
	for i, row := range remaining {
		if row.ID == *in.After {
			insertAt = i + 1
			target = row
			found = true
		} else if found && ordered[startIdx].PanelID == blockID && row.PanelID == target.PanelID {
			insertAt = i + 1
		}
	}
	if !found {
		return 0, domain.NotFound(apiv3.CodeNotFound, "Reference block not found in this deck.", "Verify the 'after' block ID.")
	}
	return insertAt, nil
}

func (s *Service) persistBlockMove(
	ctx context.Context,
	reordered []contentports.BlockOrderRow,
	blockID int64,
	target contentports.BlockMoveTarget,
	actorAgentID int64,
	actorSessionID *int64,
	now time.Time,
) error {
	newPos := 1
	for i, row := range reordered {
		pos := i + 1
		if row.ID == blockID {
			newPos = pos
		}
		if err := s.stores.BlockMoves.UpdateBlockPosition(ctx, row.ID, pos); err != nil {
			return err
		}
	}
	newVer := target.BlkVer + 1
	if err := s.stores.BlockMoves.BumpMovedBlockVersion(ctx, blockID, newVer, actorAgentID, actorSessionID, now); err != nil {
		return err
	}
	return s.stores.BlockMoves.InsertMoveBlockVersion(ctx, blockID, newVer, target.BlkContent, target.BlkAttID, target.BlkCaption, newPos, target.BlkStatus, actorAgentID, actorSessionID, now)
}

func isLiveSectionOrderRow(row contentports.BlockOrderRow) bool {
	return row.BlkType == string(domain.BlockTypeSection) && !row.Archived
}
