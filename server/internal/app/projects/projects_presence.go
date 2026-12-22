package projects

import (
	"context"
	"errors"
	"fmt"
	"odea/server/internal/domain"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
	"strings"
	"time"
)

// -- Presences & collector drifts --------------------------------------------

// WritePresence writes declared presence for a repository on a machine.
func (s *Service) WritePresence(ctx context.Context, actor domain.Actor, repoID int64, machineName, path, role string, confirmed bool) (ProjectView, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	if actor.Kind != domain.ActorOperator && !strings.EqualFold(actor.MachineName, machineName) {
		return ProjectView{}, domain.Forbidden(
			apiv3.CodeOtherMachine,
			fmt.Sprintf("A session on `%s` cannot write declared presence for `%s`.", actor.MachineName, machineName),
			fmt.Sprintf("Declare presence from a session running on `%s`.", machineName),
		)
	}
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" || len(cleanPath) > domain.ProjectPathMax {
		return ProjectView{}, domain.InvalidInput(apiv3.CodeInvalidField, "path is required.", "Provide a valid filesystem path.")
	}
	m, err := s.stores.PresenceActivity.FindMachineByName(ctx, repo.OwnerUserID, machineName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ProjectView{}, domain.NotFound(apiv3.CodeNoMachine, fmt.Sprintf("Unknown machine `%s`.", machineName), "Verify the machine name.")
		}
		return ProjectView{}, err
	}
	if ref, err := s.guardPresenceChange(ctx, actor, repo, m, cleanPath, confirmed); err != nil {
		return ProjectView{}, err
	} else if ref != nil {
		return ProjectView{}, ref
	}
	if _, err := s.stores.Presence.UpsertPresence(ctx, domain.RepositoryPresence{
		RepositoryID: repo.ID,
		MachineID:    m.ID,
		Path:         cleanPath,
		Role:         strings.TrimSpace(role),
		UpdatedAt:    s.clock.Now().UTC(),
		UpdatedBy:    domain.ActorAuthorLabel(actor),
	}); err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, repo, false)
}

// guardPresenceChange refuses, with 409, an explicit declaration that needs a
// confirmation. Only the interface operator is exempt: a person in the interface
// chooses the folder knowingly. A session, even one the person launched, and the CLI
// are never exempt.
func (s *Service) guardPresenceChange(ctx context.Context, actor domain.Actor, repo domain.Repository, m domain.Machine, newPath string, confirmed bool) (*domain.Refusal, error) {
	if actor.Kind == domain.ActorOperator {
		return nil, nil
	}
	return s.checkPresenceChange(ctx, repo, m, newPath, confirmed)
}

// checkPresenceChange gathers what domain.CheckPresenceChange decides from: the folder
// the repository declares on the machine, the live sessions still working in it, and
// the project that already declares the requested folder.
func (s *Service) checkPresenceChange(ctx context.Context, repo domain.Repository, m domain.Machine, newPath string, confirmed bool) (*domain.Refusal, error) {
	if confirmed {
		return nil, nil
	}
	presences, err := s.stores.Presence.ListPresencesForRepo(ctx, repo.ID)
	if err != nil {
		return nil, err
	}
	var declared string
	for _, p := range presences {
		if p.MachineID == m.ID && p.ArchivedAt == nil {
			declared = p.Path
		}
	}
	in := domain.PresenceChange{ProjectName: repo.DisplayName, MachineName: m.Name, DeclaredPath: declared, NewPath: newPath}
	if declared != "" {
		since := s.clock.Now().UTC().Add(-domain.RepositoryMoveLiveWindow)
		if in.OtherLiveFolders, err = s.stores.Presence.ListLiveSessionFolders(ctx, repo.ID, m.ID, since); err != nil {
			return nil, err
		}
	}
	owner, found, err := s.stores.RepositoryLookups.GetRepositoryByPresencePath(ctx, repo.OwnerUserID, m.ID, newPath)
	if err != nil {
		return nil, err
	}
	if found && owner.ID != repo.ID {
		in.ClaimedBy = owner.DisplayName
	}
	return domain.CheckPresenceChange(in), nil
}

