package worker

// A session whose turn a usage limit cut (#1058): the persistent fact is the kind
// of its failed turn, kept on the session by the failure report. The relay moves it
// to the next subscription at once, or waits for a limit the tool says will lift
// within minutes and wakes it then — once. Rules live in domain/turn_cut.go.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

// creditLineThreads are the threads a line about a blocked session goes to: the one
// where it works first, then the launch origin to inform whoever launched it.
// A wake-up only goes to the first, the only one where the session takes part.
func creditLineThreads(sess workerports.CreditSession) []int64 {
	var out []int64
	if len(sess.WorkThreadIDs) > 0 {
		out = append(out, sess.WorkThreadIDs[0])
	}
	if o := sess.LaunchOriginThreadID; o != nil && *o > 0 && (len(out) == 0 || out[0] != *o) {
		out = append(out, *o)
	}
	return out
}

// creditAlertHeldThreads are the threads a pause alert goes to: the ones where a
// message is held and, when nothing is held (a suspension reaches sessions with
// nothing waiting), the ones of creditLineThreads.
func creditAlertHeldThreads(c creditBlockedSession, inputs *creditFailoverInputs) []int64 {
	if held := inputs.heldMessages[c.sess.SessionID].ThreadIDs; len(held) > 0 {
		return held
	}
	return creditLineThreads(c.sess)
}

// lineageTried lists the accounts the session's lineage left in the last day: no
// target for it. ok is false when they cannot be read — the session is then left
// for the next tick rather than risk going back.
func (s *Service) lineageTried(ctx context.Context, sess workerports.CreditSession, now time.Time) ([]domain.TriedAttempt, bool) {
	if !sess.CreditSwitchedLineage {
		return nil, true
	}
	left, err := s.stores.CreditRescue.ListLineageLeftAccounts(ctx, sess.SessionID, now.Add(-domain.LineageLeftWindow))
	if err != nil {
		s.logger.Warn("credit failover: lineage accounts unreadable, the session is not switched",
			slog.Int64("session_id", sess.SessionID), slog.String("error", err.Error()))
		return nil, false
	}
	return domain.LeftAccountsTried(left, now), true
}

// applyTurnCut decides what happens to a session whose turn a limit cut. It reports
// whether it handled the session (waiting, held, woken); false means "move it", and
// the normal switch follows.
func (s *Service) applyTurnCut(ctx context.Context, c creditBlockedSession, inputs *creditFailoverInputs, now time.Time) (bool, int, []pendingThreadEvent) {
	scopes := domain.ScopesForModel(c.tool, c.sess.Model, c.provider)
	windows := inputs.board.StateOf(c.account).Windows
	limitOn := domain.CreditExhausted(windows, scopes, now) != nil
	action, at := domain.DecideTurnCut(c.sess.TurnWaitUntil, limitOn, domain.TurnCutResetsAt(windows, scopes, now), now)
	label := fmt.Sprintf("%s@%s#%s", c.sess.AgentName, c.sess.MachineName, c.sess.Code)
	cutKey := c.sess.TurnCutAt.UTC().Format(time.RFC3339Nano)
	switch action {
	case domain.TurnCutHold:
		return true, 0, nil
	case domain.TurnCutWait:
		content := fmt.Sprintf("Usage limit reached for %s (%s): waiting until %s, then it resumes.", label, c.provider, at.UTC().Format("15:04 UTC"))
		targetThreads, msgEvent, evData, prepErr := s.prepareTurnCutLines(ctx, c, "turn_cut_wait", cutKey, content, creditLineThreads(c.sess), "message.created", now)
		if prepErr != nil {
			s.logger.Warn("turn cut line not written", slog.Int64("session_id", c.sess.SessionID), slog.String("cause", "turn_cut_wait"), slog.String("error", prepErr.Error()))
			return true, 0, nil
		}
		var events []pendingThreadEvent
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			if err := s.stores.CreditRescue.SetSessionTurnWait(txCtx, c.sess.SessionID, at); err != nil {
				return err
			}
			var txErr error
			events, txErr = s.insertTurnCutLinesTx(txCtx, c, targetThreads, content, msgEvent, evData, "message.created", now)
			return txErr
		})
		if err != nil {
			s.logger.Warn("credit failover: wait not recorded", slog.Int64("session_id", c.sess.SessionID), slog.String("error", err.Error()))
			return true, 0, nil
		}
		s.recordTurnCutSlots(ctx, c, "turn_cut_wait", cutKey, targetThreads, now)
		return true, 1, events
	case domain.TurnCutResume:
		threads := creditLineThreads(c.sess)
		if len(threads) == 0 || len(c.sess.WorkThreadIDs) == 0 {
			// Nowhere to reach it: the cut ends, the session stays as it is.
			if err := s.stores.CreditRescue.ClearSessionTurnCut(ctx, c.sess.SessionID); err != nil {
				s.logger.Warn("credit failover: cut not cleared", slog.Int64("session_id", c.sess.SessionID), slog.String("error", err.Error()))
			}
			return true, 0, nil
		}
		content := fmt.Sprintf("The usage limit of %s (%s) is lifted: resume the work your last turn left unfinished.", label, c.provider)
		targetThreads, msgEvent, evData, prepErr := s.prepareTurnCutLines(ctx, c, "turn_cut_resume", cutKey, content, c.sess.WorkThreadIDs[:1], "wake", now)
		if prepErr != nil {
			s.logger.Warn("turn cut line not written", slog.Int64("session_id", c.sess.SessionID), slog.String("cause", "turn_cut_resume"), slog.String("error", prepErr.Error()))
			return true, 0, nil
		}
		var events []pendingThreadEvent
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var txErr error
			events, txErr = s.insertTurnCutLinesTx(txCtx, c, targetThreads, content, msgEvent, evData, "wake", now)
			if txErr != nil {
				return txErr
			}
			if len(events) > 0 {
				return s.stores.CreditRescue.ClearSessionTurnCut(txCtx, c.sess.SessionID)
			}
			return nil
		})
		if err != nil {
			s.logger.Warn("credit failover: resume not recorded", slog.Int64("session_id", c.sess.SessionID), slog.String("error", err.Error()))
			return true, 0, nil
		}
		s.recordTurnCutSlots(ctx, c, "turn_cut_resume", cutKey, targetThreads, now)
		return true, len(events), events
	}
	return false, 0, nil
}

