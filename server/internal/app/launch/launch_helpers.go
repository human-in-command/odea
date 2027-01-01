package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"strings"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type launchProjectResult struct {
	sel          launchSelection
	resolvedRepo string
	resolvedCWD  string
	project      domain.ProjectMarks
	usable       []domain.Installation
}

func (s *Service) launchMatchExplicitToolAndProject(ctx context.Context, actor domain.Actor, in LaunchSessionInput, rc launchRefusalContext, mach domain.Machine, snap launchMachineSnapshot, sel launchSelection, prepared launchPrepared) (launchProjectResult, error) {
	if prepared.rawTool != "" && len(snap.declared) > 0 {
		matched := toolaccounts.MatchInstalledTool(prepared.rawTool, prepared.normalizedTool, snap.unsuspended)
		if matched == nil {
			// The tool is only served here by a suspended account.
			if inst := toolaccounts.MatchInstalledTool(prepared.rawTool, prepared.normalizedTool, snap.available); inst != nil {
				if ref := domain.CheckInstallationNotSuspended(*inst, snap.ownerAccounts); ref != nil {
					s.notifyLaunchRefusal(ctx, rc, sel, ref)
					return launchProjectResult{}, ref
				}
			}
			// The tool is declared on the machine but the owner's decision
			// keeps it out (#971): the refusal names the gesture and who can
			// do it, instead of the generic "not served".
			if inst := toolaccounts.MatchInstalledTool(prepared.rawTool, prepared.normalizedTool, snap.declared); inst != nil {
				if state := toolaccounts.OwnerKeptOutState(*inst, snap.choices); state != "" {
					ref := ownerKeptOutRefusal(actor, mach.Name, *inst, state)
					s.notifyLaunchRefusal(ctx, rc, sel, ref)
					return launchProjectResult{}, ref
				}
			}
			if inst := toolaccounts.ConsentBlockedInstallation(prepared.rawTool, snap.declared, snap.choices); inst != nil {
				ref := domain.ConsentRequiredRefusal(actor.Kind, mach.Name, inst.Tool)
				s.notifyLaunchRefusal(ctx, rc, sel, ref)
				return launchProjectResult{}, ref
			}
			if toolaccounts.MissingSubscriptionInstallation(prepared.rawTool, prepared.normalizedTool, snap.declared, snap.choices) != nil {
				ref := domain.MissingSubscriptionRefusal(sel.Tool, mach.Name)
				s.notifyLaunchRefusal(ctx, rc, sel, ref)
				return launchProjectResult{}, ref
			}
			why := fmt.Sprintf("Tool %q is not served by machine %q (no available tools).", sel.Tool, mach.Name)
			whatToDo := fmt.Sprintf("Verify tool installations and exclusions on machine %q.", mach.Name)
			if len(snap.availableTools) > 0 {
				availList := strings.Join(snap.availableTools, ", ")
				why = fmt.Sprintf("Tool %q is not served by machine %q (available: %s).", sel.Tool, mach.Name, availList)
				whatToDo = fmt.Sprintf("Choose one of the available tools on %s: %s.", mach.Name, availList)
			}
			ref := domain.InvalidInput(
				apiv3.CodeInvalidField,
				why,
				whatToDo,
				apiv3.FieldProblem{Name: "tool", Problem: "not served by target machine"},
			)
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return launchProjectResult{}, ref
		}
		sel.Tool = matched.Tool
		id := matched.ID
		sel.InstallationID = &id
	}
	// Pre-resolve target repository/folder and ZDR requirement before
	// arbitration or new-thread creation so refusals leave no orphan threads.
	resolvedRepo := strings.TrimSpace(in.Repo)
	resolvedCWD := strings.TrimSpace(in.CWD)
	if resolvedCWD == "" && resolvedRepo != "" {
		resolvedRepo, resolvedCWD = resolveLaunchRepository(resolvedRepo, snap.installations, sel.InstallationID, snap.choices)
	}
	// The owner's data marks (#211): on a client project they decide alone.
	project, err := s.accounts.LaunchProjectMarks(ctx, actor.UserID, mach.ID, resolvedRepo, resolvedCWD, snap.installations)
	if err != nil {
		return launchProjectResult{}, err
	}
	usableInstallations := domain.InstallationsForProject(snap.unsuspended, snap.ownerAccounts, project)
	if sel.InstallationID == nil && prepared.rawTool == "" {
		pool, refused := domain.MajorConfirmedPool(usableInstallations, in.ConfirmUntestedVersion)
		if refused != nil {
			ref := domain.UntestedMajorRefusal(*refused, mach.Name)
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return launchProjectResult{}, ref
		}
		usableInstallations = pool
	}
	return launchProjectResult{
		sel:          sel,
		resolvedRepo: resolvedRepo,
		resolvedCWD:  resolvedCWD,
		project:      project,
		usable:       usableInstallations,
	}, nil
}

