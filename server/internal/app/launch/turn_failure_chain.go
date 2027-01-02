package launch

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// spawnChainRetry (#1007) replans through planLaunch, minus the tried subscriptions, an
// Odea-chosen launch whose first turn failed with a retryable kind. It runs in the
// caller's transaction; nil when no candidate passes: the failure is said as usual.
func (s *Service) spawnChainRetry(
	txCtx context.Context,
	actor domain.Actor,
	failedAct domain.Action,
	kind apiv3.TurnFailureKind,
	cause string,
	now time.Time,
	amend func(*apiv3.SpawnParameters) error,
) (*domain.Action, error) {
	params, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](failedAct.Parameters)
	if values == nil {
		return nil, nil // unreadable parameters: no retry
	}
	in, prepared, reqActor, tried := chainRetryRequest(actor, failedAct, params, kind)
	// A retry's refusal is not posted: the failure line is already said.
	rc := launchRefusalContext{role: in.Role, machineName: in.Machine}
	txCtx = s.withRetryBounds(txCtx, failedAct)
	plan, err := s.planLaunch(txCtx, reqActor, in, prepared, rc, tried)
	if err != nil {
		// A failed read is not "no candidate": the report fails.
		if asRefusal(err) != nil && !errors.Is(err, domain.ErrUnavailable) {
			return nil, nil // no candidate left: the failure is said as usual
		}
		return nil, err // a real error goes up
	}
	if plan == nil || !s.isWithinRetryBounds(txCtx, reqActor, plan.sel) {
		return nil, nil
	}
	// Last barrier: a retry must have a target account, and it must not be one
	// already tried — otherwise the chain would loop on the same subscription.
	if !domain.ChainRetryTargetAllowed(plan.sel.AccountID, tried) {
		return nil, nil
	}
	prov, label := s.refusedSubscription(txCtx, reqActor, failedAct, params)
	next := chainRetryParams(failedAct.Parameters, params, plan, tried, prov, label, cause)
	if levels := shared.LevelBoundsIn(txCtx); levels.IsBounded() {
		level := s.launchedLevel(txCtx, reqActor, plan.sel)
		next.Level = &level
	}
	if amend != nil {
		if err := amend(&next); err != nil {
			return nil, err
		}
	}
	nextJSON, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	if err := s.observeRepeatedLaunch(txCtx, failedAct); err != nil {
		return nil, err
	}
	created, err := s.stores.Launches.CreateAction(txCtx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: plan.sel.InstallationID,
		TargetToolAccountID:  plan.sel.AccountID,
		RequesterKind:        failedAct.RequesterKind,
		RequesterAgentID:     failedAct.RequesterAgentID,
		RequesterSessionID:   failedAct.RequesterSessionID,
		RequesterHandle:      failedAct.RequesterHandle,
		OriginThreadID:       failedAct.OriginThreadID,
		ParentActionID:       &failedAct.ID,
		Depth:                failedAct.Depth + 1,
		State:                domain.ActionStateRequested,
		Parameters:           nextJSON,
		RequestedAt:          now,
		ReplacesSessionID:    failedAct.ReplacesSessionID,
	})
	if err != nil {
		return nil, err
	}
	if s.stores.Seats != nil {
		if err := s.stores.Seats.RepeatSeatReservation(txCtx, failedAct.ID, created.ID, now); err != nil {
			return nil, err
		}
	}
	return &created, nil
}

