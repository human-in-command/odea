package ui

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func (s *Service) ListPresets(ctx context.Context, actor domain.Actor) ([]uiports.UIPresetRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.Presets.ListUIPresets(ctx, userID)
}

func (s *Service) CreatePreset(ctx context.Context, actor domain.Actor, rawTitle, rawContent, rawPlace string) (uiports.UIPresetRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.UIPresetRow{}, err
	}
	title, ref := domain.ValidatePresetTitle(rawTitle)
	if ref != nil {
		return uiports.UIPresetRow{}, ref
	}
	content, ref := domain.ValidatePresetContent(rawContent)
	if ref != nil {
		return uiports.UIPresetRow{}, ref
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
		t, ref := domain.ValidatePresetTitle(*rawTitle)
		if ref != nil {
			return uiports.UIPresetRow{}, ref
		}
		row.Title = t
		changed = true
	}
	if rawContent != nil {
		c, ref := domain.ValidatePresetContent(*rawContent)
		if ref != nil {
			return uiports.UIPresetRow{}, ref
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
