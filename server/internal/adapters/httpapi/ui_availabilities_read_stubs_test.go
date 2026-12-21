package httpapi

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIAvailabilitiesReadRepository = (*fakeUIRepo)(nil)
	_ uiports.UIAvailabilitiesReadRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) GetAvailabilityByID(context.Context, int64, int64) (uiports.UIAvailabilityRow, error) {
	return uiports.UIAvailabilityRow{}, nil
}

func (s *stubUIRepo) ListAvailabilitiesByUser(context.Context, int64) ([]uiports.UIAvailabilityRow, error) {
	return []uiports.UIAvailabilityRow{}, nil
}

func (s *stubUIRepo) GetAvailabilityActivityScope(context.Context, int64, int64) (uiports.UIAvailabilityScopeRow, error) {
	return uiports.UIAvailabilityScopeRow{}, nil
}

func (s *stubUIRepo) ListTeamAnnouncementTakes(context.Context, int64) ([]uiports.UIAnnouncementTakeRow, error) {
	return []uiports.UIAnnouncementTakeRow{}, nil
}

func (s *stubUIRepo) ListTeamAnnouncements(context.Context, int64) ([]uiports.UIAnnouncementRow, error) {
	return []uiports.UIAnnouncementRow{}, nil
}

func (s *stubUIRepo) GetTeamMembershipForAgents(context.Context, int64, int64) (uiports.UITeamMembershipView, error) {
	return uiports.UITeamMembershipView{}, nil
}

func (s *stubUIRepo) ListActiveTeamAgents(context.Context, int64, time.Time) ([]uiports.UITeamAgentRow, error) {
	return []uiports.UITeamAgentRow{}, nil
}
