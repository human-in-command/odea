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

// loadPresencesForBatch loads existing presence rows once for a connector batch.
// When the read fails, ok is false so callers skip writing merged presences
// rather than overwriting live rows with empty defaults (#2903).
func (s *Service) loadPresencesForBatch(ctx context.Context, sessionIDs []int64) (map[int64]ports.SessionPresence, bool) {
	if s.ephemeral == nil || len(sessionIDs) == 0 {
		return nil, false
	}
	existing, err := s.ephemeral.GetPresences(ctx, sessionIDs)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("orchestration: presence read failed, skipping merge",
				slog.Int("sessions", len(sessionIDs)),
				slog.String("error", err.Error()),
			)
		}
		return nil, false
	}
	if existing == nil {
		existing = make(map[int64]ports.SessionPresence, len(sessionIDs))
	}
	return existing, true
}

func (s *Service) upsertMergedPresences(ctx context.Context, presences []ports.SessionPresence) {
	if s.ephemeral == nil || len(presences) == 0 {
		return
	}
	ids := sessionIDsOf(presences, func(p ports.SessionPresence) int64 { return p.SessionID })
	if !hasDuplicateIDs(ids) {
		_ = s.ephemeral.UpsertPresencesBatch(ctx, presences, sessionPresenceTTL)
		return
	}
	for _, p := range presences {
		_ = s.ephemeral.UpsertPresence(ctx, p, sessionPresenceTTL)
	}
}

// markSessionPresenceBusy records a busy observation on the presence,
// monotonically: an out-of-order older report never moves LastBusyAt back.
func markSessionPresenceBusy(p *ports.SessionPresence, now time.Time) {
	if p.LastBusyAt == nil || now.After(*p.LastBusyAt) {
		t := now.UTC()
		p.LastBusyAt = &t
	}
}
