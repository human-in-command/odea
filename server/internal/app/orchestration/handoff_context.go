package orchestration

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type loadedHandoffContext struct {
	threads  []domain.HandoffThreadInventory
	launched []domain.HandoffLaunchedSession
}

func loadHandoffContext(
	ctx context.Context,
	handoffs orchestrationports.HandoffInventoryRepository,
	sessionID, agentID int64,
	now time.Time,
) loadedHandoffContext {
	if handoffs == nil {
		return loadedHandoffContext{}
	}
	var loaded loadedHandoffContext
	if inv, err := handoffs.BuildSessionThreadInventory(ctx, sessionID, agentID, now); err == nil {
		loaded.threads = inv
	}
	if l, err := handoffs.ListAliveSpawnedSessions(ctx, sessionID); err == nil {
		loaded.launched = l
	}
	return loaded
}

// resolveHandoffOriginalContext preserves the launch brief from the root spawn.
// A handoff note is never treated as an original brief.
func (s *Service) resolveHandoffOriginalContext(ctx context.Context, sess domain.SessionDetail) (string, string) {
	role := strings.TrimSpace(sess.Role)
	if s.stores.HandoffContext != nil {
		if originalRole, originalBrief, err := s.stores.HandoffContext.ResolveHandoffOriginalContext(ctx, sess.ID); err == nil {
			if strings.TrimSpace(originalRole) != "" {
				role = strings.TrimSpace(originalRole)
			}
			return role, strings.TrimSpace(originalBrief)
		}
	}
	return role, ""
}

func addOriginalHandoffContext(params map[string]any, role, brief string) {
	if strings.TrimSpace(role) != "" {
		params["original_role"] = strings.TrimSpace(role)
	}
	if strings.TrimSpace(brief) != "" {
		params["original_brief"] = strings.TrimSpace(brief)
	}
}

func (s *Service) buildSuccessorInstruction(
	ctx context.Context,
	sess domain.SessionDetail,
	requesterLabel string,
	note string,
	choice *domain.HandoffChoice,
	fallbackCredit bool,
	now time.Time,
	automatic bool,
) string {
	loaded := loadHandoffContext(ctx, s.stores.HandoffInventory, sess.ID, sess.AgentID, now)
	originalRole, originalBrief := s.resolveHandoffOriginalContext(ctx, sess)
	brief := domain.BuildSuccessorInstruction(domain.HandoffInstructionInput{
		Requester:      requesterLabel,
		Automatic:      automatic,
		OldSession:     sessionDisplayLabel(sess),
		HandoffNote:    note,
		OriginalRole:   originalRole,
		OriginalBrief:  originalBrief,
		Threads:        loaded.threads,
		Choice:         choice,
		Launched:       loaded.launched,
		FallbackCredit: fallbackCredit,
	})
	if s.stores.Authz != nil {
		if inTeam, err := s.stores.Authz.TakesPartInTeamThread(ctx, sess.ID); err == nil && inTeam {
			brief = domain.TeamSessionNotice + "\n\n" + brief
		}
	}
	return brief
}
