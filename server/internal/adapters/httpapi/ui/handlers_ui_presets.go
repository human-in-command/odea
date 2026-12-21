package ui

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiports "odea/server/internal/ports/ui"
)

func presetToJSON(row uiports.UIPresetRow) Preset {
	return Preset{
		ID:        row.ID,
		Title:     row.Title,
		Content:   row.Content,
		Place:     row.Place,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (h *Handler) handleAdminListPresets(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]Preset, 0)
	if h.deps.UI != nil {
		rows, err := h.deps.UI.ListPresets(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		for _, row := range rows {
			items = append(items, presetToJSON(row))
		}
	}
	httpx.WriteJSON(w, http.StatusOK, PresetsListResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}

func (h *Handler) handleAdminCreatePreset(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Place   string `json:"place"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database not configured"))
		return
	}
	row, err := h.deps.UI.CreatePreset(r.Context(), actor, body.Title, body.Content, body.Place)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, presetToJSON(row))
}

func (h *Handler) handleAdminPatchPreset(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	presetID, err := httpx.ParsePositiveID(r.PathValue("preset_id"), "preset_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
		Place   *string `json:"place"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database not configured"))
		return
	}
	row, err := h.deps.UI.PatchPreset(r.Context(), actor, presetID, body.Title, body.Content, body.Place)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, presetToJSON(row))
}

func (h *Handler) handleAdminDeletePreset(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	presetID, err := httpx.ParsePositiveID(r.PathValue("preset_id"), "preset_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database not configured"))
		return
	}
	if err := h.deps.UI.DeletePreset(r.Context(), actor, presetID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, PresetDeleteResponse{
		Deleted: presetID,
		Removed: presetID,
		Ok:      true,
	})
}