func (s *Service) launchPickTargetInstallation(ctx context.Context, rc launchRefusalContext, ownerUserID int64, machineName string, project domain.ProjectMarks, snap launchMachineSnapshot, usableInstallations []domain.Installation, sel launchSelection) (launchSelection, error) {
	if sel.InstallationID == nil {
		for _, inst := range usableInstallations {
			if sel.Tool != "" && strings.EqualFold(inst.Tool, sel.Tool) {
				id := inst.ID
				sel.InstallationID = &id
				break
			}
		}
	}
	if sel.InstallationID == nil && len(usableInstallations) > 0 && sel.Tool == "" {
		quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, ownerUserID)
		if err != nil {
			return sel, err
		}
		quotas = s.stores.KeyCredit.With(ctx, ownerUserID, snap.ownerAccounts, quotas, s.clock.Now().UTC())
		keptOut := domain.UnknownFillings(domain.AccountsOn(usableInstallations, snap.ownerAccounts), quotas, s.clock.Now().UTC())
		maps.Copy(keptOut, domain.ManualOnlyAccounts(snap.ownerAccounts))
		for _, acc := range snap.ownerAccounts {
			if domain.BillsAtZero(acc) {
				keptOut[domain.SubscriptionKey(acc.ID, acc.Provider)] = true
			}
		}
		maps.Copy(keptOut, domain.UnusableKeyAccounts(snap.ownerAccounts))
		if project.NoProject {
			maps.Copy(keptOut, domain.SupervisedProviders(snap.ownerAccounts))
		}
		pickIdx := domain.FirstPickable(usableInstallations, snap.ownerAccounts, keptOut)
		if pickIdx < 0 {
			ref := domain.UnusableKeyAmong(usableInstallations, snap.ownerAccounts)
			if ref == nil {
				ref = domain.NothingPickable(machineName)
			}
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return sel, ref
		}
		id := usableInstallations[pickIdx].ID
		sel.InstallationID = &id
		sel.Tool = usableInstallations[pickIdx].Tool
	}
	return sel, nil
}

