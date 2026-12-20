package app

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIProjectIndexRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIProjectIndexRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIProjectIndexRepository = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *stubToolAccountUIRepo) ListSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubMachineActionsUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *stubMachineActionsUIRepo) ListSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}

func (s *stubUIOperationsRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return domain.NewProjectIndex(nil, nil, nil, nil)
}
func (s *stubUIOperationsRepo) ListSessionProjectRows(context.Context, []int64) ([]ports.SessionProjectRow, error) {
	return nil, nil
}
