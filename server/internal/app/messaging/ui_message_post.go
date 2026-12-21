package messaging

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// CheckUIPostReferences verifies that any referenced document or reply target
// belongs to threadID.
func (s *Service) CheckUIPostReferences(ctx context.Context, threadID int64, viewingDoc, replyTo *int64) error {
	if viewingDoc != nil {
		exists, err := s.stores.UIPostContext.DocumentInThreadExists(ctx, *viewingDoc, threadID)
		if err != nil || !exists {
			return domain.NotFound(apiv3.CodeNotFound, "Referenced document not found in this thread.", "Verify viewing_doc.")
		}
	}
	if replyTo != nil {
		exists, err := s.stores.UIPostContext.MessageInThreadExists(ctx, *replyTo, threadID)
		if err != nil || !exists {
			return domain.NotFound(apiv3.CodeNotFound, "Referenced reply_to message not found in this thread.", "Verify reply_to.")
		}
	}
	return nil
}

func unknownUIPostRecipient(ref string) error {
	return domain.NotFound(apiv3.CodeUnknownAgent, fmt.Sprintf("Unknown agent %q.", ref), "Verify the 'for' recipient.")
}

// ResolveUIPostRecipient resolves the 'for' target of a human UI message into
// an agent ID and optional session ID.
func (s *Service) ResolveUIPostRecipient(ctx context.Context, actor domain.Actor, threadID int64, teamID *int64, forRef string) (agentID, sessionID *int64, err error) {
	rawFor := strings.TrimSpace(forRef)
	if agID, ok := domain.ParsePublicAgentRef(rawFor); ok {
		ag, sess, findErr := s.stores.UIPostRecipient.FindThreadParticipantByAgent(ctx, threadID, agID)
		if errors.Is(findErr, domain.ErrNotFound) {
			return nil, nil, unknownUIPostRecipient(rawFor)
		}
		if findErr != nil {
			return nil, nil, fmt.Errorf("resolve 'for' agent ref: %w", findErr)
		}
		return &ag, sess, nil
	}
	if strings.HasPrefix(strings.ToLower(rawFor), "dispo:") && teamID != nil && *teamID > 0 {
		avID, parseErr := strconv.ParseInt(strings.TrimSpace(rawFor[len("dispo:"):]), 10, 64)
		if parseErr != nil || avID <= 0 {
			return nil, nil, unknownUIPostRecipient(rawFor)
		}
		ag, sess, findErr := s.stores.UIPostRecipient.FindThreadParticipantByAvailability(ctx, threadID, avID, *teamID)
		if errors.Is(findErr, domain.ErrNotFound) {
			return nil, nil, unknownUIPostRecipient(rawFor)
		}
		if findErr != nil {
			return nil, nil, fmt.Errorf("resolve 'for' dispo ref: %w", findErr)
		}
		return &ag, sess, nil
	}
	parsed, ref := domain.ParseAgentTarget(rawFor)
	if ref != nil {
		return nil, nil, ref
	}
	if parsed.SessionCode != "" {
		ag, sess, findErr := s.stores.UIPostRecipient.FindSessionRecipient(ctx, parsed.SessionCode, actor.PlatformAdmin, actor.UserID)
		if errors.Is(findErr, domain.ErrNotFound) {
			return nil, nil, domain.NotFound(apiv3.CodeUnknownSession, fmt.Sprintf("Unknown session code %q.", parsed.SessionCode), "Verify the 'for' recipient.")
		}
		if findErr != nil {
			return nil, nil, findErr
		}
		return &ag, &sess, nil
	}
	ag, findErr := s.stores.UIPostRecipient.FindAgentRecipient(ctx, parsed.AgentName, parsed.MachineName, actor.PlatformAdmin, actor.UserID)
	if errors.Is(findErr, domain.ErrNotFound) {
		return nil, nil, unknownUIPostRecipient(forRef)
	}
	if findErr != nil {
		return nil, nil, findErr
	}
	return &ag, nil, nil
}

// LookupUserDisplayName returns the user's trimmed display name (falling back
// to login in the repository), or "" if unavailable.
func (s *Service) LookupUserDisplayName(ctx context.Context, userID int64) string {
	if userID <= 0 {
		return ""
	}
	dn, err := s.stores.UIPostContext.GetUserDisplayName(ctx, userID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(dn)
}
