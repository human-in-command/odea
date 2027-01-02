package runtime

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// liveSessionValues reads back what is stored for the sessions a tick accepted.
// presences holds the in-memory presence map loaded (and merged) by the batch;
// it may be nil when the presence store is absent or unreadable.
// A failed read returns nil: the event then has no list, and the screens reread.
func (s *Service) liveSessionValues(ctx context.Context, acks []ConnectorSessionAck, presences map[int64]ports.SessionPresence, now time.Time) []domain.LiveSessionValue {
	ids := make([]int64, 0, len(acks))
	for _, a := range acks {
		if a.Taken {
			ids = append(ids, a.SessionID)
		}
	}
	if len(ids) == 0 {
		return []domain.LiveSessionValue{}
	}
	measures, err := s.stores.ConnectorTelemetry.ListSessionMeasures(ctx, ids)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("read session values for the live event", "sessions", len(ids), "error", err)
		}
		return nil
	}
	out := make([]domain.LiveSessionValue, 0, len(measures))
	for _, m := range measures {
		var inTurn *bool
		if p, ok := presences[m.SessionID]; ok {
			inTurn = p.InTurn
		}
		out = append(out, domain.LiveSessionValueOf(now, m, inTurn))
	}
	return out
}
