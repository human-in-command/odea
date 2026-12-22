package content

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
)

// IsBlockInHumanDeck reports whether blockID belongs to a human-audience deck
// attached to threadID, falling back to detail/deck lookups when needed. The
// caller asks before writing: a failed read refuses the write.
func (s *Service) IsBlockInHumanDeck(ctx context.Context, actor domain.Actor, threadID, blockID int64) (bool, error) {
	audience, err := s.stores.Warnings.GetBlockDeckAudience(ctx, threadID, blockID)
	if err == nil {
		return strings.EqualFold(strings.TrimSpace(audience), "human"), nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return false, domain.Unavailable(err)
	}
	blk, err := s.GetBlockDetail(ctx, actor, threadID, blockID)
	if err != nil {
		return false, unlessAbsent(err)
	}
	deck, err := s.GetDeck(ctx, actor, threadID, blk.DeckID, false)
	if err != nil {
		return false, unlessAbsent(err)
	}
	return strings.EqualFold(strings.TrimSpace(deck.Audience), "human"), nil
}

// unlessAbsent keeps a failure and drops the answers "not found" and "not
// yours": the write that follows refuses those itself.
func unlessAbsent(err error) error {
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden) {
		return nil
	}
	return domain.Unavailable(err)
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
