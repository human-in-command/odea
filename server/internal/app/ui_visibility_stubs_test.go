package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.UIVisibilityRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIVisibilityRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIVisibilityRepository = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) ListUserTeamIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListTeamThreadRefs(context.Context, []int64) ([]ports.UITeamThreadRef, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListUserTeamAvailabilities(context.Context, []int64, int64) ([]ports.UITeamAvailabilityRef, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListThreadTeamNames(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}
func (s *stubToolAccountUIRepo) ListAgentAvailabilityRefs(context.Context, int64, []int64, time.Time) map[int64]string {
	return map[int64]string{}
}
func (s *stubToolAccountUIRepo) ListAgentAvailabilityRefsByTeams(context.Context, []int64, []int64, time.Time) map[int64]map[int64]string {
	return map[int64]map[int64]string{}
}
func (s *stubToolAccountUIRepo) ResolveTextRefs(context.Context, int64, ports.UITextRefTargets) ([]ports.UITextRefRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListBreadcrumbs(context.Context, ports.UIBreadcrumbQuery) ([]ports.UIBreadcrumbRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) GetSessionThreadReceipt(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubMachineActionsUIRepo) ListUserTeamIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListTeamThreadRefs(context.Context, []int64) ([]ports.UITeamThreadRef, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListUserTeamAvailabilities(context.Context, []int64, int64) ([]ports.UITeamAvailabilityRef, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListThreadTeamNames(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}
func (s *stubMachineActionsUIRepo) ListAgentAvailabilityRefs(context.Context, int64, []int64, time.Time) map[int64]string {
	return map[int64]string{}
}
func (s *stubMachineActionsUIRepo) ListAgentAvailabilityRefsByTeams(context.Context, []int64, []int64, time.Time) map[int64]map[int64]string {
	return map[int64]map[int64]string{}
}
func (s *stubMachineActionsUIRepo) ResolveTextRefs(context.Context, int64, ports.UITextRefTargets) ([]ports.UITextRefRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListBreadcrumbs(context.Context, ports.UIBreadcrumbQuery) ([]ports.UIBreadcrumbRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) GetSessionThreadReceipt(context.Context, int64, int64) (int64, error) {
	return 0, nil
}

func (s *stubUIOperationsRepo) ListUserTeamIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListTeamThreadRefs(context.Context, []int64) ([]ports.UITeamThreadRef, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListUserTeamAvailabilities(context.Context, []int64, int64) ([]ports.UITeamAvailabilityRef, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListThreadTeamNames(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}
func (s *stubUIOperationsRepo) ListAgentAvailabilityRefs(context.Context, int64, []int64, time.Time) map[int64]string {
	return map[int64]string{}
}
func (s *stubUIOperationsRepo) ListAgentAvailabilityRefsByTeams(context.Context, []int64, []int64, time.Time) map[int64]map[int64]string {
	return map[int64]map[int64]string{}
}
func (s *stubUIOperationsRepo) ResolveTextRefs(context.Context, int64, ports.UITextRefTargets) ([]ports.UITextRefRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListBreadcrumbs(context.Context, ports.UIBreadcrumbQuery) ([]ports.UIBreadcrumbRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) GetSessionThreadReceipt(context.Context, int64, int64) (int64, error) {
	return 0, nil
}
