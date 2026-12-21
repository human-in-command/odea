package messaging

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// SetEphemeralStore attaches the volatile presence store used to enrich session liveness.
func (s *Service) SetEphemeralStore(e ports.EphemeralStore) {
	s.ephemeral = e
}

// sessionLiveness loads durable session liveness from Postgres and overlays volatile
// WaitingUntil / LastPulseAt from EphemeralStore so Cluster (Valkey) never reads stale SQL.
func (s *Service) sessionLiveness(ctx context.Context, sessionID int64) (domain.SessionLiveness, error) {
	live, err := s.stores.Receipts.GetSessionLiveness(ctx, sessionID)
	if err != nil || s.ephemeral == nil {
		return live, err
	}
	pres, pErr := s.ephemeral.GetPresence(ctx, sessionID)
	if pErr == nil && pres != nil {
		live.WaitingUntil = pres.WaitingUntil
		live.LastPulseAt = pres.LastPulseAt
	}
	return live, nil
}
