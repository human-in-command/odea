package projects

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
)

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
func (s *Service) threadSheetItem(ctx context.Context, rid int64, entry *presentSheet, visMap map[int64]domain.ThreadSheetVisibility, hasThirdParty, agentOpenedGW, isOperatorUI bool, unread *shared.UnreadParts) (ThreadSheetItem, bool) {
	var itemUnread []apiv3.UnreadPart
	var ver *domain.RepositorySheetVersion
	if entry.repo.CurrentVersion > 0 {
		v, err := s.stores.Sheets.GetSheetVersion(ctx, rid, entry.repo.CurrentVersion)
		if errors.Is(err, domain.ErrNotFound) {
			// A missing version is an absence, shown as an empty sheet.
			err = nil
		} else if err == nil {
			ver = &v
		}
		if !unread.Read(ctx, apiv3.UnreadPartThreadSheet, err, slog.Int64("repository_id", rid)) {
			itemUnread = []apiv3.UnreadPart{apiv3.UnreadPartThreadSheet}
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
		Unread:             itemUnread,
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
	unread := shared.NewUnreadParts(nil)
	for _, rid := range order {
		if it, ok := s.threadSheetItem(ctx, rid, present[rid], visMap, hasThirdParty, agentOpenedGW, isOperatorUI, unread); ok {
			items = append(items, it)
		}
	}

	out := ThreadSheetsView{
		ThreadID:   threadID,
		Items:      items,
		Count:      len(items),
		OperatorUI: isOperatorUI,
		Unread:     unread.List(),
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
