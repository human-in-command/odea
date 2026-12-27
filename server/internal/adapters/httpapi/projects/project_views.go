package projects

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
)

func (h *handler) loadProjectColors(ctx context.Context) map[string]httpx.RepoColor {
	actor, _ := httpx.ActorFromContext(ctx)
	return h.reads.RepoColors(ctx, actor.UserID)
}

func (h *handler) projectViewJSON(ctx context.Context, pv projectsapp.ProjectView) httpx.ProjectViewJSON {
	out := projectViewToJSON(pv)
	applyProjectColor(&out, h.loadProjectColors(ctx))
	return out
}

func applyProjectColor(out *httpx.ProjectViewJSON, colors map[string]httpx.RepoColor) {
	out.ColorKey = httpx.ProjectColorKey(out.DisplayName, out.CanonicalKey)
	c := httpx.ProjectColor(colors, out.ColorKey)
	out.ColorSlot = c.Slot
	out.ColorHex = c.Color
}

func (h *handler) enrichProjectItemJSON(ctx context.Context, pv projectsapp.ProjectView, includeDetail bool) httpx.ProjectViewJSON {
	return h.enrichProjectItemJSONWith(ctx, pv, includeDetail, h.loadProjectColors(ctx))
}

func (h *handler) enrichProjectItemJSONWith(ctx context.Context, pv projectsapp.ProjectView, includeDetail bool, colors map[string]httpx.RepoColor) httpx.ProjectViewJSON {
	out := projectViewToJSON(pv)
	applyProjectColor(&out, colors)
	if h.svc != nil && pv.Repository.DisplayName != "" {
		if out.Sheet != nil {
			h.enrichSheetAuthorFields(ctx, out.Sheet)
		}
		for i := range out.Versions {
			h.enrichSheetAuthorFields(ctx, &out.Versions[i])
		}
		normalizeProjectPresenceMeasured(&out)
		out.ActiveAgents = h.buildProjectActiveAgentsJSON(ctx, pv.Repository.DisplayName, pv.Repository.OwnerUserID)
	}
	if includeDetail {
		mandateHistory := make([]httpx.MandateHistoryJSON, 0)
		mergedRepos := make([]httpx.MergedRepositoryJSON, 0)
		if h.svc != nil {
			mandateHistory = h.buildProjectMandateHistoryJSON(ctx, pv.Repository.ID, pv.Repository.OwnerUserID)
			mergedRepos = h.buildProjectMergedReposJSON(ctx, pv.Repository.ID, pv.Repository.OwnerUserID)
		}
		out.MandateHistory = &mandateHistory
		out.MergedRepositories = &mergedRepos
	}
	return out
}

func normalizeProjectPresenceMeasured(out *httpx.ProjectViewJSON) {
	for i := range out.Presences {
		m := out.Presences[i].Measured
		if m == nil {
			continue
		}
		if len(m.SystemdUnits) == 0 && len(m.Timers) == 0 && len(m.K3sNamespaces) == 0 && len(m.Ports) == 0 && len(m.Domains) == 0 {
			out.Presences[i].Measured = nil
		}
	}
}

