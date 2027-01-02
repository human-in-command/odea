package launch

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type ConnectorActionsResult struct {
	Actions []domain.Action
	// ConfigVersion is the version of the polling machine's own configuration
	// (see ConnectorConfigView.Version); empty when it could not be read.
	ConfigVersion string
}

// WaitConnectorActions implements event-driven long-polling for GET
// /api/v3/connector/actions. knownConfig is the configuration version the
// connector last read: the poll ends as soon as the machine's version differs
// from it, without waiting for an action.
func (s *Service) WaitConnectorActions(ctx context.Context, actor domain.Actor, knownConfig string, wait time.Duration) (ConnectorActionsResult, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return ConnectorActionsResult{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may poll connector actions.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	if wait < 0 {
		wait = 0
	}
	if wait > 55*time.Second {
		wait = 55 * time.Second
	}

	res, err := s.pollMachineActions(ctx, actor)
	if err != nil {
		return ConnectorActionsResult{}, err
	}
	if knownConfig == "" {
		// The connector holds no version to compare with: only a change made
		// during this poll wakes it, otherwise it would never wait.
		knownConfig = res.ConfigVersion
	}
	ready := func(r ConnectorActionsResult) bool {
		return len(r.Actions) > 0 || (r.ConfigVersion != "" && r.ConfigVersion != knownConfig)
	}
	if ready(res) || wait == 0 || s.bus == nil {
		return res, nil
	}

	sub, err := s.bus.Subscribe(ctx, shared.ActionChannel(actor.MachineID))
	if err != nil {
		return ConnectorActionsResult{}, fmt.Errorf("subscribe to machine action channel: %w", err)
	}
	defer func() { _ = sub.Close() }()

	// Re-check after subscribing to close the race window between initial claim and subscribe.
	res, err = s.pollMachineActions(ctx, actor)
	if err != nil || ready(res) {
		return res, err
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return res, nil
		case <-timer.C:
			return res, nil
		case _, ok := <-sub.Events():
			if !ok {
				return res, nil
			}
			res, err = s.pollMachineActions(ctx, actor)
			if err != nil || ready(res) {
				return res, err
			}
		}
	}
}

// pollMachineActions claims the actions; an unread configuration version stays empty.
func (s *Service) pollMachineActions(ctx context.Context, actor domain.Actor) (ConnectorActionsResult, error) {
	actions, err := s.claimMachineActions(ctx, actor, 20)
	if err != nil {
		return ConnectorActionsResult{}, err
	}
	res := ConnectorActionsResult{Actions: actions}
	if choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, actor.MachineID); err == nil { // best effort: claimed actions must reach the connector
		res.ConfigVersion = toolaccounts.ConnectorConfigVersion(choices)
	}
	return res, nil
}

