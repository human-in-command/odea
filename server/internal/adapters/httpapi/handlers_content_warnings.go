package httpapi

import (
	"context"

	"odea/server/internal/domain"
)

// isHumanReviewingHumanDeck returns true when the human operator is performing
// a mid-review action (verdict or remark) on a deck targeting the human. Such
// intermediate gestures must not wake agents before the final feedback gesture.
func (rt *Router) isHumanReviewingHumanDeck(ctx context.Context, actor domain.Actor, threadID, blockID int64) bool {
	if actor.Kind != domain.ActorOperator || rt.deps.Content == nil {
		return false
	}
	return rt.deps.Content.IsBlockInHumanDeck(ctx, actor, threadID, blockID)
}

// warnBlockAuthor leaves a targeted breadcrumb for the author of a block after a
// mutation by someone else. It is best effort and returns the notified names.
func (rt *Router) warnBlockAuthor(ctx context.Context, actor domain.Actor, threadID, blockID int64, line func(who string, blockID int64, subject string) string) []string {
	woken := []string{}
	if rt.deps.Content == nil {
		return woken
	}
	blk, err := rt.deps.Content.GetBlockDetail(ctx, actor, threadID, blockID)
	if err != nil {
		return woken
	}
	name, err := rt.deps.Content.WarnAgent(ctx, actor, threadID, blk.CreatedBy, blk.CreatedSession, func(who, subject string) string {
		return line(who, blk.ID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken
}

// warnProposer leaves a breadcrumb for the author of a proposal that was just
// accepted or rejected.
func (rt *Router) warnProposer(ctx context.Context, actor domain.Actor, threadID, proposalID int64, accepted bool) []string {
	if rt.deps.Content == nil {
		return []string{}
	}
	woken, err := rt.deps.Content.WarnProposalAuthor(ctx, actor, threadID, proposalID, accepted)
	if err != nil {
		return []string{}
	}
	return woken
}
