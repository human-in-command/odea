package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// LaunchOfferJSON is one launchable tool installation offer returned to the UI.
type LaunchOfferJSON struct {
	InstallationID int64                      `json:"installation_id"`
	Machine        string                     `json:"machine"`
	Tool           string                     `json:"tool"`
	Version        string                     `json:"version"`
	Capabilities   map[string]json.RawMessage `json:"capabilities"`
	Models         []launchModelJSON          `json:"models"`
	// RequiresModel: the tool cannot be launched while Models is empty.
	RequiresModel     bool                     `json:"requires_model,omitempty"`
	Repositories      []launchRepoJSON         `json:"repositories"`
	RepositoryDetails []launchRepoJSON         `json:"repository_details"`
	Provider          string                   `json:"provider,omitempty"`
	AccountLabel      string                   `json:"account_label,omitempty"`
	Accounts          []launchOfferAccountJSON `json:"accounts,omitempty"`
}

type launchRepoJSON struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	Spaces    []string `json:"spaces"`
	AllSpaces bool     `json:"all_spaces"`
}

// LaunchUnavailableOfferJSON describes an unavailable launch option.
type LaunchUnavailableOfferJSON struct {
	Deprecated bool                  `json:"deprecated,omitempty"`
	Family     string                `json:"family,omitempty"`
	Level      domain.CognitiveLevel `json:"level,omitempty"`
	Machine    string                `json:"machine,omitempty"`
	Reason     string                `json:"reason,omitempty"`
	Tool       string                `json:"tool,omitempty"`
}

// LaunchOffersResponseJSON is the GET /api/v3/ui/launch and thread launch response.
type LaunchOffersResponseJSON struct {
	Active      bool                         `json:"active"`
	Offers      []LaunchOfferJSON            `json:"offers"`
	Unavailable []LaunchUnavailableOfferJSON `json:"unavailable"`
	// MachinesWithoutOffer: connected machines that offer no launch, with
	// why (no agent installed / no accepted tool) — never "no machine" (#1039).
	MachinesWithoutOffer []launchMachineBlockerJSON `json:"machines_without_offer,omitempty"`
	// HasThread: the user already has a thread, open or closed (#1039).
	HasThread bool `json:"has_thread"`
}

type launchMachineBlockerJSON struct {
	Machine    string                     `json:"machine"`
	ReasonCode domain.LaunchBlockerReason `json:"reason_code"`
}

type launchActionJSON struct {
	ID          int64              `json:"id"`
	ActionID    int64              `json:"action_id"`
	Type        string             `json:"type"`
	State       domain.ActionState `json:"state"`
	ThreadID    int64              `json:"thread_id"`
	RequestedAt string             `json:"requested_at"`
}

func (h *Handler) queryLaunchOffers(ctx context.Context, userID int64) ([]LaunchOfferJSON, []launchMachineBlockerJSON, bool, error) {
	offers := make([]LaunchOfferJSON, 0)
	if !h.deps.DBReady || h.deps.UI == nil {
		return offers, nil, false, nil
	}

	snap, err := h.deps.UI.GetLaunchOffersSnapshot(ctx, userID)
	if err != nil {
		return nil, nil, false, err
	}

	toolDecisions, excludedRepos, confirmedRepos := buildLaunchInventoryFilters(snap.Choices)
	idx := h.LoadProjectIndex(ctx, userID)
	awaitingConsent := make(map[string]bool)

	for _, entry := range snap.Offers {
		inst := entry.Installation
		if st := toolDecisions[inst.MachineID].StateOf(inst.Tool); st == "excluded" || st == "detected" {
			continue
		}
		if domain.InstallationAwaitsConsent(inst) {
			awaitingConsent[inst.MachineName] = true
			continue
		}
		var caps map[string]json.RawMessage
		if len(inst.Capabilities) > 0 {
			_ = json.Unmarshal(inst.Capabilities, &caps)
		}

		models := ExtractLaunchOfferModels(caps)
		repos := ExtractLaunchOfferRepos(caps, confirmedRepos[inst.MachineID], excludedRepos[inst.MachineID])
		attachLaunchRepoSpaces(repos, idx, inst.MachineID)

		offer := LaunchOfferJSON{
			InstallationID:    inst.ID,
			Machine:           inst.MachineName,
			Tool:              inst.Tool,
			Version:           httpx.DerefStrPtr(entry.Version),
			Capabilities:      httpx.CanonicalRawMap(caps),
			Models:            models,
			RequiresModel:     domain.RequiresKnownModel(inst.Tool),
			Repositories:      repos,
			RepositoryDetails: repos,
		}
		if entry.AccountProvider != "" {
			offer.Provider = entry.AccountProvider
		}
		if entry.AccountLabel != "" {
			offer.AccountLabel = entry.AccountLabel
		}
		if accs := BuildLaunchOfferAccounts(inst); len(accs) > 0 {
			offer.Accounts = accs
		}
		offers = append(offers, offer)
	}
	return offers, launchMachinesWithoutOffer(snap.Machines, offers, awaitingConsent, h.deps.Clock.Now().UTC()), snap.HasThread, nil
}

