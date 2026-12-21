package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIPresetsRepository = (*fakeUIRepo)(nil)
	_ uiports.UIPresetsRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) ListUIPresets(context.Context, int64) ([]uiports.UIPresetRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (uiports.UIPresetRow, error) {
	return uiports.UIPresetRow{}, nil
}
func (f *fakeUIRepo) GetUIPreset(context.Context, int64, int64) (uiports.UIPresetRow, error) {
	return uiports.UIPresetRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (f *fakeUIRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) ListUIPresets(context.Context, int64) ([]uiports.UIPresetRow, error) {
	return nil, nil
}
func (s *stubUIRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (uiports.UIPresetRow, error) {
	return uiports.UIPresetRow{}, nil
}
func (s *stubUIRepo) GetUIPreset(context.Context, int64, int64) (uiports.UIPresetRow, error) {
	return uiports.UIPresetRow{}, domain.ErrNotFound
}
func (s *stubUIRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (s *stubUIRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}
