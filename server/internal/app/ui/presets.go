package ui

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func isValidPresetTitle(title string) bool {
	return title != "" && len(title) <= 100 && !strings.ContainsAny(title, "\r\n")
}

// ListPresets lists prompt presets owned by the authenticated UI operator.
func (s *Service) ListPresets(ctx context.Context, actor domain.Actor) ([]uiports.UIPresetRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.Presets.ListUIPresets(ctx, userID)
}

// CreatePreset validates and persists a new prompt preset for the authenticated UI operator.
func (s *Service) CreatePreset(ctx context.Context, actor domain.Actor, rawTitle, rawContent, rawPlace string) (uiports.UIPresetRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.UIPresetRow{}, err
	}
	title := strings.TrimSpace(rawTitle)
	if !isValidPresetTitle(title) {
		return uiports.UIPresetRow{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Preset title must be a single line between 1 and 100 characters.",
			"Provide a valid preset title.",
			apiv3.FieldProblem{Name: "title", Problem: "must be 1..100 single-line characters"},
		)
	}
	content := strings.TrimSpace(rawContent)
	if content == "" {
		return uiports.UIPresetRow{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Preset content cannot be empty.",
			"Provide non-empty preset content.",
			apiv3.FieldProblem{Name: "content", Problem: "required"},
		)
	}
	place := domain.PresetPlace(strings.TrimSpace(strings.ToLower(rawPlace)))
	if place == "" {
		place = domain.PresetPlaceThread
	}
	if !place.Valid() {
		return uiports.UIPresetRow{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Preset place must be 'thread', 'for_you', or 'both'.",
			"Specify a valid place.",
			apiv3.FieldProblem{Name: "place", Problem: "must be thread, for_you, or both"},
		)
	}
	now := s.clock.Now().UTC()
	return s.stores.Presets.CreateUIPreset(ctx, userID, title, content, place, now)
}

// PatchPreset loads, validates, and updates an operator's prompt preset.
func (s *Service) PatchPreset(ctx context.Context, actor domain.Actor, presetID int64, rawTitle, rawContent, rawPlace *string) (uiports.UIPresetRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.UIPresetRow{}, err
	}
	row, err := s.stores.Presets.GetUIPreset(ctx, presetID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIPresetRow{}, domain.NotFound(apiv3.CodeNotFound, "Preset not found.", "Verify the preset ID.")
		}
		return uiports.UIPresetRow{}, err
	}

	changed := false
	if rawTitle != nil {
		t := strings.TrimSpace(*rawTitle)
		if !isValidPresetTitle(t) {
			return uiports.UIPresetRow{}, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid preset title.", "Title must be 1..100 single-line characters.")
		}
		row.Title = t
		changed = true
	}
	if rawContent != nil {
		c := strings.TrimSpace(*rawContent)
		if c == "" {
			return uiports.UIPresetRow{}, domain.InvalidInput(apiv3.CodeInvalidField, "Preset content cannot be empty.", "Provide non-empty content.")
		}
		row.Content = c
		changed = true
	}
	if rawPlace != nil {
		p := domain.PresetPlace(strings.TrimSpace(strings.ToLower(*rawPlace)))
		if !p.Valid() {
			return uiports.UIPresetRow{}, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid preset place.", "Use 'thread', 'for_you', or 'both'.")
		}
		row.Place = p
		changed = true
	}
	if changed {
		row.UpdatedAt = s.clock.Now().UTC()
		if err := s.stores.Presets.UpdateUIPreset(ctx, presetID, userID, row.Title, row.Content, row.Place, row.UpdatedAt); err != nil {
			return uiports.UIPresetRow{}, err
		}
	}
	return row, nil
}

// DeletePreset deletes an operator's prompt preset.
func (s *Service) DeletePreset(ctx context.Context, actor domain.Actor, presetID int64) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	deleted, err := s.stores.Presets.DeleteUIPreset(ctx, presetID, userID)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.NotFound(apiv3.CodeNotFound, "Preset not found.", "Verify the preset ID.")
	}
	return nil
}
