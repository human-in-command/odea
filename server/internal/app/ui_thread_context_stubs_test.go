package app

import (
	"context"

	"odea/server/internal/ports"
)

var (
	_ ports.UIThreadContextRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIThreadContextRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIThreadContextRepository = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) ListThreadSessionProjectRows(context.Context, []int64) ([]ports.ThreadSessionProjectRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListThreadsAwaitingUser(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListThreadsWithUserWakeup(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (s *stubToolAccountUIRepo) ListOverviewSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubMachineActionsUIRepo) ListThreadSessionProjectRows(context.Context, []int64) ([]ports.ThreadSessionProjectRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListThreadsAwaitingUser(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListThreadsWithUserWakeup(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (s *stubMachineActionsUIRepo) ListOverviewSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubUIOperationsRepo) ListThreadSessionProjectRows(context.Context, []int64) ([]ports.ThreadSessionProjectRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListThreadsAwaitingUser(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListThreadsWithUserWakeup(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (s *stubUIOperationsRepo) ListOverviewSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}
