package launch

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TurnFailureInput is a connector's report of a turn it could not run for one
// of its sessions.
type TurnFailureInput struct {
	SessionKey string
	Cause      string
	Kind       string // apiv3.TurnFailureKind; "" from an older connector means "other"
	SignIn     bool   // the tool must be signed in again
	FirstTurn  bool   // the first turn of a spawn
	GaveUp     bool   // the connector will not try again

	CredentialFingerprint string
}

type TurnFailureResult struct {
	Said bool // a line was written in a thread
	Wait bool // the session had worked: report again if its wake-ups fail too
}

// ReportTurnFailure says why a session does not answer. A failed first turn
// fails the spawn, unless its session has already written in Odea: its threads
// get the same line as a spawn that never started. A session that can no longer be woken is said once, in the open thread where
// it was last needed, until it writes again.
type turnFailureTarget struct {
	key       string
	cause     string
	kind      apiv3.TurnFailureKind
	sess      domain.SessionDetail
	known     bool
	firstTurn bool
	act       domain.Action
	spawned   bool
	wait      bool
}

func parseTurnFailureInput(actor domain.Actor, in TurnFailureInput) (string, string, apiv3.TurnFailureKind, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return "", "", "", domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report failed turns.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	key := strings.TrimSpace(in.SessionKey)
	if key == "" {
		return "", "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"A session key is required to report a failed turn.",
			"Provide 'session_key' in the request body.",
			apiv3.FieldProblem{Name: "session_key", Problem: "required"},
		)
	}
	cause := domain.TurnFailureCause(in.Cause)
	kind, err := apiv3.ParseTurnFailureKind(in.Kind)
	if err != nil {
		return "", "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Unknown turn failure kind.",
			"Send one of: other, model_gone, sign_in, quota, network, credential.",
			apiv3.FieldProblem{Name: "kind", Problem: "unknown"},
		)
	}
	return key, cause, kind, nil
}

func (s *Service) resolveTurnFailureTarget(ctx context.Context, actor domain.Actor, in TurnFailureInput) (turnFailureTarget, error) {
	key, cause, kind, err := parseTurnFailureInput(actor, in)
	if err != nil {
		return turnFailureTarget{}, err
	}
	out := turnFailureTarget{key: key, cause: cause, kind: kind}
	out.sess, err = s.sessions.FindActiveSessionByKey(ctx, actor.MachineID, key)
	out.known = err == nil
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return turnFailureTarget{}, err
	}

	firstTurn := in.FirstTurn
	if firstTurn && !out.known {
		if out.sess, out.known, err = s.endedReliefSuccessor(ctx, actor.MachineID, key); err != nil {
			return turnFailureTarget{}, err
		}
	}
	if firstTurn && out.known {
		written, err := s.stores.SpawnActions.SessionHasWritten(ctx, out.sess.ID)
		if err != nil {
			return turnFailureTarget{}, err
		}
		// A turn a usage limit cut is never waited on: the session has unfinished
		// work and the failure is its persistent state (below).
		if written && !in.SignIn && !in.GaveUp && kind != apiv3.TurnFailureQuota {
			out.wait = true
			return out, nil
		}
		firstTurn = !written
	}

	out.firstTurn = firstTurn
	if firstTurn {
		if out.known {
			out.act, err = s.stores.SpawnActions.FindSpawnActionForSession(ctx, out.sess.ID, actor.MachineID, key)
		} else {
			// The tool died before it declared its session.
			out.act, err = s.stores.SpawnAttach.FindUnattachedSpawnActionBySessionKey(ctx, actor.MachineID, key)
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return turnFailureTarget{}, err
		}
		out.spawned = err == nil
	}
	if !out.known && !out.spawned {
		return turnFailureTarget{}, domain.NotFound(
			apiv3.CodeUnknownSession,
			"No active session of this machine has this key.",
			"Nothing to do: the session has ended.",
		)
	}
	return out, nil
}