// WriteMeasuredPresence stores collector-measured host metadata for a repository presence.
func (s *Service) WriteMeasuredPresence(ctx context.Context, actor domain.Actor, repoID int64, machineName string, in MeasuredPresenceInput) (ProjectView, error) {
	if ref := domain.CheckCollectorOnly(actor); ref != nil {
		return ProjectView{}, ref
	}
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	if !strings.EqualFold(actor.MachineName, machineName) {
		return ProjectView{}, domain.Forbidden(
			apiv3.CodeOtherMachine,
			fmt.Sprintf("Machine `%s` cannot write measured presence for `%s`.", actor.MachineName, machineName),
			fmt.Sprintf("Push measured presence using the token of `%s`.", machineName),
		)
	}
	m, err := s.stores.PresenceActivity.FindMachineByName(ctx, repo.OwnerUserID, machineName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ProjectView{}, domain.NotFound(apiv3.CodeNoMachine, fmt.Sprintf("Unknown machine `%s`.", machineName), "Verify the machine name.")
		}
		return ProjectView{}, err
	}
	norm, ref := domain.NormalizeMeasuredPresence(domain.MeasuredPresence{
		SystemdUnits:  in.SystemdUnits,
		Timers:        in.Timers,
		K3sNamespaces: in.K3sNamespaces,
		Ports:         in.Ports,
		Domains:       in.Domains,
	})
	if ref != nil {
		return ProjectView{}, ref
	}
	now := s.clock.Now().UTC()
	measuredAt := now
	if raw := strings.TrimSpace(in.MeasuredAt); raw != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			measuredAt = parsed.UTC()
		} else if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			measuredAt = parsed.UTC()
		}
	}
	if _, err := s.stores.Presence.UpsertMeasuredPresence(ctx, repo.ID, m.ID, in.Path, norm, measuredAt, actor.MachineName, now); err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, repo, false)
}

// pushDriftOne resolves and records one drift of a batch; found is false when
// the drift names no known project of the owner (then it is ignored).
func (s *Service) pushDriftOne(ctx context.Context, actor domain.Actor, m domain.Machine, forgeMap map[string]string, idx int, item domain.DriftInput, now time.Time, res *PushDriftsResult) error {
	hasTarget := (item.RepositoryID != nil && *item.RepositoryID > 0) ||
		strings.TrimSpace(item.DisplayName) != "" || strings.TrimSpace(item.CanonicalKey) != "" || strings.TrimSpace(item.Path) != ""
	if !hasTarget {
		return domain.InvalidInput(apiv3.CodeInvalidField,
			fmt.Sprintf("drifts[%d] must identify a project via repository_id, display_name, canonical_key, or path.", idx),
			"Provide at least one project identifier on each drift entry.")
	}
	norm, ref := domain.NormalizeDriftItem(item, now)
	if ref != nil {
		return ref
	}
	repo, found, err := s.resolveCollectorTarget(ctx, actor.UserID, m.ID, forgeMap, item)
	if err != nil {
		return err
	}
	if !found {
		res.Ignored++
		res.Items = append(res.Items, PushDriftItem{Status: "ignored", Fingerprint: norm.Fingerprint})
		return nil
	}
	norm.OwnerUserID = actor.UserID
	norm.RepositoryID = repo.ID
	norm.MachineID = m.ID
	norm.CreatedAt = now
	saved, isNew, err := s.stores.Drifts.InsertDriftIfNew(ctx, norm)
	if err != nil {
		return err
	}
	status := "deduplicated"
	if isNew {
		res.Created++
		status = "created"
	} else {
		res.Deduplicated++
	}
	res.Items = append(res.Items, PushDriftItem{Status: status, Fingerprint: saved.Fingerprint, Drift: &saved, DisplayName: repo.DisplayName})
	return nil
}