func (h *handler) buildProjectActiveAgentsJSON(ctx context.Context, displayName string, ownerUserID int64) []httpx.ActiveAgentJSON {
	rows, err := h.svc.ListProjectActiveAgents(ctx, displayName, ownerUserID)
	if err != nil {
		return make([]httpx.ActiveAgentJSON, 0)
	}
	out := make([]httpx.ActiveAgentJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.ActiveAgentJSON{
			AgentID: row.AgentID, Name: row.Name, Handle: row.Handle,
			Machine: row.Machine, AgentType: row.AgentType,
			SessionCount: row.SessionCount, LastSeenAt: row.LastSeenAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

func (h *handler) buildProjectMandateHistoryJSON(ctx context.Context, repositoryID, ownerUserID int64) []httpx.MandateHistoryJSON {
	rows, err := h.svc.ListRepositoryMandateHistory(ctx, repositoryID, ownerUserID)
	if err != nil {
		return make([]httpx.MandateHistoryJSON, 0)
	}
	out := make([]httpx.MandateHistoryJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.MandateHistoryJSON{
			ID: row.ID, Scope: row.Scope, Exceptions: row.Exceptions,
			Active: row.RevokedAt == nil, GrantedAt: row.GrantedAt.UTC().Format(time.RFC3339Nano),
			GrantedBy: row.GrantedBy, RevokedAt: httpx.NullableTimeStr(row.RevokedAt), RevokedBy: row.RevokedBy,
		})
	}
	return out
}

func (h *handler) buildProjectMergedReposJSON(ctx context.Context, repositoryID, ownerUserID int64) []httpx.MergedRepositoryJSON {
	rows, err := h.svc.ListRepositoryMergedSources(ctx, repositoryID, ownerUserID)
	if err != nil {
		return make([]httpx.MergedRepositoryJSON, 0)
	}
	out := make([]httpx.MergedRepositoryJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.MergedRepositoryJSON{
			ID: row.SourceRepoID, MergeID: row.MergeID, DisplayName: row.DisplayName,
			CanonicalKey: row.CanonicalKey, MergedAt: row.MergedAt.UTC().Format(time.RFC3339Nano), MergedBy: row.MergedBy,
		})
	}
	return out
}

func (h *handler) enrichSheetAuthorFields(ctx context.Context, sh *httpx.SheetVersionJSON) {
	if h.svc == nil {
		return
	}
	if sh.ID <= 0 {
		return
	}
	authors, err := h.svc.GetSheetVersionAuthors(ctx, sh.ID)
	if err != nil {
		return
	}
	sh.AuthorAgentID = authors.AuthorAgentID
	sh.AuthorSessionID = authors.AuthorSessionID
	sh.AuthorMachine = authors.AuthorMachine
}

func (h *handler) listForgeAliasesForOwner(ctx context.Context, userID int64) ([]httpx.ForgeAliasJSON, error) {
	out := make([]httpx.ForgeAliasJSON, 0)
	if h.svc == nil || userID <= 0 {
		return out, nil
	}
	rows, err := h.svc.ListForgeAliasesByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	out = make([]httpx.ForgeAliasJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.ForgeAliasJSON{
			ID: row.ID, AliasHost: row.AliasHost, CanonicalHost: row.CanonicalHost,
			CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339Nano), CreatedBy: row.CreatedBy,
		})
	}
	return out, nil
}

func (h *handler) listProjectForgeAliasesJSON(ctx context.Context, actor domain.Actor) []httpx.ForgeAliasJSON {
	out, err := h.listForgeAliasesForOwner(ctx, actor.UserID)
	if err != nil {
		return make([]httpx.ForgeAliasJSON, 0)
	}
	return out
}

func (h *handler) listProjectMachinesJSON(ctx context.Context, actor domain.Actor) []httpx.MachineJSON {
	out := make([]httpx.MachineJSON, 0)
	if h.svc == nil {
		return out
	}
	items, err := h.svc.ListProjectMachines(ctx, actor.UserID)
	if err != nil {
		return out
	}
	out = make([]httpx.MachineJSON, 0, len(items))
	for _, item := range items {
		out = append(out, httpx.MachineJSON{ID: item.ID, Name: item.Name, Kind: domain.MachineKind(item.Kind), Online: item.Online})
	}
	return out
}

// UIProjectAlert is one unresolved project sheet alert passed from the UI dashboard.
type UIProjectAlert struct {
	ID             int64
	RepositoryID   int64
	RepositoryKey  string
	RepositoryName string
	Spaces         []string
	AllSpaces      bool
	Kind           string
	BaseVersion    *int
	NewVersion     *int
	ActorLabel     string
	Reason         string
	CreatedAt      time.Time
}

// UIForYouAlertsLookup loads project alerts for the For You dashboard when preloaded data omitted them.
type UIForYouAlertsLookup interface {
	ForYouProjectAlerts(ctx context.Context, actor domain.Actor) ([]UIProjectAlert, error)
}

// LoadForYouProjectAlerts builds the For You project alerts slice for actor.
func LoadForYouProjectAlerts(ctx context.Context, svc *projectsapp.Service, uiAlerts UIForYouAlertsLookup, actor domain.Actor, preloaded []UIProjectAlert) []httpx.ForYouProjectAlertJSON {
	h := &handler{svc: svc}
	return h.loadForYouProjectAlerts(ctx, uiAlerts, actor, preloaded)
}

