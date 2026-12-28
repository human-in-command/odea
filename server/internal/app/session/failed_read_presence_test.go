package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type failingSessionPresenceStore struct {
	ports.PresenceStore
	getErr      error
	upsertCalls int
	presences   map[int64]ports.SessionPresence
}

func (s *failingSessionPresenceStore) GetPresence(_ context.Context, sessionID int64) (*ports.SessionPresence, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if p, ok := s.presences[sessionID]; ok {
		cp := p
		return &cp, nil
	}
	return nil, nil
}

func (s *failingSessionPresenceStore) UpsertPresence(_ context.Context, pres ports.SessionPresence, _ time.Duration) error {
	s.upsertCalls++
	if s.presences == nil {
		s.presences = make(map[int64]ports.SessionPresence)
	}
	s.presences[pres.SessionID] = pres
	return nil
}

// #2903: recordDeclaredSessionPresence must not overwrite an existing presence when GetPresence fails.
func TestRecordDeclaredSessionPresence_SkipsUpsertOnReadError(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	eph := &failingSessionPresenceStore{
		getErr: errors.New("valkey timeout"),
		presences: map[int64]ports.SessionPresence{
			77: {SessionID: 77, Presence: "busy", ActivityState: "working"},
		},
	}
	svc := &Service{ephemeral: eph}

	svc.recordDeclaredSessionPresence(ctx, DeclareSessionResult{
		Outcome: "attached",
		Session: domain.SessionDetail{Session: domain.Session{ID: 77}},
	}, now)
	if eph.upsertCalls != 0 {
		t.Fatalf("expected 0 UpsertPresence calls on read error, got %d", eph.upsertCalls)
	}
	if eph.presences[77].Presence != "busy" || eph.presences[77].ActivityState != "working" {
		t.Fatalf("existing presence was overwritten: %+v", eph.presences[77])
	}
}

// #2903: applyPatchPresence must not overwrite an existing presence when GetPresence fails.
func TestApplyPatchPresence_SkipsUpsertOnReadError(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	eph := &failingSessionPresenceStore{
		getErr: errors.New("valkey timeout"),
		presences: map[int64]ports.SessionPresence{
			88: {SessionID: 88, Presence: "busy", ActivityState: "working"},
		},
	}
	svc := &Service{ephemeral: eph}

	svc.applyPatchPresence(ctx, 88, PatchSessionInput{HasPresenceNote: true}, "", "focus", now)
	if eph.upsertCalls != 0 {
		t.Fatalf("expected 0 UpsertPresence calls on read error, got %d", eph.upsertCalls)
	}
	if eph.presences[88].Presence != "busy" || eph.presences[88].ActivityState != "working" {
		t.Fatalf("existing presence was overwritten: %+v", eph.presences[88])
	}
}