// ReportTurnFailure persists the failure state and records any visible notification
// or retry chain action.
func (s *Service) ReportTurnFailure(ctx context.Context, actor domain.Actor, in TurnFailureInput) (TurnFailureResult, error) {
	if err := s.accounts.RecordTurnCredential(ctx, actor, toolaccounts.TurnCredentialReport{
		SessionKey: in.SessionKey, Fingerprint: in.CredentialFingerprint, Failure: cmp.Or(in.Kind, string(apiv3.TurnFailureOther)),
	}); err != nil {
		return TurnFailureResult{}, err
	}
	target, err := s.resolveTurnFailureTarget(ctx, actor, in)
	if err != nil {
		return TurnFailureResult{}, err
	}
	if target.wait {
		return TurnFailureResult{Wait: true}, nil
	}

	now := s.clock.Now().UTC()
	var (
		event        string
		posted       = map[int64]int64{}
		retryAct     *domain.Action
		retryTermAct *domain.Action
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		clear(posted)
		ev, retry, retryTerm, txErr := s.applyTurnFailureInTx(txCtx, actor, target, in, posted, now)
		event = ev
		retryAct = retry
		retryTermAct = retryTerm
		return txErr
	})
	if err != nil {
		return TurnFailureResult{}, err
	}
	for tid, mid := range posted {
		s.messaging.PublishThreadWakeup(ctx, tid, domain.LiveMessageCreated{
			ThreadID: tid, MessageID: mid, Event: event,
		}, now)
	}
	s.publishTurnFailureActions(ctx, actor.MachineID, retryAct, retryTermAct)

	// A failed turn sets the account aside as a failed launch does: the
	// account is the one the session was spawned on.
	act := target.act
	spawned := target.spawned
	if !spawned && target.known {
		act, err = s.stores.SpawnActions.FindSpawnActionForSession(ctx, target.sess.ID, actor.MachineID, target.key)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return TurnFailureResult{}, err
		}
		spawned = err == nil
	}
	if spawned && target.kind != apiv3.TurnFailureModelGone && target.kind != apiv3.TurnFailureCredential {
		// A withdrawn model is not a credit event: never "credit paused" for it.
		var sess *domain.SessionDetail
		if target.known {
			sess = &target.sess
		}
		s.recordAccountFailurePause(ctx, actor.UserID, actor.MachineID, act, sess, target.cause, nil, now)
	}
	return TurnFailureResult{Said: len(posted) > 0}, nil
}

func (s *Service) applyTurnFailureInTx(
	txCtx context.Context,
	actor domain.Actor,
	target turnFailureTarget,
	in TurnFailureInput,
	posted map[int64]int64,
	now time.Time,
) (string, *domain.Action, *domain.Action, error) {
	// Record the persistent turn failure first so even sessions without a thread
	// keep the state; omit the blockage line for non-first quota cuts handled by the relay.
	if target.known && in.Kind != "" {
		if err := s.stores.DeliveryState.SetTurnFailureBlockage(txCtx, target.sess.ID, blockageCause(target.cause, target.kind), string(target.kind), now); err != nil {
			return "", nil, nil, err
		}
		if !target.firstTurn && target.kind == apiv3.TurnFailureQuota {
			return "", nil, nil, nil
		}
	}

	var (
		content      string
		lineEvent    domain.ThreadEvent
		threadIDs    []int64
		retryAct     *domain.Action
		retryTermAct *domain.Action
	)
	if target.spawned {
		act := target.act
		var err error
		content, lineEvent, threadIDs, retryAct, retryTermAct, err = s.applySpawnFailureInTx(
			txCtx, actor, target.sess, target.known, &act, target.cause, target.kind, in.SignIn, now,
		)
		if err != nil || content == "" {
			return "", retryAct, retryTermAct, err
		}
		if retryAct != nil {
			threadIDs = nil
		} else if act.ParentActionID != nil {
			content, lineEvent = appendChainRefusalsToFailure(act, target.cause, content, lineEvent)
		}
	} else {
		var err error
		content, lineEvent, threadIDs, err = s.buildWakeFailureInTx(
			txCtx, actor, target.sess, target.key, target.cause, target.kind, in.SignIn, in.GaveUp,
		)
		if err != nil {
			return "", nil, nil, err
		}
	}

	event, err := s.postTurnFailureThreadsInTx(txCtx, threadIDs, content, lineEvent, posted, now)
	return event, retryAct, retryTermAct, err
}

// firstTurnFailureResult is the result of a spawn whose first turn failed.
type firstTurnFailureResult struct {
	Detail          string `json:"detail"`
	FirstTurnFailed bool   `json:"first_turn_failed"`
}

