package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIOverviewSessionsRepo struct {
	firstMsgAt   *time.Time
	buckets      []uiports.UIOverviewSeriesBucket
	colorSlots   []uiports.UIRepoColorSlot
	sessions     []uiports.UIOverviewSessionRow
	ancestors    []uiports.UIOverviewSessionAncestor
	sessCounts   []uiports.UIOverviewSessionThreadCountRow
	humans       []uiports.UIOverviewHumanRow
	humanCounts  []uiports.UIOverviewAgentThreadCountRow
	guests       []uiports.UIOverviewGuestRow
	humanParts   []uiports.UIHumanThreadParticipation
	guestVolumes []uiports.UIOverviewAgentThreadCountRow
}

func (s *stubUIOverviewSessionsRepo) GetOverviewFirstMessageAt(context.Context, int64) (*time.Time, error) {
	return s.firstMsgAt, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewWindowSeriesBuckets(context.Context, int64, time.Time, int, int) ([]uiports.UIOverviewSeriesBucket, error) {
	return s.buckets, nil
}
func (s *stubUIOverviewSessionsRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	return s.colorSlots, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewSessions(context.Context, int64, time.Time, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionRow, error) {
	return s.sessions, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewSessionAncestors(context.Context, []int64) ([]uiports.UIOverviewSessionAncestor, error) {
	return s.ancestors, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewSessionThreadCounts(context.Context, int64, []int64, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	return s.sessCounts, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewHumans(context.Context, int64) ([]uiports.UIOverviewHumanRow, error) {
	return s.humans, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewHumanThreadCounts(context.Context, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	return s.humanCounts, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewActiveGuests(context.Context, int64) ([]uiports.UIOverviewGuestRow, error) {
	return s.guests, nil
}
func (s *stubUIOverviewSessionsRepo) ListHumanThreadParticipations(context.Context, []int64) ([]uiports.UIHumanThreadParticipation, error) {
	return s.humanParts, nil
}
func (s *stubUIOverviewSessionsRepo) ListOverviewGuestVolumes(context.Context, []int64, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	return s.guestVolumes, nil
}

func TestUIOverviewSessionsService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	first := now.Add(-24 * time.Hour)
	repo := &stubUIOverviewSessionsRepo{
		firstMsgAt:   &first,
		buckets:      []uiports.UIOverviewSeriesBucket{{Bucket: 1, Count: 4}},
		colorSlots:   []uiports.UIRepoColorSlot{{Repo: "odea", Slot: 2}},
		sessions:     []uiports.UIOverviewSessionRow{{ID: 10, Code: "abc12", WakeMode: domain.WakeModePush}},
		ancestors:    []uiports.UIOverviewSessionAncestor{{ID: 10, Code: "abc12"}},
		sessCounts:   []uiports.UIOverviewSessionThreadCountRow{{SessionID: 10, ThreadID: 20, Count: 3, Recent: 1}},
		humans:       []uiports.UIOverviewHumanRow{{AgentID: 30, Handle: "op@agora"}},
		humanCounts:  []uiports.UIOverviewAgentThreadCountRow{{AgentID: 30, ThreadID: 20, Count: 2, Recent: 1}},
		guests:       []uiports.UIOverviewGuestRow{{AgentID: 40, ThreadID: 20, DisplayName: "Guest"}},
		humanParts:   []uiports.UIHumanThreadParticipation{{AgentID: 30, ThreadID: 20}},
		guestVolumes: []uiports.UIOverviewAgentThreadCountRow{{AgentID: 40, ThreadID: 20, Count: 5, Recent: 2}},
	}
	svc := NewService(Stores{OverviewSessions: repo, OverviewActors: repo}, ports.NewFakeClock(now), "test")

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
}

type stubUIOverviewWorkBundleRepo struct {
	bundle uiports.UIOverviewSessionsBundle
}

func (s *stubUIOverviewWorkBundleRepo) ListOverviewSessionWorkBuckets(context.Context, []int64, time.Time, int) ([]uiports.UIOverviewSessionWorkBucket, error) {
	return nil, nil
}
func (s *stubUIOverviewWorkBundleRepo) ListOverviewLauncherNodes(context.Context, []int64) ([]uiports.UIOverviewLauncherNode, error) {
	return nil, nil
}
func (s *stubUIOverviewWorkBundleRepo) LoadOverviewSessionsBundle(context.Context, uiports.UIOverviewSessionsBundleRequest) (uiports.UIOverviewSessionsBundle, error) {
	return s.bundle, nil
}

func TestServiceLoadOverviewSessionsBundleDerivesProjectsAndLevels(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	idx := domain.NewProjectIndex([]domain.ProjectIndexRepo{{
		ID:           42,
		CanonicalKey: "git.example.test/org/odea",
		DisplayName:  "odea",
		Spaces:       []string{"work"},
	}}, nil, nil, nil)
	repoID := int64(42)
	workRepo := &stubUIOverviewWorkBundleRepo{
		bundle: uiports.UIOverviewSessionsBundle{
			Loaded:            true,
			OwnerProjectIndex: idx,
			SessionExtras: []uiports.OverviewSessionExtraRow{
				{
					SessionID:    10,
					MachineOwner: 7,
					Input:        domain.SessionProjectInput{RepositoryID: &repoID},
					Parameters:   []byte(`{"level":"expert"}`),
				},
				{
					SessionID:    11,
					MachineOwner: 99,
					Input:        domain.SessionProjectInput{AgentRepo: "secret-foreign-repo"},
					Parameters:   []byte(`{"rank":40}`),
				},
			},
		},
	}
	svc := NewService(Stores{OverviewWork: workRepo}, ports.NewFakeClock(now), "test")
	got, err := svc.LoadOverviewSessionsBundle(context.Background(), uiports.UIOverviewSessionsBundleRequest{UserID: 7, Now: now})
	if err != nil {
		t.Fatalf("LoadOverviewSessionsBundle: %v", err)
	}
	if got.RequestedLevels[10] != "expert" || got.RequestedLevels[11] != "expert" {
		t.Fatalf("RequestedLevels = %v, want expert for 10 and 11", got.RequestedLevels)
	}
	if got.SessionProjects[10].DisplayName != "odea" {
		t.Fatalf("SessionProjects[10] = %+v, want odea", got.SessionProjects[10])
	}
	if _, ok := got.SessionProjects[11]; ok {
		t.Fatalf("foreign machine agent_repo must not resolve against viewer index: %+v", got.SessionProjects[11])
	}

	nilSvc := NewService(Stores{}, ports.NewFakeClock(now), "test")
	empty, err := nilSvc.LoadOverviewSessionsBundle(context.Background(), uiports.UIOverviewSessionsBundleRequest{UserID: 7})
	if err != nil || empty.Loaded {
		t.Fatalf("nil OverviewWork = (%+v, %v), want unloaded empty bundle", empty, err)
	}
}
