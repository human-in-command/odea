package handoff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/app/shared"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type RequestHandoffInput struct {
	Reason         string
	DelayMinutes   int
	Tool           string
	Model          string
	Reasoning      string
	Level          string
	PromptCacheTTL string
	Confirm        bool
	// ConfirmExhausted is separate from Confirm: it approves only a 409 account_exhausted (#912).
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
	SetupByOdea bool
	// The warm hibernation sets KeepContinuation: no arbitration nor refusal at the request;
	// the wake-up checks the setup and arbitrates only when it is unavailable.
	KeepContinuation bool
	ToolAccountID    int64
	// ActorKind is who asks: the refusal of a successor's tool is worded for
	// them. Empty for the handoffs Odea launches itself.
	ActorKind  domain.ActorKind
	OwnerChose bool
}

type preparedHandoff struct {
	Tool              string
	Model             string
	Reasoning         string
	Level             string
	Isolation         string
	PromptCacheTTL    string
	PromptCacheOrigin apiv3.PromptCacheOrigin
	Depth             int
	ToolChanged       bool
	Choice            *domain.HandoffChoice
	FallbackCredit    bool
	// CurrentTool and CurrentModel describe the outgoing session, to tell a
	// level rise from a continuation.
	CurrentTool    string
	CurrentModel   string
	CurrentEffort  string
	LevelFallback  *domain.LevelFallback
	WaitsForLevels bool
	WaitCause      domain.HandoffWaitCause
	// Project carries the data marks of the session's project (#211).
	Project         handoffProject
	TargetInstID    *int64
	TargetAccountID *int64
	Provider        string
	// LaunchChoice says who chose the setup: "odea" when the level arbitration
	// did, so a failed first turn of the successor falls back to the next
	// subscription; empty or "requester" otherwise.
	LaunchChoice              string
	Arbitrated                bool
	ArbitratedSaturated       bool
	ArbitratedSaturatedReason string
	ArbitratedUnavailable     string
}

// The outgoing session is left running (#121). A read failure refuses too:
// suspension must never be skipped silently.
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