// PushDrifts records a batch of repository drifts reported by a collector machine.
func (s *Service) PushDrifts(ctx context.Context, actor domain.Actor, in PushDriftsInput) (PushDriftsResult, error) {
	if ref := domain.CheckCollectorOnly(actor); ref != nil {
		return PushDriftsResult{}, ref
	}
	if len(in.Drifts) > domain.DriftBatchMax {
		return PushDriftsResult{}, domain.InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("At most %d drifts per batch.", domain.DriftBatchMax), "Split the batch.")
	}
	targetMachine := strings.TrimSpace(in.Machine)
	if targetMachine == "" {
		targetMachine = actor.MachineName
	}
	if !strings.EqualFold(actor.MachineName, targetMachine) {
		return PushDriftsResult{}, domain.Forbidden(
			apiv3.CodeOtherMachine,
			fmt.Sprintf("Machine `%s` cannot push drifts for `%s`.", actor.MachineName, targetMachine),
			"Push drifts from the machine itself.",
		)
	}
	m, err := s.stores.PresenceActivity.FindMachineByName(ctx, actor.UserID, targetMachine)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return PushDriftsResult{}, domain.NotFound(apiv3.CodeNoMachine, fmt.Sprintf("Unknown machine `%s`.", targetMachine), "Verify the machine name.")
		}
		return PushDriftsResult{}, err
	}

	now := s.clock.Now().UTC()
	forgeMap, err := s.ForgeAliasMap(ctx, actor.UserID)
	if err != nil {
		return PushDriftsResult{}, err
	}
	res := PushDriftsResult{Machine: m.Name, Items: make([]PushDriftItem, 0, len(in.Drifts))}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		for idx, item := range in.Drifts {
			if err := s.pushDriftOne(txCtx, actor, m, forgeMap, idx, item, now, &res); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return PushDriftsResult{}, err
	}
	return res, nil
}

// PushDriftsResult summarizes a pushed drift batch.
type PushDriftsResult struct {
	Machine      string
	Created      int
	Deduplicated int
	Ignored      int
	Items        []PushDriftItem
}

// PushDriftItem is the outcome of one pushed drift.
type PushDriftItem struct {
	Status      string
	Fingerprint string
	DisplayName string
	Drift       *domain.RepositoryDrift
}

// resolveCollectorTarget finds the active repository a collector drift refers to.
// An unknown target is reported as not found (never an error) so one unknown repository
// does not abort the batch.
func (s *Service) resolveCollectorTarget(ctx context.Context, ownerID, machineID int64, forgeMap map[string]string, item domain.DriftInput) (domain.Repository, bool, error) {
	active := func(r domain.Repository) (domain.Repository, bool, error) {
		r, err := s.resolveActiveRepository(ctx, r)
		return r, err == nil, err
	}
	if item.RepositoryID != nil && *item.RepositoryID > 0 {
		repo, err := s.stores.Repositories.GetRepository(ctx, *item.RepositoryID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.Repository{}, false, nil
			}
			return domain.Repository{}, false, err
		}
		if repo.OwnerUserID != ownerID {
			return domain.Repository{}, false, nil
		}
		return active(repo)
	}
	if name := strings.TrimSpace(item.DisplayName); name != "" {
		if repo, ok, err := s.stores.Repositories.GetRepositoryByName(ctx, ownerID, name); err != nil {
			return domain.Repository{}, false, err
		} else if ok {
			return repo, true, nil
		}
	}
	if raw := strings.TrimSpace(item.CanonicalKey); raw != "" {
		key := domain.NormalizeRemote(raw, forgeMap)
		if key == "" {
			key = raw
		}
		if repo, ok, err := s.stores.Repositories.GetRepositoryByCanonicalKey(ctx, ownerID, key); err != nil {
			return domain.Repository{}, false, err
		} else if ok {
			return active(repo)
		}
	}
	if path := strings.TrimSpace(item.Path); path != "" {
		if repo, ok, err := s.stores.RepositoryLookups.GetRepositoryByPresencePath(ctx, ownerID, machineID, path); err != nil {
			return domain.Repository{}, false, err
		} else if ok {
			return active(repo)
		}
	}
	return domain.Repository{}, false, nil
}

