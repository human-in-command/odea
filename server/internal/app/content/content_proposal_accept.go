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

// AcceptProposal applies an open proposal to its block in one transaction and
// returns the block ID.
func (s *Service) AcceptProposal(ctx context.Context, actor domain.Actor, threadID, proposalID, agentID int64, sessionID *int64) (int64, []string, error) {
	now := s.clock.Now().UTC()
	var blockID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		target, err := s.lockProposalTarget(txCtx, actor, threadID, proposalID)
		if err != nil {
			return err
		}
		if err := checkProposalAcceptable(actor, agentID, target); err != nil {
			return err
		}
		blockID = target.BlockID
		next := planAcceptedBlock(target, now, agentID, sessionID)
		return s.writeAcceptedProposal(txCtx, proposalID, target, next)
	})
	if err != nil {
		return 0, nil, err
	}
	return blockID, s.warnProposalAuthorBestEffort(ctx, actor, threadID, proposalID, true), nil
}

func proposalNotFound() error {
	return domain.NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
}

// lockProposalTarget locks the deck attachment, then the proposal and its
// block, in the canonical order (deck_threads, then decks/blocks/proposals).
func (s *Service) lockProposalTarget(ctx context.Context, actor domain.Actor, threadID, proposalID int64) (contentports.ProposalAcceptTarget, error) {
	lock, lockErr := s.stores.ProposalAccepts.LockProposalDeck(ctx, threadID, proposalID)
	if lockErr != nil {
		if errors.Is(lockErr, domain.ErrNotFound) {
			return contentports.ProposalAcceptTarget{}, proposalNotFound()
		}
		return contentports.ProposalAcceptTarget{}, lockErr
	}
	// the deck row is locked before its blocks, as every writer does
	if err := s.openRoundForAuthor(ctx, actor, lock.DeckID); err != nil {
		return contentports.ProposalAcceptTarget{}, err
	}
	t, err := s.stores.ProposalAccepts.LoadProposalAcceptTarget(ctx, proposalID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return t, proposalNotFound()
		}
		return t, err
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, []int64{t.ThreadID})
	if err != nil {
		return contentports.ProposalAcceptTarget{}, err
	}
	if !readable[t.ThreadID] {
		return contentports.ProposalAcceptTarget{}, proposalNotFound()
	}
	deckID, err := s.lockedBlockDeckEditable(ctx, actor, threadID, lock, nil, proposalNotFound())
	if err != nil {
		return contentports.ProposalAcceptTarget{}, err
	}
	t.DeckID = deckID
	return t, nil
}

// checkProposalAcceptable refuses, in order: a caller who is neither the block
// owner nor an operator, a closed proposal, an archived deck or block, and a
// block that moved past the version the proposal targets.
func checkProposalAcceptable(actor domain.Actor, actorAgentID int64, t contentports.ProposalAcceptTarget) error {
	if actor.Kind != domain.ActorOperator && actorAgentID != t.BlockOwner {
		return domain.Forbidden(apiv3.RefusalCode("not_owner"), "Only the block owner or a human operator can accept this proposal.", "Ask the block owner.")
	}
	if t.State != "open" {
		return domain.Conflict(apiv3.RefusalCode("proposal_closed"), "This proposal is already closed.", "Reload the proposals list.")
	}
	if t.DeckArchived != nil {
		return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	if t.BlockArchive != nil {
		return domain.Conflict(apiv3.CodeBlockArchived, "This block is archived.", "Restore the block first.")
	}
	if t.BlockVersion != t.VersionBase {
		return domain.Conflict(apiv3.RefusalCode("proposal_stale"), fmt.Sprintf("Block has changed since proposal (v%d vs v%d).", t.BlockVersion, t.VersionBase), "Review the latest block version before deciding.")
	}
	return nil
}

// planAcceptedBlock computes the block row once the proposal is applied: an
// archive marks it archived, an edit replaces the caption of an attachment or
// the content of any other block and reopens a block sent back for rework.
func planAcceptedBlock(t contentports.ProposalAcceptTarget, now time.Time, agentID int64, sessionID *int64) contentports.AcceptedBlockWrite {
	next := contentports.AcceptedBlockWrite{
		BlockID: t.BlockID, Version: t.BlockVersion + 1, Content: t.BlockContent, Caption: t.BlockCaption, Status: t.BlockStatus,
		ActorAgentID: agentID, SessionID: sessionID, At: now,
	}
	if t.Operation == "archive" {
		next.ArchivedAt = &now
		next.ArchivedBy = &agentID
		return next
	}
	if domain.BlockType(t.BlockType) == domain.BlockTypeAttachment {
		next.Caption = t.Caption
	} else if t.Content != nil {
		next.Content = t.Content
	}
	next.Status = requeuedBlockStatus(next.Status)
	return next
}

// writeAcceptedProposal updates the block, records its new version, settles
// its panel and marks the proposal accepted.
func (s *Service) writeAcceptedProposal(ctx context.Context, proposalID int64, t contentports.ProposalAcceptTarget, next contentports.AcceptedBlockWrite) error {
	if err := s.stores.ProposalAccepts.ApplyAcceptedProposalToBlock(ctx, next); err != nil {
		return err
	}
	if err := s.stores.ProposalAccepts.InsertAcceptedProposalVersion(ctx, next, t, proposalID); err != nil {
		return err
	}
	var err error
	if t.Operation == "archive" {
		err = s.stores.BlockPanels.ArchivePanelContents(ctx, t.BlockID, next.ActorAgentID, next.SessionID, next.At)
	} else {
		if err := s.markPanelWritten(ctx, t.BlockID); err != nil {
			return err
		}
		err = s.askPanelAgain(ctx, t.BlockID, next.ActorAgentID, next.SessionID, next.At, sentBack)
	}
	if err != nil {
		return err
	}
	return s.stores.ProposalAccepts.MarkProposalAccepted(ctx, proposalID, next)
}