func (h *handler) loadForYouProjectAlerts(ctx context.Context, uiAlerts UIForYouAlertsLookup, actor domain.Actor, preloaded []UIProjectAlert) []httpx.ForYouProjectAlertJSON {
	if h.svc != nil && actor.UserID > 0 {
		keys := make(map[int64]string, len(preloaded))
		for _, a := range preloaded {
			keys[a.RepositoryID] = a.RepositoryKey
		}
		if list, err := h.svc.ForYouAlerts(ctx, actor.UserID); err == nil {
			for _, it := range list {
				if it.RepositoryKey != "" {
					keys[it.Alert.RepositoryID] = it.RepositoryKey
				}
			}
			h.populateMissingProjectAlertKeys(ctx, list, keys)
			out := make([]httpx.ForYouProjectAlertJSON, 0, len(list))
			for _, it := range list {
				out = append(out, buildForYouProjectAlertFromService(it, keys[it.Alert.RepositoryID]))
			}
			return out
		}
	}
	projectAlerts := preloaded
	if len(projectAlerts) == 0 && h.svc != nil && uiAlerts != nil && actor.UserID > 0 {
		// The dashboard data was loaded without alerts: load them now.
		if loaded, err := uiAlerts.ForYouProjectAlerts(ctx, actor); err == nil {
			projectAlerts = loaded
		}
	}
	alertDiffs := h.loadProjectAlertDiffs(ctx, projectAlerts)
	alerts := make([]httpx.ForYouProjectAlertJSON, 0, len(projectAlerts))
	for _, a := range projectAlerts {
		alerts = append(alerts, buildForYouProjectAlertFallback(a, alertDiffs[a.ID]))
	}
	return alerts
}

func (h *handler) populateMissingProjectAlertKeys(ctx context.Context, list []projectsapp.ForYouAlert, keys map[int64]string) {
	if h.svc == nil || len(list) == 0 {
		return
	}
	missing := make([]int64, 0)
	seen := make(map[int64]bool, len(list))
	for _, it := range list {
		rid := it.Alert.RepositoryID
		if keys[rid] == "" && !seen[rid] {
			seen[rid] = true
			missing = append(missing, rid)
		}
	}
	if len(missing) == 0 {
		return
	}
	fetched, err := h.svc.ListRepositoryKeysByIDs(ctx, missing)
	if err != nil {
		return
	}
	for rid, ckey := range fetched {
		keys[rid] = ckey
	}
}

func (h *handler) loadProjectAlertDiffs(ctx context.Context, projectAlerts []UIProjectAlert) map[int64][]domain.SheetDiffEntry {
	alertDiffs := make(map[int64][]domain.SheetDiffEntry)
	if h.svc == nil || len(projectAlerts) == 0 {
		return alertDiffs
	}
	alertIDs := make([]int64, 0, len(projectAlerts))
	for _, a := range projectAlerts {
		alertIDs = append(alertIDs, a.ID)
	}
	rawDiffs, err := h.svc.ListRepositoryAlertDiffs(ctx, alertIDs)
	if err != nil {
		return alertDiffs
	}
	for id, raw := range rawDiffs {
		if len(raw) == 0 {
			continue
		}
		var parsed []domain.SheetDiffEntry
		if json.Unmarshal(raw, &parsed) == nil {
			alertDiffs[id] = parsed
		}
	}
	return alertDiffs
}