func (s *Service) launchValidateChosenTool(ctx context.Context, rc launchRefusalContext, machineName string, project domain.ProjectMarks, snap launchMachineSnapshot, sel launchSelection) error {
	// Final word on the resolved tool, whichever path chose it (explicit, by model,
	// arbitrated or picked): a suspended provider is never launched.
	if sel.Tool != "" {
		if ref := domain.CheckToolNotSuspended(sel.Tool, snap.available, snap.ownerAccounts); ref != nil {
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return ref
		}
	}
	if sel.Tool == "" && len(snap.available) > 0 && len(snap.unsuspended) == 0 {
		ref := domain.AllAccountsSuspendedRefusal(machineName)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	if sel.Tool == "" {
		ref := domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("No spawnable tool could be selected on machine %q.", machineName),
			fmt.Sprintf("Declare and confirm a tool on %s or specify 'tool' explicitly.", machineName),
			apiv3.FieldProblem{Name: "tool", Problem: "required"},
		)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	if ref := domain.CheckProjectTool(project, sel.Tool, snap.available, snap.ownerAccounts); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	return nil
}

func (s *Service) launchFinalizeSelection(ctx context.Context, actor domain.Actor, in LaunchSessionInput, rc launchRefusalContext, mach domain.Machine, snap launchMachineSnapshot, rank int, sel launchSelection, project domain.ProjectMarks, resolvedRepo, resolvedCWD string) (launchFinalized, error) {
	// Checks the model against the tool's declared catalog on this machine and takes
	// the account from the installation's model lists, never from the tool's
	// default account.
	quad, err := s.ResolveLaunchQuadruplet(
		ctx, actor.UserID, mach.Name, snap.available, sel.InstallationID,
		sel.Tool, sel.Model, sel.Provider, sel.AccountID, snap.ownerAccounts,
	)
	if err != nil {
		return launchFinalized{}, err
	}
	if quad.Refusal != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, quad.Refusal)
		return launchFinalized{}, quad.Refusal
	}
	sel.InstallationID = quad.InstallationID
	sel.AccountID = quad.AccountID
	sel.Model = quad.Model
	sel.Provider = quad.Provider
	confirmMajor, err := s.checkLaunchMajor(ctx, in, rc, mach.Name, snap, sel)
	if err != nil {
		return launchFinalized{}, err
	}
	// Explicit launch on an exhausted or quota-paused subscription (#912):
	// refused here, once the account and model are resolved, unless confirmed.
	if err := s.checkLaunchNotExhausted(ctx, actor, in, rc, sel, snap); err != nil {
		return launchFinalized{}, err
	}
	if ref := domain.CheckProjectModel(project, sel.Tool, sel.Model, snap.available, snap.ownerAccounts); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return launchFinalized{}, ref
	}
	// Max-tier guardrail on the final model (explicit, arbitrated, or the
	// installation's declared default), ranked with the owner's level settings.
	choices, legacy, err := s.accounts.LevelConfigOf(ctx, actor.UserID)
	if err != nil {
		return launchFinalized{}, err
	}
	var levelFallback *domain.LevelFallback
	if strings.TrimSpace(in.Level) != "" {
		levelFallback = domain.NewLevelFallback(rank, sel.Tool, sel.Model, sel.effort, choices, legacy, sel.levelReason)
	}
	finalModelRank, unknownModel := toolaccounts.GuardedModelRank(sel.Tool, sel.Model, sel.effort,
		toolaccounts.FindInstallationByIDOrTool(snap.available, sel.InstallationID, sel.Tool), rank, choices, legacy)
	approvedBy, permErr := s.CheckMaxLevelApproval(ctx, actor, in.ApprovedBy, unknownModel, rank, finalModelRank)
	if permErr != nil {
		var permRef *domain.Refusal
		if errors.As(permErr, &permRef) {
			s.notifyLaunchRefusal(ctx, rc, sel, permRef)
			return launchFinalized{}, permRef
		}
		return launchFinalized{}, permErr
	}
	if isoRef := domain.CheckIsolationSupported(sel.Tool, in.Isolation); isoRef != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, isoRef)
		return launchFinalized{}, isoRef
	}
	cacheProv, cacheAccess, cacheDefault := AccountCacheSpec(snap.ownerAccounts, sel.AccountID, sel.Provider)
	cacheTTL, cacheRef := domain.ActiveModelCatalog().ResolveLaunchPromptCacheTTL(
		sel.Tool, cacheProv, cacheAccess, in.PromptCacheTTL, cacheDefault,
	)
	if cacheRef != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, cacheRef)
		return launchFinalized{}, cacheRef
	}
	sel.promptCache = domain.LaunchPromptCacheSelection(in.PromptCacheTTL, cacheTTL)
	// Re-resolve repository with the finalized target installation, then
	// enforce repository approval guards before any write.
	if strings.TrimSpace(in.CWD) == "" && strings.TrimSpace(in.Repo) != "" {
		resolvedRepo, resolvedCWD = resolveLaunchRepository(strings.TrimSpace(in.Repo), snap.installations, sel.InstallationID, snap.choices)
	}
	warning, err := s.launchThreadWarning(ctx, actor.UserID, domain.ThreadSession{
		ThreadID: in.ThreadID, MachineID: mach.ID, Tool: sel.Tool, Model: sel.Model, ClientZDR: project.ClientZDR,
	})
	if err != nil {
		return launchFinalized{}, err
	}
	if errRef := CheckRepositoryApproval(actor, mach.ID, mach.Name, sel.Tool, resolvedRepo, resolvedCWD, snap.installations, snap.choices); errRef != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, errRef)
		return launchFinalized{}, errRef
	}
	return launchFinalized{
		sel:           sel,
		levelFallback: levelFallback,
		approvedBy:    approvedBy,
		warning:       warning,
		resolvedRepo:  resolvedRepo,
		resolvedCWD:   resolvedCWD,
		level:         domain.LaunchedLevel(sel.Tool, sel.Model, sel.effort, rank, choices, legacy),
		confirmMajor:  confirmMajor,
	}, nil
}

type launchThreadCreation struct {
	threadID     int64
	subject      string
	attachedDocs []domain.AttachedDocSummary
	docsAttached bool
}