// chainRetryRequest rebuilds the original launch request from the failed action's
// parameters: the same thread, role, brief, level and project, with nothing imposed
// (the chain only runs for an Odea-chosen launch), plus the accumulated tried list.
func chainRetryRequest(
	actor domain.Actor,
	failedAct domain.Action,
	params apiv3.SpawnParameters,
	kind apiv3.TurnFailureKind,
) (LaunchSessionInput, launchPrepared, domain.Actor, []domain.TriedAttempt) {
	str := func(v *string) string {
		if v == nil {
			return ""
		}
		return strings.TrimSpace(*v)
	}
	var model string
	if params.Model != nil {
		model = *params.Model
	}
	tried := domain.TriedOfParams(failedAct.Parameters)
	tried = domain.AppendTried(tried, params.ToolAccountID, model, kind == apiv3.TurnFailureModelGone)

	origin := failedAct.OriginThreadID
	if origin == nil || *origin <= 0 {
		if params.OriginThreadID > 0 {
			origin = &params.OriginThreadID
		}
	}
	in := LaunchSessionInput{
		ThreadID:       deref(params.ThreadID),
		OriginThreadID: deref(origin),
		Machine:        cmp.Or(str(params.Machine), actor.MachineName),
		Level:          str(params.Level),
		Role:           str(params.Role),
		Brief:          str(params.Brief),
		Repo:           cmp.Or(str(params.Repo), str(params.Repository)),
		CWD:            cmp.Or(str(params.CWD), str(params.Folder)),
		Confirm:        true,
	}
	prepared := launchPrepared{
		originThreadID: in.OriginThreadID,
		machineName:    in.Machine,
		sel:            launchSelection{},
	}
	reqActor := domain.Actor{UserID: actor.UserID, Kind: domain.ActorOperator}
	if failedAct.RequesterKind == domain.RequesterKindAgent {
		reqActor.Kind = domain.ActorSession
		reqActor.SessionID = deref(failedAct.RequesterSessionID)
		reqActor.AgentID = deref(failedAct.RequesterAgentID)
	}
	return in, prepared, reqActor, tried
}

// refusedSubscription names the subscription the failed action ran on, for the
// chain's refusal list: the parameters first, then the account itself — the plan's
// snapshot no longer lists the tried accounts, so the owner's list is read.
func (s *Service) refusedSubscription(
	txCtx context.Context,
	reqActor domain.Actor,
	failedAct domain.Action,
	params apiv3.SpawnParameters,
) (string, string) {
	// The account the failed action ran on wins over the parameters, which may
	// still carry the previous attempt's fields (#1007).
	failedAccID := failedAct.TargetToolAccountID
	if failedAccID == nil {
		if params.ToolAccountID > 0 {
			failedAccID = &params.ToolAccountID
		}
	}
	if failedAccID != nil {
		// Text only: the parameters name the subscription when this read fails. It
		// runs in its own savepoint, since a failed statement would otherwise abort
		// the transaction that launches the retry.
		var accounts []domain.ToolAccount
		if err := s.tx.WithinTx(txCtx, func(readCtx context.Context) error {
			var readErr error
			accounts, readErr = s.stores.ToolAccounts.ListToolAccountsByOwner(readCtx, reqActor.UserID)
			return readErr
		}); err != nil {
			s.warnRead("tool accounts", deref(failedAct.TargetSessionID), err)
		}
		for i := range accounts {
			acc := &accounts[i]
			if acc.ID == *failedAccID {
				return acc.Provider, acc.Label
			}
		}
	}
	prov := providerOfAction(failedAct)
	return prov, strings.TrimSpace(params.AccountLabel)
}

// chainRetryParams builds the next action's parameters: the same work, the new
// selection, its own choice fact ("odea", so the chain continues after a second
// failure), the accumulated tried list and refusals, and the new model's effort.
func chainRetryParams(
	failedParams []byte,
	next apiv3.SpawnParameters,
	plan *launchPlan,
	tried []domain.TriedAttempt,
	prov, label, cause string,
) apiv3.SpawnParameters {
	choice := domain.ChoiceOdea
	next.Tool = plan.sel.Tool
	next.ToolVersionMajor = plan.sel.toolVersionMajor
	next.Model = &plan.sel.Model
	next.MachineID = &plan.mach.ID
	next.Machine = &plan.mach.Name
	next.Choice = &choice
	next.Tried = tried
	// The chain's refusals travel with the action: the start line says them, and
	// the last failure line lists them.
	next.Refusals = domain.AppendRefusal(domain.RefusalsOfParams(failedParams), prov, label, cause)
	next.Reasoning = plan.sel.effort
	// Every account field is replaced, so a stale provider or account of the
	// previous attempt never rides along (#1007).
	toolaccounts.PopulateActionAccountParams(&next, plan.sel.AccountID, plan.sel.Provider, plan.snap.ownerAccounts)
	return next
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func providerOfAction(act domain.Action) string {
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](act.Parameters)
	return strings.TrimSpace(params.Provider)
}
