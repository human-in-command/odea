package handoff

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// handoffEventData gathers what a handoff system line in a thread says: who
// asked, and what the successor runs on compared with the predecessor.
func (s *Service) handoffEventData(ctx context.Context, h domain.Handoff, old domain.SessionDetail) domain.HandoffDetail {
	requester := h.RequesterHandle
	if h.RequesterSessionID != nil && *h.RequesterSessionID != h.SessionID && s.sessions != nil {
		s.readForLine(ctx, h.ID, "requester session", func(readCtx context.Context) error {
			rs, err := s.sessions.GetSessionByID(readCtx, *h.RequesterSessionID)
			if err == nil {
				requester = fmt.Sprintf("%s#%s", rs.Handle(), rs.Code)
			}
			return err
		})
	}
	var before domain.HandoffSetup
	if old.ID > 0 {
		before.Tool = domain.InferSessionTool(old.Adapter, old.AgentType)
	}
	s.readForLine(ctx, h.ID, "predecessor setup", func(readCtx context.Context) error {
		m, r, _, err := s.stores.HandoffInventory.GetSessionHandoffMetadata(readCtx, h.SessionID)
		if err == nil {
			before.Model, before.Effort = m, r
		}
		return err
	})
	params := readHandoffParameters(h.Parameters)
	after := domain.HandoffSetup{Tool: params.Tool, Model: params.Model, Effort: params.Reasoning}
	if h.ActionID != nil && *h.ActionID > 0 {
		s.readForLine(ctx, h.ID, "launch action", func(readCtx context.Context) error {
			act, err := s.stores.Actions.GetActionByID(readCtx, *h.ActionID)
			if err != nil || len(act.Parameters) == 0 {
				return err
			}
			var launched spawnSetup
			if json.Unmarshal(act.Parameters, &launched) == nil {
				after = domain.HandoffSetup{Tool: launched.Tool, Model: launched.Model, Effort: launched.Reasoning}
			}
			return nil
		})
	}
	after = domain.HandoffSetup{Tool: strings.TrimSpace(after.Tool), Model: strings.TrimSpace(after.Model), Effort: strings.TrimSpace(after.Effort)}
	return domain.HandoffEventData(h, requester, before, after, params.CreditSwitch)
}

func (s *Service) readSuccession(ctx context.Context, handoff domain.Handoff, successorID int64) domain.Succession {
	var next domain.Succession
	s.readForLine(ctx, handoff.ID, "succession", func(readCtx context.Context) (err error) {
		next, err = s.stores.HandoffRelay.ReadSuccession(readCtx, handoff.SessionID, successorID)
		return err
	})
	return next
}

// readForLine runs a read made only for a thread line inside its own savepoint:
// a failed statement would otherwise abort the handoff transaction. The line
// then says less.
func (s *Service) readForLine(ctx context.Context, handoffID int64, what string, read func(context.Context) error) {
	if err := s.tx.WithinTx(ctx, read); err != nil {
		logger := s.logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("read for the handoff line failed",
			slog.Int64("handoff_id", handoffID),
			slog.String("read", what),
			slog.String("error", err.Error()),
		)
	}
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

func (s *Service) postHandoffWaitingLines(
	ctx context.Context,
	handoff domain.Handoff,
	sess domain.SessionDetail,
	cause domain.HandoffWaitCause,
	now time.Time,
) ([]domain.HandoffTransferredThread, error) {
	detail := s.handoffEventData(ctx, handoff, sess)
	detail.Stage = domain.HandoffLineStageSuccessorWaiting
	detail.Predecessor = handoffPredecessorLabel(sess)
	_, raw, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if err != nil {
		return nil, err
	}
	return s.stores.WarmHibernate.PostHandoffStageLines(ctx, sess.ID, domain.HandoffSuccessorWaitingWithCauseContent(detail.Predecessor, cause), raw, now)
}

func (s *Service) postHandoffWakeWaitingLinesTx(
	txCtx context.Context,
	handoff domain.Handoff,
	sess domain.SessionDetail,
	cause domain.WakeWaitCause,
	now time.Time,
) ([]domain.HandoffTransferredThread, error) {
	detail := s.handoffEventData(txCtx, handoff, sess)
	detail.Stage = domain.HandoffLineStageWakeWaiting
	detail.Predecessor = handoffPredecessorLabel(sess)
	detail.WaitCause = cause
	_, raw, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if err != nil {
		return nil, err
	}
	content := domain.HandoffWakeWaitingContent(detail.Predecessor, cause)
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
	if len(lines) == 0 {
		return
	}
	for _, tr := range lines {
		if tr.ThreadID <= 0 || tr.MessageID <= 0 {
			continue
		}
		invited := domain.LiveMessageCreated{ThreadID: tr.ThreadID, MessageID: tr.MessageID, HandoffID: handoffID, Event: "invited"}
		s.messaging.PublishThreadScreensEvent(ctx, tr.ThreadID, invited, now)
	}
}