func (s *Service) launchCreateTargetThread(ctx context.Context, actor domain.Actor, in LaunchSessionInput, ownerUserID, initialThreadID int64) (launchThreadCreation, error) {
	creation := launchThreadCreation{threadID: initialThreadID}
	if initialThreadID == 0 && in.NewThread != nil {
		subject := strings.TrimSpace(in.NewThread.Subject)
		if subject == "" {
			subject = "Session launch"
		}
		creation.subject = subject
		var err error
		if len(in.NewThread.Participants) > 0 && s.messaging != nil {
			creation.threadID, creation.attachedDocs, err = s.launchCreateThreadWithParticipants(ctx, actor, in, subject)
		} else {
			creation.threadID, creation.attachedDocs, err = s.launchCreateThreadDirect(ctx, actor, in, ownerUserID, subject)
		}
		if err != nil {
			return launchThreadCreation{}, err
		}
		creation.docsAttached = true
	}
	if len(in.DocIDs) > 0 && creation.threadID <= 0 {
		return launchThreadCreation{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Attaching documents on launch requires a target thread or new_thread.",
			"Provide thread_id or new_thread alongside doc_ids.",
			apiv3.FieldProblem{Name: "doc_ids", Problem: "requires a target thread"},
		)
	}
	return creation, nil
}

func (s *Service) launchCreateThreadWithParticipants(ctx context.Context, actor domain.Actor, in LaunchSessionInput, subject string) (int64, []domain.AttachedDocSummary, error) {
	created, err := s.messaging.CreateThread(ctx, actor, messagingapp.CreateThreadInput{
		Subject:      subject,
		Goal:         in.NewThread.Goal,
		Participants: in.NewThread.Participants,
		Access:       in.NewThread.Access,
		TeamID:       in.NewThread.TeamID,
		DocIDs:       in.DocIDs,
		DocReadOnly:  in.DocReadOnly,
	})
	if err != nil {
		return 0, nil, err
	}
	var attachedDocs []domain.AttachedDocSummary
	if len(in.DocIDs) > 0 && s.content != nil {
		decks, dErr := s.content.ListDecks(ctx, actor, created.ID, false, len(in.DocIDs)+20)
		if dErr != nil {
			return 0, nil, dErr
		}
		for _, dk := range decks {
			attachedDocs = append(attachedDocs, domain.AttachedDocSummary{
				ID:         dk.ID,
				Title:      dk.Title,
				AccessMode: domain.DeckAccessMode(domain.EffectiveDeckAccessMode(dk.IsOrigin, dk.AccessMode, dk.OriginHasActiveGateway)),
			})
		}
	}
	return created.ID, attachedDocs, nil
}

func (s *Service) launchCreateThreadDirect(ctx context.Context, actor domain.Actor, in LaunchSessionInput, ownerUserID int64, subject string) (int64, []domain.AttachedDocSummary, error) {
	sub, subRef := domain.ValidateThreadSubject(subject)
	if subRef != nil {
		return 0, nil, subRef
	}
	goal, goalRef := domain.ValidateThreadGoal(in.NewThread.Goal)
	if goalRef != nil {
		return 0, nil, goalRef
	}
	access, accRef := domain.ValidateThreadAccess(in.NewThread.Access)
	if accRef != nil {
		return 0, nil, accRef
	}
	var threadID int64
	var attachedDocs []domain.AttachedDocSummary
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		tid, docs, txErr := s.launchCreateThreadInTx(txCtx, actor, in, ownerUserID, sub, goal, access)
		threadID = tid
		attachedDocs = docs
		return txErr
	})
	if err != nil {
		return 0, nil, err
	}
	return threadID, attachedDocs, nil
}

func (s *Service) launchCreateThreadInTx(txCtx context.Context, actor domain.Actor, in LaunchSessionInput, ownerUserID int64, sub, goal, access string) (int64, []domain.AttachedDocSummary, error) {
	tid, txErr := s.stores.Launches.CreateLaunchThread(txCtx, ownerUserID, actor, sub, goal, access, s.clock.Now().UTC())
	if txErr != nil {
		return 0, nil, txErr
	}
	s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureOpenThread, tid, actor))
	docs, txErr := s.attachLaunchDocsInTx(txCtx, actor, in, tid)
	if txErr != nil {
		return 0, nil, txErr
	}
	return tid, docs, nil
}

