package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ResolveRemark resolves or reopens remarkID when actor is the remark author,
// the block owner, or an operator. already is true when no change was needed.
func (s *Service) ResolveRemark(
	ctx context.Context,
	actor domain.Actor,
	actorAgentID int64,
	whoName string,
	threadID, remarkID int64,
	resolve bool,
) (domain.BlockRemark, bool, error) {
	target, err := s.stores.RemarkResolves.GetRemarkForResolution(ctx, threadID, remarkID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.BlockRemark{}, false, domain.NotFound(apiv3.CodeNotFound, "Remark not found.", "Verify the remark ID.")
		}
		return domain.BlockRemark{}, false, err
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, []int64{target.Remark.ThreadID})
	if err != nil {
		return domain.BlockRemark{}, false, err
	}
	if !readable[target.Remark.ThreadID] {
		return domain.BlockRemark{}, false, domain.NotFound(apiv3.CodeNotFound, "Remark not found.", "Verify the remark ID.")
	}
	if err := s.checkAttachedDeckEditableInThread(ctx, target.Deck); err != nil {
		return domain.BlockRemark{}, false, err
	}
	if target.DeckArchived != nil {
		return domain.BlockRemark{}, false, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if actor.Kind != domain.ActorOperator {
		owner := target.DeckOwner
		if target.BlockOwner != nil {
			owner = *target.BlockOwner
		}
		if actorAgentID != target.Remark.ByAgent && actorAgentID != owner {
			return domain.BlockRemark{}, false, domain.Forbidden(apiv3.CodeNotAuthor, "Only the remark author or block owner can resolve or reopen this remark.", "Ask the author or an operator.")
		}
	}
	rm := target.Remark
	already := (resolve && rm.ResolvedAt != nil) || (!resolve && rm.ResolvedAt == nil)
	if already {
		return rm, true, nil
	}
	if resolve {
		now := s.clock.Now().UTC()
		if err := s.stores.RemarkResolves.ResolveBlockRemark(ctx, remarkID, whoName, now); err != nil {
			return domain.BlockRemark{}, false, err
		}
		rm.ResolvedAt = &now
		rm.ResolvedBy = whoName
		return rm, false, nil
	}
	if err := s.stores.RemarkResolves.ReopenBlockRemark(ctx, remarkID); err != nil {
		return domain.BlockRemark{}, false, err
	}
	rm.ResolvedAt = nil
	rm.ResolvedBy = ""
	return rm, false, nil
}
