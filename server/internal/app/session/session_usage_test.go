package session

import (
	"context"
	"errors"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type sessionUsageStubRepo struct {
	repoColors      map[string]int
	repoColorsErr   error
	sessions        []sessionports.UsageSessionRow
	sessionsErr     error
	spawnActions    []sessionports.SessionSpawnActionRow
	spawnActionsErr error
	threadSubjects  map[int64]string
	subjectsErr     error
	oldestMinute    *time.Time
	oldestErr       error
	samples         map[int64][]domain.UsageMinuteSample
	samplesErr      error
	msgCounts       map[int64]sessionports.SessionMessageCounts
	msgCountsErr    error
	quotaHistory    []domain.QuotaHistorySample
	quotaHistoryErr error
	quotaCalls      [][2]time.Time
	accountSummary  sessionports.OwnerAccountUsageSummary
	summaryErr      error
	accounts        []sessionports.UsageAccountRow
	handoffsErr     error
	cyclesErr       error
	minuteDetail    sessionports.SessionMinuteDetail

	spawnCalled       bool
	spawnQueryIDs     []int64
	threadsCalled     bool
	samplesCalled     bool
	msgCountsCalled   bool
	bundleCacheCalled []bool
}

func (r *sessionUsageStubRepo) ListOwnerRepoColors(context.Context, int64) (map[string]int, error) {
	if r.repoColorsErr != nil {
		return nil, r.repoColorsErr
	}
	return r.repoColors, nil
}

func (r *sessionUsageStubRepo) ListUsageSessions(context.Context, int64, time.Time, time.Time) ([]sessionports.UsageSessionRow, error) {
	if r.sessionsErr != nil {
		return nil, r.sessionsErr
	}
	return r.sessions, nil
}

func (r *sessionUsageStubRepo) ListSessionSpawnActions(_ context.Context, ids []int64) ([]sessionports.SessionSpawnActionRow, error) {
	r.spawnCalled = true
	r.spawnQueryIDs = append([]int64(nil), ids...)
	if r.spawnActionsErr != nil {
		return nil, r.spawnActionsErr
	}
	return r.spawnActions, nil
}

func (r *sessionUsageStubRepo) ListThreadSubjectsByIDs(context.Context, []int64) (map[int64]string, error) {
	r.threadsCalled = true
	if r.subjectsErr != nil {
		return nil, r.subjectsErr
	}
	return r.threadSubjects, nil
}

func (r *sessionUsageStubRepo) GetOldestActivityMinute(context.Context) (*time.Time, error) {
	if r.oldestErr != nil {
		return nil, r.oldestErr
	}
	return r.oldestMinute, nil
}

func (r *sessionUsageStubRepo) ListUsageMinuteSamples(context.Context, []int64, time.Time, time.Time, float64, int64) (map[int64][]domain.UsageMinuteSample, error) {
	r.samplesCalled = true
	if r.samplesErr != nil {
		return nil, r.samplesErr
	}
	return r.samples, nil
}

func (r *sessionUsageStubRepo) ListSessionMessageCounts(context.Context, []int64, time.Time, time.Time) (map[int64]sessionports.SessionMessageCounts, error) {
	r.msgCountsCalled = true
	if r.msgCountsErr != nil {
		return nil, r.msgCountsErr
	}
	return r.msgCounts, nil
}

func (r *sessionUsageStubRepo) ListOwnerAccountCycleVolumes(_ context.Context, _ int64, q []sessionports.AccountCycleQuery) ([]domain.UsageCycleVolume, error) {
	if r.cyclesErr != nil {
		return nil, r.cyclesErr
	}
	return make([]domain.UsageCycleVolume, len(q)), nil
}

func (r *sessionUsageStubRepo) ListOwnerQuotaHistoryInRange(_ context.Context, _ int64, since, until time.Time) ([]domain.QuotaHistorySample, error) {
	r.quotaCalls = append(r.quotaCalls, [2]time.Time{since, until})
	if r.quotaHistoryErr != nil {
		return nil, r.quotaHistoryErr
	}
	return FilterQuotaHistoryRange(r.quotaHistory, since, until), nil
}

func (r *sessionUsageStubRepo) ListOwnerAccountUsageSummary(context.Context, int64, time.Time) (sessionports.OwnerAccountUsageSummary, error) {
	if r.summaryErr != nil {
		return sessionports.OwnerAccountUsageSummary{}, r.summaryErr
	}
	return r.accountSummary, nil
}

func (r *sessionUsageStubRepo) ListOwnerHandoffUsage(context.Context, int64, time.Time, time.Time) ([]sessionports.HandoffUsageRow, error) {
	return nil, r.handoffsErr
}

func (r *sessionUsageStubRepo) GetSessionMinuteDetail(context.Context, int64, int64, time.Time, time.Time) (sessionports.SessionMinuteDetail, error) {
	return r.minuteDetail, nil
}

func (r *sessionUsageStubRepo) ListOwnerLaunchChains(context.Context, int64, []int64) (sessionports.LaunchChains, error) {
	return sessionports.LaunchChains{}, nil
}

func (r *sessionUsageStubRepo) ListSessionLineage(context.Context, int64, []int64) (sessionports.SessionLineageData, error) {
	return sessionports.SessionLineageData{}, nil
}

func (r *sessionUsageStubRepo) ListOwnerUsageAccounts(context.Context, int64, time.Time) ([]sessionports.UsageAccountRow, error) {
	return nil, nil
}

func TestGetUIUsageSnapshotEmptySessionsSkipsSecondaryReads(t *testing.T) {
	t.Parallel()
	oldest := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	repo := &sessionUsageStubRepo{oldestMinute: &oldest}
	svc := NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test")

	since := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	win := domain.ParseUsageWindow("24h")
	snap, err := svc.GetUIUsageSnapshot(context.Background(), 7, since, until, win)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Sessions) != 0 || len(snap.SessionIDs) != 0 {
		t.Fatalf("expected empty sessions, got %+v", snap)
	}
	if repo.spawnCalled || repo.threadsCalled || repo.samplesCalled || repo.msgCountsCalled {
		t.Fatalf("expected spawn, thread, message count, and sample queries to be skipped when no sessions")
	}
	if snap.MeasuredSince == nil || !snap.MeasuredSince.Equal(oldest) {
		t.Fatalf("expected MeasuredSince=%v, got %v", oldest, snap.MeasuredSince)
	}
}