func (s *Service) WaitConnectorEvents(ctx context.Context, actor domain.Actor, wait time.Duration) (runtimeapp.ConnectorWaitResult, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return runtimeapp.ConnectorWaitResult{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may call /api/v3/connector/wait.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	if wait < 0 {
		wait = 0
	}
	if wait > 55*time.Second {
		wait = 55 * time.Second
	}

	actions, err := s.claimMachineActions(ctx, actor, 20)
	if err != nil {
		return runtimeapp.ConnectorWaitResult{}, err
	}
	if len(actions) > 0 || wait == 0 || s.bus == nil {
		return runtimeapp.ConnectorWaitResult{
			Actions:    actions,
			Woken:      len(actions) > 0,
			ServerTime: s.clock.Now().UTC(),
		}, nil
	}

	sub, err := s.bus.Subscribe(ctx, shared.ActionChannel(actor.MachineID), shared.ConnectorChannel(actor.MachineID))
	if err != nil {
		return runtimeapp.ConnectorWaitResult{}, fmt.Errorf("subscribe to connector wait channels: %w", err)
	}
	defer func() { _ = sub.Close() }()

	actions, err = s.claimMachineActions(ctx, actor, 20)
	if err != nil {
		return runtimeapp.ConnectorWaitResult{}, err
	}
	if len(actions) > 0 {
		return runtimeapp.ConnectorWaitResult{
			Actions:    actions,
			Woken:      true,
			ServerTime: s.clock.Now().UTC(),
		}, nil
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return runtimeapp.ConnectorWaitResult{Actions: []domain.Action{}, ServerTime: s.clock.Now().UTC()}, nil
	case <-timer.C:
		return runtimeapp.ConnectorWaitResult{Actions: []domain.Action{}, ServerTime: s.clock.Now().UTC()}, nil
	case _, ok := <-sub.Events():
		if !ok {
			return runtimeapp.ConnectorWaitResult{Actions: []domain.Action{}, ServerTime: s.clock.Now().UTC()}, nil
		}
		actions, err = s.claimMachineActions(ctx, actor, 20)
		if err != nil {
			return runtimeapp.ConnectorWaitResult{}, err
		}
		return runtimeapp.ConnectorWaitResult{
			Actions:    actions,
			Woken:      true,
			ServerTime: s.clock.Now().UTC(),
		}, nil
	}
}

func (s *Service) ReportActionResult(ctx context.Context, actor domain.Actor, actionID int64, in ActionResultInput) (domain.Action, error) {
	if actor.Kind != domain.ActorMachine && !actor.CanAdmin() {
		return domain.Action{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only machine connectors or operators can report action results.",
			"Authenticate with a machine token.",
		)
	}
	state, err := normalizeActionResultState(in.State)
	if err != nil {
		return domain.Action{}, err
	}
	existing, err := s.loadReportableAction(ctx, actor, actionID)
	if err != nil {
		return domain.Action{}, err
	}
	payload, rawResult, err := buildActionResultPayload(in)
	if err != nil {
		return domain.Action{}, err
	}
	if existing.Type == domain.ActionTypeHostToolUpdate {
		state, payload, rawResult, err = toolaccounts.SettleToolUpdateResult(existing, state, payload)
		if err != nil {
			return domain.Action{}, err
		}
	}
	if existing.Type == apiv3.ActionAccountCredentialEntrust {
		state, payload, rawResult, err = s.settleKeyEntrust(ctx, existing, state, payload)
		if err != nil {
			return domain.Action{}, err
		}
		in = ActionResultInput{State: state}
	}
	targetMachineID, err := s.reportedMachineID(ctx, actor, existing)
	if err != nil {
		return domain.Action{}, err
	}
	now := s.clock.Now().UTC()
	handoffID := handoffIDOfParams(existing.Parameters)
	delegateToHandoff := toolaccounts.IsSpawnActionType(existing.Type) && state == domain.ActionStateRejected && handoffID > 0 && s.handoffs != nil
	updated, postedFailures, retried, exhaustedTriedTools, releasedOwnerID, err := s.completeActionResultTx(ctx, actor, existing, state, rawResult, in, payload, delegateToHandoff, now)
	if err != nil {
		return domain.Action{}, err
	}
	if delegateToHandoff {
		if _, rErr := s.handoffs.RetryRejectedHandoffLaunch(ctx, handoffID, updated.ID, extractActionReasonCode(payload), extractActionFailureReason(in, payload)); rErr != nil && s.logger != nil {
			s.logger.Warn("retry rejected handoff launch failed; sweeper will recover",
				"handoff_id", handoffID, "action_id", updated.ID, "error", rErr.Error())
		}
	}
	if retried == nil && len(exhaustedTriedTools) > 0 {
		s.recordAutoLaunchRefusal(ctx, actor, targetMachineID, updated, extractActionReasonCode(payload), extractActionFailureReason(in, payload), exhaustedTriedTools, now)
	}
	s.publishTurnFailureActions(ctx, targetMachineID, retried, nil)
	s.publishPostedActionFailures(ctx, updated, postedFailures, now)
	s.publishStructuresChanged(ctx, releasedOwnerID)
	updated = s.attachSpawnedSessionByKeyAfterResult(ctx, targetMachineID, updated, payload)
	s.updateAccountPauseAfterAction(ctx, actor, updated, in, payload, now)
	return updated.WithOriginFor(actor), nil
}

func normalizeActionResultState(raw string) (string, error) {
	state := strings.ToLower(strings.TrimSpace(raw))
	if state == "unsupported" {
		state = domain.ActionStateRejected
	}
	switch state {
	case domain.ActionStateDone, domain.ActionStateFailed, domain.ActionStateRejected, domain.ActionStateCancelled:
		return state, nil
	default:
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Action result state must be one of done, failed, rejected, or cancelled.",
			"Set 'state' to done, failed, rejected, or cancelled.",
			apiv3.FieldProblem{Name: "state", Problem: "invalid terminal state"},
		)
	}
}