func (arb handoffArbitrationResult) subscription(kept *domain.ToolAccount) (string, *int64) {
	if kept != nil {
		return strings.ToLower(strings.TrimSpace(kept.Provider)), &kept.ID
	}
	if arb.accountID > 0 {
		id := arb.accountID
		return arb.provider, &id
	}
	return arb.provider, nil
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
	allInstallations = domain.FilterInstallationsForTried(allInstallations, project.closed)
	_, availableInstallations, _ := toolaccountsapp.FilterAvailableInstallations(allInstallations, choices)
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
	installations = domain.WithoutInstallationsAwaitingMajorConfirmation(installations)
	if len(installations) == 0 {
		return handoffArbitrationResult{}, nil
	}
	var arbChoice *domain.ArbitrationChoice
	var arbErr error
	if project.marks.ClientZDR {
		arbChoice, arbErr = s.accounts.PickForClient(ctx, toolaccountsapp.ClientPick{
			OwnerUserID: sess.OwnerUserID, Rank: rankToArbitrate, Installations: installations,
			Kind: "handoff", Project: project.marks, ToolNamed: reqTool != "",
		})
	} else if reqTool != "" {
		arbChoice, arbErr = s.accounts.ArbitrateForTool(ctx, sess.OwnerUserID, rankToArbitrate, installations, project.marks, "handoff")
	} else {
		arbChoice, arbErr = s.accounts.ArbitrateForRank(ctx, sess.OwnerUserID, rankToArbitrate, installations, project.marks, "handoff", nil)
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

type handoffAdmission struct {
	project                              handoffProject
	reqTool, reqModel, targetTool, model string
	reasoning, provider                  string
	accountID                            *int64
	rank                                 int
	setModel                             func(string)
}

type admittedHandoff struct {
	quad             launchapp.QuadrupletResolution
	model, reasoning string
}

func (s *Service) admitHandoffSetup(ctx context.Context, sess domain.SessionDetail, input RequestHandoffInput, asked handoffAdmission) (admittedHandoff, error) {
	project, targetTool := asked.project, asked.targetTool
	finalModel, finalReasoning, provider, accountID, err := s.applyHandoffZDRChoice(
		ctx, sess.OwnerUserID, asked.rank, project, asked.reqModel, targetTool, asked.model, asked.reasoning, asked.provider, asked.accountID, asked.setModel,
	)
	if err != nil {
		return admittedHandoff{}, err
	}
	if err := s.checkHandoffToolNotSuspended(ctx, sess, targetTool); err != nil {
		return admittedHandoff{}, err
	}
	if ref := domain.CheckProjectTool(project.marks, targetTool, project.machine, project.accounts); ref != nil {
		return admittedHandoff{}, ref
	}
	quad, err := s.prepareHandoffQuadruplet(ctx, input.ActorKind, sess, asked.reqTool, asked.reqModel, targetTool, finalModel, provider, accountID, project)
	if err != nil {
		return admittedHandoff{}, err
	}
	if quad.Refusal != nil {
		return admittedHandoff{}, quad.Refusal
	}
	if quad.Model != "" && quad.Model != finalModel {
		finalModel = quad.Model
		finalReasoning = domain.ReconcileModelEffort(finalModel, finalReasoning)
		asked.setModel(finalModel)
	}
	if err := s.checkHandoffNotExhausted(ctx, sess, input, targetTool, finalModel, quad.AccountID); err != nil {
		return admittedHandoff{}, err
	}
	if ref := domain.CheckProjectModel(project.marks, targetTool, finalModel, project.machine, project.accounts); ref != nil {
		return admittedHandoff{}, ref
	}
	return admittedHandoff{quad: quad, model: finalModel, reasoning: finalReasoning}, nil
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

	project, err := s.loadSuccessorProject(ctx, sess, in, currentTool)
	if err != nil {
		return preparedHandoff{}, err
	}
	inheritedModel, inheritedReasoning, inheritedLevel, depth, previous, err := s.inheritedSetup(ctx, sess)
	if err != nil {
		return preparedHandoff{}, err
	}
	levelChoices, levelLegacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return preparedHandoff{}, err
	}

	kept, err := s.handoffAccount(ctx, sess, in, currentTool, inheritedModel)
	if err != nil {
		return preparedHandoff{}, err
	}

	setup := handoffAsked{tool: currentTool, model: inheritedModel, effort: inheritedReasoning, level: inheritedLevel, rank: targetRank,
		reqTool: reqTool, reqModel: reqModel, reqReasoning: reqReasoning, choices: levelChoices, legacy: levelLegacy}
	ctx, bounded := s.boundHandoff(ctx, sess, in.OwnerChose, setup)
	if bounded.moved() {
		targetRank = domain.RankOfCognitiveLevel(bounded.to)
		reqModel, reqReasoning, reqLevel, kept, inheritedLevel = "", "", "", nil, string(bounded.to)
	}
	// A model already resolved (the delayed launch of a handoff) is not arbitrated again.
	var arb handoffArbitrationResult
	waiting := handoffWait{bounded: bounded, setup: setup, isChosen: reqModel != "" || kept != nil,
		prep: preparedHandoff{Tool: currentTool, Model: inheritedModel, Reasoning: inheritedReasoning, CurrentTool: currentTool,
			CurrentModel: inheritedModel, CurrentEffort: inheritedReasoning, Depth: depth, Project: project}}
	if sess.OwnerUserID > 0 && reqModel == "" && kept == nil {
		arb, err = s.arbitrateHandoffLaunch(
			ctx, sess, project, reqTool, currentTool, inheritedModel, inheritedReasoning, inheritedLevel,
			targetRank, in.UnknownRank, levelChoices, levelLegacy,
		)
		if err != nil {
			return waiting.insteadOf(err)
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
	waiting.isChosen = waiting.isChosen || arb.arbitrated
	waiting.prep.Tool, waiting.prep.Model, waiting.prep.Reasoning, waiting.prep.Choice = targetTool, finalModel, finalReasoning, choice
	arbitratedProvider, arbitratedAccountID := arb.subscription(kept)
	admitted, err := s.admitHandoffSetup(ctx, sess, in, handoffAdmission{project: project, reqTool: reqTool, reqModel: reqModel, targetTool: targetTool,
		model: finalModel, reasoning: finalReasoning, provider: arbitratedProvider, accountID: arbitratedAccountID, rank: targetRank, setModel: setChoiceModel})
	if err != nil {
		return waiting.insteadOf(err)
	}
	quad, finalModel, finalReasoning := admitted.quad, admitted.model, admitted.reasoning
	var levelFallback *domain.LevelFallback
	if targetRank > 0 {
		levelFallback, choice = buildHandoffLevelFallback(targetRank, targetTool, finalModel, finalReasoning, reqReasoning, levelChoices, levelLegacy, arb.levelReason, choice)
	}
	levelFallback, outsideLevels := bounded.check(targetTool, finalModel, finalReasoning, setup, levelFallback)
	cacheAccounts, err := s.handoffCacheAccounts(ctx, sess, project)
	if err != nil {
		return preparedHandoff{}, err
	}
	cache, cacheRef := resolveHandoffPromptCache(targetTool, cacheAccounts, quad.AccountID, quad.Provider, in.PromptCacheTTL, promptCacheSelectionOf(previous.PromptCacheTTL, previous.PromptCacheOrigin))
	if cacheRef != nil {
		return preparedHandoff{}, cacheRef
	}
	return preparedHandoff{
		Tool: targetTool, Model: finalModel, Reasoning: finalReasoning,
		Level:             handoffLevelKept(reqLevel, reqModel, reqReasoning, inheritedLevel),
		Isolation:         domain.IsolationForSuccessor(previous.Isolation, targetTool, toolChanged),
		PromptCacheTTL:    string(cache.TTL),
		PromptCacheOrigin: cache.Origin,
		CurrentTool:       currentTool, CurrentModel: inheritedModel, CurrentEffort: inheritedReasoning,
		LevelFallback: levelFallback, Project: project,
		TargetInstID: quad.InstallationID, TargetAccountID: quad.AccountID, Provider: quad.Provider,
		Depth: depth, ToolChanged: toolChanged, Choice: choice,
		FallbackCredit: strings.TrimSpace(in.HandoffNote) != "" && strings.EqualFold(strings.TrimSpace(in.TriggerKind), "auto"),
		Arbitrated:     arb.arbitrated, ArbitratedSaturated: arb.saturated,
		ArbitratedUnavailable: arb.unavailable, ArbitratedSaturatedReason: arb.saturatedReason,
	}, outsideLevels
}

type oldSessionEnd struct {
	spawnAct       *domain.Action
	installationID *int64
}

func (s *Service) readOldSessionEnd(ctx context.Context, oldSess domain.SessionDetail) (oldSessionEnd, error) {
	var end oldSessionEnd
	if oldSess.EndedAt != nil {
		return end, nil
	}
	spawnAct, err := s.stores.HandoffInventory.GetSessionLastSpawnAction(ctx, oldSess.ID)
	if err != nil || spawnAct == nil {
		return end, err
	}
	end.spawnAct = spawnAct
	_, _, instID, err := s.stores.HandoffInventory.GetSessionHandoffMetadata(ctx, oldSess.ID)
	if err != nil {
		return end, err
	}
	if instID != nil && *instID > 0 {
		end.installationID = instID
	}
	return end, nil
}

func (s *Service) finishOldSession(
	ctx context.Context,
	handoff domain.Handoff,
	oldSess domain.SessionDetail,
	end oldSessionEnd,
	succLabel string,
	gentle bool,
	now time.Time,
) {
	if oldSess.EndedAt != nil {
		_ = s.stores.Handoffs.SetHandoffEnd(ctx, handoff.ID, domain.HandoffEndClosed, nil)
		return
	}

	if end.spawnAct != nil {
		if gentle {
			if wait, _ := shared.SessionWaitsForGentleEnd(ctx, s.ephemeral, oldSess.ID); domain.HandoffSoftEndShouldWait(wait, handoff.WaitEndsAt, now) {
				_ = s.stores.Handoffs.SetHandoffPendingEnd(ctx, handoff.ID, now)
				return
			}
		}
		built, buildErr := shared.HandoffTerminateAction(shared.HandoffTerminateInput{
			Session: shared.TerminatePayloadInput{
				MachineID:  oldSess.MachineID,
				SessionID:  oldSess.ID,
				Tool:       domain.InferSessionTool(oldSess.Adapter, oldSess.AgentType),
				SessionKey: oldSess.SessionKey,
				Code:       oldSess.Code,
				PID:        oldSess.PID,
				CWD:        oldSess.CWD,
			},
			HandoffID:          handoff.ID,
			Successor:          succLabel,
			Spawn:              end.spawnAct,
			OriginThreadID:     end.spawnAct.OriginThreadID,
			InstallationID:     end.installationID,
			RequesterKind:      handoff.RequesterKind,
			RequesterAgentID:   handoff.RequesterAgentID,
			RequesterSessionID: handoff.RequesterSessionID,
			RequesterHandle:    handoff.RequesterHandle,
		}, now)
		if buildErr == nil {
			var created domain.Action
			actErr := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
				var txErr error
				created, txErr = s.stores.Launches.CreateAction(txCtx, built)
				if txErr != nil {
					return txErr
				}
				aid := created.ID
				return s.stores.Handoffs.SetHandoffEnd(txCtx, handoff.ID, domain.HandoffEndTerminated, &aid)
			})
			if actErr == nil {
				shared.PublishMachineWake(ctx, s.bus, s.clock, oldSess.MachineID, domain.LiveActionRequested{
					ActionID:  created.ID,
					HandoffID: handoff.ID,
					SessionID: oldSess.ID,
					Type:      created.Type,
				})
				return
			}
		}
	}

	// Externally managed session (terminal/IDE), or the terminate could not be queued.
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
	inTurn, _ := shared.SessionWaitsForGentleEnd(ctx, s.ephemeral, sessionID)
	if domain.HandoffSoftEndShouldWait(inTurn, pending.WaitEndsAt, now) {
		return false, nil
	}
	oldSess, err := s.sessions.GetSessionByID(ctx, pending.SessionID)
	gone := errors.Is(err, domain.ErrNotFound)
	if err != nil && !gone {
		return false, err
	}
	var end oldSessionEnd
	if !gone {
		if end, err = s.readOldSessionEnd(ctx, oldSess); err != nil {
			return false, err
		}
	}
	claimed, err := s.stores.HandoffReturns.TakePendingHandoffEnd(ctx, pending.ID)
	if err != nil || !claimed {
		return false, err
	}
	if gone {
		_ = s.stores.Handoffs.SetHandoffEnd(ctx, pending.ID, domain.HandoffEndClosed, nil)
		return true, nil
	}
	var succLabel string
	if pending.SuccessorSessionID != nil {
		if succ, sErr := s.sessions.GetSessionByID(ctx, *pending.SuccessorSessionID); sErr == nil { // best effort: only names the successor in a line
			succLabel = succ.DisplayLabel()
		}
	}
	s.finishOldSession(ctx, pending, oldSess, end, succLabel, false, now)
	return true, nil
}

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

// One query for all the done handoffs, not one per handoff (#1435).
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

// The 30-minute AFTER_RETURN cooldown stops handoffs from looping right after a takeover.
func (s *Service) IsHandoffReturnCooldownActive(ctx context.Context, sessionID int64) (bool, error) {
	dec, err := s.handoffReturnCooldown(ctx, sessionID, nil, nil)
	if err != nil {
		return false, err
	}
	return dec.Active, nil
}
