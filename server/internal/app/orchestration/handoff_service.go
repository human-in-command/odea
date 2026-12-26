package orchestration

// Handoff service: inputs, shared preparation and finishing helpers, and
// return-status queries.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type RequestHandoffInput struct {
	Reason       string
	DelayMinutes int
	Tool         string
	Model        string
	Reasoning    string
	Level        string
	Confirm      bool
	// ConfirmExhausted approves an explicit handoff (tool or model named) toward
	// a subscription exhausted or paused for quota, refused with 409
	// account_exhausted otherwise (#912). Separate from Confirm.
	ConfirmExhausted bool
	HandoffNote      string
	TriggerKind      string
	TriggerContext   *int
	TriggerThreshold *int
	// ApprovedBy is the id of the human message approving a max-tier
	// successor requested by an agent (--approved-by); 0 when none is cited.
	ApprovedBy int64
	// UnknownRank is the rank to arbitrate when the session's own rank cannot be
	// read (no recorded model or effort); 0 keeps the session's tool as it is.
	UnknownRank int
	// KeepContinuation asks for the successor to keep the tool, model and effort
	// of the session as they are: no credit arbitration and no refusal when the
	// handoff is requested. The warm hibernation sets it; the wake-up checks the
	// setup and arbitrates only when it is unavailable.
	KeepContinuation bool
	// ActorKind is who asks: the refusal of a successor's tool is worded for
	// them. Empty for the handoffs Odea launches itself.
	ActorKind domain.ActorKind
}

type preparedHandoff struct {
	Tool           string
	Model          string
	Reasoning      string
	Level          string
	Isolation      string
	Depth          int
	ToolChanged    bool
	Choice         *domain.HandoffChoice
	FallbackCredit bool
	// CurrentTool and CurrentModel describe the outgoing session, to tell a
	// level rise from a continuation.
	CurrentTool   string
	CurrentModel  string
	CurrentEffort string
	// LevelFallback is set when the requested level could not be served.
	LevelFallback *domain.LevelFallback
	// Project carries the data marks of the session's project (#211).
	Project         handoffProject
	TargetInstID    *int64
	TargetAccountID *int64
	Provider        string
	// LaunchChoice says who chose the setup: "odea" when the level arbitration
	// did, so a failed first turn of the successor falls back to the next
	// subscription; empty or "requester" otherwise.
	LaunchChoice string
	// Arbitrated is true when credit arbitration picked a candidate;
	// ArbitratedSaturated is true when that candidate came from an already
	// saturated subscription (and ArbitratedUnavailable says why).
	Arbitrated          bool
	ArbitratedSaturated bool
	// ArbitratedSaturatedReason says why, when ArbitratedSaturated.
	ArbitratedSaturatedReason string
	ArbitratedUnavailable     string
}