// -- Thread sheet isolation --------------------------------------------------

// presentSheet is one repository of the thread sheet list with whether every
// participant that added it is an agent.
type presentSheet struct {
	repo            domain.Repository
	allAddedByAgent bool
}

// threadThirdPartyFlags reports whether a third party can read the thread and
// whether an agent opened one of its gateways.
func threadThirdPartyFlags(scope projectports.ThreadScopeInfo, participants []projectports.ThreadParticipantRepoInfo, activeGateways []projectports.ActiveGatewayInfo) (hasThirdParty, agentOpenedGW bool) {
	distinctOwners := make(map[int64]struct{})
	for _, p := range participants {
		if p.OwnerUserID != nil {
			distinctOwners[*p.OwnerUserID] = struct{}{}
		}
	}
	hasThirdParty = len(activeGateways) > 0 || scope.Scope == "team" || len(distinctOwners) > 1
	for _, gw := range activeGateways {
		if strings.Contains(gw.CreatedBy, "@") && !strings.HasSuffix(strings.ToLower(gw.CreatedBy), "@"+domain.HumanAddressSuffix) {
			agentOpenedGW = true
			break
		}
	}
	return hasThirdParty, agentOpenedGW
}

// collectPresentSheets matches each agent participant of the owner to its
// repository, keeping first-seen order and the agent-added flag.
func (s *Service) collectPresentSheets(ctx context.Context, actor domain.Actor, participants []projectports.ThreadParticipantRepoInfo, forgeMap map[string]string, ownerRepos []domain.Repository, presMap map[int64][]domain.RepositoryPresence) ([]int64, map[int64]*presentSheet, error) {
	var order []int64
	present := make(map[int64]*presentSheet)
	for _, p := range participants {
		if p.OwnerUserID == nil || *p.OwnerUserID != actor.UserID {
			continue
		}
		if domain.AgentTypeNature(p.AgentType) != domain.AgentNatureTool {
			continue
		}
		matched, err := s.ResolveRepoForParticipant(ctx, p, actor.UserID, forgeMap, ownerRepos, presMap)
		if err != nil {
			return nil, nil, err
		}
		if matched == nil {
			continue
		}
		addedByAgent := (p.AddedByType != "" && !domain.IsHumanAgentType(p.AddedByType)) ||
			(p.AddedByType == "" && p.ThreadCreatedByType != "" && !domain.IsHumanAgentType(p.ThreadCreatedByType))
		if existing, ok := present[matched.ID]; ok {
			if !addedByAgent {
				existing.allAddedByAgent = false
			}
		} else {
			order = append(order, matched.ID)
			present[matched.ID] = &presentSheet{repo: *matched, allAddedByAgent: addedByAgent}
		}
	}
	return order, present, nil
}

// threadSheetItem builds one visible item of the thread sheet list; ok is
// false when the state hides it from the caller.
func (s *Service) threadSheetItem(ctx context.Context, rid int64, entry *presentSheet, visMap map[int64]domain.ThreadSheetVisibility, hasThirdParty, agentOpenedGW, isOperatorUI bool) (ThreadSheetItem, bool) {
	var ver *domain.RepositorySheetVersion
	if entry.repo.CurrentVersion > 0 {
		if v, err := s.stores.Sheets.GetSheetVersion(ctx, rid, entry.repo.CurrentVersion); err == nil {
			ver = &v
		}
	}
	title := ""
	pfOK := false
	if ver != nil {
		title = ver.Title
		pfOK = ver.PreflightOK
	}
	showable := domain.IsShowableOutside(entry.repo.CurrentVersion, pfOK, title, entry.repo.Mark)
	needsApproval := hasThirdParty && (agentOpenedGW || entry.allAddedByAgent)
	explicitState := ""
	var decidedAt *time.Time
	decidedBy := ""
	if vis, ok := visMap[rid]; ok {
		explicitState = vis.State
		t := vis.DecidedAt
		decidedAt = &t
		decidedBy = vis.DecidedBy
	}
	state := domain.ComputeThreadSheetState(showable, explicitState, needsApproval)
	if !isOperatorUI && state != "approved" {
		return ThreadSheetItem{}, false
	}
	return ThreadSheetItem{
		RepositoryID:       rid,
		DisplayName:        entry.repo.DisplayName,
		State:              state,
		CanManage:          isOperatorUI,
		ShowableOutside:    showable,
		NeedsHumanApproval: needsApproval,
		DecidedAt:          decidedAt,
		DecidedBy:          decidedBy,
		Sheet:              domain.ProjectShowableSheet(ver),
	}, true
}

