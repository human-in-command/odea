package orchestration

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func choiceStateMap(in map[string]string) map[string]apiv3.ChoiceState {
	if in == nil {
		return nil
	}
	out := make(map[string]apiv3.ChoiceState, len(in))
	for k, v := range in {
		out[k] = apiv3.ChoiceState(v)
	}
	return out
}

func choiceStateMapIfNonEmpty(in map[string]string) map[string]apiv3.ChoiceState {
	if len(in) == 0 {
		return nil
	}
	return choiceStateMap(in)
}

func (h *Handler) handleConnectorConfig(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	cfg, err := h.deps.Orchestration.GetConnectorConfig(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	insts := make([]apiv3.Installation, 0, len(cfg.Installations))
	for _, inst := range cfg.Installations {
		insts = append(insts, InstallationToJSON(inst))
	}
	tools := choiceStateMap(cfg.Tools)
	roots := choiceStateMap(cfg.Roots)
	toolAccounts := choiceStateMap(cfg.ToolAccounts)
	repositories := choiceStateMap(cfg.Repositories)
	trustedRoots := choiceStateMap(cfg.TrustedRoots)
	globalMCPs := choiceStateMapIfNonEmpty(cfg.GlobalMCPs)
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorConfigResponse{
		Machine:      cfg.Machine,
		Account:      cfg.Account,
		Version:      cfg.Version,
		Tools:        tools,
		Roots:        roots,
		ToolAccounts: toolAccounts,
		Repositories: repositories,
		TrustedRoots: trustedRoots,
		GlobalMCPs:   globalMCPs,
		Choices: apiv3.ConnectorChoices{
			Tools:        tools,
			Roots:        roots,
			ToolAccounts: toolAccounts,
			Repositories: repositories,
			TrustedRoots: trustedRoots,
			GlobalMCPs:   globalMCPs,
		},
		Folders:        cfg.Folders,
		Installations:  insts,
		PublicationKey: h.deps.PublishedPublicKey(),
		ServedVersion:  h.deps.ServedVersionForMachine(actor.MachineName),
		Timezone:       domain.LocationOrUTC(h.deps.Location).String(),
		Confirmed:      true,

		ManagedAccounts: managedAccountsToJSON(cfg.ManagedAccounts),
	})
}

func (h *Handler) handleConnectorFolders(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	folders, err := h.deps.Orchestration.GetConnectorFolders(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorFoldersResponse{
		Machine: actor.MachineName,
		Folders: folders,
	})
}
