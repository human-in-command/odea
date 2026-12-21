package httpapi

import (
	"context"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionSupportRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) ListGuestMessageMeta(context.Context, []int64) ([]sessionports.GuestMessageMetaRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListActiveToolOutages(context.Context, []int64) ([]sessionports.ActiveToolOutageRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListSessionSpawnParameters(context.Context, []int64) ([]sessionports.SessionLaunchParamsRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListCandidateOpenSessions(context.Context, int64, int64) ([]sessionports.CandidateOpenSessionRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListCandidateIdleAgents(context.Context, int64, int64) ([]sessionports.CandidateIdleAgentRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) GetSessionOwnerUserID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *f1StubSessionRepo) GetServedWelcome(context.Context, int64) (sessionports.ServedWelcomeRow, error) {
	return sessionports.ServedWelcomeRow{}, nil
}
func (r *f1StubSessionRepo) GetUserDisplayName(context.Context, int64) (string, error) {
	return "", nil
}
