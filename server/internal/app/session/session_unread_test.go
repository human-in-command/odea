package session

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

var errRead = errors.New("read failed")

// unreadUsageRepo holds one paid account with a running quota cycle and one
// session launched from a thread, so every read of the usage is made.
func unreadUsageRepo(now time.Time) *sessionUsageStubRepo {
	spawn, thread, resets := int64(9), int64(42), now.Add(time.Hour)
	return &sessionUsageStubRepo{
		sessions: []sessionports.UsageSessionRow{{ID: 1, SpawnActionID: &spawn, SpawnActionType: domain.ActionTypeSessionSpawn, SpawnOriginThreadID: &thread}},
		accounts: []sessionports.UsageAccountRow{{ID: 3, BillingTier: "paid"}},
		quotaHistory: []domain.QuotaHistorySample{{
			ToolAccountID: 3, Window: "5h", Utilization: 40, MeasuredAt: now.Add(-time.Minute), ResetsAt: &resets,
		}},
	}
}

func unreadUsageService(repo *sessionUsageStubRepo) *Service {
	return NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test")
}

func TestUsageSnapshotNamesEachFailedRead(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for part, breakRead := range map[apiv3.UnreadPart]func(*sessionUsageStubRepo){
		apiv3.UnreadPartRepoColors:      func(r *sessionUsageStubRepo) { r.repoColorsErr = errRead },
		apiv3.UnreadPartMessageCounts:   func(r *sessionUsageStubRepo) { r.msgCountsErr = errRead },
		apiv3.UnreadPartMeasuredSince:   func(r *sessionUsageStubRepo) { r.oldestErr = errRead },
		apiv3.UnreadPartHandoffs:        func(r *sessionUsageStubRepo) { r.handoffsErr = errRead },
		apiv3.UnreadPartThreadSubjects:  func(r *sessionUsageStubRepo) { r.subjectsErr = errRead },
		apiv3.UnreadPartSessionLaunches: func(r *sessionUsageStubRepo) { r.sessions[0].SpawnActionID, r.spawnActionsErr = nil, errRead },
		apiv3.UnreadPartQuotaHistory:    func(r *sessionUsageStubRepo) { r.quotaHistoryErr = errRead },
		apiv3.UnreadPartSubscriptions:   func(r *sessionUsageStubRepo) { r.summaryErr = errRead },
		apiv3.UnreadPartCycleVolumes:    func(r *sessionUsageStubRepo) { r.cyclesErr = errRead },
	} {
		repo := unreadUsageRepo(now)
		breakRead(repo)
		snap, _, err := unreadUsageService(repo).GetUIUsageViewData(context.Background(), 7, now.Add(-24*time.Hour), now,
			domain.ParseUsageWindow("24h"), now, UIUsageViewOptions{IncludeSubscriptions: true, IncludeMessageCounts: true})
		if err != nil {
			t.Fatalf("%s: error %v", part, err)
		}
		if !slices.Contains(snap.Unread, part) {
			t.Errorf("%s: Unread = %v", part, snap.Unread)
		}
	}
}

func TestUsageSnapshotFailsWithoutItsSessions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	repo := unreadUsageRepo(now)
	repo.sessionsErr = errRead
	_, _, err := unreadUsageService(repo).GetUIUsageViewData(context.Background(), 7, now.Add(-24*time.Hour), now,
		domain.ParseUsageWindow("24h"), now, UIUsageViewOptions{})
	if !errors.Is(err, errRead) {
		t.Fatalf("err = %v", err)
	}
}

func TestUsageSingleReadsReturnTheirError(t *testing.T) {
	t.Parallel()
	repo := &sessionUsageStubRepo{oldestErr: errRead, summaryErr: errRead}
	svc := unreadUsageService(repo)
	if _, err := svc.GetOldestActivityMinute(context.Background()); !errors.Is(err, errRead) {
		t.Errorf("oldest minute: err = %v", err)
	}
	if _, err := svc.GetOwnerAccountUsageSummary(context.Background(), 7, time.Now()); !errors.Is(err, errRead) {
		t.Errorf("account summary: err = %v", err)
	}
}