func TestGetUIUsageSnapshotParsesSpawnActionsMessagesAndQuotaHistory(t *testing.T) {
	t.Parallel()
	tid := int64(42)
	oldest := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	since := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	repo := &sessionUsageStubRepo{
		repoColors: map[string]int{"agora": 2},
		sessions: []sessionports.UsageSessionRow{
			{ID: 101, Agent: "alice", Machine: "workstation", Repo: "agora"},
			{ID: 102, Agent: "bob", Machine: "laptop", Repo: "agora"},
		},
		spawnActions: []sessionports.SessionSpawnActionRow{
			{ResultRaw: []byte(`{"session_id":101}`), RequesterHandle: "alice@workstation", OriginThreadID: &tid, ParametersRaw: []byte(`{"level":"high"}`)},
			{ResultRaw: []byte(`{"session_id":102}`), RequesterHandle: ""},
			{ResultRaw: []byte(`{"session_id":0}`), RequesterHandle: "ignored@host"},
		},
		threadSubjects: map[int64]string{42: "Usage extraction"},
		oldestMinute:   &oldest,
		samples: map[int64][]domain.UsageMinuteSample{
			101: {{Bar: 1, Input: 100, Output: 50, Requests: 2}},
		},
		msgCounts: map[int64]sessionports.SessionMessageCounts{
			101: {InWindow: 3, Total: 12},
		},
		quotaHistory: []domain.QuotaHistorySample{
			{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 30, MeasuredAt: since},
			{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 40, MeasuredAt: until},
		},
	}
	svc := NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test")

	snap, err := svc.GetUIUsageSnapshot(context.Background(), 7, since, until, domain.ParseUsageWindow("24h"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if snap.RepoSlots["agora"] != 2 {
		t.Fatalf("expected repo slot 2, got %v", snap.RepoSlots)
	}
	if len(snap.Launches) != 2 {
		t.Fatalf("expected 2 launches, got %d", len(snap.Launches))
	}
	if snap.Launches[101].Launcher != "alice" || snap.Launches[101].ThreadID == nil || *snap.Launches[101].ThreadID != 42 {
		t.Fatalf("unexpected launch 101: %+v", snap.Launches[101])
	}
	if snap.Launches[102].Launcher != "?" {
		t.Fatalf("expected fallback launcher '?', got %q", snap.Launches[102].Launcher)
	}
	if snap.ThreadSubjects[42] != "Usage extraction" {
		t.Fatalf("unexpected thread subjects: %v", snap.ThreadSubjects)
	}
	if len(snap.Samples[101]) != 1 {
		t.Fatalf("expected 1 sample for session 101, got %v", snap.Samples)
	}
	if snap.MessageCounts[101].InWindow != 3 || snap.MessageCounts[101].Total != 12 {
		t.Fatalf("unexpected message counts: %+v", snap.MessageCounts)
	}
	if len(snap.QuotaHistory) != 2 {
		t.Fatalf("expected 2 quota history samples, got %d", len(snap.QuotaHistory))
	}
}

func TestGetUIUsageSnapshotBestEffortSecondaryErrors(t *testing.T) {
	t.Parallel()
	boom := errors.New("db hiccup")
	repo := &sessionUsageStubRepo{
		repoColorsErr:   boom,
		sessions:        []sessionports.UsageSessionRow{{ID: 11, Agent: "alice"}},
		spawnActionsErr: boom,
		handoffsErr:     boom,
		subjectsErr:     boom,
		oldestErr:       boom,
		samplesErr:      boom,
		msgCountsErr:    boom,
		quotaHistoryErr: boom,
		summaryErr:      boom,
	}
	svc := NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test")

	now := time.Now().UTC()
	snap, err := svc.GetUIUsageSnapshot(context.Background(), 7, now.Add(-24*time.Hour), now, domain.ParseUsageWindow("24h"))
	if err != nil {
		t.Fatalf("a failed secondary read must not fail the answer, got %v", err)
	}
	if len(snap.Sessions) != 1 || snap.RepoSlots == nil || snap.Launches == nil || snap.ThreadSubjects == nil || snap.Samples == nil || snap.MessageCounts == nil {
		t.Fatalf("expected initialized maps and session row, got %+v", snap)
	}
	if snap.MeasuredSince != nil {
		t.Fatalf("expected nil MeasuredSince on error, got %v", snap.MeasuredSince)
	}
	want := []apiv3.UnreadPart{
		apiv3.UnreadPartRepoColors, apiv3.UnreadPartSessionLaunches, apiv3.UnreadPartMessageCounts,
		apiv3.UnreadPartMeasuredSince, apiv3.UnreadPartHandoffs, apiv3.UnreadPartQuotaHistory,
	}
	if !slices.Equal(snap.Unread, want) {
		t.Fatalf("Unread = %v, want %v", snap.Unread, want)
	}
}
func (r *sessionUsageStubRepo) ListUsageCacheMinutes(context.Context, []int64, time.Time, time.Time) (map[int64][]domain.UsageCacheMinute, error) {
	return nil, nil
}

func (r *sessionUsageStubRepo) LoadUsageWindowBundle(_ context.Context, _ int64, _, _ time.Time, _ float64, _ int64, includeCacheMinutes bool) (sessionports.UsageWindowBundle, error) {
	r.bundleCacheCalled = append(r.bundleCacheCalled, includeCacheMinutes)
	if r.sessionsErr != nil {
		return sessionports.UsageWindowBundle{}, r.sessionsErr
	}
	return sessionports.UsageWindowBundle{
		Sessions: r.sessions,
		Samples:  r.samples,
	}, nil
}

func (r *sessionUsageStubRepo) LoadOwnerUsageAccountsAndSummary(context.Context, int64, time.Time) (sessionports.OwnerUsageAccountsAndSummary, error) {
	if r.summaryErr != nil {
		return sessionports.OwnerUsageAccountsAndSummary{}, r.summaryErr
	}
	return sessionports.OwnerUsageAccountsAndSummary{
		Accounts: r.accounts,
		Summary:  r.accountSummary,
	}, nil
}

func TestFilterQuotaHistoryRangeExactBoundariesAndUnion(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 30, 0, time.UTC)
	// Window [since, until] starts BEFORE now-35d and ends AFTER now (like truncated+1m).
	since := now.Add(-40 * 24 * time.Hour)
	until := now.Truncate(time.Minute).Add(time.Minute)
	subSince := now.Add(-usageQuotaHistorySpan)
	subUntil := now

	samples := []domain.QuotaHistorySample{
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 1, MeasuredAt: since.Add(-time.Nanosecond)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 10, MeasuredAt: since},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 20, MeasuredAt: subSince.Add(-time.Nanosecond)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 30, MeasuredAt: subSince},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 40, MeasuredAt: subUntil},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 50, MeasuredAt: subUntil.Add(time.Nanosecond)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 60, MeasuredAt: until},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "5h", Utilization: 70, MeasuredAt: until.Add(time.Nanosecond)},
	}

	repo := &sessionUsageStubRepo{quotaHistory: samples}
	svc := NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test")

	snap, sub, err := svc.GetUIUsageViewData(context.Background(), 7, since, until, domain.ParseUsageWindow("30d"), now, UIUsageViewOptions{IncludeSubscriptions: true})
	if err != nil {
		t.Fatalf("GetUIUsageViewData: %v", err)
	}
	if len(repo.quotaCalls) != 1 {
		t.Fatalf("expected 1 unified quota_history query, got %d (%v)", len(repo.quotaCalls), repo.quotaCalls)
	}
	if !repo.quotaCalls[0][0].Equal(since) || !repo.quotaCalls[0][1].Equal(until) {
		t.Fatalf("union range = [%v, %v], want [%v, %v]", repo.quotaCalls[0][0], repo.quotaCalls[0][1], since, until)
	}
	// Window [since, until] must include 10..60 (6 samples), excluding since-1ns and until+1ns.
	if len(snap.QuotaHistory) != 6 || snap.QuotaHistory[0].Utilization != 10 || snap.QuotaHistory[5].Utilization != 60 {
		t.Fatalf("window QuotaHistory = %+v, want utilizations 10..60", snap.QuotaHistory)
	}
	// Subscriptions [now-35d, now] must include 30 and 40 only (exact boundaries), excluding subSince-1ns and subUntil+1ns.
	if sub == nil || len(sub.History) != 2 || sub.History[0].Utilization != 30 || sub.History[1].Utilization != 40 {
		t.Fatalf("subscriptions History = %+v, want utilizations 30 and 40", sub)
	}
}