// launchMachinesWithoutOffer names each connected machine that offers no
// launch and what it still lacks (#1039), in machine order.
func launchMachinesWithoutOffer(machines []uiports.LaunchMachineRow, offers []LaunchOfferJSON, awaitingConsent map[string]bool, now time.Time) []launchMachineBlockerJSON {
	withOffer := make(map[string]bool, len(offers))
	for _, o := range offers {
		withOffer[o.Machine] = true
	}
	var out []launchMachineBlockerJSON
	for _, m := range machines {
		if m.Kind != "machine" {
			continue
		}
		alive := domain.IsMachineOnline(domain.MachineLiveness{ConnectorSeenAt: m.LastActivityAt}, now, domain.MachineConnectorWindow, domain.MachineSessionWindow)
		if reason := domain.LaunchMachineBlocker(alive, m.Installations, awaitingConsent[m.Name], withOffer[m.Name]); reason != "" {
			out = append(out, launchMachineBlockerJSON{Machine: m.Name, ReasonCode: reason})
		}
	}
	return out
}

func buildLaunchInventoryFilters(choices []uiports.LaunchInventoryChoice) (map[int64]domain.ToolDecisions, map[int64]map[string]bool, map[int64][]string) {
	toolChoices := make(map[int64][]domain.InventoryChoice)
	excludedRepos := make(map[int64]map[string]bool)
	confirmedRepos := make(map[int64][]string)
	for _, c := range choices {
		nk := httpx.NormalizeInventoryKind(c.Kind)
		ns := httpx.NormalizeInventoryState(c.State)
		switch nk {
		case "tool":
			toolChoices[c.MachineID] = append(toolChoices[c.MachineID], domain.InventoryChoice{Kind: c.Kind, Key: c.Key, State: c.State})
		case "repository":
			ck := domain.RepoPathKey(c.Key)
			switch ns {
			case "excluded":
				if excludedRepos[c.MachineID] == nil {
					excludedRepos[c.MachineID] = make(map[string]bool)
				}
				excludedRepos[c.MachineID][ck] = true
			case "confirmed":
				confirmedRepos[c.MachineID] = append(confirmedRepos[c.MachineID], c.Key)
			}
		}
	}
	toolDecisions := make(map[int64]domain.ToolDecisions, len(toolChoices))
	for machineID, choices := range toolChoices {
		toolDecisions[machineID] = domain.ToolDecisionsOf(choices)
	}
	return toolDecisions, excludedRepos, confirmedRepos
}

func attachLaunchRepoSpaces(repos []launchRepoJSON, idx *domain.ProjectIndex, machineID int64) {
	for i := range repos {
		var set domain.SpaceSet
		if p, ok := idx.Resolve(domain.SessionProjectInput{
			CWD:       repos[i].Path,
			AgentRepo: repos[i].Name,
			MachineID: machineID,
		}); ok {
			set = domain.SpaceSet{
				Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
				AllSpaces: p.AllSpaces,
			}
		}
		repos[i].Spaces = httpx.NonNilStrings(set.Keys)
		repos[i].AllSpaces = set.AllSpaces
	}
}

// launchModelJSON is a model a tool declares: a bare name, or an object with
// its own id and details.
type launchModelJSON struct {
	name   string
	object map[string]json.RawMessage
}

// WebContractType declares the TypeScript shape MarshalJSON writes: a bare name
// or the object the tool declared.
func (launchModelJSON) WebContractType() string { return "string | Record<string, Untyped>" }

func (m launchModelJSON) MarshalJSON() ([]byte, error) {
	if m.object != nil {
		return httpx.UnescapedJSON(m.object), nil
	}
	return httpx.UnescapedJSON(m.name), nil
}

// ExtractLaunchOfferModels reads declared models from installation capabilities.
func ExtractLaunchOfferModels(caps map[string]json.RawMessage) []launchModelJSON {
	out := make([]launchModelJSON, 0)
	if caps == nil {
		return out
	}
	raw, _ := httpx.RawMessageList(caps, "models")
	for _, item := range raw {
		var s string
		if json.Unmarshal(item, &s) == nil {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, launchModelJSON{name: t})
			}
			continue
		}
		m := httpx.AnyToRawMap(item)
		if m == nil {
			continue
		}
		if httpx.StringFromRawMap(m, "id") != "" {
			out = append(out, launchModelJSON{object: httpx.CanonicalRawMap(m)})
		}
	}
	return out
}