func (s *Service) prepareTurnCutLines(ctx context.Context, blocked creditBlockedSession, by, cutKey, content string, threads []int64, event string, now time.Time) ([]int64, string, []byte, error) {
	sessionLabel := fmt.Sprintf("%s@%s#%s", blocked.sess.AgentName, blocked.sess.MachineName, blocked.sess.Code)
	var lineEvent domain.ThreadEvent
	if event == "wake" {
		// Delivered to the session like a wake-up: the line is the occurrence.
		lineEvent = domain.TurnCutResumeEvent(content)
	} else {
		lineEvent = domain.TurnCutWaitEvent(blocked.provider, sessionLabel)
	}
	msgEvent, evData, encErr := domain.EncodeEventFields(lineEvent)
	if encErr != nil {
		return nil, "", nil, encErr
	}
	pending := make([]int64, 0, len(threads))
	for _, tid := range threads {
		if s.hasCreditAlertSlot(ctx, blocked.sess.SessionID, tid, blocked.provider, by+":"+cutKey, now) {
			continue
		}
		pending = append(pending, tid)
	}
	return pending, msgEvent, evData, nil
}

func (s *Service) recordTurnCutSlots(ctx context.Context, blocked creditBlockedSession, by, cutKey string, threads []int64, now time.Time) {
	for _, tid := range threads {
		s.recordCreditAlertSlot(ctx, blocked.sess.SessionID, tid, blocked.provider, by+":"+cutKey, now)
	}
}

// insertTurnCutLinesTx writes one system line per thread inside the caller's tx.
func (s *Service) insertTurnCutLinesTx(txCtx context.Context, blocked creditBlockedSession, threads []int64, content, msgEvent string, evData []byte, event string, now time.Time) ([]pendingThreadEvent, error) {
	var events []pendingThreadEvent
	for _, tid := range threads {
		msgID, inserted, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, tid, content, msgEvent, evData, nil, nil, now)
		if err != nil {
			return nil, err
		}
		if !inserted {
			continue
		}
		var live domain.LiveEvent = domain.LiveCreditExhausted{
			ThreadID: tid, MessageID: msgID, SessionID: blocked.sess.SessionID, Provider: blocked.provider,
		}
		if event == "wake" {
			live = domain.LiveMessagePosted{
				ThreadID: tid, MessageID: msgID, SessionID: blocked.sess.SessionID, Provider: blocked.provider, Event: "wake",
			}
		}
		events = append(events, pendingThreadEvent{ThreadID: tid, Event: live})
	}
	return events, nil
}