func TestGetUIUsageSnapshotSpawnActionIDAndNullFallback(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	since := now.Add(-24 * time.Hour)
	actID := int64(900)
	tid1 := int64(51)
	tid2 := int64(52)

	// 1. When every session has spawn_action_id populated, ListSessionSpawnActions is skipped.
	repoDirect := &sessionUsageStubRepo{
		sessions: []sessionports.UsageSessionRow{
			{
				ID: 101, Agent: "a1", SpawnActionID: &actID, SpawnActionType: "odea/host.session.spawn",
				SpawnRequesterHandle: "coord@box", SpawnOriginThreadID: &tid1, SpawnParameters: []byte(`{"level":"expert"}`),
			},
		},
		threadSubjects: map[int64]string{51: "Golden thread"},
	}
	svcDirect := NewService(nil, Stores{Usage: repoDirect, LaunchUsage: repoDirect, AccountUsage: repoDirect, UsageBatch: repoDirect}, nil, nil, "test")
	snapDirect, err := svcDirect.GetUIUsageSnapshot(context.Background(), 7, since, now, domain.ParseUsageWindow("24h"))
	if err != nil {
		t.Fatalf("GetUIUsageSnapshot direct: %v", err)
	}
	if repoDirect.spawnCalled {
		t.Fatal("expected ListSessionSpawnActions skipped when all sessions carry spawn_action_id")
	}
	if snapDirect.Launches[101].Launcher != "coord" || snapDirect.ThreadSubjects[51] != "Golden thread" {
		t.Fatalf("unexpected direct launch metadata: %+v %+v", snapDirect.Launches, snapDirect.ThreadSubjects)
	}

	// 2. A session with spawn_action_id == nil stays in Sessions and uses the fallback only for itself.
	repoMixed := &sessionUsageStubRepo{
		sessions: []sessionports.UsageSessionRow{
			{ID: 101, Agent: "a1", SpawnActionID: &actID, SpawnActionType: "odea/host.session.spawn", SpawnRequesterHandle: "coord@box"},
			{ID: 102, Agent: "a2", SpawnActionID: nil}, // legacy or external NULL row
		},
		spawnActions: []sessionports.SessionSpawnActionRow{
			{SessionID: 102, RequesterHandle: "legacy@box", OriginThreadID: &tid2},
		},
		threadSubjects: map[int64]string{52: "Legacy thread"},
	}
	svcMixed := NewService(nil, Stores{Usage: repoMixed, LaunchUsage: repoMixed, AccountUsage: repoMixed, UsageBatch: repoMixed}, nil, nil, "test")
	snapMixed, err := svcMixed.GetUIUsageSnapshot(context.Background(), 7, since, now, domain.ParseUsageWindow("24h"))
	if err != nil {
		t.Fatalf("GetUIUsageSnapshot mixed: %v", err)
	}
	if len(snapMixed.Sessions) != 2 {
		t.Fatalf("expected NULL spawn_action_id session preserved, got %d sessions", len(snapMixed.Sessions))
	}
	if !repoMixed.spawnCalled || len(repoMixed.spawnQueryIDs) != 1 || repoMixed.spawnQueryIDs[0] != 102 {
		t.Fatalf("expected fallback queried only for NULL session 102, got called=%v ids=%v", repoMixed.spawnCalled, repoMixed.spawnQueryIDs)
	}
	if snapMixed.Launches[102].Launcher != "legacy" || snapMixed.ThreadSubjects[52] != "Legacy thread" {
		t.Fatalf("unexpected fallback launch metadata: %+v %+v", snapMixed.Launches, snapMixed.ThreadSubjects)
	}
}

