package httpapi

import (
	"context"
	"time"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionUIListRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) ListUISessions(context.Context, int64) ([]sessionports.UISessionListRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListAgentThreadParticipations(context.Context, []int64) ([]sessionports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUISessionActions(context.Context, []int64, []int64) ([]sessionports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListSessionTakeoverSources(context.Context, []int64) ([]sessionports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUIInstallations(context.Context, []int64) ([]sessionports.UIInstallationRow, error) {
	return nil, nil
}
