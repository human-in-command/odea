package httpapi

import (
	"context"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIProjectIndexRepository = (*fakeUIRepo)(nil)
	_ uiports.UIProjectIndexRepository = (*stubUIRepo)(nil)
)

func (s *fakeUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *fakeUIRepo) ListSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *stubUIRepo) ListSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	return nil, nil
}
