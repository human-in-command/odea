package orchestration

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

// loadHandoffContext reads what a successor's brief is built from. The launch
// brief comes from the root spawn: a handoff note is never treated as one.
// Call it outside any transaction.
func (s *Service) loadHandoffContext(ctx context.Context, sess domain.SessionDetail, now time.Time) shared.HandoffContext {
	return shared.HandoffSources{
		Inventory: s.stores.HandoffInventory,
		Origin:    s.stores.HandoffContext,
		Team:      s.stores.Authz,
		Logger:    s.logger,
	}.Load(ctx, shared.HandoffPredecessor{SessionID: sess.ID, AgentID: sess.AgentID, Role: sess.Role}, now)
}

// resolveHandoffOriginalContext is the original role and brief alone, for the
// launch parameters.
func (s *Service) resolveHandoffOriginalContext(ctx context.Context, sess domain.SessionDetail) (string, string) {
	loaded := shared.HandoffSources{Origin: s.stores.HandoffContext, Logger: s.logger}.
		Load(ctx, shared.HandoffPredecessor{SessionID: sess.ID, AgentID: sess.AgentID, Role: sess.Role}, time.Time{})
	return loaded.OriginalRole, loaded.OriginalBrief
}

func addOriginalHandoffContext(params map[string]any, role, brief string) {
	if strings.TrimSpace(role) != "" {
		params["original_role"] = strings.TrimSpace(role)
	}
	if strings.TrimSpace(brief) != "" {
		params["original_brief"] = strings.TrimSpace(brief)
	}
}

func buildSuccessorInstruction(
	loaded shared.HandoffContext,
	sess domain.SessionDetail,
	requesterLabel string,
	note string,
	choice *domain.HandoffChoice,
	fallbackCredit bool,
	automatic bool,
) string {
	return loaded.Instruction(domain.HandoffInstructionInput{
		Requester:      requesterLabel,
		Automatic:      automatic,
		OldSession:     sessionDisplayLabel(sess),
		HandoffNote:    note,
		Choice:         choice,
		FallbackCredit: fallbackCredit,
	})
}