// ExtractLaunchOfferRepos reads declared and confirmed repositories from capabilities.
func ExtractLaunchOfferRepos(caps map[string]json.RawMessage, confirmed []string, excluded map[string]bool) []launchRepoJSON {
	seen := make(map[string]bool)
	out := make([]launchRepoJSON, 0)
	addRepo := func(name, path string) {
		path = strings.TrimSpace(path)
		name = strings.TrimSpace(name)
		if path == "" && name == "" {
			return
		}
		key := domain.RepoPathKey(path)
		if key == "" {
			key = domain.RepoPathKey(name)
		}
		if excluded[key] || seen[key] {
			return
		}
		seen[key] = true
		if name == "" {
			name = httpx.RepoBaseName(path)
		}
		if path == "" {
			path = name
		}
		out = append(out, launchRepoJSON{Name: name, Path: path})
	}
	if caps != nil {
		raw, _ := httpx.RawMessageList(caps, "repositories")
		for _, item := range raw {
			var s string
			if json.Unmarshal(item, &s) == nil {
				addRepo(httpx.RepoBaseName(s), s)
				continue
			}
			m := httpx.AnyToRawMap(item)
			if m == nil {
				continue
			}
			rPath := httpx.StringFromRawMap(m, "path")
			rName := httpx.StringFromRawMap(m, "name")
			addRepo(rName, rPath)
		}
	}
	for _, p := range confirmed {
		addRepo(httpx.RepoBaseName(p), p)
	}
	return out
}

func (h *Handler) handleUIGetLaunchOffers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	offers, withoutOffer, hasThread, err := h.queryLaunchOffers(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	filterLaunchOffersByContext(offers, contextMode, strings.TrimSpace(r.URL.Query().Get("keep_repo")))
	httpx.WriteJSON(w, http.StatusOK, LaunchOffersResponseJSON{
		Active:               true,
		Offers:               offers,
		Unavailable:          []LaunchUnavailableOfferJSON{},
		MachinesWithoutOffer: withoutOffer,
		HasThread:            hasThread,
	})
}

func (h *Handler) handleUIGetThreadLaunch(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	offers, withoutOffer, hasThread, err := h.queryLaunchOffers(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, LaunchOffersResponseJSON{
		Active:               true,
		Offers:               offers,
		Unavailable:          []LaunchUnavailableOfferJSON{},
		MachinesWithoutOffer: withoutOffer,
		HasThread:            hasThread,
	})
}

func (h *Handler) handleUILaunchInThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Machine    string `json:"machine"`
		Tool       string `json:"tool"`
		Repository string `json:"repository"`
		Folder     string `json:"folder"`
		Role       string `json:"role"`
		Brief      string `json:"brief"`
		Model      string `json:"model"`
		Level      string `json:"level"`
		Reasoning  string `json:"reasoning"`
		Effort     string `json:"effort"`
		Isolation  string `json:"isolation"`
		// ConfirmExhausted approves the launch on an exhausted or quota-paused
		// subscription (409 account_exhausted otherwise, #912).
		ConfirmExhausted bool `json:"confirm_exhausted"`
		// ConfirmRunning approves the launch while a chain of this requester is
		// still alive for the same thread and role (#1007 C).
		ConfirmRunning bool `json:"confirm_running"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.LaunchSession != nil {
		res, err := h.deps.LaunchSession(r.Context(), actor, LaunchSessionInput{
			ThreadID:         threadID,
			Machine:          body.Machine,
			Tool:             body.Tool,
			Repo:             body.Repository,
			CWD:              body.Folder,
			Role:             body.Role,
			Brief:            body.Brief,
			Model:            body.Model,
			Level:            body.Level,
			Reasoning:        httpx.FirstNonEmpty(body.Reasoning, body.Effort),
			Isolation:        body.Isolation,
			ConfirmExhausted: body.ConfirmExhausted,
			ConfirmRunning:   body.ConfirmRunning,
		})
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, launchActionJSON{
			ID:          res.ActionID,
			ActionID:    res.ActionID,
			Type:        res.ActionType,
			State:       domain.ActionState(res.ActionState),
			ThreadID:    threadID,
			RequestedAt: res.RequestedAt.UTC().Format(time.RFC3339Nano),
		})
		return
	}
	httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("orchestration service not configured"))
}

// filterLaunchOffersByContext drops from launch offers the repositories of the other
// context's projects (`repositories` and `repository_details`, which share their items).
// `keepRepo`: a repository the caller already chose (prefilled from a project), kept under any
// filter. A thread's own launch read (/ui/threads/{id}/launch) is never filtered. No-op
// without a filter.
func filterLaunchOffersByContext(offers []LaunchOfferJSON, mode, keepRepo string) {
	if mode == "" || mode == domain.SpaceKeyAll {
		return
	}
	keep := func(repo launchRepoJSON) bool {
		if keepRepo != "" && repo.Name == keepRepo {
			return true
		}
		return domain.SpaceSetVisible(domain.SpaceSet{Keys: repo.Spaces, AllSpaces: repo.AllSpaces}, mode)
	}
	for i := range offers {
		kept := make([]launchRepoJSON, 0, len(offers[i].Repositories))
		for _, repo := range offers[i].Repositories {
			if keep(repo) {
				kept = append(kept, repo)
			}
		}
		offers[i].Repositories = kept
		offers[i].RepositoryDetails = kept
	}
}