func (s *Service) loadReportableAction(ctx context.Context, actor domain.Actor, actionID int64) (domain.Action, error) {
	existing, err := s.stores.Actions.GetActionByID(ctx, actionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Action{}, domain.NotFound(
				domain.CodeActionNotFound,
				fmt.Sprintf("Action %d was not found.", actionID),
				"Verify the action identifier.",
			)
		}
		return domain.Action{}, err
	}
	if actor.Kind == domain.ActorMachine && !actor.CanAdmin() {
		machID, _, ownErr := s.stores.Actions.GetActionOwnership(ctx, actionID)
		if ownErr != nil {
			return domain.Action{}, ownErr
		}
		if machID != actor.MachineID {
			return domain.Action{}, domain.Forbidden(
				apiv3.CodeForeignSession,
				"You cannot report a result for an action targeting another machine.",
				"Authenticate with the target machine token.",
			)
		}
	}
	return existing, nil
}

func buildActionResultPayload(in ActionResultInput) (toolaccounts.ActionResultPayload, []byte, error) {
	payload := make(toolaccounts.ActionResultPayload, len(in.Result)+2)
	for k, v := range in.Result {
		payload[k] = v
	}
	if detail := strings.TrimSpace(in.Detail); detail != "" {
		rawDetail, err := json.Marshal(detail)
		if err != nil {
			return nil, nil, fmt.Errorf("marshal action detail: %w", err)
		}
		payload["detail"] = rawDetail
	}
	if code := strings.TrimSpace(in.ReasonCode); code != "" {
		rawCode, err := json.Marshal(code)
		if err != nil {
			return nil, nil, fmt.Errorf("marshal action reason code: %w", err)
		}
		payload["reason_code"] = rawCode
	}
	rawResult, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal action result: %w", err)
	}
	return payload, rawResult, nil
}

type postedActionFailure struct {
	threadID int64
	msgID    int64
	event    string
}

func (s *Service) settleKeyEntrust(ctx context.Context, action domain.Action, state string, payload toolaccounts.ActionResultPayload) (string, toolaccounts.ActionResultPayload, []byte, error) {
	var raw []byte
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		state, payload, raw, txErr = s.accounts.SettleKeyEntrustResult(txCtx, action, state, payload)
		return txErr
	})
	return state, payload, raw, err
}

func (s *Service) completeActionResultTx(ctx context.Context, actor domain.Actor, existing domain.Action, state string, rawResult []byte, in ActionResultInput, payload toolaccounts.ActionResultPayload, skipHandoffFailurePost bool, now time.Time) (domain.Action, []postedActionFailure, *domain.Action, []string, int64, error) {
	var updated domain.Action
	var postedFailures []postedActionFailure
	var retried *domain.Action
	var exhaustedTriedTools []string
	var releasedOwnerID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		releasedOwnerID = 0
		seatOwnerID, txErr := s.unclaimedSeatOwnerInTx(txCtx, existing.Type, state, existing.ID)
		if txErr != nil {
			return txErr
		}
		done, txErr := s.completeActionResultInTx(txCtx, existing, state, rawResult, payload, now)
		if txErr != nil {
			return txErr
		}
		updated = done
		releasedOwnerID = seatOwnerID
		reason := extractActionFailureReason(in, payload)
		retried, txErr = s.retryLaunchOfUnusableKey(txCtx, actor, updated, reason, now)
		if txErr != nil || retried != nil {
			return txErr
		}
		if !skipHandoffFailurePost {
			retried, exhaustedTriedTools, txErr = s.retryRejectedAutoLaunch(txCtx, actor, updated, reason, now)
			if txErr != nil || retried != nil {
				return txErr
			}
			postedFailures, txErr = s.postSpawnFailureMessagesInTx(txCtx, updated, in, payload, now)
			if txErr != nil {
				return txErr
			}
		}
		postedFailures, txErr = s.applyKeyEntrustInTx(txCtx, updated, payload, postedFailures)
		return txErr
	})
	if err != nil {
		return domain.Action{}, nil, nil, nil, 0, err
	}
	return updated, postedFailures, retried, exhaustedTriedTools, releasedOwnerID, nil
}

