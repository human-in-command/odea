package launch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type launchSelection struct {
	domain.LaunchTarget
	effort      string
	levelReason string
	promptCache domain.PromptCacheSelection
}

type launchRefusalContext struct {
	notifyTarget   int64
	originThreadID int64
	role           string
	machineName    string
}

func launchNotifyTarget(writable bool, threadID int64) int64 {
	if writable && threadID > 0 {
		return threadID
	}
	return 0
}

func (s *Service) notifyLaunchRefusal(ctx context.Context, rc launchRefusalContext, sel launchSelection, ref *domain.Refusal) {
	s.notifySpawnRefusal(ctx, rc.notifyTarget, rc.originThreadID, rc.role, rc.machineName, sel.Tool, sel.Model, ref.Why, refusalReasonCode(ref), ref.LaunchDetails())
}

func (s *Service) LaunchSession(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (LaunchSessionResult, error) {
	kept := domain.KeptGesture{Asker: actor, Call: domain.KeptCallLaunchSession, Reason: in.Because}
	return shared.MakeGesture(ctx, s.gestures, kept, in, s.makeLaunch)
}

func (s *Service) RepeatKeptGesture(ctx context.Context, kept domain.KeptGesture) (domain.MadeGesture, error) {
	var opensThread bool
	launched, err := shared.RepeatGesture(ctx, s.gestures, kept, func(ctx context.Context, actor domain.Actor, input LaunchSessionInput) (LaunchSessionResult, error) {
		opensThread = input.ThreadID == 0 && input.NewThread != nil
		if err := s.checkThreadsStillRead(ctx, actor, input.ThreadID, input.OriginThreadID); err != nil {
			return LaunchSessionResult{}, err
		}
		return s.makeLaunch(ctx, actor, input)
	})
	if err != nil || !opensThread {
		return domain.MadeGesture{}, err
	}
	return domain.MadeGesture{ThreadID: launched.ThreadID}, nil
}

func (s *Service) checkThreadsStillRead(ctx context.Context, actor domain.Actor, threadIDs ...int64) error {
	for _, threadID := range threadIDs {
		if threadID == 0 || s.messaging == nil {
			continue
		}
		if err := s.messaging.AuthorizeThreadRead(ctx, actor, threadID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) makeLaunch(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (LaunchSessionResult, error) {
	prepared, err := s.launchPrepareActor(ctx, actor, in)
	if err != nil {
		return LaunchSessionResult{}, domain.ReadFailed(err)
	}
	earlyRC := launchRefusalContext{
		originThreadID: prepared.originThreadID,
		role:           strings.TrimSpace(in.Role),
		machineName:    prepared.machineName,
	}
	// #1007 C: while a launch chain of this requester is alive for this thread
	// and role, a new ask for the same role is a 409, not a double launch. Its
	// own confirmation flag (confirm_running) passes, as for the other 409s.
	chainRef, chainErr := s.checkLaunchChainBusy(ctx, actor, in)
	if chainErr != nil {
		return LaunchSessionResult{}, domain.ReadFailed(chainErr)
	}
	if chainRef != nil {
		return LaunchSessionResult{}, chainRef
	}
	if err := s.launchCheckLiaison(ctx, actor, earlyRC, prepared.sel); err != nil {
		return LaunchSessionResult{}, domain.ReadFailed(err)
	}
	targetThreadWritable, inTeamThread, err := s.launchCheckTargetThread(ctx, actor, in, earlyRC, prepared.sel)
	if err != nil {
		return LaunchSessionResult{}, domain.ReadFailed(err)
	}
	replacedID, takeoverRef, takeoverErr := s.checkPausedRole(ctx, actor, in)
	if takeoverErr != nil {
		return LaunchSessionResult{}, domain.ReadFailed(takeoverErr)
	}
	if takeoverRef != nil {
		return LaunchSessionResult{}, takeoverRef
	}
	rc := launchRefusalContext{
		notifyTarget:   launchNotifyTarget(targetThreadWritable, in.ThreadID),
		originThreadID: prepared.originThreadID,
		role:           strings.TrimSpace(in.Role),
		machineName:    prepared.machineName,
	}
	plan, err := s.planLaunch(ctx, actor, in, prepared, rc, nil)
	if err != nil {
		return LaunchSessionResult{}, err
	}
	rank, mach, snap, sel, finalized := plan.rank, plan.mach, plan.snap, plan.finalized.sel, plan.finalized
	if in.Starter {
		// Before any thread exists: a connector that does not declare the starter folder
		// is refused here, in the interface's words, not by a late system line.
		if inst := toolaccounts.FindInstallationByIDOrTool(snap.installations, sel.InstallationID, sel.Tool); inst == nil || !domain.InstallationOffersStarter(inst.Capabilities) {
			return LaunchSessionResult{}, domain.StarterUnavailableRefusal(mach.Name, sel.Tool)
		}
	}
	if err := s.checkLaunchedSeat(ctx, actor, in.Seat); err != nil {
		return LaunchSessionResult{}, err
	}
	creation, err := s.launchCreateTargetThread(ctx, actor, in, actor.UserID, in.ThreadID)
	if err != nil {
		return LaunchSessionResult{}, err
	}
	now := s.clock.Now().UTC()
	input := launchCreationInputFor(actor.UserID, actor, in, mach, creation.threadID, inTeamThread, creation.docsAttached, creation.attachedDocs, sel, rank, finalized.levelFallback, finalized.warning, finalized.resolvedRepo, finalized.resolvedCWD, prepared.originThreadID, finalized.approvedBy, prepared.taskContract, creation.subject, snap.ownerAccounts, now)
	input.replacesSessionID = replacedID
	input.level = finalized.level
	input.confirmMajor = finalized.confirmMajor
	result, err := s.persistLaunchAction(ctx, input)
	if err != nil {
		return LaunchSessionResult{}, err
	}
	s.publishMachineWake(ctx, mach.ID, domain.LiveActionRequested{
		ActionID: result.action.ID,
		Type:     result.action.Type,
	})
	if result.briefMsgIDPtr != nil && creation.threadID > 0 && s.bus != nil {
		ch := fmt.Sprintf("thread_%d", creation.threadID)
		brief := domain.LiveMessagePosted{ThreadID: creation.threadID, MessageID: *result.briefMsgIDPtr, ActionID: result.action.ID}
		if ev, mErr := ports.NewEvent(brief, ch, now); mErr == nil {
			_ = s.bus.Publish(ctx, ch, ev)
		}
	}
	return LaunchSessionResult{
		Action:         result.action,
		ThreadID:       creation.threadID,
		BriefMessageID: result.briefMsgIDPtr,
		ChosenTool:     sel.Tool,
		ChosenModel:    sel.Model,
		ChosenEffort:   sel.effort,
		Rank:           rank,
		LevelFallback:  finalized.levelFallback,
		Warning:        finalized.warning,
		AttachedDocs:   result.attachedDocs,
		TaskContract:   prepared.taskContract,
		Seat:           result.seat,
	}, nil
}

type launchPrepared struct {
	taskContract   *domain.TaskContract
	originThreadID int64
	machineName    string
	rawTool        string
	normalizedTool string
	sel            launchSelection
}

// launchPlan is a launch's final selection, before any write: the machine, the
// resolved tool/model/account and the project marks, all guards passed.
type launchPlan struct {
	rank        int
	mach        domain.Machine
	machineName string
	snap        launchMachineSnapshot
	sel         launchSelection
	finalized   launchFinalized
}

// planLaunch selects without writing: read outside a transaction, written inside.
// exclude holds the (account, model) attempts of a retry chain (#1007): an empty
// model excludes the whole account, a model_gone entry only that model.
func (s *Service) planLaunch(ctx context.Context, actor domain.Actor, in LaunchSessionInput, prepared launchPrepared, rc launchRefusalContext, exclude []domain.TriedAttempt) (_ *launchPlan, err error) {
	// Nothing is written here: any error that is not a refusal is a failed read.
	defer func() { err = domain.ReadFailed(err) }()
	sel := prepared.sel
	rank, mach, machineName, err := s.launchResolveLevelAndMachine(ctx, actor, in, prepared, rc)
	if err != nil {
		return nil, err
	}
	rc.machineName = machineName
	snap, err := s.loadLaunchMachineSnapshot(ctx, actor.UserID, mach.ID)
	if err != nil {
		return nil, err
	}
	if len(exclude) > 0 {
		// The tried subscriptions are out of the snapshot itself, so the board,
		// the project filtering and the quadruplet all see the same reduced world.
		snap.ownerAccounts = domain.FilterAccountsForTried(snap.ownerAccounts, exclude)
		snap.installations = domain.FilterInstallationsForTried(snap.installations, exclude)
		snap.declared = domain.FilterInstallationsForTried(snap.declared, exclude)
		snap.available = domain.FilterInstallationsForTried(snap.available, exclude)
		snap.unsuspended = domain.FilterInstallationsForTried(snap.unsuspended, exclude)
	}
	if sel.AccountID != nil && *sel.AccountID > 0 {
		var err error
		sel, err = s.launchPrepareExplicitAccount(ctx, rc, mach, snap, sel)
		if err != nil {
			return nil, err
		}
	}
	projRes, err := s.launchMatchExplicitToolAndProject(ctx, actor, in, rc, mach, snap, sel, prepared)
	if err != nil {
		return nil, err
	}
	sel = projRes.sel
	rank, sel, err = s.launchArbitrateUnsetToolModel(ctx, actor.Kind, in, rc, mach.Name, actor.UserID, projRes.project, snap, projRes.usable, rank, sel, exclude)
	if err != nil {
		return nil, err
	}
	sel, err = s.launchPickTargetInstallation(ctx, rc, actor.UserID, mach.Name, projRes.project, snap, projRes.usable, sel)
	if err != nil {
		return nil, err
	}
	if err := s.launchValidateChosenTool(ctx, rc, mach.Name, projRes.project, snap, sel); err != nil {
		return nil, err
	}
	sel, err = s.launchPickModelForChosenTool(ctx, rc, actor.UserID, projRes.project, snap, projRes.usable, rank, sel)
	if err != nil {
		return nil, err
	}
	finalized, err := s.launchFinalizeSelection(ctx, actor, in, rc, mach, snap, rank, sel, projRes.project, projRes.resolvedRepo, projRes.resolvedCWD)
	if err != nil {
		return nil, err
	}
	return &launchPlan{
		rank:        rank,
		mach:        mach,
		machineName: machineName,
		snap:        snap,
		sel:         finalized.sel,
		finalized:   finalized,
	}, nil
}

func (s *Service) launchPrepareActor(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (launchPrepared, error) {
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		return launchPrepared{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"External gateways cannot launch sessions.",
			"Authenticate as an agent session or human operator.",
		)
	}
	var taskContract *domain.TaskContract
	if domain.HasJSONValue(in.OutputSchema) {
		if actor.Kind != domain.ActorSession {
			return launchPrepared{}, domain.Forbidden(
				domain.CodeTaskContractAgentOnly,
				"Ephemeral task contracts (output_schema) can only be requested by an agent session.",
				"Authenticate as an active agent session (X-Odea-Session) on POST /api/v3/sessions/spawn.",
			)
		}
		tc, ref := domain.ParseTaskContractFromOutputSchema(in.OutputSchema)
		if ref != nil {
			return launchPrepared{}, ref
		}
		taskContract = &tc
	}
	originThreadID := in.OriginThreadID
	if originThreadID <= 0 && actor.Kind == domain.ActorSession && actor.SessionID > 0 && s.messaging.IsConfigured() {
		if tid, ok := s.messaging.ResolveSoleOpenParticipantThread(ctx, actor); ok {
			originThreadID = tid
		}
	}
	// A team thread is never where a launch made elsewhere comes from: the session would
	// join it, and its failures would be said there.
	if originThreadID > 0 {
		team, err := s.isTeamThread(ctx, originThreadID)
		if err != nil {
			return launchPrepared{}, err
		}
		if team {
			originThreadID = 0
		}
	}
	machineName := strings.TrimSpace(in.Machine)
	if machineName == "" {
		machineName = actor.MachineName
	}
	// Before anything is read about the target machine, or posted anywhere.
	if ref := domain.CheckLaunchScope(actor, machineName); ref != nil {
		return launchPrepared{}, ref
	}
	rawTool := strings.TrimSpace(in.Tool)
	if strings.EqualFold(rawTool, "auto") {
		rawTool = ""
	}
	normalizedTool := domain.NormalizeToolAlias(rawTool)
	var accountID *int64
	if in.ToolAccountID != nil && *in.ToolAccountID > 0 {
		id := *in.ToolAccountID
		accountID = &id
	}
	sel := launchSelection{LaunchTarget: domain.LaunchTarget{Tool: normalizedTool, Model: strings.TrimSpace(in.Model), AccountID: accountID}}
	return launchPrepared{
		taskContract:   taskContract,
		originThreadID: originThreadID,
		machineName:    machineName,
		rawTool:        rawTool,
		normalizedTool: normalizedTool,
		sel:            sel,
	}, nil
}

// checkLaunchChainBusy returns the 409 while a chain of this requester is alive for
// the thread and role (#1007 C), unless ConfirmRunning is set. A read error goes
// up: it is not a reason to launch twice.
func (s *Service) checkLaunchChainBusy(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (*domain.Refusal, error) {
	if in.ConfirmRunning || in.ThreadID <= 0 {
		return nil, nil
	}
	var reqAgentID, reqSessionID *int64
	if actor.AgentID > 0 {
		v := actor.AgentID
		reqAgentID = &v
	}
	if actor.SessionID > 0 {
		v := actor.SessionID
		reqSessionID = &v
	}
	act, alive, err := s.stores.Launches.FindAliveChainLaunch(ctx, RequesterKindOf(actor), reqAgentID, reqSessionID, in.ThreadID, strings.TrimSpace(in.Role), s.clock.Now().UTC())
	if err != nil {
		return nil, err
	}
	if !alive {
		return nil, nil
	}
	return domain.ChainBusyRefusal(act, in.Role), nil
}

func (s *Service) launchCheckLiaison(ctx context.Context, actor domain.Actor, rc launchRefusalContext, sel launchSelection) error {
	// Liaison sessions holding a team availability cannot spawn new sessions.
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return nil
	}
	isLiaison, err := s.stores.Authz.IsLiaisonSession(ctx, actor.SessionID)
	if err != nil {
		return err
	}
	if !isLiaison {
		return nil
	}
	ref := domain.Forbidden(
		domain.CodeLiaisonCannotLaunch,
		"Liaison sessions cannot launch new sessions.",
		"Work within your team threads or ask the owner to launch a session.",
	)
	s.notifyLaunchRefusal(ctx, rc, sel, ref)
	return ref
}

func (s *Service) launchCheckTargetThread(ctx context.Context, actor domain.Actor, in LaunchSessionInput, rc launchRefusalContext, sel launchSelection) (bool, bool, error) {
	// Enforce thread scope, archive state, and participant membership before
	// mutating any state or creating a new thread.
	if in.ThreadID > 0 && s.messaging.IsConfigured() {
		th, err := s.messaging.LoadThread(ctx, in.ThreadID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				ref := domain.NotFound(
					apiv3.CodeNotFound,
					fmt.Sprintf("Thread %d was not found.", in.ThreadID),
					"Verify the thread identifier.",
				)
				s.notifyLaunchRefusal(ctx, rc, sel, ref)
				return false, false, ref
			}
			return false, false, err
		}
		// Participation comes before the thread's state.
		if err := s.launchCheckThreadParticipant(ctx, actor, th, rc, sel); err != nil {
			return false, false, err
		}
		if th.State == domain.ThreadStateArchived {
			ref := domain.Conflict(
				apiv3.CodeThreadArchived,
				"Cannot launch a session into an archived thread (read-only).",
				"Choose an open personal thread or create a new thread.",
			)
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return false, false, ref
		}
		inTeamThread, err := s.launchCheckTeamThreadScope(ctx, actor, th, rc, sel)
		if err != nil {
			return false, false, err
		}
		return !inTeamThread, inTeamThread, nil
	} else if in.ThreadID > 0 {
		return true, false, nil
	} else if in.ThreadID == 0 && in.NewThread != nil && in.NewThread.TeamID != nil && *in.NewThread.TeamID > 0 {
		ref := domain.Conflict(
			domain.CodeTeamThreadLaunch,
			"A session launch cannot create a team thread.",
			"Launch into a personal thread instead.",
		)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return false, false, ref
	}
	return false, false, nil
}

func (s *Service) launchCheckTeamThreadScope(ctx context.Context, actor domain.Actor, th domain.Thread, rc launchRefusalContext, sel launchSelection) (bool, error) {
	if th.Scope != domain.ThreadScopeTeam && (th.TeamID == nil || *th.TeamID <= 0) {
		return false, nil
	}
	isMember := false
	var err error
	if th.TeamID != nil {
		if isMember, err = s.messaging.IsTeamMember(ctx, *th.TeamID, actor.UserID); err != nil {
			return false, err
		}
	}
	if ref := domain.CheckTeamThreadLaunch(actor, th, isMember); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return false, ref
	}
	return true, nil
}

func (s *Service) launchCheckThreadParticipant(ctx context.Context, actor domain.Actor, th domain.Thread, rc launchRefusalContext, sel launchSelection) error {
	if actor.Kind != domain.ActorSession || actor.AgentID <= 0 {
		return nil
	}
	hasPart, err := s.messaging.HasParticipant(ctx, th.ID, actor.AgentID, actor.SessionID)
	if err != nil {
		return err
	}
	if !hasPart {
		ref, err := s.messaging.RefuseOutsideThread(ctx, actor, th, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Thread %d was not found.", th.ID),
			"Verify the thread identifier.",
		))
		if err != nil {
			return err
		}
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	return nil
}

// launchCheckRequest refuses what a launch refuses whatever its machine, and
// returns the rank asked.
func (s *Service) launchCheckRequest(ctx context.Context, actor domain.Actor, in LaunchSessionInput, prepared launchPrepared, rc launchRefusalContext) (int, error) {
	rank, ref := domain.ParseLevel(in.Level)
	if ref != nil {
		s.notifyLaunchRefusal(ctx, rc, prepared.sel, ref)
		return 0, ref
	}
	if ref := domain.CheckLevelWithoutExplicitChoice(in.Level, prepared.rawTool, prepared.sel.Model); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, prepared.sel, ref)
		return 0, ref
	}
	if ref := domain.CheckModelRequiresTool(prepared.rawTool, prepared.sel.Model); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, prepared.sel, ref)
		return 0, ref
	}
	// An agent's pre-flight: a plain 409 before anything is created or posted.
	if ref := domain.CheckSpawnChoice(actor, in.AvailabilityID != nil && *in.AvailabilityID > 0,
		in.Level, prepared.rawTool, prepared.sel.Model, in.Reasoning, in.Because, in.ApprovedBy); ref != nil {
		return 0, ref
	}
	// An explicit max level is refused before any arbitration; the model
	// that will really run is judged once resolved, below.
	if _, permErr := s.CheckMaxLevelApproval(ctx, actor, in.ApprovedBy, "", rank); permErr != nil {
		var permRef *domain.Refusal
		if errors.As(permErr, &permRef) {
			s.notifyLaunchRefusal(ctx, rc, prepared.sel, permRef)
			return 0, permRef
		}
		return 0, permErr
	}
	return rank, nil
}