// checkHandoffToolNotSuspended refuses a successor whose tool no account in play
// serves (#121). The outgoing session itself is left running. A read
// failure refuses too: suspension must never be skipped silently.
func (s *Service) checkHandoffToolNotSuspended(ctx context.Context, sess domain.SessionDetail, tool string) error {
	if sess.OwnerUserID <= 0 || strings.TrimSpace(tool) == "" {
		return nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	if !domain.ReadSuspensions(accounts).Any() {
		return nil
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	if ref := domain.CheckToolNotSuspended(tool, insts, accounts); ref != nil {
		return ref
	}
	return nil
}

func sessionDisplayLabel(sess domain.SessionDetail) string {
	base := fmt.Sprintf("%s#%s", sess.Handle(), sess.Code)
	if role := strings.TrimSpace(sess.Role); role != "" {
		return fmt.Sprintf(`%s "%s"`, base, role)
	}
	return base
}

type handoffArbitrationResult struct {
	tool            string
	model           string
	effort          string
	provider        string
	accountID       int64
	levelReason     string
	arbitrated      bool
	saturated       bool
	unavailable     string
	saturatedReason string
}

func (s *Service) arbitrateHandoffLaunch(
	ctx context.Context,
	sess domain.SessionDetail,
	project handoffProject,
	reqTool, currentTool, inheritedModel, inheritedReasoning, inheritedLevel string,
	targetRank, unknownRank int,
	levelChoices []domain.LevelModelChoice,
	levelLegacy []domain.UserLevelOverride,
) (handoffArbitrationResult, error) {
	rankToArbitrate := domain.SuccessorRank(targetRank, inheritedLevel, currentTool, inheritedModel, inheritedReasoning, levelChoices, levelLegacy)
	if rankToArbitrate == 0 {
		rankToArbitrate = unknownRank
	}
	if rankToArbitrate <= 0 {
		return handoffArbitrationResult{}, nil
	}
	allInstallations, instErr := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if instErr != nil {
		return handoffArbitrationResult{}, fmt.Errorf("list installations for machine %d: %w", sess.MachineID, instErr)
	}
	// A failed guard read refuses.
	choices, choicesErr := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, sess.MachineID)
	if choicesErr != nil {
		return handoffArbitrationResult{}, fmt.Errorf("list inventory choices for machine %d: %w", sess.MachineID, choicesErr)
	}
	_, availableInstallations, _ := filterAvailableInstallations(allInstallations, choices)
	installations := availableInstallations
	if reqTool != "" {
		var filtered []domain.Installation
		for _, inst := range availableInstallations {
			if strings.EqualFold(domain.NormalizeToolAlias(inst.Tool), reqTool) {
				filtered = append(filtered, inst)
			}
		}
		installations = filtered
	}
	installations = domain.InstallationsForProject(installations, project.accounts, project.marks)
	if len(installations) == 0 {
		return handoffArbitrationResult{}, nil
	}
	var arbChoice *domain.ArbitrationChoice
	var arbErr error
	if project.marks.ClientZDR {
		arbChoice, arbErr = s.pickForClient(ctx, clientPick{
			OwnerUserID: sess.OwnerUserID, Rank: rankToArbitrate, Installations: installations,
			Kind: "handoff", Project: project.marks, ToolNamed: reqTool != "",
		})
	} else if reqTool != "" {
		arbChoice, arbErr = s.arbitrateForTool(ctx, sess.OwnerUserID, rankToArbitrate, installations, project.marks, "handoff")
	} else {
		arbChoice, arbErr = s.arbitrateForRank(ctx, sess.OwnerUserID, rankToArbitrate, installations, project.marks, "handoff", nil)
	}
	if arbErr != nil {
		return handoffArbitrationResult{}, arbErr
	}
	if arbChoice == nil {
		return handoffArbitrationResult{}, nil
	}
	res := handoffArbitrationResult{
		tool:            domain.NormalizeToolAlias(arbChoice.Model.Tool),
		model:           strings.TrimSpace(arbChoice.Model.ID),
		effort:          arbChoice.Model.Effort,
		provider:        strings.ToLower(strings.TrimSpace(arbChoice.Model.Account)),
		accountID:       arbChoice.Model.ToolAccountID,
		levelReason:     arbChoice.Unavailable,
		arbitrated:      true,
		saturated:       arbChoice.Saturated,
		unavailable:     arbChoice.Unavailable,
		saturatedReason: arbChoice.SaturatedReason,
	}
	// A plain continuation on the same model keeps the effort of the
	// session, when it already gives that level.
	if targetRank == 0 && arbChoice.Unavailable == "" && strings.EqualFold(res.tool, currentTool) &&
		domain.CanonicalModelID(res.model) == domain.CanonicalModelID(inheritedModel) {
		res.effort = ""
	}
	return res, nil
}

func buildHandoffChoice(
	reqTool, reqModel, reqReasoning, reqLevel, currentTool, inheritedModel, inheritedReasoning string,
	arb handoffArbitrationResult,
) (targetTool string, toolChanged bool, choice *domain.HandoffChoice, finalModel, finalReasoning string) {
	targetTool = reqTool
	if targetTool == "" && arb.tool != "" {
		targetTool = arb.tool
	}
	if targetTool == "" {
		targetTool = currentTool
	}
	toolChanged = targetTool != "" && currentTool != "" && !strings.EqualFold(targetTool, currentTool)

	setChoice := func() *domain.HandoffChoice {
		if choice == nil {
			choice = &domain.HandoffChoice{}
		}
		return choice
	}
	if reqTool != "" || (toolChanged && arb.tool != "") {
		setChoice().Tool = targetTool
	}
	if reqModel != "" {
		m := reqModel
		setChoice().Model = &m
	} else if arb.model != "" {
		m := arb.model
		setChoice().Model = &m
	}
	if reqReasoning != "" {
		r := reqReasoning
		setChoice().Reasoning = &r
	} else if arb.effort != "" && reqModel == "" {
		r := arb.effort
		setChoice().Reasoning = &r
	}
	if reqLevel != "" {
		setChoice().Level = reqLevel
	}

	finalModel, finalReasoning = domain.ResolveSuccessorModelEffort(
		choice,
		inheritedModel,
		inheritedReasoning,
		toolChanged,
		targetTool,
	)
	return targetTool, toolChanged, choice, finalModel, finalReasoning
}

// handoffLevelKept is the level recorded on the successor. None when an effort
// or a model was asked without one: the model it gets may then be of another
// level, which its own model tells.
func handoffLevelKept(reqLevel, reqModel, reqReasoning, inheritedLevel string) string {
	if reqLevel == "" && reqModel == "" && reqReasoning == "" {
		return inheritedLevel
	}
	return reqLevel
}

func (s *Service) prepareHandoffLaunch(
	ctx context.Context,
	sess domain.SessionDetail,
	in RequestHandoffInput,
) (_ preparedHandoff, err error) {
	// Nothing is written here: any error that is not a refusal is a failed read.
	defer func() { err = domain.ReadFailed(err) }()
	currentTool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	reqTool, reqModel, reqReasoning, reqLevel, targetRank, err := parseHandoffLaunchRequest(in)
	if err != nil {
		return preparedHandoff{}, err
	}

	project, err := s.loadHandoffProject(ctx, sess)
	if err != nil {
		return preparedHandoff{}, err
	}
	inheritedModel, inheritedReasoning, inheritedLevel, depth, previous, err := s.inheritedSetup(ctx, sess)
	if err != nil {
		return preparedHandoff{}, err
	}
	levelChoices, levelLegacy, err := s.levelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return preparedHandoff{}, err
	}

	// A model already resolved (the delayed launch of a handoff) is not arbitrated again.
	var arb handoffArbitrationResult
	if sess.OwnerUserID > 0 && reqModel == "" {
		arb, err = s.arbitrateHandoffLaunch(
			ctx, sess, project, reqTool, currentTool, inheritedModel, inheritedReasoning, inheritedLevel,
			targetRank, in.UnknownRank, levelChoices, levelLegacy,
		)
		if err != nil {
			return preparedHandoff{}, err
		}
	}

	targetTool, toolChanged, choice, finalModel, finalReasoning := buildHandoffChoice(
		reqTool, reqModel, reqReasoning, reqLevel, currentTool, inheritedModel, inheritedReasoning, arb,
	)
	setChoiceModel := func(m string) {
		if choice == nil {
			choice = &domain.HandoffChoice{}
		}
		choice.Model = &m
	}
	arbitratedProvider := arb.provider
	var arbitratedAccountID *int64
	if arb.accountID > 0 {
		id := arb.accountID
		arbitratedAccountID = &id
	}
	finalModel, finalReasoning, arbitratedProvider, arbitratedAccountID, err = s.applyHandoffZDRChoice(
		ctx, sess.OwnerUserID, targetRank, project, reqModel, targetTool, finalModel, finalReasoning, arbitratedProvider, arbitratedAccountID, setChoiceModel,
	)
	if err != nil {
		return preparedHandoff{}, err
	}
	if err := s.checkHandoffToolNotSuspended(ctx, sess, targetTool); err != nil {
		return preparedHandoff{}, err
	}
	if ref := domain.CheckProjectTool(project.marks, targetTool, project.machine, project.accounts); ref != nil {
		return preparedHandoff{}, ref
	}
	quad, qErr := s.prepareHandoffQuadruplet(ctx, in.ActorKind, sess, reqTool, reqModel, targetTool, finalModel, arbitratedProvider, arbitratedAccountID, project)
	if qErr != nil {
		return preparedHandoff{}, qErr
	}
	if quad.Refusal != nil {
		return preparedHandoff{}, quad.Refusal
	}
	if quad.Model != "" && quad.Model != finalModel {
		finalModel = quad.Model
		finalReasoning = domain.ReconcileModelEffort(finalModel, finalReasoning)
		setChoiceModel(finalModel)
	}
	// Explicit handoff toward an exhausted or quota-paused subscription (#912),
	// refused once the successor's account and model are resolved, unless
	// confirmed. Handoffs Odea triggers itself stay exempt.
	if err := s.checkHandoffNotExhausted(ctx, sess, in, targetTool, finalModel, quad.AccountID); err != nil {
		return preparedHandoff{}, err
	}
	if ref := domain.CheckProjectModel(project.marks, targetTool, finalModel, project.machine, project.accounts); ref != nil {
		return preparedHandoff{}, ref
	}
	var levelFallback *domain.LevelFallback
	if targetRank > 0 {
		levelFallback, choice = buildHandoffLevelFallback(
			targetRank, targetTool, finalModel, finalReasoning, reqReasoning,
			levelChoices, levelLegacy, arb.levelReason, choice,
		)
	}
	isolation := domain.IsolationForSuccessor(previous.Isolation, targetTool, toolChanged)
	fallbackCredit := strings.TrimSpace(in.HandoffNote) != "" && strings.EqualFold(strings.TrimSpace(in.TriggerKind), "auto")

	return preparedHandoff{
		Tool:                      targetTool,
		Model:                     finalModel,
		Reasoning:                 finalReasoning,
		Level:                     handoffLevelKept(reqLevel, reqModel, reqReasoning, inheritedLevel),
		Isolation:                 isolation,
		CurrentTool:               currentTool,
		CurrentModel:              inheritedModel,
		CurrentEffort:             inheritedReasoning,
		LevelFallback:             levelFallback,
		Project:                   project,
		TargetInstID:              quad.InstallationID,
		TargetAccountID:           quad.AccountID,
		Provider:                  quad.Provider,
		Depth:                     depth,
		ToolChanged:               toolChanged,
		Choice:                    choice,
		FallbackCredit:            fallbackCredit,
		Arbitrated:                arb.arbitrated,
		ArbitratedSaturated:       arb.saturated,
		ArbitratedUnavailable:     arb.unavailable,
		ArbitratedSaturatedReason: arb.saturatedReason,
	}, nil
}

