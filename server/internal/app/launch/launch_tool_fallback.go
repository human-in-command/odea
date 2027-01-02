package launch

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func handoffIDOfParams(raw []byte) int64 {
	if len(raw) == 0 {
		return 0
	}
	params, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)
	if values == nil || params.HandoffID == nil || *params.HandoffID <= 0 {
		return 0
	}
	return *params.HandoffID
}

func (s *Service) retryRejectedAutoLaunch(
	txCtx context.Context,
	actor domain.Actor,
	failedAct domain.Action,
	cause string,
	now time.Time,
) (*domain.Action, []string, error) {
	if !toolaccounts.IsSpawnActionType(failedAct.Type) || failedAct.State != domain.ActionStateRejected {
		return nil, nil, nil
	}
	if isReliefLaunch(failedAct.Parameters) || handoffIDOfParams(failedAct.Parameters) > 0 {
		return nil, nil, nil
	}
	if domain.ChoiceOfParams(failedAct.Parameters) != domain.ChoiceOdea {
		return nil, nil, nil
	}
	params, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](failedAct.Parameters)
	if values == nil {
		return nil, nil, nil
	}
	triedTools := domain.AppendTriedTool(domain.TriedToolsOfParams(failedAct.Parameters), params.Tool)
	if len(triedTools) == 0 {
		return nil, nil, nil
	}

	input, prepared, reqActor := autoLaunchToolFallbackRequest(actor, failedAct, params, triedTools)
	refusalCtx := launchRefusalContext{role: input.Role, machineName: input.Machine}
	txCtx = s.withRetryBounds(txCtx, failedAct)
	triedAccounts := domain.TriedOfParams(failedAct.Parameters)
	plan, err := s.planLaunch(txCtx, reqActor, input, prepared, refusalCtx, triedAccounts)
	if err != nil {
		if asRefusal(err) != nil && !errors.Is(err, domain.ErrUnavailable) {
			return nil, triedTools, nil
		}
		return nil, nil, err
	}
	if plan == nil || !s.isWithinRetryBounds(txCtx, reqActor, plan.sel) {
		return nil, triedTools, nil
	}
	normNext := strings.ToLower(strings.TrimSpace(domain.NormalizeToolAlias(plan.sel.Tool)))
	if normNext == "" || slices.Contains(triedTools, normNext) {
		return nil, triedTools, nil
	}

	prov, label := s.refusedSubscription(txCtx, reqActor, failedAct, params)
	next := chainRetryParams(failedAct.Parameters, params, plan, triedAccounts, prov, label, cause)
	next.TriedTools = triedTools
	if levels := shared.LevelBoundsIn(txCtx); levels.IsBounded() {
		level := s.launchedLevel(txCtx, reqActor, plan.sel)
		next.Level = &level
	}
	nextJSON, err := json.Marshal(next)
	if err != nil {
		return nil, nil, err
	}
	if err := s.observeRepeatedLaunch(txCtx, failedAct); err != nil {
		return nil, nil, err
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
		return nil, nil, err
	}
	if s.stores.Seats != nil {
		if err := s.stores.Seats.RepeatSeatReservation(txCtx, failedAct.ID, created.ID, now); err != nil {
			return nil, nil, err
		}
	}
	return &created, nil, nil
}

func autoLaunchToolFallbackRequest(
	actor domain.Actor,
	failedAct domain.Action,
	params apiv3.SpawnParameters,
	triedTools []string,
) (LaunchSessionInput, launchPrepared, domain.Actor) {
	str := func(v *string) string {
		if v == nil {
			return ""
		}
		return strings.TrimSpace(*v)
	}
	origin := failedAct.OriginThreadID
	if origin == nil || *origin <= 0 {
		if params.OriginThreadID > 0 {
			origin = &params.OriginThreadID
		}
	}
	input := LaunchSessionInput{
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
		originThreadID: input.OriginThreadID,
		machineName:    input.Machine,
		sel:            launchSelection{},
		triedTools:     triedTools,
	}
	reqActor := domain.Actor{UserID: actor.UserID, Kind: domain.ActorOperator}
	if failedAct.RequesterKind == domain.RequesterKindAgent {
		reqActor.Kind = domain.ActorSession
		reqActor.SessionID = deref(failedAct.RequesterSessionID)
		reqActor.AgentID = deref(failedAct.RequesterAgentID)
	}
	return input, prepared, reqActor
}

func (s *Service) recordAutoLaunchRefusal(
	ctx context.Context,
	actor domain.Actor,
	targetMachineID int64,
	failedAct domain.Action,
	reasonCode, reason string,
	triedTools []string,
	now time.Time,
) {
	if s.stores.LaunchRefusals == nil || len(triedTools) == 0 {
		return
	}
	ownerID := actor.UserID
	machineID := targetMachineID
	if (ownerID <= 0 || machineID <= 0) && s.stores.Actions != nil {
		if mID, oID, err := s.stores.Actions.GetActionOwnership(ctx, failedAct.ID); err == nil {
			if machineID <= 0 {
				machineID = mID
			}
			if ownerID <= 0 {
				ownerID = oID
			}
		} else if s.logger != nil {
			s.logger.Warn("read action ownership for launch refusal failed",
				slog.Int64("action_id", failedAct.ID),
				slog.String("error", err.Error()),
			)
		}
	}
	if ownerID <= 0 || machineID <= 0 {
		return
	}
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](failedAct.Parameters)
	repo := ""
	if params.Repo != nil && strings.TrimSpace(*params.Repo) != "" {
		repo = strings.TrimSpace(*params.Repo)
	} else if params.Repository != nil {
		repo = strings.TrimSpace(*params.Repository)
	}
	var threadID *int64
	targetTID, originTID := extractSpawnActionThreads(failedAct)
	if tid := cmp.Or(targetTID, originTID); tid > 0 {
		v := tid
		threadID = &v
	}
	aid := failedAct.ID
	if strings.TrimSpace(reason) == "" {
		reason = "Automatic launch was refused by the machine on all eligible tools."
	}
	if _, err := s.stores.LaunchRefusals.RecordLaunchRefusal(ctx, domain.LaunchRefusal{
		OwnerUserID: ownerID,
		Kind:        domain.LaunchRefusalKindAutoLaunch,
		MachineID:   machineID,
		ActionID:    &aid,
		ThreadID:    threadID,
		Repo:        repo,
		ReasonCode:  strings.TrimSpace(reasonCode),
		Reason:      reason,
		TriedTools:  triedTools,
		OccurredAt:  now,
	}); err != nil && s.logger != nil {
		s.logger.Warn("record auto-launch refusal failed",
			slog.Int64("action_id", failedAct.ID),
			slog.Int64("owner_user_id", ownerID),
			slog.String("error", err.Error()),
		)
	}
}
