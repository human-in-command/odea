package httpapi

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIMessageThreadRepository = (*fakeUIRepo)(nil)
	_ uiports.UIMessageThreadRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIRepo) ResolveVisibleMessageThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
func (s *stubUIRepo) ResolveVisibleDeckThread(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
