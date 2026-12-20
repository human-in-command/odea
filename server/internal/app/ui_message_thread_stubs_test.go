package app

import (
	"context"

	"odea/server/internal/ports"
)

var (
	_ ports.UIMessageThreadRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIOperationsRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIThreadSettingsRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUILaunchRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIEraseRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIInvitationsRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIOrgAdminRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIOrgMembersRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIAvailabilitiesReadRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIAvailabilitiesWriteRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIQuestionsRepo)(nil)
	_ ports.UIMessageThreadRepository = (*stubUIThreadAdminRepo)(nil)
)

func (s *stubToolAccountUIRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubToolAccountUIRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubMachineActionsUIRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubMachineActionsUIRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIOperationsRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIOperationsRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIThreadSettingsRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIThreadSettingsRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUILaunchRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUILaunchRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIEraseRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIEraseRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIInvitationsRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIInvitationsRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIOrgAdminRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIOrgAdminRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIOrgMembersRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIOrgMembersRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIAvailabilitiesReadRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIAvailabilitiesReadRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIAvailabilitiesWriteRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIAvailabilitiesWriteRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIQuestionsRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIQuestionsRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIThreadAdminRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIThreadAdminRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
