package httpapi

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.UIVisibilityRepository = (*fakeUIRepo)(nil)
	_ ports.UIVisibilityRepository = (*stubUIRepo)(nil)
)

func (s *fakeUIRepo) ListUserTeamIDs(context.Context, int64) ([]int64, error) { return nil, nil }
func (s *fakeUIRepo) ListTeamThreadRefs(context.Context, []int64) ([]ports.UITeamThreadRef, error) {
	return nil, nil
}
func (s *fakeUIRepo) ListUserTeamAvailabilities(context.Context, []int64, int64) ([]ports.UITeamAvailabilityRef, error) {
	return nil, nil
}
func (s *fakeUIRepo) ListThreadTeamNames(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}
func (s *fakeUIRepo) ListAgentAvailabilityRefs(context.Context, int64, []int64, time.Time) map[int64]string {
	return map[int64]string{}
}
func (s *fakeUIRepo) ListAgentAvailabilityRefsByTeams(context.Context, []int64, []int64, time.Time) map[int64]map[int64]string {
	return map[int64]map[int64]string{}
}
func (s *fakeUIRepo) ResolveTextRefs(context.Context, int64, ports.UITextRefTargets) ([]ports.UITextRefRow, error) {
	return nil, nil
}
func (s *fakeUIRepo) ListBreadcrumbs(context.Context, ports.UIBreadcrumbQuery) ([]ports.UIBreadcrumbRow, error) {
	return nil, nil
}
func (s *fakeUIRepo) GetSessionThreadReceipt(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIRepo) ListUserTeamIDs(context.Context, int64) ([]int64, error) { return nil, nil }
func (s *stubUIRepo) ListTeamThreadRefs(context.Context, []int64) ([]ports.UITeamThreadRef, error) {
	return nil, nil
}
func (s *stubUIRepo) ListUserTeamAvailabilities(context.Context, []int64, int64) ([]ports.UITeamAvailabilityRef, error) {
	return nil, nil
}
func (s *stubUIRepo) ListThreadTeamNames(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}
func (s *stubUIRepo) ListAgentAvailabilityRefs(context.Context, int64, []int64, time.Time) map[int64]string {
	return map[int64]string{}
}
func (s *stubUIRepo) ListAgentAvailabilityRefsByTeams(context.Context, []int64, []int64, time.Time) map[int64]map[int64]string {
	return map[int64]map[int64]string{}
}
func (s *stubUIRepo) ResolveTextRefs(context.Context, int64, ports.UITextRefTargets) ([]ports.UITextRefRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListBreadcrumbs(context.Context, ports.UIBreadcrumbQuery) ([]ports.UIBreadcrumbRow, error) {
	return nil, nil
}
func (s *stubUIRepo) GetSessionThreadReceipt(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
