package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIPresetsRepository = (*fakeUIRepo)(nil)
	_ ports.UIPresetsRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) ListUIPresets(context.Context, int64) ([]ports.UIPresetRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, nil
}
func (f *fakeUIRepo) GetUIPreset(context.Context, int64, int64) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (f *fakeUIRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) ListUIPresets(context.Context, int64) ([]ports.UIPresetRow, error) {
	return nil, nil
}
func (s *stubUIRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, nil
}
func (s *stubUIRepo) GetUIPreset(context.Context, int64, int64) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, domain.ErrNotFound
}
func (s *stubUIRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (s *stubUIRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}