func (s *Service) applySpawnFailureInTx(
	txCtx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	known bool,
	act *domain.Action,
	cause string,
	kind apiv3.TurnFailureKind,
	signIn bool,
	now time.Time,
) (string, domain.ThreadEvent, []int64, *domain.Action, *domain.Action, error) {
	result, _ := json.Marshal(firstTurnFailureResult{Detail: cause, FirstTurnFailed: true})
	failed, err := s.stores.SpawnActions.FailSpawnAction(txCtx, act.ID, result, now)
	if err != nil || !failed {
		return "", nil, nil, nil, nil, err
	}
	act.State = domain.ActionStateFailed
	_, launchEv := formatSpawnFailureMessage(*act, cause, "")
	launchEv.SignIn = signIn
	content, _ := formatSpawnFailureMessage(*act, failureLine(cause, launchEv.Tool, launchEv.Machine, signIn, kind), "")
	targetThread, originThread := extractSpawnActionThreads(*act)
	threadIDs := uniquePositiveThreadIDs(targetThread, originThread)

	relief, choice := isReliefLaunch(act.Parameters), domain.ChoiceOfParams(act.Parameters)
	if relief {
		choice = domain.ChoiceOdea
	}
	if !domain.RetryableFirstTurnFailure(kind, choice) {
		return content, launchEv, threadIDs, nil, nil, nil
	}
	if relief && known {
		retryAct, err := s.spawnReliefRetry(txCtx, actor, sess, *act, kind, cause, now)
		return content, launchEv, threadIDs, retryAct, nil, err
	}
	retryAct, err := s.spawnChainRetry(txCtx, actor, *act, kind, cause, now, nil)
	if err != nil || retryAct == nil || !known {
		return content, launchEv, threadIDs, retryAct, nil, err
	}
	retryTermAct, err := s.terminateRetriedSessionInTx(txCtx, sess, *act, now)
	return content, launchEv, threadIDs, retryAct, retryTermAct, err
}

func (s *Service) terminateRetriedSessionInTx(
	txCtx context.Context,
	sess domain.SessionDetail,
	act domain.Action,
	now time.Time,
) (*domain.Action, error) {
	termParams, err := shared.MarshalTerminateActionParams(shared.TerminatePayloadInput{
		MachineID: sess.MachineID, SessionID: sess.ID, Tool: sess.Adapter,
		SessionKey: sess.SessionKey, Code: sess.Code, PID: sess.PID, CWD: sess.CWD,
		Reason: "retried on another subscription (launch chain)", EndReason: apiv3.SessionEndFailed, SpawnAct: &act,
	})
	if err != nil {
		return nil, err
	}
	termAct, err := s.stores.Launches.CreateAction(txCtx, domain.Action{
		Type:            domain.ActionTypeSessionTerminate,
		TargetSessionID: &sess.ID,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: "Odea",
		OriginThreadID:  act.OriginThreadID,
		ParentActionID:  &act.ID,
		Depth:           act.Depth + 1,
		State:           domain.ActionStateRequested,
		Parameters:      termParams,
		RequestedAt:     now,
	})
	if err != nil {
		return nil, err
	}
	if _, err = s.sessions.CloseSession(txCtx, sess.ID, apiv3.SessionEndFailed, now); err != nil {
		return nil, err
	}
	if err = s.stores.Authz.RemoveSessionFromOpenThreads(txCtx, sess.ID); err != nil {
		return nil, err
	}
	return &termAct, nil
}

func (s *Service) buildWakeFailureInTx(
	txCtx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	key, cause string,
	kind apiv3.TurnFailureKind,
	signIn, gaveUp bool,
) (string, domain.ThreadEvent, []int64, error) {
	threadID, err := s.stores.SpawnActions.ThreadForWakeFailure(txCtx, sess.ID)
	if err != nil {
		return "", nil, nil, err
	}
	label := sess.Handle() + "#" + sess.Code
	if role := strings.TrimSpace(sess.Role); role != "" {
		label = sess.Handle() + "#" + role
	}
	content := fmt.Sprintf("%s can no longer be woken, its messages wait: %s", label,
		failureLine(cause, sess.Adapter, sess.MachineName, signIn, kind))
	lineEvent := domain.InvitedEvent{
		Cause: domain.InviteCauseWakeFailed,
		WakeFail: &domain.WakeFailDetail{
			Machine: sess.MachineName, Reason: cause, Session: label, SessionID: sess.ID,
			SignIn: signIn, Tool: sess.Adapter,
		},
	}
	threadIDs := uniquePositiveThreadIDs(threadID)
	if gaveUp {
		// Only says the line in one more thread: the failure is said without it.
		sact, err := s.stores.SpawnActions.FindSpawnActionForSession(txCtx, sess.ID, actor.MachineID, key)
		switch {
		case err == nil:
			_, origin := extractSpawnActionThreads(sact)
			threadIDs = uniquePositiveThreadIDs(append(threadIDs, origin)...)
		case !errors.Is(err, domain.ErrNotFound):
			s.warnRead("spawn action", sess.ID, err)
		}
	}
	return content, lineEvent, threadIDs, nil
}