func (s *Service) completeActionResultInTx(txCtx context.Context, existing domain.Action, state string, rawResult []byte, payload toolaccounts.ActionResultPayload, now time.Time) (domain.Action, error) {
	termEndReason, err := s.validatedTerminateEndReason(existing, state)
	if err != nil {
		return domain.Action{}, err
	}
	updated, txErr := s.stores.Actions.CompleteAction(txCtx, existing.ID, state, rawResult, now)
	if errors.Is(txErr, domain.ErrConflict) {
		return domain.Action{}, domain.Conflict(
			domain.CodeActionAlreadyFinished,
			fmt.Sprintf("Action %d is already in terminal state %q.", existing.ID, existing.State),
			"Reload the action state; terminal actions cannot be completed twice.",
		)
	}
	if txErr != nil {
		return domain.Action{}, txErr
	}
	if txErr = s.accounts.ApplyCredentialProbeInTx(txCtx, updated, payload); txErr != nil {
		return domain.Action{}, txErr
	}
	if txErr = s.applyConfirmedSessionEffortInTx(txCtx, updated, now); txErr != nil {
		return domain.Action{}, txErr
	}
	if txErr = s.closeTerminatedSessionInTx(txCtx, updated, termEndReason, now); txErr != nil {
		return domain.Action{}, txErr
	}
	return updated, nil
}

func (s *Service) applyKeyEntrustInTx(txCtx context.Context, updated domain.Action, payload toolaccounts.ActionResultPayload, posted []postedActionFailure) ([]postedActionFailure, error) {
	threadID, messageID, err := s.accounts.ApplyKeyEntrustInTx(txCtx, updated, payload)
	if err != nil || messageID == 0 {
		return posted, err
	}
	return append(posted, postedActionFailure{threadID: threadID, msgID: messageID, event: "key_entrustment"}), nil
}

func (s *Service) applyConfirmedSessionEffortInTx(txCtx context.Context, updated domain.Action, now time.Time) error {
	// The machine confirmed the new effort: only now is it the session's.
	if updated.Type != domain.ActionTypeSessionEffortSet || updated.State != domain.ActionStateDone ||
		updated.TargetSessionID == nil || s.sessions == nil {
		return nil
	}
	var p struct {
		Reasoning string `json:"reasoning"`
	}
	if json.Unmarshal(updated.Parameters, &p) != nil || p.Reasoning == "" {
		return nil
	}
	return s.stores.SessionMetadata.UpdateSessionReasoning(txCtx, *updated.TargetSessionID, p.Reasoning, now)
}

func (s *Service) postSpawnFailureMessagesInTx(txCtx context.Context, updated domain.Action, in ActionResultInput, payload toolaccounts.ActionResultPayload, now time.Time) ([]postedActionFailure, error) {
	// Echo spawn failures/rejections into the target and origin threads on
	// the first transition into a terminal failure state so callers and
	// humans see the failure live in context.
	if !toolaccounts.IsSpawnActionType(updated.Type) ||
		(updated.State != domain.ActionStateFailed && updated.State != domain.ActionStateRejected) {
		return nil, nil
	}
	return s.postLaunchFailedLinesInTx(txCtx, updated, extractActionFailureReason(in, payload), extractActionReasonCode(payload), now)
}

// postLaunchFailedLinesInTx says in the target and origin threads of a launch
// why it failed.
func (s *Service) postLaunchFailedLinesInTx(txCtx context.Context, act domain.Action, reason, reasonCode string, now time.Time) ([]postedActionFailure, error) {
	targetTID, originTID := extractSpawnActionThreads(act)
	notifyThreads := uniquePositiveThreadIDs(targetTID, originTID)
	if len(notifyThreads) == 0 {
		return nil, nil
	}
	content, failure := formatSpawnFailureMessage(act, reason, reasonCode)
	_, evData, evErr := domain.EncodeEventFields(failure)
	if evErr != nil {
		return nil, evErr
	}
	var postedFailures []postedActionFailure
	for _, tid := range notifyThreads {
		mid, pErr := s.stores.Actions.PostThreadSystemMessage(txCtx, tid, content, "launch_failed", evData, now)
		if pErr != nil {
			return nil, pErr
		}
		if mid > 0 {
			postedFailures = append(postedFailures, postedActionFailure{threadID: tid, msgID: mid})
		}
	}
	return postedFailures, nil
}