// ListThreadSheets lists the directory sheets visible to the caller in one thread.
func (s *Service) ListThreadSheets(ctx context.Context, actor domain.Actor, threadID int64, isOperatorUI bool) (ThreadSheetsView, error) {
	// Guests and unauthenticated actors NEVER receive any directory sheet, and must not
	// be able to probe thread existence across the instance.
	if actor.Kind == domain.ActorGateway || actor.UserID <= 0 {
		return ThreadSheetsView{ThreadID: threadID, Items: []ThreadSheetItem{}, Count: 0}, nil
	}
	scope, err := s.stores.ThreadSheets.GetThreadScope(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ThreadSheetsView{}, domain.NotFound(apiv3.CodeNotFound, fmt.Sprintf("Thread %d was not found.", threadID), "Check the thread identifier.")
		}
		return ThreadSheetsView{}, err
	}

	// Liaison sessions NEVER receive any directory sheet.
	liaison, err := s.isLiaison(ctx, actor)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	if liaison {
		return ThreadSheetsView{ThreadID: threadID, Items: []ThreadSheetItem{}, Count: 0}, nil
	}
	if !isOperatorUI && scope.OwnerUserID != nil && *scope.OwnerUserID != actor.UserID {
		return ThreadSheetsView{ThreadID: threadID, Items: []ThreadSheetItem{}, Count: 0}, nil
	}

	now := s.clock.Now().UTC()
	participants, err := s.stores.ThreadSheets.ListThreadParticipantInfo(ctx, threadID)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	activeGateways, err := s.stores.ThreadSheets.ListActiveGatewaysForThread(ctx, threadID, now)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	visMap, err := s.stores.ThreadSheets.ListThreadSheetVisibility(ctx, threadID)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	hasThirdParty, agentOpenedGW := threadThirdPartyFlags(scope, participants, activeGateways)

	ownerRepos, err := s.stores.Repositories.ListRepositories(ctx, actor.UserID, false)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	presMap, err := s.stores.Presence.ListPresencesForOwner(ctx, actor.UserID)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	forgeMap, err := s.ForgeAliasMap(ctx, actor.UserID)
	if err != nil {
		return ThreadSheetsView{}, err
	}
	order, present, err := s.collectPresentSheets(ctx, actor, participants, forgeMap, ownerRepos, presMap)
	if err != nil {
		return ThreadSheetsView{}, err
	}

	items := make([]ThreadSheetItem, 0, len(order))
	for _, rid := range order {
		if it, ok := s.threadSheetItem(ctx, rid, present[rid], visMap, hasThirdParty, agentOpenedGW, isOperatorUI); ok {
			items = append(items, it)
		}
	}

	out := ThreadSheetsView{
		ThreadID:   threadID,
		Items:      items,
		Count:      len(items),
		OperatorUI: isOperatorUI,
	}
	if isOperatorUI {
		out.SharedWithThirdParty = &hasThirdParty
	}
	return out, nil
}