type launchCreationInput struct {
	ownerUserID              int64
	actor                    domain.Actor
	in                       LaunchSessionInput
	mach                     domain.Machine
	threadID                 int64
	inTeamThread             bool
	docsAttachedDuringCreate bool
	attachedDocs             []domain.AttachedDocSummary
	sel                      launchSelection
	rank                     int
	levelFallback            *domain.LevelFallback
	warning                  string
	resolvedRepo             string
	resolvedCWD              string
	originThreadID           int64
	replacesSessionID        int64
	approvedBy               int64
	taskContract             *domain.TaskContract
	confirmMajor             *domain.Installation
	newThreadSubject         string
	ownerAccounts            []domain.ToolAccount
	now                      time.Time
	level                    domain.CognitiveLevel
}

func launchCreationInputFor(ownerUserID int64, actor domain.Actor, in LaunchSessionInput, mach domain.Machine, threadID int64, inTeamThread, docsAttachedDuringCreate bool, attachedDocs []domain.AttachedDocSummary, sel launchSelection, rank int, levelFallback *domain.LevelFallback, warning, resolvedRepo, resolvedCWD string, originThreadID, approvedBy int64, taskContract *domain.TaskContract, newThreadSubject string, ownerAccounts []domain.ToolAccount, now time.Time) launchCreationInput {
	return launchCreationInput{
		ownerUserID:              ownerUserID,
		actor:                    actor,
		in:                       in,
		mach:                     mach,
		threadID:                 threadID,
		inTeamThread:             inTeamThread,
		docsAttachedDuringCreate: docsAttachedDuringCreate,
		attachedDocs:             attachedDocs,
		sel:                      sel,
		rank:                     rank,
		levelFallback:            levelFallback,
		warning:                  warning,
		resolvedRepo:             resolvedRepo,
		resolvedCWD:              resolvedCWD,
		originThreadID:           originThreadID,
		approvedBy:               approvedBy,
		taskContract:             taskContract,
		newThreadSubject:         newThreadSubject,
		ownerAccounts:            ownerAccounts,
		now:                      now,
	}
}

type launchCreationResult struct {
	action        domain.Action
	briefMsgIDPtr *int64
	attachedDocs  []domain.AttachedDocSummary
	seat          *domain.LaunchedSeat
}

func (s *Service) persistLaunchAction(ctx context.Context, input launchCreationInput) (launchCreationResult, error) {
	var result launchCreationResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		res, txErr := s.createLaunchActionInTx(txCtx, input)
		result = res
		return txErr
	})
	if err != nil {
		return launchCreationResult{}, err
	}
	return result, nil
}

func (s *Service) createLaunchActionInTx(txCtx context.Context, input launchCreationInput) (launchCreationResult, error) {
	attachedDocs := input.attachedDocs
	if !input.docsAttachedDuringCreate && input.threadID > 0 && len(input.in.DocIDs) > 0 {
		docs, err := s.attachLaunchDocsInTx(txCtx, input.actor, input.in, input.threadID)
		if err != nil {
			return launchCreationResult{}, err
		}
		attachedDocs = append(attachedDocs, docs...)
	}
	// In a team thread the brief goes to the session alone.
	briefText := strings.TrimSpace(input.in.Brief)
	instruction := briefText
	if input.inTeamThread {
		instruction = strings.TrimSpace(domain.TeamSessionNotice + "\n\n" + briefText)
	}
	var briefMsgIDPtr *int64
	if briefText != "" && input.threadID > 0 && !input.inTeamThread {
		summary := formatLaunchBriefSummary(strings.TrimSpace(input.in.Role), input.sel.Tool, input.mach.Name)
		mid, err := s.stores.Launches.PostLaunchBriefMessage(txCtx, input.threadID, input.ownerUserID, input.actor, briefText, summary, input.now)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return launchCreationResult{}, err
		}
		if mid > 0 {
			briefMsgIDPtr = &mid
		}
	}
	paramsJSON, err := buildLaunchActionParams(input, briefText, instruction, briefMsgIDPtr, attachedDocs)
	if err != nil {
		return launchCreationResult{}, err
	}
	originThread, reqAgentID, reqSessionID, handle := launchActionRequesters(input)
	if err := s.recordMajorConfirmationInTx(txCtx, input, handle); err != nil {
		return launchCreationResult{}, err
	}
	s.observeLaunch(txCtx, input, originThread)
	createdAction, err := s.stores.Launches.CreateAction(txCtx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: input.sel.InstallationID,
		TargetToolAccountID:  input.sel.AccountID,
		RequesterKind:        RequesterKindOf(input.actor),
		RequesterAgentID:     reqAgentID,
		RequesterSessionID:   reqSessionID,
		RequesterHandle:      handle,
		OriginThreadID:       originThread,
		Depth:                1,
		State:                domain.ActionStateRequested,
		Parameters:           paramsJSON,
		ReplacesSessionID:    positiveID(input.replacesSessionID),
		RequestedAt:          input.now,
	})
	if err != nil {
		return launchCreationResult{}, err
	}
	if err := s.claimLaunchTrialInTx(txCtx, input); err != nil {
		return launchCreationResult{}, err
	}
	actionID := createdAction.ID
	if err := s.ConsumeMaxLevelApproval(txCtx, input.actor, input.approvedBy, "spawn", &actionID, nil); err != nil {
		return launchCreationResult{}, err
	}
	seat, err := s.reserveLaunchedSeatInTx(txCtx, input, actionID)
	if err != nil {
		return launchCreationResult{}, err
	}
	return launchCreationResult{action: createdAction, briefMsgIDPtr: briefMsgIDPtr, attachedDocs: attachedDocs, seat: seat}, nil
}