func appendChainRefusalsToFailure(act domain.Action, cause, content string, lineEvent domain.ThreadEvent) (string, domain.ThreadEvent) {
	refusals := domain.AppendRefusal(domain.RefusalsOfParams(act.Parameters), providerOfAction(act), "", cause)
	formatted := domain.FormatRefusalList(refusals)
	if formatted == "" {
		return content, lineEvent
	}
	content += "; " + formatted
	if launchEv, ok := lineEvent.(domain.LaunchFailedEvent); ok {
		launchEv.Refusals = domain.ChainRefusalsOf(domain.RefusalsOfParams(act.Parameters))
		lineEvent = launchEv
	}
	return content, lineEvent
}

func (s *Service) postTurnFailureThreadsInTx(
	txCtx context.Context,
	threadIDs []int64,
	content string,
	lineEvent domain.ThreadEvent,
	posted map[int64]int64,
	now time.Time,
) (string, error) {
	if len(threadIDs) == 0 {
		return "", nil
	}
	event, evData, err := domain.EncodeEventFields(lineEvent)
	if err != nil {
		return "", err
	}
	for _, tid := range threadIDs {
		mid, err := s.stores.Actions.PostThreadSystemMessage(txCtx, tid, content, event, evData, now)
		if err != nil {
			return "", err
		}
		if mid > 0 {
			posted[tid] = mid
		}
	}
	return event, nil
}

func (s *Service) publishTurnFailureActions(ctx context.Context, machineID int64, retryAct, retryTermAct *domain.Action) {
	for _, act := range []*domain.Action{retryAct, retryTermAct} {
		if act == nil {
			continue
		}
		s.publishMachineWake(ctx, machineID, domain.LiveActionRequested{
			ActionID: act.ID,
			Type:     act.Type,
		})
	}
}

// blockageCause: the state carries what to do, before the cause, for a
// withdrawn model or a reached usage limit.
func blockageCause(cause string, kind apiv3.TurnFailureKind) string {
	switch kind {
	case apiv3.TurnFailureModelGone:
		return strings.TrimSpace(domain.ModelGoneHint) + " " + cause
	case apiv3.TurnFailureQuota:
		return strings.TrimSpace(domain.QuotaHint) + " " + cause
	case apiv3.TurnFailureCredential:
		return strings.TrimSpace(domain.CredentialHint) + " " + cause
	}
	return cause
}

// failureLine: the cause line plus, for a withdrawn model or a reached usage
// limit, what to do.
func failureLine(cause, tool, machine string, signIn bool, kind apiv3.TurnFailureKind) string {
	line := domain.TurnFailureLine(cause, tool, machine, signIn)
	if kind == apiv3.TurnFailureModelGone {
		line += domain.ModelGoneHint
	}
	if kind == apiv3.TurnFailureQuota {
		line += domain.QuotaHint
	}
	if kind == apiv3.TurnFailureCredential {
		line += domain.CredentialHint
	}
	return line
}

// ReportTurnSuccess: a connector reports a turn that really succeeded. Only
// this clears a 'turn' failure state on the session; clearing nothing (unknown
// or ended session, no state, a 'delivery' state) is a no-op.
func (s *Service) ReportTurnSuccess(ctx context.Context, actor domain.Actor, sessionKey, fingerprint string) error {
	if err := s.accounts.RecordTurnCredential(ctx, actor, toolaccounts.TurnCredentialReport{SessionKey: sessionKey, Fingerprint: fingerprint}); err != nil {
		return err
	}
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report successful turns.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	key := strings.TrimSpace(sessionKey)
	if key == "" {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"A session key is required to report a successful turn.",
			"Provide 'session_key' in the request body.",
			apiv3.FieldProblem{Name: "session_key", Problem: "required"},
		)
	}
	sess, err := s.sessions.FindActiveSessionByKey(ctx, actor.MachineID, key)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.stores.DeliveryState.ClearTurnBlockage(ctx, sess.ID); err != nil {
		return err
	}
	// The first successful turn of a session on a paused account ends its pause (and
	// the single trial it may hold).
	s.liftAccountPauseAfterTurn(ctx, sess)
	return nil
}