func (s *Service) publishPostedActionFailures(ctx context.Context, updated domain.Action, postedFailures []postedActionFailure, now time.Time) {
	for _, pf := range postedFailures {
		failed := domain.LiveMessageCreated{
			ThreadID:  pf.threadID,
			MessageID: pf.msgID,
			ActionID:  updated.ID,
			Event:     cmp.Or(pf.event, "launch_failed"),
			State:     updated.State,
		}
		if s.messaging != nil {
			s.messaging.PublishThreadWakeup(ctx, pf.threadID, failed, now)
		} else if s.bus != nil {
			ch := fmt.Sprintf("thread_%d", pf.threadID)
			if ev, mErr := ports.NewEvent(failed, ch, now); mErr == nil {
				_ = s.bus.Publish(ctx, ch, ev)
			}
		}
	}
}

// A result is accepted only once: read before recording it.
func (s *Service) reportedMachineID(ctx context.Context, actor domain.Actor, act domain.Action) (int64, error) {
	if actor.MachineID > 0 || !toolaccounts.IsSpawnActionType(act.Type) {
		return actor.MachineID, nil
	}
	machineID, _, err := s.stores.Actions.GetActionOwnership(ctx, act.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return 0, nil
	}
	return machineID, err
}

// attachSpawnedSessionByKeyAfterResult handles the race where the spawned
// session declared itself before actions/{id}/result arrived: auto-join it
// immediately by session_key.
func (s *Service) attachSpawnedSessionByKeyAfterResult(ctx context.Context, targetMachineID int64, updated domain.Action, payload toolaccounts.ActionResultPayload) domain.Action {
	if !toolaccounts.IsSpawnActionType(updated.Type) || updated.State != domain.ActionStateDone || updated.TargetSessionID != nil {
		return updated
	}
	var sessionKey string
	if rawKey, ok := payload["session_key"]; ok {
		_ = json.Unmarshal(rawKey, &sessionKey)
	}
	if strings.TrimSpace(sessionKey) == "" {
		return updated
	}
	if targetMachineID <= 0 || s.sessions == nil {
		return updated
	}
	sess, findErr := s.sessions.FindActiveSessionByKey(ctx, targetMachineID, strings.TrimSpace(sessionKey))
	if findErr != nil {
		return updated
	}
	_ = s.attachSpawnedSession(ctx, updated, sess)
	if reloaded, getErr := s.stores.Actions.GetActionByID(ctx, updated.ID); getErr == nil { // best effort: the result is already recorded
		return reloaded
	}
	return updated
}

// validatedTerminateEndReason verifies before state transition that a
// completing terminate action carries a valid written end_reason so a bad
// action is refused without marking it done.
func (s *Service) validatedTerminateEndReason(act domain.Action, state string) (apiv3.SessionEndReason, error) {
	if !domain.IsTerminateActionType(act.Type) || state != domain.ActionStateDone || s.sessions == nil {
		return "", nil
	}
	if terminateResultSessionID(act) <= 0 {
		return "", nil
	}
	return shared.TerminateActionEndReason(act)
}

// closeTerminatedSessionInTx marks the target session as ended inside the
// action-completion transaction when a terminate action finishes cleanly.
func (s *Service) closeTerminatedSessionInTx(txCtx context.Context, updated domain.Action, endReason apiv3.SessionEndReason, now time.Time) error {
	if !endReason.IsWritten() || s.sessions == nil {
		return nil
	}
	targetSessionID := terminateResultSessionID(updated)
	if targetSessionID <= 0 {
		return nil
	}
	sess, sErr := s.sessions.GetSessionByID(txCtx, targetSessionID)
	if sErr != nil {
		if errors.Is(sErr, domain.ErrNotFound) {
			return nil
		}
		return sErr
	}
	if sess.EndedAt == nil {
		if _, cErr := s.sessions.CloseSession(txCtx, targetSessionID, endReason, now); cErr != nil {
			return cErr
		}
	}
	return nil
}

func terminateResultSessionID(updated domain.Action) int64 {
	if updated.TargetSessionID != nil && *updated.TargetSessionID > 0 {
		return *updated.TargetSessionID
	}
	if len(updated.Parameters) == 0 {
		return 0
	}
	var p struct {
		SessionID int64 `json:"session_id"`
	}
	if json.Unmarshal(updated.Parameters, &p) == nil && p.SessionID > 0 {
		return p.SessionID
	}
	return 0
}
