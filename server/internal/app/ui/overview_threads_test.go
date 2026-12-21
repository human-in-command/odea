package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIOverviewThreadsRepo struct {
	threads      []uiports.UIOverviewThreadRow
	totals       map[int64]int
	messages     []uiports.UIOverviewThreadMessageRow
	participants []uiports.UIOverviewThreadParticipantRow
	humanMembers []uiports.UIOverviewHumanMemberRow
	wakeups      map[int64]uiports.UIOverviewThreadWakeupRow
	guestCounts  map[int64]int
	last3        []uiports.UIOverviewLast3Row
	avails       []uiports.UIOverviewAvailabilityRow
	userTeams    []uiports.UIOverviewUserTeamRow
	teamMembers  []uiports.UIOverviewTeamMemberRow
	orgCounts    []uiports.UIOverviewOrgCountRow
	threadLinks  []uiports.UISessionThreadLink
}

func (s *stubUIOverviewThreadsRepo) ListOverviewThreads(context.Context, int64, time.Time, bool) ([]uiports.UIOverviewThreadRow, error) {
	return s.threads, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadTotals(context.Context, []int64) (map[int64]int, error) {
	return s.totals, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadMessages(context.Context, []int64, time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	return s.messages, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadParticipants(context.Context, []int64) ([]uiports.UIOverviewThreadParticipantRow, error) {
	return s.participants, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadHumanMembers(context.Context, []int64) ([]uiports.UIOverviewHumanMemberRow, error) {
	return s.humanMembers, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadWakeups(context.Context, []int64) (map[int64]uiports.UIOverviewThreadWakeupRow, error) {
	return s.wakeups, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadGuestCounts(context.Context, []int64) (map[int64]int, error) {
	return s.guestCounts, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewThreadLast3(context.Context, []int64) ([]uiports.UIOverviewLast3Row, error) {
	return s.last3, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewAvailabilities(context.Context, int64, time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	return s.avails, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewUserTeams(context.Context, int64) ([]uiports.UIOverviewUserTeamRow, error) {
	return s.userTeams, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewTeamMembers(context.Context, []int64) ([]uiports.UIOverviewTeamMemberRow, error) {
	return s.teamMembers, nil
}
func (s *stubUIOverviewThreadsRepo) ListOverviewOrgCounts(context.Context, []int64) ([]uiports.UIOverviewOrgCountRow, error) {
	return s.orgCounts, nil
}
func (s *stubUIOverviewThreadsRepo) ListSessionThreadLinks(context.Context, []int64) ([]uiports.UISessionThreadLink, error) {
	return s.threadLinks, nil
}

func TestUIOverviewThreadsAndSharingService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIOverviewThreadsRepo{
		threads:      []uiports.UIOverviewThreadRow{{ID: 11, Subject: "t", State: domain.ThreadStateOpen}},
		totals:       map[int64]int{11: 4},
		messages:     []uiports.UIOverviewThreadMessageRow{{ThreadID: 11, SessionCode: "abc"}},
		participants: []uiports.UIOverviewThreadParticipantRow{{ThreadID: 11, SessionCode: "abc"}},
		humanMembers: []uiports.UIOverviewHumanMemberRow{{ThreadID: 11, AgentID: 7}},
		wakeups:      map[int64]uiports.UIOverviewThreadWakeupRow{11: {Body: "wake"}},
		guestCounts:  map[int64]int{11: 2},
		last3:        []uiports.UIOverviewLast3Row{{ThreadID: 11, MessageID: 9}},
		avails:       []uiports.UIOverviewAvailabilityRow{{ID: 1, TeamID: 5}},
		userTeams:    []uiports.UIOverviewUserTeamRow{{ID: 5, Name: "core"}},
		teamMembers:  []uiports.UIOverviewTeamMemberRow{{TeamID: 5, UserID: 1}},
		orgCounts:    []uiports.UIOverviewOrgCountRow{{ID: 3, MemberCount: 2, TeamCount: 1}},
		threadLinks:  []uiports.UISessionThreadLink{{SessionID: 10, ThreadID: 11}},
	}
	svc := NewService(Stores{OverviewThreads: repo, OverviewThreadMembers: repo, OverviewSharing: repo}, ports.NewFakeClock(now), "test")

	if got, err := svc.ListOverviewThreads(context.Background(), 1, now.Add(-time.Hour), false); err != nil || len(got) != 1 {
		t.Fatalf("threads = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadTotals(context.Background(), []int64{11}); err != nil || got[11] != 4 {
		t.Fatalf("totals = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadMessages(context.Background(), []int64{11}, now.Add(-time.Hour)); err != nil || len(got) != 1 {
		t.Fatalf("messages = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadParticipants(context.Background(), []int64{11}); err != nil || len(got) != 1 {
		t.Fatalf("participants = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadHumanMembers(context.Background(), []int64{11}); err != nil || len(got) != 1 {
		t.Fatalf("humanMembers = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadWakeups(context.Background(), []int64{11}); err != nil || got[11].Body != "wake" {
		t.Fatalf("wakeups = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadGuestCounts(context.Background(), []int64{11}); err != nil || got[11] != 2 {
		t.Fatalf("guestCounts = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadLast3(context.Background(), []int64{11}); err != nil || len(got) != 1 {
		t.Fatalf("last3 = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewAvailabilities(context.Background(), 1, now); err != nil || len(got) != 1 {
		t.Fatalf("avails = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewUserTeams(context.Background(), 1); err != nil || len(got) != 1 {
		t.Fatalf("userTeams = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewTeamMembers(context.Background(), []int64{5}); err != nil || len(got) != 1 {
		t.Fatalf("teamMembers = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewOrgCounts(context.Background(), []int64{3}); err != nil || len(got) != 1 {
		t.Fatalf("orgCounts = (%+v, %v)", got, err)
	}
	if got, err := svc.ListSessionThreadLinks(context.Background(), []int64{10}); err != nil || len(got) != 1 {
		t.Fatalf("threadLinks = (%+v, %v)", got, err)
	}
	if got, err := svc.ListOverviewThreadTotals(context.Background(), nil); err != nil || len(got) != 0 {
		t.Fatalf("empty totals = (%+v, %v)", got, err)
	}
}