// postMovedLinesTx says, in the threads of a session moved by the relay, where it
// went. It runs in the switch's transaction. Only a turn cut or a suspension is
// said: the other causes already have their alert.
func (s *Service) postMovedLinesTx(txCtx context.Context, c creditBlockedSession, targetTool, targetModel string, now time.Time) error {
	if c.cause != domain.UnavailableCauseTurnCut && c.cause != domain.UnavailableCauseSuspended {
		return nil
	}
	label := fmt.Sprintf("%s@%s#%s", c.sess.AgentName, c.sess.MachineName, c.sess.Code)
	content := fmt.Sprintf("Moved %s from %s to %s/%s (%s).", label, c.provider, targetTool, targetModel, c.cause.Label())
	event, evData, err := domain.EncodeEventFields(domain.CreditMovedLineEvent(label, c.provider, targetTool, targetModel, string(c.cause)))
	if err != nil {
		return err
	}
	for _, tid := range creditLineThreads(c.sess) {
		if _, _, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, tid, strings.TrimSpace(content), event, evData, nil, nil, now); err != nil {
			return err
		}
	}
	return nil
}

// endDuplicateRelaunchSession ends a failed session whose work was launched again in
// the same thread (#1007): a terminate action on its machine, and a line in the
// origin thread saying why.
func (s *Service) endDuplicateRelaunchSession(ctx context.Context, c creditBlockedSession, now time.Time) (*pendingMachineEvent, error) {
	sess := c.sess
	var parentActionID *int64
	var spawnActPtr *domain.Action
	// Only enriches the end request: the session ends without it.
	spawnAct, err := s.stores.Actions.FindSpawnActionForSession(ctx, sess.SessionID, sess.MachineID, sess.SessionKey)
	switch {
	case err == nil:
		id := spawnAct.ID
		parentActionID = &id
		cp := spawnAct
		spawnActPtr = &cp
	case !errors.Is(err, domain.ErrNotFound):
		s.logger.Warn("credit failover: spawn action unreadable, the end is requested without it",
			slog.Int64("session_id", sess.SessionID), slog.String("error", err.Error()))
	}
	label := fmt.Sprintf("%s@%s#%s", sess.AgentName, sess.MachineName, sess.Code)
	params, err := shared.MarshalTerminateActionParams(shared.TerminatePayloadInput{
		MachineID:  sess.MachineID,
		SessionID:  sess.SessionID,
		Tool:       c.tool,
		SessionKey: sess.SessionKey,
		Code:       sess.Code,
		CWD:        sess.CWD,
		Reason:     "the same work was launched again in the same thread",
		EndReason:  apiv3.SessionEndFailed,
		SpawnAct:   spawnActPtr,
	})
	if err != nil {
		return nil, err
	}
	var act domain.Action
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		act, txErr = s.stores.Actions.CreateWorkerAction(txCtx, domain.Action{
			Type:            domain.ActionTypeSessionTerminate,
			TargetSessionID: &sess.SessionID,
			RequesterKind:   "operator",
			RequesterHandle: "Odea",
			OriginThreadID:  sess.LaunchOriginThreadID,
			ParentActionID:  parentActionID,
			Depth:           1,
			State:           domain.ActionStateRequested,
			Parameters:      params,
			RequestedAt:     now,
		})
		if txErr != nil {
			return txErr
		}
		if sess.LaunchOriginThreadID != nil {
			endEvent, evData, encErr := domain.EncodeEventFields(domain.EndRequestedEvent{
				Action:  act.ID,
				Actor:   domain.SystemEventActor(),
				Reason:  "relaunched_in_thread",
				Session: label,
			})
			if encErr != nil {
				return encErr
			}
			content := fmt.Sprintf("End requested for %s: the same work was launched again in thread #%d (action #%d).",
				label, *sess.LaunchOriginThreadID, act.ID)
			if _, _, txErr = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, *sess.LaunchOriginThreadID, content, endEvent, evData, nil, nil, now); txErr != nil {
				return txErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &pendingMachineEvent{
		MachineID: sess.MachineID,
		Event: domain.LiveActionCreated{
			ActionID:  act.ID,
			MachineID: sess.MachineID,
			Type:      act.Type,
		},
	}, nil
}