func (s *Service) launchResolveLevelAndMachine(ctx context.Context, actor domain.Actor, in LaunchSessionInput, prepared launchPrepared, rc launchRefusalContext) (int, domain.Machine, string, error) {
	machineName := prepared.machineName
	rank, err := s.launchCheckRequest(ctx, actor, in, prepared, rc)
	if err != nil {
		return 0, domain.Machine{}, machineName, err
	}
	if machineName == "" {
		ref := domain.InvalidInput(
			apiv3.CodeMachineRequired,
			"Target machine is required to launch a session.",
			"Specify 'machine' in the launch payload.",
			apiv3.FieldProblem{Name: "machine", Problem: "required"},
		)
		s.notifyLaunchRefusal(ctx, rc, prepared.sel, ref)
		return 0, domain.Machine{}, machineName, ref
	}
	ownerUserID := actor.UserID
	mach, err := s.machines.GetMachineByOwnerAndName(ctx, ownerUserID, machineName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			ref := domain.NotFound(
				apiv3.CodeNoMachine,
				fmt.Sprintf("Machine %q was not found.", machineName),
				"Verify the machine name and enrollment status.",
			)
			s.notifyLaunchRefusal(ctx, rc, prepared.sel, ref)
			return 0, domain.Machine{}, machineName, ref
		}
		return 0, domain.Machine{}, machineName, fmt.Errorf("lookup target machine %q: %w", machineName, err)
	}
	machineName = mach.Name
	rc.machineName = machineName
	if mach.RetiredAt != nil {
		ref := domain.Conflict(
			apiv3.CodeMachineRetired,
			fmt.Sprintf("Machine %q is retired and cannot launch sessions.", mach.Name),
			"Choose an active machine.",
		)
		s.notifyLaunchRefusal(ctx, rc, prepared.sel, ref)
		return 0, domain.Machine{}, machineName, ref
	}
	return rank, mach, machineName, nil
}