func (s *Service) finishOldSession(
	ctx context.Context,
	handoff domain.Handoff,
	oldSess domain.SessionDetail,
	succLabel string,
	gentle bool,
	now time.Time,
) {
	if oldSess.EndedAt != nil {
		_ = s.stores.Handoffs.SetHandoffEnd(ctx, handoff.ID, domain.HandoffEndClosed, nil)
		return
	}

	prevSpawn, _ := s.stores.HandoffInventory.GetSessionLastSpawnAction(ctx, oldSess.ID)
	launchedByAgora := prevSpawn != nil

	if launchedByAgora {
		if gentle && s.isSessionInTurn(ctx, oldSess.ID) {
			_ = s.stores.Handoffs.SetHandoffPendingEnd(ctx, handoff.ID, now)
			return
		}
		tool := domain.InferSessionTool(oldSess.Adapter, oldSess.AgentType)
		paramsJSON, paramsErr := shared.MarshalTerminateActionParams(shared.TerminatePayloadInput{
			MachineID:  oldSess.MachineID,
			SessionID:  oldSess.ID,
			Tool:       tool,
			SessionKey: oldSess.SessionKey,
			Code:       oldSess.Code,
			PID:        oldSess.PID,
			CWD:        oldSess.CWD,
			Reason:     fmt.Sprintf("handed off to %s", succLabel),
			EndReason:  apiv3.SessionEndHandoff,
			HandoffID:  handoff.ID,
			SpawnAct:   prevSpawn,
		})
		if paramsErr == nil {
			var targetInstID *int64
			if _, _, instID, mErr := s.stores.HandoffInventory.GetSessionHandoffMetadata(ctx, oldSess.ID); mErr == nil && instID != nil && *instID > 0 {
				iid := *instID
				targetInstID = &iid
			}
			var (
				termAct domain.Action
				actErr  error
			)
			actErr = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
				sid := oldSess.ID
				var txErr error
				termAct, txErr = s.stores.Launches.CreateAction(txCtx, domain.Action{
					Type:                 domain.ActionTypeSessionTerminate,
					TargetSessionID:      &sid,
					TargetInstallationID: targetInstID,
					RequesterKind:        handoff.RequesterKind,
					RequesterAgentID:     handoff.RequesterAgentID,
					RequesterSessionID:   handoff.RequesterSessionID,
					RequesterHandle:      handoff.RequesterHandle,
					Depth:                1,
					State:                domain.ActionStateRequested,
					Parameters:           paramsJSON,
					RequestedAt:          now,
				})
				if txErr != nil {
					return txErr
				}
				aid := termAct.ID
				return s.stores.Handoffs.SetHandoffEnd(txCtx, handoff.ID, domain.HandoffEndTerminated, &aid)
			})
			if actErr == nil {
				s.publishMachineWake(ctx, oldSess.MachineID, domain.LiveActionRequested{
					ActionID:  termAct.ID,
					HandoffID: handoff.ID,
					SessionID: oldSess.ID,
					Type:      termAct.Type,
				})
				return
			}
		}
	}

	// Externally managed session (terminal/IDE) or terminate queueing fallback:
	// mark handed off and notify the predecessor with a final breadcrumb.
	_ = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.Handoffs.SetHandoffEnd(txCtx, handoff.ID, domain.HandoffEndMarked, nil); err != nil {
			return err
		}
		oid := oldSess.ID
		_, err := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, oldSess.AgentID, &oid, domain.BreadcrumbKindSignal, domain.HandoffLineRelayed(succLabel), now)
		return err
	})
}

