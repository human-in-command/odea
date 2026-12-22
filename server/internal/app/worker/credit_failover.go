package worker

// Worker credit failover tick and owner credit evaluation.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

// RunCreditFailoverTick evaluates unavailable subscriptions per owner (exhausted
// credit, human suspension, or repeated launch failures), posts alerts when a
// session waits, and triggers at most one automatic cross-tool switch per owner
// per tick. Dormant sessions are never woken or alerted.
func (s *Service) RunCreditFailoverTick(ctx context.Context) (int, error) {
	var (
		totalEffects  int
		threadEvents  []pendingThreadEvent
		machineEvents []pendingMachineEvent
	)
	now := s.clock.Now().UTC()

	acquired, err := s.withTickLock(ctx, "credit_failover", lockKeyCreditFailover, func(lockCtx context.Context) error {
		owners, err := s.stores.CreditRead.ListToolAccountOwners(lockCtx)
		if err != nil {
			return err
		}
		for _, ownerID := range owners {
			n, te, me, err := s.evaluateOwnerCreditFailover(lockCtx, ownerID, now)
			if err != nil {
				s.logger.Warn("credit failover evaluation failed for owner",
					slog.Int64("owner_user_id", ownerID),
					slog.String("error", err.Error()),
				)
				continue
			}
			totalEffects += n
			threadEvents = append(threadEvents, te...)
			machineEvents = append(machineEvents, me...)
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, threadEvents, now)
	s.publishMachineEvents(ctx, machineEvents, now)
	return totalEffects, nil
}

func (s *Service) evaluateOwnerCreditFailover(
	ctx context.Context,
	ownerID int64,
	now time.Time,
) (int, []pendingThreadEvent, []pendingMachineEvent, error) {
	inputs, err := s.loadCreditFailoverInputs(ctx, ownerID, now)
	if err != nil {
		return 0, nil, nil, err
	}
	if inputs == nil {
		return 0, nil, nil, nil
	}
	effects, machineEvents := s.wakeCreditResetMachines(ctx, ownerID, inputs, now)
	var threadEvents []pendingThreadEvent
	blocked := s.collectCreditBlockedSessions(ctx, ownerID, inputs, now)
	if len(blocked) == 0 {
		return effects, threadEvents, machineEvents, nil
	}
	arbiterCtx, err := s.buildCreditFailoverArbiter(ctx, ownerID, inputs, now)
	if err != nil {
		// No switch without it; what is already claimed above still goes out.
		s.logger.Warn("credit failover: switch data unreadable, no switch until the next pass",
			slog.Int64("owner_user_id", ownerID),
			slog.String("error", err.Error()),
		)
		return effects, threadEvents, machineEvents, nil
	}
	switched := false
	for _, c := range blocked {
		out := s.handleCreditBlockedSession(ctx, ownerID, c, inputs, arbiterCtx, switched, now)
		effects += out.effects
		threadEvents = append(threadEvents, out.threadEvents...)
		machineEvents = append(machineEvents, out.machineEvents...)
		switched = switched || out.switched
	}
	return effects, threadEvents, machineEvents, nil
}

// creditSessionOutcome is what handling one blocked session produced.
type creditSessionOutcome struct {
	effects       int
	threadEvents  []pendingThreadEvent
	machineEvents []pendingMachineEvent
	switched      bool
}

// handleCreditBlockedSession ends, switches or pauses one blocked session. No
// further switch is made once the tick has already switched a session.
func (s *Service) handleCreditBlockedSession(
	ctx context.Context,
	ownerID int64,
	c creditBlockedSession,
	inputs *creditFailoverInputs,
	arbiterCtx creditFailoverArbiterContext,
	switched bool,
	now time.Time,
) creditSessionOutcome {
	var out creditSessionOutcome
	idle, idleKnown := creditSessionIdle(inputs.presences[c.sess.SessionID])
	switchHistory := domain.CreditSwitchHistory{
		LaunchedByAgora:    c.sess.LaunchedByAgora,
		AlreadyRelayed:     c.sess.AlreadyRelayed,
		AbandonedAutoCount: c.sess.AbandonedAutoCount,
		LastAbandonedAt:    c.sess.LastAbandonedAt,
	}
	// #1007: the requester launched the same work again in the same thread
	// under the same role — the failed session is ended, not relayed.
	later, err := s.countLaterThreadLaunches(ctx, ownerID, c.sess)
	if err != nil {
		s.warnSessionSkipped(c.sess.SessionID, err)
		return out
	}
	if domain.DuplicateRelaunch(later, c.sess.NeverWorked) {
		me, endErr := s.endDuplicateRelaunchSession(ctx, c, now)
		if endErr != nil {
			s.logger.Warn("credit failover: could not end a duplicate relaunch",
				slog.Int64("session_id", c.sess.SessionID),
				slog.String("error", endErr.Error()),
			)
			return out
		}
		if me != nil {
			out.machineEvents = append(out.machineEvents, *me)
		}
		out.effects++
		return out
	}
	if c.turnCut && inputs.autoSwitch && c.cause != domain.UnavailableCauseSuspended {
		if done, n, events := s.applyTurnCut(ctx, c, inputs, now); done {
			out.effects += n
			out.threadEvents = append(out.threadEvents, events...)
			return out
		}
	}
	var triedOK bool
	if c.tried, triedOK = s.lineageTried(ctx, c.sess, now); !triedOK {
		return out
	}
	targetInst, target, err := s.selectCreditFailoverTarget(ctx, c, inputs, arbiterCtx, switchHistory, now)
	if err != nil {
		s.warnSessionSkipped(c.sess.SessionID, err)
		return out
	}
	var chosenTarget *domain.ArbitrationChoice
	if targetInst != nil {
		chosenTarget = &domain.ArbitrationChoice{Model: target}
	}
	// Two sessions never work in the same files at once: without proof that this
	// one is between two turns, it is not switched. When the circuit breaker
	// decides to pause (no healthy target or lineage already relayed), post the
	// deduplicated pause line and leave the session paused cleanly.
	if domain.DecideCreditSwitchAction(switchHistory, chosenTarget, now) == domain.CreditSwitchActionPause || !idleKnown {
		if c.cause == domain.UnavailableCauseLaunchFailures {
			return out
		}
		n, events := s.postCreditAlert(ctx, c, creditAlertHeldThreads(c, inputs), now)
		out.effects += n
		out.threadEvents = append(out.threadEvents, events...)
		return out
	}
	if !idle || switched ||
		(c.sess.LastGlobalAutoAt != nil && now.Before(c.sess.LastGlobalAutoAt.Add(time.Minute))) {
		return out // next tick
	}
	act, err := s.executeCreditSwitch(ctx, ownerID, c, targetInst, target, now, inputs, arbiterCtx)
	if err != nil {
		s.logger.Warn("credit switch failed",
			slog.Int64("session_id", c.sess.SessionID),
			slog.String("error", err.Error()),
		)
		return out
	}
	out.switched = true
	out.effects++
	out.machineEvents = append(out.machineEvents, pendingMachineEvent{
		MachineID: c.sess.MachineID,
		Event: domain.LiveActionCreated{
			ActionID:  act.ID,
			MachineID: c.sess.MachineID,
			Type:      act.Type,
		},
	})
	return out
}

// creditBlockedSession is a session stopped by an unavailable subscription.
type creditBlockedSession struct {
	sess           workerports.CreditSession
	tool           string
	provider       string
	cause          domain.UnavailableCause
	window         domain.QuotaWindow // exhausted, when cause == UnavailableCauseExhausted
	suspendedAt    *time.Time
	handoffWaiting bool
	// project holds the data marks of the session's project.
	project domain.ProjectMarks
	// turnCut: a usage limit cut the session's last turn; tried: the accounts its
	// lineage left in the last day, no target for it.
	turnCut bool
	tried   []domain.TriedAttempt
}

// collectCreditBlockedSessions collects the sessions stopped by an unavailable
// subscription (exhausted credit, human suspension, or repeated launch
// failures) while something awaits them, waiting handoffs first.
func (s *Service) collectCreditBlockedSessions(ctx context.Context, ownerID int64, inputs *creditFailoverInputs, now time.Time) []creditBlockedSession {
	var blocked []creditBlockedSession
	for _, sess := range inputs.sessions {
		if c, ok := s.classifyCreditBlockedSession(ctx, sess, ownerID, inputs, now); ok {
			blocked = append(blocked, c)
		}
	}
	sortCreditBlockedSessions(blocked)
	return blocked
}

// classifyCreditBlockedSession reports whether one open session is blocked by
// an unavailable subscription while something awaits it.
func (s *Service) classifyCreditBlockedSession(ctx context.Context, sess workerports.CreditSession, ownerID int64, inputs *creditFailoverInputs, now time.Time) (creditBlockedSession, bool) {
	tool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	prov := orchestrationapp.ResolveSessionCreditProvider(
		orchestrationapp.CreditSessionProviderInput{
			ToolAccountID: sess.ToolAccountID,
			Model:         sess.Model,
			MachineID:     sess.MachineID,
		},
		tool, inputs.installations, inputs.accounts, inputs.accountByID,
	)
	if prov == "" {
		return creditBlockedSession{}, false
	}
	provKey := prov
	c := creditBlockedSession{sess: sess, tool: tool, provider: prov}
	if at, ok := inputs.suspensions[provKey]; ok {
		c.cause = domain.UnavailableCauseSuspended
		c.suspendedAt = &at
	} else if window := domain.CreditExhausted(inputs.quotasByProv[prov], domain.ScopesForModel(tool, sess.Model, prov), now); window != nil {
		c.cause = domain.UnavailableCauseExhausted
		c.window = *window
	} else if _, ok := inputs.failingProviders[provKey]; ok {
		c.cause = domain.UnavailableCauseLaunchFailures
	} else if domain.TurnCutAwaitsSession(sess.TurnCutAt, sess.NeverWorked) {
		c.cause = domain.UnavailableCauseTurnCut
	} else {
		return creditBlockedSession{}, false
	}
	c.turnCut = domain.TurnCutAwaitsSession(sess.TurnCutAt, sess.NeverWorked)
	c.handoffWaiting = sess.HasActiveHandoff && sess.ActiveHandoffID != nil && sess.ActiveHandoffState == domain.HandoffStateNote
	if sess.HasPendingTerminate || (sess.HasActiveHandoff && !c.handoffWaiting) {
		return creditBlockedSession{}, false // already leaving
	}
	// #1007 C: the emergency relay leaves the sessions of a running launch chain
	// alone — the chain already answers the failure with its next launch.
	if sess.ChainRunning {
		return creditBlockedSession{}, false
	}
	// A suspension moves the session as soon as its turn ends, with nothing
	// waiting; a turn a limit cut is unfinished work whatever the cause found.
	awaited := domain.MessageAwaitsSession(sess.WaitingSince, now) || c.turnCut || c.cause == domain.UnavailableCauseSuspended
	if !c.handoffWaiting && !awaited {
		return creditBlockedSession{}, false
	}
	project, err := s.sessionProjectMarks(ctx, ownerID, sess.SessionID)
	if err != nil {
		s.warnSessionSkipped(sess.SessionID, fmt.Errorf("read project marks: %w", err))
		return creditBlockedSession{}, false
	}
	c.project = project
	// A subscription kept for manual use says nothing when it runs out or fails
	// launches, unless a client project has no other one.
	if c.cause != domain.UnavailableCauseSuspended && !c.project.ClientZDR && inputs.manualOnly[prov] {
		return creditBlockedSession{}, false
	}
	return c, true
}

// sortCreditBlockedSessions puts waiting handoffs first, then the sessions a
// human works with.
func sortCreditBlockedSessions(blocked []creditBlockedSession) {
	sort.SliceStable(blocked, func(i, j int) bool {
		prio := func(c creditBlockedSession) int {
			switch {
			case c.handoffWaiting:
				return 0
			case c.sess.HasHumanThread:
				return 1
			default:
				return 2
			}
		}
		pi, pj := prio(blocked[i]), prio(blocked[j])
		if pi != pj {
			return pi < pj
		}
		return blocked[i].sess.SessionID > blocked[j].sess.SessionID
	})
}

// creditFailoverArbiterContext holds the arbiter setup for one evaluation.
type creditFailoverArbiterContext struct {
	arbiter             domain.Arbiter
	quotaAccounts       map[string]domain.QuotaAccount
	lastSwitchByProv    map[string]time.Time
	targetInstallations []domain.Installation
	activeByAccount     map[int64]int
}

// buildCreditFailoverArbiter builds the arbiter and target context for an owner.
func (s *Service) buildCreditFailoverArbiter(ctx context.Context, ownerID int64, inputs *creditFailoverInputs, now time.Time) (creditFailoverArbiterContext, error) {
	quotaAccounts := make(map[string]domain.QuotaAccount, len(inputs.quotasByProv))
	for prov, windows := range inputs.quotasByProv {
		quotaAccounts[prov] = orchestrationapp.BuildQuotaAccount(prov, windows, now)
	}
	arbiter := domain.NewDefaultArbiter()
	arbiter.ManualOnly = inputs.manualOnly
	arbiter.Suspended = domain.SuspendedProviders(inputs.accounts)
	arbiter.Unknown = domain.UnknownFillings(inputs.accounts, inputs.quotas, now)
	arbiter.Weights = domain.LaunchWeights(inputs.accounts)
	arbiter.PreferredTools = domain.PreferredToolsOf(inputs.accounts)
	// free subscriptions without a reading take turns (#970)
	if s.stores.CreditArbitration != nil {
		launches, err := s.stores.CreditArbitration.ListProviderLastLaunches(ctx, ownerID)
		if err != nil {
			return creditFailoverArbiterContext{}, fmt.Errorf("list last launches: %w", err)
		}
		arbiter.LastLaunch = domain.LastLaunchByProvider(launches)
	}
	arbiter.AccountTiers = domain.BillingTiersOf(inputs.accounts)
	arbiter.QuotaPaused = domain.QuotaPausedProviders(inputs.accounts, now)
	var activeByAccount map[int64]int
	hasLocal := false
	for _, acc := range inputs.accounts {
		if domain.EffectiveAccountBillingTier(acc) == domain.BillingTierLocal {
			hasLocal = true
			break
		}
	}
	if hasLocal && s.stores.CreditArbitration != nil {
		openSessions, err := s.stores.CreditArbitration.ListOpenSessionsForArbitration(ctx, ownerID)
		if err != nil {
			return creditFailoverArbiterContext{}, fmt.Errorf("list open sessions: %w", err)
		}
		activeByAccount = domain.CountActiveSessionsByAccount(openSessions)
	}
	arbiter.LocalUnavailable = domain.LocalUnavailableOf(inputs.installations, inputs.accounts, activeByAccount)
	// A suspended account is never a failover target.
	// Nor is one whose tool waits for the consent of the machine's owner.
	targetInstallations := domain.WithoutInstallationsAwaitingConsent(
		domain.WithoutSuspendedInstallations(inputs.installations, inputs.accounts))
	var lastSwitchByProv map[string]time.Time
	if s.stores.CreditArbitration != nil {
		recentSwitches, err := s.stores.CreditArbitration.ListRecentCreditSwitches(ctx, ownerID, now.Add(-domain.CreditTargetCooldown))
		if err != nil {
			return creditFailoverArbiterContext{}, fmt.Errorf("list recent credit switches: %w", err)
		}
		lastSwitchByProv = domain.LatestCreditSwitchByProvider(recentSwitches, now)
	}
	return creditFailoverArbiterContext{
		arbiter:             arbiter,
		quotaAccounts:       quotaAccounts,
		lastSwitchByProv:    lastSwitchByProv,
		targetInstallations: targetInstallations,
		activeByAccount:     activeByAccount,
	}, nil
}

// countLaterThreadLaunches counts the launches the requester made again in the
// blocked session's origin thread under its role, after the session started
// (#1007). Without an origin thread or a role there is nothing to compare.
// Its own spawn is left out of the count: unread, it would count as a duplicate.
func (s *Service) countLaterThreadLaunches(ctx context.Context, ownerID int64, sess workerports.CreditSession) (int, error) {
	if sess.LaunchOriginThreadID == nil || *sess.LaunchOriginThreadID <= 0 || strings.TrimSpace(sess.Role) == "" {
		return 0, nil
	}
	exclude := int64(0)
	spawnAct, err := s.stores.Actions.FindSpawnActionForSession(ctx, sess.SessionID, sess.MachineID, sess.SessionKey)
	switch {
	case err == nil:
		exclude = spawnAct.ID
	case !errors.Is(err, domain.ErrNotFound):
		return 0, fmt.Errorf("find spawn action: %w", err)
	}
	n, err := s.stores.CreditRescue.CountLaterThreadLaunches(ctx, ownerID, *sess.LaunchOriginThreadID, sess.Role, sess.StartedAt, exclude)
	if err != nil {
		return 0, fmt.Errorf("count later thread launches: %w", err)
	}
	return n, nil
}

// warnSessionSkipped logs a failed read that leaves a session for the next pass:
// without it, nothing is decided about this session.
func (s *Service) warnSessionSkipped(sessionID int64, err error) {
	s.logger.Warn("credit failover: read failed, the session waits for the next pass",
		slog.Int64("session_id", sessionID),
		slog.String("error", err.Error()),
	)
}

// creditSwitchLevel is the level of the session's launch, while it still runs the model of
// that launch: the successor is picked at it and carries it on.
func creditSwitchLevel(c creditBlockedSession) string {
	return domain.LaunchLevelKept(c.tool, c.sess.Model, c.sess.Reasoning, c.sess.LaunchParams)
}

// selectCreditFailoverTarget finds the best failover target for a blocked
// session when its switch history allows a switch.
func (s *Service) selectCreditFailoverTarget(ctx context.Context, c creditBlockedSession, inputs *creditFailoverInputs, arbiterCtx creditFailoverArbiterContext, switchHistory domain.CreditSwitchHistory, now time.Time) (*domain.Installation, domain.AvailableModel, error) {
	// Suspending is the human's own act: it always switches, regardless of
	// auto_switch_on_unavailable. Exhausted credit and repeated launch
	// failures require the setting.
	if (!inputs.autoSwitch && c.cause != domain.UnavailableCauseSuspended) || !domain.CreditSwitchAllowed(switchHistory, now) {
		return nil, domain.AvailableModel{}, nil
	}
	// Find the best target of the same level on the same machine, respecting project marks.
	var (
		machInsts   []domain.Installation
		machChoices []domain.InventoryChoice
		choicesRead bool
	)
	if s.stores.CreditArbitration != nil {
		// The repository approval check below depends on them.
		choices, err := s.stores.CreditArbitration.ListInventoryChoicesByMachine(ctx, c.sess.MachineID)
		if err != nil {
			return nil, domain.AvailableModel{}, fmt.Errorf("list inventory choices: %w", err)
		}
		machChoices, choicesRead = choices, true
		for _, inst := range inputs.installations {
			if inst.MachineID == c.sess.MachineID {
				machInsts = append(machInsts, inst)
			}
		}
	}
	rank := domain.SuccessorRank(0, creditSwitchLevel(c), c.tool, c.sess.Model, c.sess.Reasoning, inputs.choices, inputs.overrides)
	sessInstallations := domain.FilterInstallationsForTried(
		domain.InstallationsForProject(arbiterCtx.targetInstallations, inputs.accounts, c.project), c.tried)
	var onMachine []domain.Installation
	for _, inst := range sessInstallations {
		if inst.MachineID == c.sess.MachineID {
			onMachine = append(onMachine, inst)
		}
	}
	// The machine's known installations, before suspension filtering: when
	// every one of them is suspended there is no candidate, and resolving
	// from the filtered ones alone would offer the whole grid (#732).
	var knownOnMachine []domain.Installation
	for _, inst := range inputs.installations {
		if inst.MachineID == c.sess.MachineID {
			knownOnMachine = append(knownOnMachine, inst)
		}
	}
	// As for a launch, a model of the grid takes the exact ID its tool declares:
	// the host connector refuses any other.
	sessCatalog := domain.FilterModelsForTried(
		shared.ResolveArbitrableModelsForAccounts(onMachine, inputs.accounts, inputs.choices, inputs.overrides), inputs.accounts, onMachine, c.tried)
	if domain.AllKnownInstallationsSuspended(knownOnMachine, inputs.accounts) {
		sessCatalog = nil
	}
	if c.project.ClientZDR || c.project.NoSupervised {
		sessCatalog = domain.ModelsOffered(sessCatalog, onMachine, inputs.accounts, c.project, c.project.ClientZDR)
	}
	targetInst, target := pickFailoverTarget(
		arbiterCtx.arbiter.ForProject(c.project, inputs.accounts), sessCatalog, arbiterCtx.quotaAccounts, inputs.quotasByProv, arbiterCtx.lastSwitchByProv, sessInstallations, inputs.accounts,
		c.sess.MachineID, c.provider, c.tool, rank, c.cause, inputs.failingProviders, now,
	)
	// No successor in a project the owner has not approved.
	if targetInst != nil && choicesRead &&
		domain.RepositoryToApprove(targetInst.Tool, machInsts, c.sess.Repo, c.sess.CWD, machChoices) != nil {
		targetInst = nil
	}
	return targetInst, target, nil
}

// executeCreditSwitch creates the emergency handoff and successor spawn action.
func (s *Service) executeCreditSwitch(ctx context.Context, ownerID int64, c creditBlockedSession, targetInst *domain.Installation, target domain.AvailableModel, now time.Time, inputs *creditFailoverInputs, arbiterCtx creditFailoverArbiterContext) (domain.Action, error) {
	paramsMap, note := s.buildCreditSwitchParams(ctx, c, targetInst, target, now)
	var act domain.Action
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var handoffID int64
		if c.handoffWaiting {
			handoffID = *c.sess.ActiveHandoffID
		} else {
			dueAt := now.Add(15 * time.Minute)
			params, _ := json.Marshal(paramsMap)
			created, txErr := s.stores.CreditRescue.CreateAutoHandoff(txCtx, domain.Handoff{
				SessionID:       c.sess.SessionID,
				AgentID:         c.sess.AgentID,
				State:           domain.HandoffStateNote,
				RequesterKind:   "operator",
				RequesterHandle: "Odea",
				OwnerUserID:     &ownerID,
				Parameters:      params,
				HandoffNote:     note,
				Reason:          fmt.Sprintf("Automatic emergency handoff from %s (%s) to %s/%s.", c.provider, c.cause, targetInst.Tool, target.ID),
				RequestedAt:     now,
				DueAt:           &dueAt,
				DepositedAt:     &now,
				TriggerKind:     "auto",
			})
			if txErr != nil {
				return txErr
			}
			handoffID = created.ID
		}
		paramsMap["handoff_id"] = handoffID
		resolvedAcc := orchestrationapp.ResolveFailoverTargetAccount(*targetInst, target, inputs.accounts, inputs.quotas, arbiterCtx.activeByAccount, now)
		if resolvedAcc.Suspended != nil || resolvedAcc.OutOfCatalog != nil {
			return domain.ErrConflict
		}
		targetAccountID := resolvedAcc.AccountID
		orchestrationapp.PopulateActionAccountParams(paramsMap, targetAccountID, resolvedAcc.Provider, inputs.accounts)
		params, _ := json.Marshal(paramsMap)
		var txErr error
		act, txErr = s.stores.Actions.CreateWorkerAction(txCtx, domain.Action{
			Type:                 domain.ActionTypeSessionSpawn,
			TargetInstallationID: &targetInst.ID,
			TargetToolAccountID:  targetAccountID,
			RequesterKind:        "operator",
			RequesterHandle:      "Odea",
			OriginThreadID:       c.sess.LaunchOriginThreadID,
			Depth:                1,
			State:                domain.ActionStateRequested,
			Parameters:           params,
			RequestedAt:          now,
		})
		if txErr != nil {
			return txErr
		}
		updated, txErr := s.stores.CreditRescue.UpdateHandoffRescueLaunch(txCtx, handoffID, note, act.ID, now)
		if txErr != nil {
			return txErr
		}
		if !updated {
			return domain.ErrConflict
		}
		return s.postMovedLinesTx(txCtx, c, targetInst.Tool, target.ID, now)
	})
	if err != nil {
		return domain.Action{}, err
	}
	return act, nil
}

func (s *Service) sessionProjectMarks(ctx context.Context, ownerID, sessionID int64) (domain.ProjectMarks, error) {
	return orchestrationapp.SessionProjectMarks(ctx, s.stores.ProjectMarks, ownerID, sessionID)
}

// creditSessionIdle reports whether a session is between two turns; known is
// false when its machine says nothing about its turns.
func creditSessionIdle(p ports.SessionPresence) (idle, known bool) {
	if p.InTurn == nil {
		return false, false
	}
	state := strings.ToLower(strings.TrimSpace(p.ActivityState))
	return !*p.InTurn && state != "working" && p.PulseState != "alive_busy", true
}