// SetThreadSheetVisibility lets the human operator approve or hide a sheet in a thread.
func (s *Service) SetThreadSheetVisibility(ctx context.Context, actor domain.Actor, threadID, repoID int64, action string) (domain.ThreadSheetVisibility, error) {
	if ref := domain.CheckHumanOperatorOnly(actor, apiv3.CodeNotOperator, "Only the human operator can manage thread sheet visibility.", "Use the web interface to approve or hide sheets."); ref != nil {
		return domain.ThreadSheetVisibility{}, ref
	}
	state, ref := domain.NormalizeThreadSheetAction(action)
	if ref != nil {
		return domain.ThreadSheetVisibility{}, ref
	}
	scope, err := s.stores.ThreadSheets.GetThreadScope(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ThreadSheetVisibility{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Check the thread identifier.")
		}
		return domain.ThreadSheetVisibility{}, err
	}
	if scope.OwnerUserID != nil && *scope.OwnerUserID != actor.UserID && !actor.CanAdmin() {
		return domain.ThreadSheetVisibility{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Check the thread identifier.")
	}
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return domain.ThreadSheetVisibility{}, err
	}
	return s.stores.ThreadSheets.UpsertThreadSheetVisibility(ctx, domain.ThreadSheetVisibility{
		ThreadID:     threadID,
		RepositoryID: repo.ID,
		OwnerUserID:  actor.UserID,
		State:        state,
		DecidedAt:    s.clock.Now().UTC(),
		DecidedBy:    domain.ActorAuthorLabel(actor),
	})
}

// participantRepoBySession resolves the repository from the participant's
// explicit session repository id or remote.
func (s *Service) participantRepoBySession(ctx context.Context, p projectports.ThreadParticipantRepoInfo, ownerID int64, forgeMap map[string]string) (*domain.Repository, error) {
	if p.SessionRepoID != nil {
		repo, err := s.stores.Repositories.GetRepository(ctx, *p.SessionRepoID)
		if err == nil && repo.OwnerUserID == ownerID {
			active, err := s.resolveActiveRepository(ctx, repo)
			return &active, err
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if key := domain.NormalizeRemote(p.SessionRepoRemote, forgeMap); key != "" {
		if repo, ok, err := s.stores.Repositories.GetRepositoryByCanonicalKey(ctx, ownerID, key); err != nil {
			return nil, err
		} else if ok {
			return &repo, nil
		}
	}
	return nil, nil
}

// participantRepoByPaths resolves the repository from the participant's
// working directories, first by recorded presence path then by agent identity.
func (s *Service) participantRepoByPaths(ctx context.Context, p projectports.ThreadParticipantRepoInfo, ownerID int64, ownerRepos []domain.Repository, presMap map[int64][]domain.RepositoryPresence) (*domain.Repository, error) {
	var cwds []string
	for _, c := range []string{p.SessionRepoRoot, p.SessionCWD} {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		cwds = append(cwds, c)
		if p.MachineID > 0 {
			if repo, ok, err := s.stores.RepositoryLookups.GetRepositoryByPresencePath(ctx, ownerID, p.MachineID, c); err != nil {
				return nil, err
			} else if ok {
				return &repo, nil
			}
		}
	}
	for _, r := range ownerRepos {
		paths := make([]string, 0, len(presMap[r.ID]))
		for _, pr := range presMap[r.ID] {
			if pr.ArchivedAt == nil {
				paths = append(paths, pr.Path)
			}
		}
		if domain.AgentMatchesRepository(p.Repo, cwds, r.DisplayName, paths) {
			cp := r
			return &cp, nil
		}
	}
	return nil, nil
}

// ResolveRepoForParticipant matches one thread participant to a repository of
// the owner, by session repository, remote, presence path, then agent identity.
func (s *Service) ResolveRepoForParticipant(ctx context.Context, p projectports.ThreadParticipantRepoInfo, ownerID int64, forgeMap map[string]string, ownerRepos []domain.Repository, presMap map[int64][]domain.RepositoryPresence) (*domain.Repository, error) {
	repo, err := s.participantRepoBySession(ctx, p, ownerID, forgeMap)
	if err != nil || repo != nil {
		return repo, err
	}
	return s.participantRepoByPaths(ctx, p, ownerID, ownerRepos, presMap)
}
