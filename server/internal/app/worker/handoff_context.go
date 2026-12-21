package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type loadedHandoffContext struct {
	threads  []domain.HandoffThreadInventory
	launched []domain.HandoffLaunchedSession
}

func loadHandoffContext(
	ctx context.Context,
	ctxRepo workerports.CreditHandoffContextRepository,
	sessionID, agentID int64,
	now time.Time,
) loadedHandoffContext {
	if ctxRepo == nil {
		return loadedHandoffContext{}
	}
	var loaded loadedHandoffContext
	if inv, err := ctxRepo.BuildSessionThreadInventory(ctx, sessionID, agentID, now); err == nil {
		loaded.threads = inv
	}
	if l, err := ctxRepo.ListAliveSpawnedSessions(ctx, sessionID); err == nil {
		loaded.launched = l
	}
	return loaded
}

func resolveRescueOriginalContext(ctx context.Context, ctxRepo workerports.CreditHandoffContextRepository, sess workerports.CreditSession) (string, string) {
	role, brief := sess.Role, sess.LaunchBrief
	if ctxRepo == nil {
		return role, brief
	}
	resolvedRole, resolvedBrief, err := ctxRepo.ResolveHandoffOriginalContext(ctx, sess.SessionID)
	if err != nil {
		return role, brief
	}
	if strings.TrimSpace(resolvedRole) != "" {
		role = resolvedRole
	}
	if strings.TrimSpace(resolvedBrief) != "" {
		brief = resolvedBrief
	}
	return role, brief
}

// buildRescueHandoffInstruction builds the emergency successor instruction for
// a credit-exhaustion relaunch, enriching it with the original role/brief when the repository can resolve them.
func (s *Service) buildRescueHandoffInstruction(
	ctx context.Context,
	sess workerports.CreditSession,
	cause domain.UnavailableCause,
	targetTool, targetModel, reasoning string,
	now time.Time,
) string {
	loaded := loadHandoffContext(ctx, s.stores.CreditHandoffCtx, sess.SessionID, sess.AgentID, now)

	choice := &domain.HandoffChoice{
		Tool: targetTool,
	}
	if targetModel != "" {
		m := targetModel
		choice.Model = &m
	}
	if reasoning != "" {
		r := reasoning
		choice.Reasoning = &r
	}
	oldLabel := fmt.Sprintf("%s@%s#%s", sess.AgentName, sess.MachineName, sess.Code)
	originalRole, originalBrief := resolveRescueOriginalContext(ctx, s.stores.CreditHandoffCtx, sess)
	return domain.BuildSuccessorInstruction(domain.HandoffInstructionInput{
		Requester:      "Odea",
		OldSession:     oldLabel,
		OriginalRole:   originalRole,
		OriginalBrief:  originalBrief,
		EmergencyCause: cause,
		Threads:        loaded.threads,
		Choice:         choice,
		Launched:       loaded.launched,
		FallbackCredit: true,
	})
}