func buildLaunchActionParams(input launchCreationInput, briefText, instruction string, briefMsgIDPtr *int64, attachedDocs []domain.AttachedDocSummary) ([]byte, error) {
	spawnRole := strings.TrimSpace(input.in.Role)
	spawnName := spawnRole
	if spawnName == "" {
		label := input.resolvedRepo
		if label == "" && input.resolvedCWD != "" {
			label = path.Base(normalizeSlashPath(input.resolvedCWD))
		}
		if label != "" {
			spawnName = label + "-" + input.sel.Tool
		} else {
			spawnName = input.sel.Tool
		}
	}
	level := strings.TrimSpace(input.in.Level)
	// who chose the tool and model, written before the resolution: the
	// requester as soon as it imposed one, else Odea (#1007 chain)
	choice := domain.LaunchChoice(input.in.Tool, input.in.Model, input.in.Reasoning, input.in.AvailabilityID != nil && *input.in.AvailabilityID > 0)
	params := apiv3.SpawnParameters{
		MachineID:         &input.mach.ID,
		Machine:           &input.mach.Name,
		Tool:              input.sel.Tool,
		Model:             &input.sel.Model,
		Level:             &level,
		Rank:              &input.rank,
		Role:              &spawnRole,
		Name:              &spawnName,
		Brief:             &briefText,
		Instruction:       &instruction,
		Repo:              &input.resolvedRepo,
		Repository:        &input.resolvedRepo,
		CWD:               &input.resolvedCWD,
		Folder:            &input.resolvedCWD,
		Choice:            &choice,
		Starter:           input.in.Starter,
		ThreadSubject:     input.newThreadSubject,
		BriefMessageID:    briefMsgIDPtr,
		Reasoning:         input.sel.effort,
		LevelFallback:     input.levelFallback,
		Warning:           input.warning,
		Isolation:         strings.TrimSpace(input.in.Isolation),
		PromptCacheTTL:    string(input.sel.promptCache.TTL),
		PromptCacheOrigin: input.sel.promptCache.Origin,
		TeamThread:        input.inTeamThread,
		AttachedDocs:      attachedDocs,
		TaskContract:      input.taskContract,
	}
	toolaccounts.PopulateActionAccountParams(&params, input.sel.AccountID, input.sel.Provider, input.ownerAccounts)
	if input.threadID > 0 {
		params.ThreadID = &input.threadID
	}
	if input.originThreadID > 0 {
		params.OriginThreadID = input.originThreadID
	}
	if input.in.AvailabilityID != nil && *input.in.AvailabilityID > 0 {
		params.AvailabilityID = *input.in.AvailabilityID
	}
	if input.approvedBy > 0 {
		params.ApprovedBy = input.approvedBy
	}
	if input.actor.Kind == domain.ActorSession {
		params.Because = domain.OneLine(input.in.Because, domain.BecauseMaxRunes)
	}
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal launch parameters: %w", err)
	}
	return paramsJSON, nil
}

func AccountCacheSpec(accounts []domain.ToolAccount, accountID *int64, fallbackProvider string) (string, domain.ToolAccountType, domain.CacheWriteTTL) {
	if accountID != nil && *accountID > 0 {
		for _, acc := range accounts {
			if acc.ID == *accountID {
				return acc.Provider, domain.ToolAccountType(acc.Type), acc.PromptCacheTTL
			}
		}
	}
	return fallbackProvider, "", ""
}
