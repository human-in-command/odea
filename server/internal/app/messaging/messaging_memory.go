package messaging

// Access of the memory reads to the content of a thread.

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AuthorizeThreadContent admits actor to the content of threadID under the rule
// of the thread reads: a session must participate, from its reading point; an
// operator who sees the thread reads it whole. Every other actor is refused.
func (s *Service) AuthorizeThreadContent(ctx context.Context, actor domain.Actor, threadID int64) (domain.Thread, domain.ThreadReadAccess, error) {
	none := domain.NoThreadReadAccess()
	switch actor.Kind {
	case domain.ActorSession, domain.ActorOperator:
	case domain.ActorMachine:
		return domain.Thread{}, none, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active session header is required to read the memory of a thread.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		)
	default:
		return domain.Thread{}, none, domain.Forbidden(
			apiv3.CodeOutOfScope,
			"This credential does not give access to the memory of a thread.",
			"Read the thread with the access you were given.",
		)
	}
	th, part, err := s.loadAuthorizedThread(ctx, actor, threadID, false)
	if err != nil {
		return domain.Thread{}, none, err
	}
	access := domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}
	switch {
	case part != nil:
		access.ReadsFrom = part.ReadsFrom
	case actor.Kind == domain.ActorSession:
		return domain.Thread{}, none, domain.Forbidden(
			apiv3.CodeNotParticipant,
			fmt.Sprintf("You are not a participant of thread %d.", th.ID),
			"Ask a participant to invite you or join the thread first.",
		)
	}
	return th, access, nil
}
