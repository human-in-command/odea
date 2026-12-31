package worker

import (
	"context"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

// buildRescueHandoffInstruction builds the emergency successor instruction for
// a credit-exhaustion relaunch. Call it outside any transaction.
func (s *Service) buildRescueHandoffInstruction(
	ctx context.Context,
	sess workerports.CreditSession,
	cause domain.UnavailableCause,
	targetTool, targetModel, reasoning string,
	now time.Time,
) string {
	src := shared.HandoffSources{Presence: s.ephemeral, Logger: s.logger}
	if repo := s.stores.CreditHandoffCtx; repo != nil {
		src.Inventory, src.Origin, src.LastNote, src.Team = repo, repo, repo, repo
	}
	loaded := src.Load(ctx, shared.HandoffPredecessor{
		SessionID: sess.SessionID, AgentID: sess.AgentID, Role: sess.Role, Brief: sess.LaunchBrief,
	}, now)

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
	return loaded.Instruction(domain.HandoffInstructionInput{
		Requester:      "Odea",
		OldSession:     domain.SessionDetail{Session: domain.Session{Code: sess.Code, Role: sess.Role}, AgentName: sess.AgentName, MachineName: sess.MachineName}.DisplayLabel(),
		EmergencyCause: cause,
		Choice:         choice,
		FallbackCredit: true,
	})
}