func TestUsageSpawnActionTypeExcludesLaunch(t *testing.T) {
	t.Parallel()
	for typ, want := range map[string]bool{"odea/host.session.spawn": true, "spawn": false, "launch": false, "": false} {
		if got := isUsageSpawnActionType(typ); got != want {
			t.Fatalf("isUsageSpawnActionType(%q) = %v, want %v", typ, got, want)
		}
	}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	actID, tid := int64(900), int64(51)
	repo := &sessionUsageStubRepo{
		sessions: []sessionports.UsageSessionRow{{ID: 101, Agent: "a1", SpawnActionID: &actID, SpawnActionType: "odea/session.effort.set", SpawnRequesterHandle: "coord@box", SpawnOriginThreadID: &tid}},
	}
	snap, err := NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test").GetUIUsageSnapshot(context.Background(), 7, now.Add(-24*time.Hour), now, domain.ParseUsageWindow("24h"))
	if err != nil {
		t.Fatalf("GetUIUsageSnapshot: %v", err)
	}
	if _, ok := snap.Launches[101]; ok {
		t.Fatalf("launch action must not give a usage launch: %+v", snap.Launches)
	}
}

func TestQuotaHistoryRangesOverlap(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if quotaHistoryRangesOverlap(now.Add(-100*24*time.Hour), now.Add(-90*24*time.Hour), now.Add(-35*24*time.Hour), now) {
		t.Fatal("far past range must not overlap")
	}
	if !quotaHistoryRangesOverlap(now.Add(-40*24*time.Hour), now.Add(-30*24*time.Hour), now.Add(-35*24*time.Hour), now) {
		t.Fatal("overlapping ranges expected")
	}
}

