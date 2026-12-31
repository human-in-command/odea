package runtime

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/ports"
)

const sessionPresenceTTL = 15 * time.Minute

func (s *Service) mergeSessionPresence(ctx context.Context, sessionID int64, now time.Time, mutate func(*ports.SessionPresence)) {
	if s.ephemeral == nil || sessionID <= 0 {
		return
	}
	var p ports.SessionPresence
	existing, err := s.ephemeral.GetPresence(ctx, sessionID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("orchestration: presence read failed, skipping merge",
				slog.Int64("session_id", sessionID),
				slog.String("error", err.Error()),
			)
		}
		return
	}
	if existing != nil {
		p = *existing
	}
	p.SessionID = sessionID
	p.LastSeenAt = now
	mutate(&p)
	_ = s.ephemeral.UpsertPresence(ctx, p, sessionPresenceTTL)
}

// markSessionPresenceBusy records a busy observation on the presence,
// monotonically: an out-of-order older report never moves LastBusyAt back.
func markSessionPresenceBusy(p *ports.SessionPresence, now time.Time) {
	if p.LastBusyAt == nil || now.After(*p.LastBusyAt) {
		t := now.UTC()
		p.LastBusyAt = &t
	}
}
