package httpapi

import (
	"net/http"
	"strings"
	"time"
)

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiForgeAliasItem struct {
	AliasHost     string `json:"alias_host"`
	CanonicalHost string `json:"canonical_host"`
	CreatedAt     string `json:"created_at"`
	CreatedBy     string `json:"created_by"`
	ID            int64  `json:"id"`
}

type uiForgeAliasesResponse struct {
	Items []uiForgeAliasItem `json:"items"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiForgeAliasDeleteResponse struct {
	ID      int64 `json:"id"`
	OK      bool  `json:"ok"`
	Removed int64 `json:"removed"`
}

func (rt *Router) handleUIForgeAliases(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	rows, err := rt.deps.UI.ListUIForgeAliases(r.Context(), actor)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]uiForgeAliasItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, uiForgeAliasItem{
			ID:            row.ID,
			AliasHost:     row.AliasHost,
			CanonicalHost: row.CanonicalHost,
			CreatedAt:     row.CreatedAt.UTC().Format(time.RFC3339Nano),
			CreatedBy:     row.CreatedBy,
		})
	}
	WriteJSON(w, http.StatusOK, uiForgeAliasesResponse{
		Items: items,
	})
}

func (rt *Router) handleUICreateForgeAlias(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	var body struct {
		AliasHost     string `json:"alias_host"`
		CanonicalHost string `json:"canonical_host"`
		Alias         string `json:"alias"`
		Canonical     string `json:"canonical"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	aliasHost := body.AliasHost
	if strings.TrimSpace(aliasHost) == "" {
		aliasHost = body.Alias
	}
	canonHost := body.CanonicalHost
	if strings.TrimSpace(canonHost) == "" {
		canonHost = body.Canonical
	}
	row, err := rt.deps.UI.UpsertUIForgeAlias(r.Context(), actor, aliasHost, canonHost)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusCreated, uiForgeAliasItem{
		ID:            row.ID,
		AliasHost:     row.AliasHost,
		CanonicalHost: row.CanonicalHost,
		CreatedAt:     row.CreatedAt.UTC().Format(time.RFC3339Nano),
		CreatedBy:     row.CreatedBy,
	})
}

func (rt *Router) handleUIDeleteForgeAlias(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	aliasID, err := parsePositiveID(r.PathValue("alias_id"), "alias_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.deps.UI.DeleteUIForgeAlias(r.Context(), actor, aliasID); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, uiForgeAliasDeleteResponse{
		OK:      true,
		ID:      aliasID,
		Removed: aliasID,
	})
}