func TestGetUIUsageViewDataRespectsOptionalReadFlags(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	since := now.Add(-24 * time.Hour)
	repo := &sessionUsageStubRepo{
		sessions: []sessionports.UsageSessionRow{{ID: 101, Agent: "a1"}},
		msgCounts: map[int64]sessionports.SessionMessageCounts{
			101: {InWindow: 5, Total: 9},
		},
	}
	svc := NewService(nil, Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test")

	snap, _, err := svc.GetUIUsageViewData(context.Background(), 7, since, now, domain.ParseUsageWindow("24h"), now, UIUsageViewOptions{
		IncludeSubscriptions: false,
		IncludeCacheMinutes:  false,
		IncludeMessageCounts: false,
	})
	if err != nil {
		t.Fatalf("GetUIUsageViewData: %v", err)
	}
	if repo.msgCountsCalled {
		t.Fatal("expected ListSessionMessageCounts skipped when IncludeMessageCounts=false")
	}
	if len(snap.MessageCounts) != 0 {
		t.Fatalf("expected empty MessageCounts, got %+v", snap.MessageCounts)
	}
	if len(repo.bundleCacheCalled) != 1 || repo.bundleCacheCalled[0] {
		t.Fatalf("expected LoadUsageWindowBundle(includeCacheMinutes=false), got %v", repo.bundleCacheCalled)
	}
}

func (r *sessionUsageStubRepo) ListOwnerKeyUsage(context.Context, int64, []int64, time.Time, time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error) {
	return nil, nil, nil
}
