package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.UIDataMarksRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIOperationsRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIThreadSettingsRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUILaunchRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIEraseRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIInvitationsRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIOrgAdminRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIOrgMembersRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIAvailabilitiesReadRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIAvailabilitiesWriteRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIQuestionsRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIThreadAdminRepo)(nil)
)

func (s *stubToolAccountUIRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubToolAccountUIRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubMachineActionsUIRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubMachineActionsUIRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIOperationsRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIOperationsRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIThreadSettingsRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIThreadSettingsRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIThreadSettingsRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUILaunchRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUILaunchRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUILaunchRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIEraseRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIEraseRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIEraseRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIInvitationsRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIInvitationsRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIInvitationsRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIOrgAdminRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIOrgAdminRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIOrgAdminRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIOrgMembersRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIOrgMembersRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIOrgMembersRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIAvailabilitiesReadRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIAvailabilitiesReadRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIAvailabilitiesReadRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIAvailabilitiesWriteRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIAvailabilitiesWriteRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIAvailabilitiesWriteRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIQuestionsRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIQuestionsRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIQuestionsRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIThreadAdminRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIThreadAdminRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIThreadAdminRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}