type launchMachineSnapshot struct {
	installations  []domain.Installation
	choices        []domain.InventoryChoice
	declared       []domain.Installation
	available      []domain.Installation
	availableTools []string
	ownerAccounts  []domain.ToolAccount
	unsuspended    []domain.Installation
}

func (s *Service) loadLaunchMachineSnapshot(ctx context.Context, ownerUserID, machineID int64) (launchMachineSnapshot, error) {
	installations, err := s.stores.Installations.ListInstallationsByMachine(ctx, machineID)
	if err != nil {
		return launchMachineSnapshot{}, fmt.Errorf("list installations for machine %d: %w", machineID, err)
	}
	// A failed guard read refuses.
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, machineID)
	if err != nil {
		return launchMachineSnapshot{}, fmt.Errorf("list inventory choices for machine %d: %w", machineID, err)
	}
	declaredInstallations, availableInstallations, availableTools := toolaccounts.FilterAvailableInstallations(installations, choices)
	ownerAccounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, ownerUserID)
	if err != nil {
		return launchMachineSnapshot{}, fmt.Errorf("list tool accounts for owner %d: %w", ownerUserID, err)
	}
	// Automatic picks never see an installation of a suspended account; an explicit
	// tool or model aimed at one is refused below with a 409.
	unsuspendedInstallations := domain.WithoutSuspendedInstallations(availableInstallations, ownerAccounts)
	return launchMachineSnapshot{
		installations:  installations,
		choices:        choices,
		declared:       declaredInstallations,
		available:      availableInstallations,
		availableTools: availableTools,
		ownerAccounts:  ownerAccounts,
		unsuspended:    unsuspendedInstallations,
	}, nil
}

func launchActionRequesters(input launchCreationInput) (*int64, *int64, *int64, string) {
	var originThread *int64
	if input.threadID > 0 {
		tid := input.threadID
		originThread = &tid
	} else if input.originThreadID > 0 {
		oid := input.originThreadID
		originThread = &oid
	}
	var reqAgentID, reqSessionID *int64
	if input.actor.AgentID > 0 {
		aid := input.actor.AgentID
		reqAgentID = &aid
	}
	if input.actor.SessionID > 0 {
		sid := input.actor.SessionID
		reqSessionID = &sid
	}
	handle := input.actor.Handle()
	if handle == "" {
		handle = input.mach.Name
	}
	return originThread, reqAgentID, reqSessionID, handle
}