// FinishHandoffIfIdle finishes a predecessor session awaiting gentle end once
// it becomes idle or once the 5-minute soft-end wait expires.
func (s *Service) FinishHandoffIfIdle(ctx context.Context, sessionID int64) (bool, error) {
	if s.sessions == nil {
		return false, nil
	}
	pending, err := s.stores.HandoffReturns.GetPendingEndHandoffBySession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	now := s.clock.Now().UTC()
	inTurn := s.isSessionInTurn(ctx, sessionID)
	if domain.HandoffSoftEndShouldWait(inTurn, pending.WaitEndsAt, now) {
		return false, nil
	}
	claimed, err := s.stores.HandoffReturns.TakePendingHandoffEnd(ctx, pending.ID)
	if err != nil || !claimed {
		return false, err
	}
	oldSess, err := s.sessions.GetSessionByID(ctx, pending.SessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			_ = s.stores.Handoffs.SetHandoffEnd(ctx, pending.ID, domain.HandoffEndClosed, nil)
			return true, nil
		}
		return false, err
	}
	succLabel := "successor"
	if pending.SuccessorSessionID != nil {
		if succ, sErr := s.sessions.GetSessionByID(ctx, *pending.SuccessorSessionID); sErr == nil {
			succLabel = sessionDisplayLabel(succ)
		}
	}
	s.finishOldSession(ctx, pending, oldSess, succLabel, false, now)
	return true, nil
}

