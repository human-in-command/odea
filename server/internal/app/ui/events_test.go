package ui

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIEventsRepo struct {
	ownerID      *int64
	teamID       *int64
	targets      []uiports.UIThreadParticipantEventTarget
	teamIDs      []int64
	gotSessionID []int64
}

func (s *stubUIEventsRepo) GetThreadEventTargets(context.Context, int64) (*int64, *int64, error) {
	return s.ownerID, s.teamID, nil
}
func (s *stubUIEventsRepo) ListThreadParticipantEventTargets(context.Context, int64) ([]uiports.UIThreadParticipantEventTarget, error) {
	return s.targets, nil
}
func (s *stubUIEventsRepo) ListSessionAncestorTeamIDs(_ context.Context, sessionIDs []int64) ([]int64, error) {
	s.gotSessionID = sessionIDs
	return s.teamIDs, nil
}

func TestUIEventsService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIEventsRepo{teamIDs: []int64{4, 9}}
	svc := NewService(Stores{Events: repo}, ports.NewFakeClock(now), "test")

	if o, tm, err := svc.GetThreadEventTargets(context.Background(), 0); err != nil || o != nil || tm != nil {
		t.Fatalf("expected nil for threadID<=0, got (%v, %v, %v)", o, tm, err)
	}
	if ids, err := svc.ListSessionAncestorTeamIDs(context.Background(), nil); err != nil || ids != nil {
		t.Fatalf("expected nil for empty sessionIDs, got (%v, %v)", ids, err)
	}
	got, err := svc.ListSessionAncestorTeamIDs(context.Background(), []int64{12})
	if err != nil || !slices.Equal(got, []int64{4, 9}) || !slices.Equal(repo.gotSessionID, []int64{12}) {
		t.Fatalf("got (%v, %v, %v)", got, err, repo.gotSessionID)
	}
}
