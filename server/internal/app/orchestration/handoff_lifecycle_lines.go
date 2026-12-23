package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// handoffEventData gathers what a handoff system line in a thread says: who
// asked, and what the successor runs on compared with the predecessor.
func (s *Service) handoffEventData(ctx context.Context, h domain.Handoff, old domain.SessionDetail) domain.HandoffDetail {
	requester := h.RequesterHandle
	if h.RequesterSessionID != nil && *h.RequesterSessionID != h.SessionID && s.sessions != nil {
		if rs, err := s.sessions.GetSessionByID(ctx, *h.RequesterSessionID); err == nil {
			requester = fmt.Sprintf("%s#%s", rs.Handle(), rs.Code)
		}
	}
	var before domain.HandoffSetup
	if old.ID > 0 {
		before.Tool = domain.InferSessionTool(old.Adapter, old.AgentType)
	}
	if m, r, _, err := s.stores.HandoffInventory.GetSessionHandoffMetadata(ctx, h.SessionID); err == nil {
		before.Model, before.Effort = m, r
	}
	params := readHandoffParameters(h.Parameters)
	after := domain.HandoffSetup{Tool: params.Tool, Model: params.Model, Effort: params.Reasoning}
	if h.ActionID != nil && *h.ActionID > 0 {
		if act, err := s.stores.Actions.GetActionByID(ctx, *h.ActionID); err == nil && len(act.Parameters) > 0 {
			var launched spawnSetup
			if json.Unmarshal(act.Parameters, &launched) == nil {
				after = domain.HandoffSetup{Tool: launched.Tool, Model: launched.Model, Effort: launched.Reasoning}
			}
		}
	}
	after = domain.HandoffSetup{Tool: strings.TrimSpace(after.Tool), Model: strings.TrimSpace(after.Model), Effort: strings.TrimSpace(after.Effort)}
	return domain.HandoffEventData(h, requester, before, after, params.CreditSwitch)
}

func handoffPredecessorLabel(sess domain.SessionDetail) string {
	if role := strings.TrimSpace(sess.Role); role != "" {
		return fmt.Sprintf("%s#%s", sess.Handle(), role)
	}
	return fmt.Sprintf("%s#%s", sess.Handle(), sess.Code)
}

func (s *Service) postHandoffNoteDepositedLinesTx(
	txCtx context.Context,
	h domain.Handoff,
	sess domain.SessionDetail,
	hibernated bool,
	now time.Time,
) ([]domain.HandoffTransferredThread, error) {
	predLabel := handoffPredecessorLabel(sess)
	detail := s.handoffEventData(txCtx, h, sess)
	detail.Stage = domain.HandoffLineStageNoteDeposited
	detail.Predecessor = predLabel
	detail.Hibernated = hibernated
	_, raw, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if err != nil {
		return nil, err
	}
	content := domain.HandoffNoteDepositedContent(predLabel, hibernated)
	return s.stores.WarmHibernate.PostHandoffStageLines(txCtx, sess.ID, content, raw, now)
}

func (s *Service) postHandoffLaunchRequestedLinesTx(
	txCtx context.Context,
	h domain.Handoff,
	sess domain.SessionDetail,
	launchActionID int64,
	now time.Time,
) ([]domain.HandoffTransferredThread, error) {
	if h.ActionID == nil && launchActionID > 0 {
		aid := launchActionID
		h.ActionID = &aid
	}
	predLabel := handoffPredecessorLabel(sess)
	detail := s.handoffEventData(txCtx, h, sess)
	detail.Stage = domain.HandoffLineStageLaunchRequested
	detail.Predecessor = predLabel
	if launchActionID > 0 {
		detail.ActionID = launchActionID
	}
	_, raw, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if err != nil {
		return nil, err
	}
	content := domain.HandoffLaunchRequestedContent(predLabel)
	return s.stores.WarmHibernate.PostHandoffStageLines(txCtx, sess.ID, content, raw, now)
}

func (s *Service) postHandoffDepositAndLaunchLinesTx(
	txCtx context.Context,
	h domain.Handoff,
	sess domain.SessionDetail,
	launchActionID int64,
	now time.Time,
) ([]domain.HandoffTransferredThread, error) {
	depLines, err := s.postHandoffNoteDepositedLinesTx(txCtx, h, sess, false, now)
	if err != nil {
		return nil, err
	}
	launchLines, err := s.postHandoffLaunchRequestedLinesTx(txCtx, h, sess, launchActionID, now)
	if err != nil {
		return nil, err
	}
	return append(depLines, launchLines...), nil
}

func (s *Service) publishHandoffStageLines(
	ctx context.Context,
	handoffID int64,
	lines []domain.HandoffTransferredThread,
	now time.Time,
) {
	if s.bus == nil || len(lines) == 0 {
		return
	}
	for _, tr := range lines {
		if tr.ThreadID <= 0 || tr.MessageID <= 0 {
			continue
		}
		thCh := fmt.Sprintf("thread_%d", tr.ThreadID)
		invited := domain.LiveMessageCreated{ThreadID: tr.ThreadID, MessageID: tr.MessageID, HandoffID: handoffID, Event: "invited"}
		if ev, err := ports.NewEvent(invited, thCh, now); err == nil {
			_ = s.bus.Publish(ctx, thCh, ev)
		}
	}
}

func (s *Service) isSessionInTurn(ctx context.Context, sessionID int64) bool {
	pm := s.GetSessionPresences(ctx, []int64{sessionID})
	if p, ok := pm[sessionID]; ok && p.InTurn != nil {
		return *p.InTurn
	}
	return false
}
