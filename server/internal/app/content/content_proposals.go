package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// GetProposalDetail returns a block proposal with its decider name and base
// block version fields, enforcing cross-thread readability.
func (s *Service) GetProposalDetail(ctx context.Context, actor domain.Actor, threadID, proposalID int64) (contentports.ProposalDetailRecord, error) {
	rec, err := s.stores.Proposals.GetProposalDetail(ctx, threadID, proposalID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return contentports.ProposalDetailRecord{}, domain.NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
		}
		return contentports.ProposalDetailRecord{}, err
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, []int64{rec.Proposal.ThreadID})
	if err != nil {
		return contentports.ProposalDetailRecord{}, err
	}
	if !readable[rec.Proposal.ThreadID] {
		return contentports.ProposalDetailRecord{}, domain.NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
	}
	return rec, nil
}

// RejectBlockProposal rejects an open proposal when actor is the block owner or
// a human operator.
func (s *Service) RejectBlockProposal(
	ctx context.Context,
	actor domain.Actor,
	threadID, proposalID, actorAgentID int64,
	actorSessionID *int64,
	reason *string,
) ([]string, error) {
	target, err := s.stores.Proposals.GetProposalForReject(ctx, threadID, proposalID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
		}
		return nil, err
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, []int64{target.ThreadID})
	if err != nil {
		return nil, err
	}
	if !readable[target.ThreadID] {
		return nil, domain.NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
	}
	if actor.Kind != domain.ActorOperator {
		if err := s.CanEditDeck(ctx, actor, threadID, target.Deck.OwnerAgent); err != nil {
			return nil, err
		}
	}
	if err := s.checkAttachedDeckEditableInThread(ctx, target.Deck); err != nil {
		return nil, err
	}
	if actor.Kind != domain.ActorOperator && actorAgentID != target.OwnerAgent {
		return nil, domain.Forbidden(apiv3.RefusalCode("not_owner"), "Only the block owner or a human operator can reject this proposal.", "Ask the block owner.")
	}
	if target.State != domain.ProposalStateOpen {
		return nil, domain.Conflict(apiv3.RefusalCode("proposal_closed"), "This proposal is already closed.", "Reload the proposals list.")
	}
	if err := s.stores.Proposals.RejectBlockProposal(ctx, proposalID, actorAgentID, actorSessionID, s.clock.Now().UTC(), reason); err != nil {
		return nil, err
	}
	return s.warnProposalAuthorBestEffort(ctx, actor, threadID, proposalID, false), nil
}

func (s *Service) WithdrawBlockProposal(
	ctx context.Context,
	threadID, proposalID, actorAgentID int64,
	actorSessionID *int64,
) error {
	target, err := s.stores.Proposals.GetProposalForWithdraw(ctx, threadID, proposalID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
		}
		return err
	}
	if actorAgentID != target.ByAgent {
		return domain.Forbidden(apiv3.CodeNotAuthor, "Only the proposal author can withdraw it.", "Ask the author to withdraw it.")
	}
	if target.State != domain.ProposalStateOpen {
		return domain.Conflict(apiv3.RefusalCode("proposal_closed"), "This proposal is already closed.", "Reload the proposals list.")
	}
	return s.stores.Proposals.WithdrawBlockProposal(ctx, proposalID, actorAgentID, actorSessionID, s.clock.Now().UTC())
}