func buildForYouProjectAlertFromService(it projectsapp.ForYouAlert, repoKey string) httpx.ForYouProjectAlertJSON {
	a := it.Alert
	diff := make([]domain.SheetDiffEntry, 0)
	if a.Diff != nil {
		diff = a.Diff
	}
	return httpx.ForYouProjectAlertJSON{
		ID: a.ID, RepositoryID: a.RepositoryID, RepositoryKey: repoKey,
		RepositoryName: it.DisplayName, DisplayName: it.DisplayName, Kind: domain.RepositoryAlertKind(a.Kind),
		BaseVersion: a.BaseVersion, NewVersion: a.NewVersion,
		BaseAuthor: it.BaseAuthor, NewAuthor: it.NewAuthor,
		ActorLabel: a.ActorLabel, Reason: a.Reason, Diff: httpx.SheetDiffEntriesJSON(diff),
		DisputeAt: a.DisputeAt, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func buildForYouProjectAlertFallback(a UIProjectAlert, diffVal []domain.SheetDiffEntry) httpx.ForYouProjectAlertJSON {
	if diffVal == nil {
		diffVal = []domain.SheetDiffEntry{}
	}
	spaces := httpx.NonNilStrings(a.Spaces)
	allSpaces := a.AllSpaces
	return httpx.ForYouProjectAlertJSON{
		ID: a.ID, RepositoryID: a.RepositoryID, RepositoryKey: a.RepositoryKey,
		RepositoryName: a.RepositoryName, DisplayName: a.RepositoryName,
		Spaces: &spaces, AllSpaces: &allSpaces, Kind: domain.RepositoryAlertKind(a.Kind),
		BaseVersion: a.BaseVersion, NewVersion: a.NewVersion,
		ActorLabel: a.ActorLabel, Reason: a.Reason, Diff: httpx.SheetDiffEntriesJSON(diffVal),
		CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func projectViewToJSON(pv projectsapp.ProjectView) httpx.ProjectViewJSON {
	r := pv.Repository
	pres := make([]httpx.PresenceJSON, 0, len(pv.Presences))
	for _, p := range pv.Presences {
		pres = append(pres, presenceToJSON(p))
	}
	drifts := make([]httpx.DriftJSON, 0, len(pv.OpenDrifts))
	for _, d := range pv.OpenDrifts {
		drifts = append(drifts, driftToJSON(d))
	}
	var sheetJSON *httpx.SheetVersionJSON
	if pv.Sheet != nil {
		s := SheetVersionToJSON(*pv.Sheet)
		sheetJSON = &s
	}
	var mandateView *httpx.MandateJSON
	if pv.Mandate != nil {
		m := mandateToJSON(*pv.Mandate)
		mandateView = &m
	}
	var modifiedAt *string
	if pv.Sheet != nil {
		modifiedAt = httpx.PtrOf(pv.Sheet.CreatedAt.UTC().Format(time.RFC3339Nano))
	}
	out := httpx.ProjectViewJSON{
		ID:              r.ID,
		CanonicalKey:    r.CanonicalKey,
		KeyAliases:      httpx.NonNilStrings(pv.KeyAliases),
		Spaces:          httpx.NonNilStrings(r.Spaces),
		AllSpaces:       r.AllSpaces,
		ClientZDR:       r.ClientZDR,
		NoSupervised:    r.NoSupervised,
		DisplayName:     r.DisplayName,
		Status:          domain.ProjectStatus(r.Status),
		CurrentVersion:  r.CurrentVersion,
		ModifiedAt:      modifiedAt,
		VerifiedAt:      httpx.NullableTimeStr(r.VerifiedAt),
		VerifiedBy:      httpx.NullableStrPtr(r.VerifiedBy),
		Mark:            httpx.NullableStrPtr(r.Mark),
		MarkReason:      httpx.NullableStrPtr(r.MarkReason),
		MarkAt:          httpx.NullableTimeStr(r.MarkAt),
		MarkBy:          httpx.NullableStrPtr(r.MarkBy),
		MergedIntoID:    r.MergedIntoID,
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:       r.UpdatedAt.UTC().Format(time.RFC3339Nano),
		Sheet:           sheetJSON,
		ActiveAgents:    make([]httpx.ActiveAgentJSON, 0),
		Presences:       pres,
		Drifts:          drifts,
		Mandate:         mandateView,
		Activity:        pv.Activity,
		ActivityScore:   pv.Activity.Score,
		Stale:           pv.Stale,
		ShowableOutside: pv.ShowableOutside,
	}
	if len(pv.Versions) > 0 {
		vers := make([]httpx.SheetVersionJSON, 0, len(pv.Versions))
		for _, v := range pv.Versions {
			vers = append(vers, SheetVersionToJSON(v))
		}
		out.Versions = vers
	}
	if pv.ConfidentialityNotice != "" {
		out.ConfidentialityNotice = pv.ConfidentialityNotice
	}
	return out
}
