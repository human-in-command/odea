package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIPresetsRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIPresetsRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIPresetsRepository = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) ListUIPresets(context.Context, int64) ([]ports.UIPresetRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, nil
}
func (s *stubToolAccountUIRepo) GetUIPreset(context.Context, int64, int64) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, domain.ErrNotFound
}
func (s *stubToolAccountUIRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (s *stubToolAccountUIRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubMachineActionsUIRepo) ListUIPresets(context.Context, int64) ([]ports.UIPresetRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, nil
}
func (s *stubMachineActionsUIRepo) GetUIPreset(context.Context, int64, int64) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, domain.ErrNotFound
}
func (s *stubMachineActionsUIRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (s *stubMachineActionsUIRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubUIOperationsRepo) ListUIPresets(context.Context, int64) ([]ports.UIPresetRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) CreateUIPreset(context.Context, int64, string, string, domain.PresetPlace, time.Time) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, nil
}
func (s *stubUIOperationsRepo) GetUIPreset(context.Context, int64, int64) (ports.UIPresetRow, error) {
	return ports.UIPresetRow{}, domain.ErrNotFound
}
func (s *stubUIOperationsRepo) UpdateUIPreset(context.Context, int64, int64, string, string, domain.PresetPlace, time.Time) error {
	return nil
}
func (s *stubUIOperationsRepo) DeleteUIPreset(context.Context, int64, int64) (bool, error) {
	return false, nil
}
