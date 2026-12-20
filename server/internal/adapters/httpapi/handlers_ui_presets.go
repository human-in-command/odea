package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func presetToJSON(row ports.UIPresetRow) uiPreset {
	return uiPreset{
		ID:        row.ID,
		Title:     row.Title,
		Content:   row.Content,
		Place:     domain.PresetPlace(row.Place),
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (rt *Router) handleAdminListPresets(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]uiPreset, 0)
	if rt.deps.UI != nil {
		rows, err := rt.deps.UI.ListPresets(r.Context(), actor)
		if err != nil {
			WriteError(w, r, rt.deps.Logger, err)
			return
		}
		for _, row := range rows {
			items = append(items, presetToJSON(row))
		}
	}
	WriteJSON(w, http.StatusOK, uiPresetsListResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}

func (rt *Router) handleAdminCreatePreset(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Place   string `json:"place"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		WriteError(w, r, rt.deps.Logger, fmt.Errorf("database not configured"))
		return
	}
	row, err := rt.deps.UI.CreatePreset(r.Context(), actor, body.Title, body.Content, body.Place)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusCreated, presetToJSON(row))
}

func (rt *Router) handleAdminPatchPreset(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	presetID, err := parsePositiveID(r.PathValue("preset_id"), "preset_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
		Place   *string `json:"place"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		WriteError(w, r, rt.deps.Logger, fmt.Errorf("database not configured"))
		return
	}
	row, err := rt.deps.UI.PatchPreset(r.Context(), actor, presetID, body.Title, body.Content, body.Place)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, presetToJSON(row))
}

func (rt *Router) handleAdminDeletePreset(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	presetID, err := parsePositiveID(r.PathValue("preset_id"), "preset_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		WriteError(w, r, rt.deps.Logger, fmt.Errorf("database not configured"))
		return
	}
	if err := rt.deps.UI.DeletePreset(r.Context(), actor, presetID); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, uiPresetDeleteResponse{
		Deleted: presetID,
		Removed: presetID,
		Ok:      true,
	})
}
