package httpapi

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIProjectIndexRepository = (*fakeUIRepo)(nil)
	_ ports.UIProjectIndexRepository = (*stubUIRepo)(nil)
)

func (s *fakeUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *fakeUIRepo) ListSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *stubUIRepo) ListSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}
