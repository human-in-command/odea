package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// RequireDocumentEditor concerns operators only: agents keep the rules of each gesture.
func (s *Service) RequireDocumentEditor(ctx context.Context, actor domain.Actor, threadID int64) error {
	if actor.Kind != domain.ActorOperator {
		return nil
	}
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return err
	}
	member := false
	if thread.Scope == domain.ThreadScopeTeam && thread.TeamID != nil {
		member, err = s.stores.Threads.IsNonGuestTeamMember(ctx, *thread.TeamID, actor.UserID)
		if err != nil {
			return err
		}
	}
	owner := thread.OwnerUserID != nil && *thread.OwnerUserID == actor.UserID
	rel := domain.VisibleThreadRelation(thread.Scope, thread.TeamVisibility, owner, member)
	if !domain.CanPerformThreadAction(domain.ThreadActionEditDocuments, rel) {
		return domain.Forbidden(
			apiv3.CodeThreadNotOperable,
			fmt.Sprintf("Thread %d is not yours: changing its documents is reserved to its owner (personal thread) or to the members of its team (team thread).", threadID),
			"Ask its owner or a member of its team.",
		).WithDetail("thread_id", threadID)
	}
	return nil
}