// GetHandoffReturnStatus computes whether a completed handoff's successor has
// returned, is still expected, or has gone silent past the return deadline.
func (s *Service) GetHandoffReturnStatus(ctx context.Context, handoffID int64, delayMin float64) (*domain.HandoffReturnStatus, error) {
	h, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
	if err != nil {
		return nil, err
	}
	retAt, err := s.stores.HandoffReturns.GetHandoffReturnTimestamp(ctx, handoffID)
	if err != nil {
		return nil, err
	}
	return domain.EvaluateHandoffReturn(h, retAt, s.clock.Now().UTC(), delayMin), nil
}

// ListHandoffReturnStatuses is GetHandoffReturnStatus for already loaded
// handoffs, in one query: the status of each done handoff by ID (#1435).
func (s *Service) ListHandoffReturnStatuses(ctx context.Context, handoffs []domain.Handoff, delayMin float64) (map[int64]*domain.HandoffReturnStatus, error) {
	ids := make([]int64, 0, len(handoffs))
	for _, h := range handoffs {
		if h.State == domain.HandoffStateDone {
			ids = append(ids, h.ID)
		}
	}
	out := make(map[int64]*domain.HandoffReturnStatus, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	returns, err := s.stores.HandoffReturns.ListHandoffReturnTimestamps(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	for _, h := range handoffs {
		if h.State != domain.HandoffStateDone {
			continue
		}
		var retAt *time.Time
		if at, ok := returns[h.ID]; ok {
			retAt = &at
		}
		out[h.ID] = domain.EvaluateHandoffReturn(h, retAt, now, delayMin)
	}
	return out, nil
}

// ListSilentHandoffs lists unseen completed handoffs for ownerUserID whose
// successor has not posted back within delayMin minutes.
func (s *Service) ListSilentHandoffs(ctx context.Context, ownerUserID int64, delayMin float64) ([]domain.Handoff, error) {
	if delayMin <= 0 {
		delayMin = domain.HandoffDefaultReturnDelayMins
	}
	cutoff := s.clock.Now().UTC().Add(-time.Duration(delayMin * float64(time.Minute)))
	return s.stores.HandoffReturns.ListSilentDoneHandoffsByOwner(ctx, ownerUserID, cutoff)
}

func (s *Service) handoffReturnCooldown(ctx context.Context, sessionID int64, triggerContext, triggerThreshold *int) (domain.HandoffReturnCooldownDecision, error) {
	if s.stores.HandoffReturns == nil {
		return domain.HandoffReturnCooldownDecision{}, nil
	}
	ret, err := s.stores.HandoffReturns.GetSuccessorRecentReturn(ctx, sessionID)
	if err != nil {
		return domain.HandoffReturnCooldownDecision{}, err
	}
	return domain.EvaluateHandoffReturnCooldown(domain.HandoffReturnCooldownInput{
		ReturnedAt:       ret.ReturnedAt,
		DoneAt:           ret.DoneAt,
		MinContextUsed:   ret.MinContextUsed,
		TriggerContext:   triggerContext,
		TriggerThreshold: triggerThreshold,
		Now:              s.clock.Now().UTC(),
	}), nil
}

// IsHandoffReturnCooldownActive reports whether sessionID is within the
// 30-minute AFTER_RETURN anti-loop cooldown window after a handoff takeover.
func (s *Service) IsHandoffReturnCooldownActive(ctx context.Context, sessionID int64) (bool, error) {
	dec, err := s.handoffReturnCooldown(ctx, sessionID, nil, nil)
	if err != nil {
		return false, err
	}
	return dec.Active, nil
}
