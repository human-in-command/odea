package messaging

import (
	"context"
	"fmt"
	"slices"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const ownerLeftOutNote = "The owner was not asked: in a thread of a crew, name the owner to ask them."

func (s *Service) leaveOwnerOut(ctx context.Context, threadID, authorID int64, parts []domain.ThreadParticipant) ([]domain.ThreadParticipant, bool) {
	if s.gestures == nil || !slices.ContainsFunc(parts, func(part domain.ThreadParticipant) bool {
		return isHumanAgentType(part.AgentType) && part.AgentID != authorID
	}) {
		return parts, false
	}
	owner := s.gestures.FindCrewOwner(ctx, threadID)
	if owner == 0 {
		return parts, false
	}
	others := slices.DeleteFunc(slices.Clone(parts), func(part domain.ThreadParticipant) bool {
		return isHumanAgentType(part.AgentType) && part.AgentID != authorID && part.OwnerUserID == owner
	})
	return others, len(others) < len(parts)
}

func noRecipientLeft(threadID int64, isOwnerLeftOut bool) *domain.Refusal {
	if isOwnerLeftOut {
		return domain.InvalidInput(apiv3.CodeRecipientRequired,
			fmt.Sprintf("Only the owner could receive this request in thread %d, and in a thread of a crew they are asked by name.", threadID),
			"Name the owner as the recipient, or post a plain message without 'request'.")
	}
	return domain.InvalidInput(apiv3.CodeRecipientRequired,
		fmt.Sprintf("Thread %d has no other participant to receive this request.", threadID),
		"Invite a recipient to the thread or post a plain message without 'request'.")
}

func (s *Service) noteOwnerLeftOut(ctx context.Context, created *domain.Message, input PostMessageInput) {
	isNamed := len(input.RequestRecipients) > 0 || input.Question || input.Announcement
	if created.Kind != domain.MessageKindRequest || isNamed || created.AuthorAgent == nil {
		return
	}
	parts, err := s.stores.ParticipantReads.ListParticipants(ctx, created.ThreadID)
	if err != nil {
		return
	}
	if _, isLeftOut := s.leaveOwnerOut(ctx, created.ThreadID, *created.AuthorAgent, parts); isLeftOut {
		created.UnwokenNote = joinNotes(created.UnwokenNote, ownerLeftOutNote)
	}
}

func joinNotes(first, second string) string {
	if first == "" {
		return second
	}
	return first + " " + second
}
