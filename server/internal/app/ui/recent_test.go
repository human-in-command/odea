package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIRecentRepo struct {
	silentRows  []uiports.UISilentCandidateRow
	lastID      int64
	recentMsgs  []uiports.UIRecentMessageRow
	deliveries  []uiports.UIRecentDeliveryRow
	openSessIDs []int64
	activity    map[int64]time.Time
	lastHuman   map[int64]time.Time
}

func (s *stubUIRecentRepo) ListSilentSessionCandidates(context.Context, int64) ([]uiports.UISilentCandidateRow, error) {
	return s.silentRows, nil
}
func (s *stubUIRecentRepo) GetLastVisibleMessageID(context.Context, int64) (int64, error) {
	return s.lastID, nil
}
func (s *stubUIRecentRepo) ListRecentMessages(context.Context, int64, *time.Time, *int64) ([]uiports.UIRecentMessageRow, error) {
	return s.recentMsgs, nil
}
func (s *stubUIRecentRepo) ListRecentDeliveries(context.Context, int64, time.Time) ([]uiports.UIRecentDeliveryRow, error) {
	return s.deliveries, nil
}
func (s *stubUIRecentRepo) ListOpenNonHumanSessionIDs(context.Context, int64) ([]int64, error) {
	return s.openSessIDs, nil
}
func (s *stubUIRecentRepo) ListPersistedUserActivity(context.Context, []int64) (map[int64]time.Time, error) {
	return s.activity, nil
}
func (s *stubUIRecentRepo) ListLastHumanMessages(context.Context, int64, []int64, int64) (map[int64]time.Time, error) {
	return s.lastHuman, nil
}

func TestUIRecentService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	joined := now.Add(-45 * time.Minute)
	human := now.Add(-15 * time.Minute)
	repo := &stubUIRecentRepo{
		silentRows: []uiports.UISilentCandidateRow{
			{ThreadID: 1, SessionID: 10, Code: "wait1", StartedAt: now.Add(-90 * time.Minute), WaitingHuman: true},
			{ThreadID: 1, SessionID: 11, Code: "fresh", StartedAt: now.Add(-90 * time.Minute), LastHumanAt: &human},
			{ThreadID: 2, SessionID: 12, Code: "quiet", StartedAt: now.Add(-90 * time.Minute), JoinedAt: &joined},
		},
		lastID:      42,
		recentMsgs:  []uiports.UIRecentMessageRow{{ID: 42, Kind: domain.MessageKindMessage}},
		deliveries:  []uiports.UIRecentDeliveryRow{{SessionCode: "quiet", ThreadID: 2, Upto: 42, At: now}},
		openSessIDs: []int64{11, 12},
		activity:    map[int64]time.Time{7: joined},
		lastHuman:   map[int64]time.Time{7: human},
	}
	svc := NewService(Stores{Recent: repo, PresenceActivity: repo}, ports.NewFakeClock(now), "test")

	cands, err := svc.ListSilentCandidates(context.Background(), 7, now, 30)
	if err != nil || len(cands) != 1 || cands[0].SessionID != 12 || cands[0].SilentMin != 45 {
		t.Fatalf("ListSilentCandidates = (%+v, %v)", cands, err)
	}
	if got, err := svc.GetLastVisibleMessageID(context.Background(), 7); err != nil || got != 42 {
		t.Fatalf("GetLastVisibleMessageID = (%d, %v)", got, err)
	}
	after := int64(40)
	if msgs, err := svc.ListRecentMessages(context.Background(), 7, nil, &after); err != nil || len(msgs) != 1 {
		t.Fatalf("ListRecentMessages = (%+v, %v)", msgs, err)
	}
	if dels, err := svc.ListRecentDeliveries(context.Background(), 7, joined); err != nil || len(dels) != 1 {
		t.Fatalf("ListRecentDeliveries = (%+v, %v)", dels, err)
	}
	if sids, err := svc.ListOpenNonHumanSessionIDs(context.Background(), 7); err != nil || len(sids) != 2 {
		t.Fatalf("ListOpenNonHumanSessionIDs = (%v, %v)", sids, err)
	}
	if act, err := svc.ListPersistedUserActivity(context.Background(), []int64{7}); err != nil || !act[7].Equal(joined) {
		t.Fatalf("ListPersistedUserActivity = (%v, %v)", act, err)
	}
	if lm, err := svc.ListLastHumanMessages(context.Background(), 7, []int64{7}, 2); err != nil || !lm[7].Equal(human) {
		t.Fatalf("ListLastHumanMessages = (%v, %v)", lm, err)
	}
}
