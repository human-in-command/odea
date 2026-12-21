package httpapi

import (
	"context"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionPulseRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) ListPulseAgents(context.Context, bool, int64) ([]sessionports.PulseAgentRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListPulseAgentThreadPairs(context.Context, []int64, bool, int64) ([]sessionports.PulseAgentThreadPair, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListPulseEndedSessionPairs(context.Context, []int64, bool, int64) ([]sessionports.PulseAgentSessionPair, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListPulseOpenSessions(context.Context, []int64, bool, int64) ([]sessionports.PulseOpenSessionRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListPulseSessionAncestors(context.Context, []int64, bool, int64) ([]sessionports.PulseSessionAncestorRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListPulseLaunchThreads(context.Context, []int64) ([]sessionports.PulseLaunchThreadRow, error) {
	return nil, nil
}
