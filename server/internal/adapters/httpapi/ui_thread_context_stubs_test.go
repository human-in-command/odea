package httpapi

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIThreadContextRepository = (*fakeUIRepo)(nil)
	_ uiports.UIThreadContextRepository = (*stubUIRepo)(nil)
)

func (s *fakeUIRepo) ListThreadSessionProjectRows(context.Context, []int64) ([]uiports.ThreadSessionProjectRow, error) {
	return nil, nil
}
func (s *fakeUIRepo) ListThreadsAwaitingUser(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *fakeUIRepo) ListThreadsWithUserWakeup(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *fakeUIRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (s *fakeUIRepo) ListOverviewSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubUIRepo) ListThreadSessionProjectRows(context.Context, []int64) ([]uiports.ThreadSessionProjectRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListThreadsAwaitingUser(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIRepo) ListThreadsWithUserWakeup(context.Context, []int64, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) ListOverviewSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	return nil, nil
}