func TestUsageSessionMinutesNamesEachFailedRead(t *testing.T) {
	t.Parallel()
	thread := int64(42)
	for part, breakRead := range map[apiv3.UnreadPart]func(*sessionUsageStubRepo){
		apiv3.UnreadPartSessionLaunches: func(r *sessionUsageStubRepo) { r.spawnActionsErr = errRead },
		apiv3.UnreadPartThreadSubjects:  func(r *sessionUsageStubRepo) { r.subjectsErr = errRead },
	} {
		repo := &sessionUsageStubRepo{
			minuteDetail: sessionports.SessionMinuteDetail{Found: true},
			spawnActions: []sessionports.SessionSpawnActionRow{{SessionID: 1, OriginThreadID: &thread}},
		}
		breakRead(repo)
		got, err := unreadUsageService(repo).GetUsageSessionMinutes(context.Background(), 7, 1, time.Now(), time.Now())
		if err != nil || !slices.Equal(got.Unread, []apiv3.UnreadPart{part}) {
			t.Errorf("%s: Unread = %v, err = %v", part, got.Unread, err)
		}
	}
}

func TestUISessionsSnapshotNamesEachFailedRead(t *testing.T) {
	t.Parallel()
	for part, breakRead := range map[apiv3.UnreadPart]func(*sessionUIListStubRepo){
		apiv3.UnreadPartSessionThreads: func(r *sessionUIListStubRepo) { r.partsErr = errRead },
		apiv3.UnreadPartLastMessages:   func(r *sessionUIListStubRepo) { r.lastMsgsErr = errRead },
		apiv3.UnreadPartSessionActions: func(r *sessionUIListStubRepo) { r.openActionsErr = errRead },
		apiv3.UnreadPartTakeovers:      func(r *sessionUIListStubRepo) { r.takeoversErr = errRead },
		apiv3.UnreadPartInstallations:  func(r *sessionUIListStubRepo) { r.installationsEr = errRead },
	} {
		repo := &sessionUIListStubRepo{sessions: []sessionports.UISessionListRow{{ID: 1, AgentID: 2, MachineID: 3}}}
		breakRead(repo)
		snap, err := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test").GetUISessionsSnapshot(context.Background(), 7)
		if err != nil || !slices.Equal(snap.Unread, []apiv3.UnreadPart{part}) {
			t.Errorf("%s: Unread = %v, err = %v", part, snap.Unread, err)
		}
	}
}

func TestPulseSnapshotNamesEachFailedRead(t *testing.T) {
	t.Parallel()
	for part, breakRead := range map[apiv3.UnreadPart]func(*sessionPulseStubRepo){
		apiv3.UnreadPartThreadLinks:    func(r *sessionPulseStubRepo) { r.threadPairsErr = errRead },
		apiv3.UnreadPartEndedSessions:  func(r *sessionPulseStubRepo) { r.endedPairsErr = errRead },
		apiv3.UnreadPartSessionLineage: func(r *sessionPulseStubRepo) { r.ancestorsErr = errRead },
	} {
		repo := &sessionPulseStubRepo{
			agents:       []sessionports.PulseAgentRow{{ID: 1, MachineID: 10}},
			openSessions: []sessionports.PulseOpenSessionRow{{AgentID: 1, SessionID: 21}},
		}
		breakRead(repo)
		snap, err := NewService(nil, Stores{Pulse: repo}, nil, nil, "test").GetPulseSnapshot(context.Background(), 1, 0)
		if err != nil || !slices.Equal(snap.Unread, []apiv3.UnreadPart{part}) {
			t.Errorf("%s: Unread = %v, err = %v", part, snap.Unread, err)
		}
	}
}
