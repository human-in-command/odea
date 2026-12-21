package content

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

// IsBlockInHumanDeck reports whether blockID belongs to a human-audience deck
// attached to threadID, falling back to detail/deck lookups when needed.
func (s *Service) IsBlockInHumanDeck(ctx context.Context, actor domain.Actor, threadID, blockID int64) bool {
	if audience, err := s.stores.Warnings.GetBlockDeckAudience(ctx, threadID, blockID); err == nil {
		return strings.EqualFold(strings.TrimSpace(audience), "human")
	}
	if blk, err := s.GetBlockDetail(ctx, actor, threadID, blockID); err == nil {
		if deck, derr := s.GetDeck(ctx, actor, threadID, blk.DeckID, false); derr == nil {
			return strings.EqualFold(strings.TrimSpace(deck.Audience), "human")
		}
	}
	return false
}

// WarnProposalAuthor sends a targeted breadcrumb to the author of a decided
// proposal and returns the notified agent names.
func (s *Service) WarnProposalAuthor(ctx context.Context, actor domain.Actor, threadID, proposalID int64, accepted bool) ([]string, error) {
	woken := []string{}
	proposer, err := s.stores.Warnings.GetProposalProposer(ctx, threadID, proposalID)
	if err != nil {
		return woken, err
	}
	name, err := s.WarnAgent(ctx, actor, threadID, proposer.ByAgent, proposer.BySession, func(who, subject string) string {
		return domain.LineProposalDecision(who, proposalID, proposer.BlockID, accepted, threadID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken, nil
}
