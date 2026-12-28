package orchestration

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/ports"
)

type failingMergePresenceStore struct {
	ports.PresenceStore
	ports.KVStore
	getErr      error
	upsertCalls int
	presences   map[int64]ports.SessionPresence
}

func (s *failingMergePresenceStore) GetPresence(_ context.Context, sessionID int64) (*ports.SessionPresence, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if p, ok := s.presences[sessionID]; ok {
		cp := p
		return &cp, nil
	}
	return nil, nil
}

func (s *failingMergePresenceStore) UpsertPresence(_ context.Context, pres ports.SessionPresence, _ time.Duration) error {
	s.upsertCalls++
	if s.presences == nil {
		s.presences = make(map[int64]ports.SessionPresence)
	}
	s.presences[pres.SessionID] = pres
	return nil
}

// #2903: mergeSessionPresence must not overwrite an existing presence with an empty one when GetPresence fails.
func TestMergeSessionPresence_SkipsUpsertOnReadError(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	eph := &failingMergePresenceStore{
		getErr: errors.New("valkey timeout"),
		presences: map[int64]ports.SessionPresence{
			42: {SessionID: 42, Presence: "busy", ActivityState: "working"},
		},
	}
	svc := &Service{ephemeral: eph}

	svc.mergeSessionPresence(ctx, 42, now, func(p *ports.SessionPresence) {
		p.ActivityState = "idle"
	})
	if eph.upsertCalls != 0 {
		t.Fatalf("expected 0 UpsertPresence calls on read error, got %d", eph.upsertCalls)
	}
	if eph.presences[42].Presence != "busy" || eph.presences[42].ActivityState != "working" {
		t.Fatalf("existing presence was overwritten: %+v", eph.presences[42])
	}

	eph.getErr = nil
	svc.mergeSessionPresence(ctx, 42, now, func(p *ports.SessionPresence) {
		p.ActivityState = "idle"
	})
	if eph.upsertCalls != 1 {
		t.Fatalf("expected 1 UpsertPresence call once read succeeds, got %d", eph.upsertCalls)
	}
	if eph.presences[42].Presence != "busy" || eph.presences[42].ActivityState != "idle" {
		t.Fatalf("expected merged presence to keep existing fields, got %+v", eph.presences[42])
	}
}
