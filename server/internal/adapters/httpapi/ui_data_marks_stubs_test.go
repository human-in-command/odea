package httpapi

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.UIDataMarksRepository = (*fakeUIRepo)(nil)
	_ ports.UIDataMarksRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (f *fakeUIRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}

func (s *stubUIRepo) LoadAccountMarks(context.Context, int64, bool) (map[int64]ports.AccountMarks, error) {
	return nil, nil
}
func (s *stubUIRepo) ToolAccountOwnedExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) ApplyToolAccountMarks(context.Context, int64, map[string]string, time.Time, string) error {
	return nil
}
