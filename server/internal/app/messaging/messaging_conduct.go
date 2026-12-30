package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// evaluateLongReminder returns the too_long conduct reminder and whether the
// thread has at least one human participant. Agent-only threads never emit
// too_long reminders.
func (s *Service) evaluateLongReminder(
	ctx context.Context,
	threadID int64,
	kind string,
	contentLen int,
	hasSummary bool,
) (*domain.ConductReminder, bool, error) {
	parts, err := s.stores.ParticipantReads.ListParticipants(ctx, threadID)
	if err != nil {
		return nil, false, err
	}
	hasHuman := false
	for _, p := range parts {
		if isHumanAgentType(p.AgentType) {
			hasHuman = true
			break
		}
	}
	if !hasHuman {
		return nil, false, nil
	}
	return domain.LongReminder(kind, contentLen, hasSummary, s.conduct.LongOver), true, nil
}

// createReactionBreadcrumb records the reaction notification breadcrumb for
// the message author's session when a human reacts so human signals still wake listeners.
func (s *Service) createReactionBreadcrumb(
	ctx context.Context,
	threadID int64,
	msg domain.Message,
	fromAgentID int64,
	handle, emoji string,
	now time.Time,
) error {
	line := domain.ReactionNotificationLine(handle, emoji, msg.ID, msg.Content)
	toAgent, toSession := *msg.AuthorAgent, msg.AuthorSession
	if msg.AuthorSession != nil {
		chain, err := s.stores.Reactions.DoneSessionChain(ctx, *msg.AuthorSession)
		if err != nil {
			return err
		}
		if target, ok := domain.SessionToTell(chain); ok {
			toAgent, toSession = target.AgentID, target.SessionID
		}
	}
	_, err := s.stores.Conduct.CreateBreadcrumb(ctx, domain.Breadcrumb{
		ToAgent:   toAgent,
		ThreadID:  &threadID,
		Kind:      domain.BreadcrumbKindReaction,
		Line:      line,
		FromAgent: &fromAgentID,
		CreatedAt: now,
		ToSession: toSession,
	})
	return err
}
