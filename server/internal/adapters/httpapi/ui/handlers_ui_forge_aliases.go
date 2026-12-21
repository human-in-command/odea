package ui

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
)

// ForgeAliasItem is one forge alias row. Fields follow the sorted JSON names,
// the order the former map encoder used.
type ForgeAliasItem struct {
	AliasHost     string `json:"alias_host"`
	CanonicalHost string `json:"canonical_host"`
	CreatedAt     string `json:"created_at"`
	CreatedBy     string `json:"created_by"`
	ID            int64  `json:"id"`
}

// ForgeAliasesResponse is the forge aliases list response.
type ForgeAliasesResponse struct {
	Items []ForgeAliasItem `json:"items"`
}

// ForgeAliasDeleteResponse is the forge alias deletion response. Fields
// follow the sorted JSON names, the order the former map encoder used.
type ForgeAliasDeleteResponse struct {
	ID      int64 `json:"id"`
	OK      bool  `json:"ok"`
	Removed int64 `json:"removed"`
}

func (h *Handler) handleUIForgeAliases(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	rows, err := h.deps.UI.ListUIForgeAliases(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]ForgeAliasItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, ForgeAliasItem{
			ID:            row.ID,
			AliasHost:     row.AliasHost,
			CanonicalHost: row.CanonicalHost,
			CreatedAt:     row.CreatedAt.UTC().Format(time.RFC3339Nano),
			CreatedBy:     row.CreatedBy,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, ForgeAliasesResponse{
		Items: items,
	})
}

func (h *Handler) handleUICreateForgeAlias(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	var body struct {
		AliasHost     string `json:"alias_host"`
		CanonicalHost string `json:"canonical_host"`
		Alias         string `json:"alias"`
		Canonical     string `json:"canonical"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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
	row, err := h.deps.UI.UpsertUIForgeAlias(r.Context(), actor, aliasHost, canonHost)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, ForgeAliasItem{
		ID:            row.ID,
		AliasHost:     row.AliasHost,
		CanonicalHost: row.CanonicalHost,
		CreatedAt:     row.CreatedAt.UTC().Format(time.RFC3339Nano),
		CreatedBy:     row.CreatedBy,
	})
}

func (h *Handler) handleUIDeleteForgeAlias(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	aliasID, err := httpx.ParsePositiveID(r.PathValue("alias_id"), "alias_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.UI.DeleteUIForgeAlias(r.Context(), actor, aliasID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ForgeAliasDeleteResponse{
		OK:      true,
		ID:      aliasID,
		Removed: aliasID,
	})
}
