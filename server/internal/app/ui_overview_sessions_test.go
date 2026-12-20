package app

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubUIOverviewSessionsRepo struct {
	ports.UIRepository
	firstMsgAt   *time.Time
	buckets      []ports.UIOverviewSeriesBucket
	colorSlots   []ports.UIRepoColorSlot
	sessions     []ports.UIOverviewSessionRow
	ancestors    []ports.UIOverviewSessionAncestor
	sessCounts   []ports.UIOverviewSessionThreadCountRow
	humans       []ports.UIOverviewHumanRow
	humanCounts  []ports.UIOverviewAgentThreadCountRow
	guests       []ports.UIOverviewGuestRow
	humanParts   []ports.UIHumanThreadParticipation
	guestVolumes []ports.UIOverviewAgentThreadCountRow
}

func (s *stubUIOverviewSessionsRepo) GetOverviewFirstMessageAt(context.Context, int64) (*time.Time, error) {
	return s.firstMsgAt, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewWindowSeriesBuckets(context.Context, int64, time.Time, int, int) ([]ports.UIOverviewSeriesBucket, error) {
	return s.buckets, nil
}
func (s *stubUIOverviewSessionsRepo) ListRepoColorSlots(context.Context, int64) ([]ports.UIRepoColorSlot, error) {
	return s.colorSlots, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewSessions(context.Context, int64, time.Time, time.Time, time.Time, bool) ([]ports.UIOverviewSessionRow, error) {
	return s.sessions, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewSessionAncestors(context.Context, []int64) ([]ports.UIOverviewSessionAncestor, error) {
	return s.ancestors, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewSessionThreadCounts(context.Context, int64, []int64, time.Time, time.Time, bool) ([]ports.UIOverviewSessionThreadCountRow, error) {
	return s.sessCounts, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewHumans(context.Context, int64) ([]ports.UIOverviewHumanRow, error) {
	return s.humans, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewHumanThreadCounts(context.Context, []int64, time.Time, time.Time) ([]ports.UIOverviewAgentThreadCountRow, error) {
	return s.humanCounts, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewActiveGuests(context.Context, int64) ([]ports.UIOverviewGuestRow, error) {
	return s.guests, nil
}
func (s *stubUIOverviewSessionsRepo) ListHumanThreadParticipations(context.Context, []int64) ([]ports.UIHumanThreadParticipation, error) {
	return s.humanParts, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewGuestVolumes(context.Context, []int64, []int64, time.Time, time.Time) ([]ports.UIOverviewAgentThreadCountRow, error) {
	return s.guestVolumes, nil
}

func TestUIOverviewSessionsService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	first := now.Add(-24 * time.Hour)
	repo := &stubUIOverviewSessionsRepo{
		firstMsgAt:   &first,
		buckets:      []ports.UIOverviewSeriesBucket{{Bucket: 1, Count: 4}},
		colorSlots:   []ports.UIRepoColorSlot{{Repo: "odea", Slot: 2}},
		sessions:     []ports.UIOverviewSessionRow{{ID: 10, Code: "abc12", WakeMode: domain.WakeModePush}},
		ancestors:    []ports.UIOverviewSessionAncestor{{ID: 10, Code: "abc12"}},
		sessCounts:   []ports.UIOverviewSessionThreadCountRow{{SessionID: 10, ThreadID: 20, Count: 3, Recent: 1}},
		humans:       []ports.UIOverviewHumanRow{{AgentID: 30, Handle: "op@agora"}},
		humanCounts:  []ports.UIOverviewAgentThreadCountRow{{AgentID: 30, ThreadID: 20, Count: 2, Recent: 1}},
		guests:       []ports.UIOverviewGuestRow{{AgentID: 40, ThreadID: 20, DisplayName: "Guest"}},
		humanParts:   []ports.UIHumanThreadParticipation{{AgentID: 30, ThreadID: 20}},
		guestVolumes: []ports.UIOverviewAgentThreadCountRow{{AgentID: 40, ThreadID: 20, Count: 5, Recent: 2}},
	}
	svc := NewUIService(repo, ports.NewFakeClock(now), "test")

	if got, err := svc.GetOverviewFirstMessageAt(context.Background(), 1); err != nil || got == nil || !got.Equal(first) {
		t.Fatalf("firstMsgAt = (%v, %v)", got, err)
	}
	if got, err := svc.ListOverviewWindowSeriesBuckets(context.Background(), 1, first, 12, 5); err != nil || len(got) != 1 {
		t.Fatalf("buckets = (%+v, %v)", got, err)
	}
	if got, err := svc.ListRepoColorSlots(context.Background(), 1); err != nil || len(got) != 1 {
		t.Fatalf("colorSlots = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewSessions(context.Background(), 1, now, now.Add(-30*time.Minute), first, false); err != nil || len(got) != 1 {
		t.Fatalf("sessions = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewSessionAncestors(context.Background(), []int64{10}); err != nil || len(got) != 1 {
		t.Fatalf("ancestors = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewSessionThreadCounts(context.Background(), 1, []int64{10}, first, now.Add(-10*time.Minute), false); err != nil || len(got) != 1 {
		t.Fatalf("sessCounts = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewHumans(context.Background(), 1); err != nil || len(got) != 1 {
		t.Fatalf("humans = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewHumanThreadCounts(context.Background(), []int64{30}, first, now.Add(-10*time.Minute)); err != nil || len(got) != 1 {
		t.Fatalf("humanCounts = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewActiveGuests(context.Background(), 1); err != nil || len(got) != 1 {
		t.Fatalf("guests = (%+v, %v)", got, err)
	}
	if got, err := svc.ListHumanThreadParticipations(context.Background(), []int64{30}); err != nil || len(got) != 1 {
		t.Fatalf("humanParts = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewGuestVolumes(context.Background(), []int64{40}, []int64{20}, first, now.Add(-10*time.Minute)); err != nil || len(got) != 1 {
		t.Fatalf("guestVolumes = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewGuestVolumes(context.Background(), []int64{40}, nil, first, now); err != nil || got != nil {
		t.Fatalf("mismatched guestVolumes = (%+v, %v), want nil", got, err)
	}
	if got, err := svc.GetOverviewFirstMessageAt(context.Background(), 0); err != nil || got != nil {
		t.Fatalf("zero user firstMsgAt = (%v, %v), want nil", got, err)
	}
}
