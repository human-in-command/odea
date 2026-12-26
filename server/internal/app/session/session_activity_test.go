package session

import (
	"context"
	"errors"
	sessionports "odea/server/internal/ports/session"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type sessionActivityStubRepo struct {
	sessions      []sessionports.ActivitySessionRow
	sessionsErr   error
	lastMsgs      map[int64]time.Time
	lastMsgsErr   error
	hourSums      map[int64]sessionports.ActivityHourSummary
	hourSumsErr   error
	historyRows   []sessionports.ActivityMinuteRow
	historyErr    error
	lastMsgCalled bool
	hourCalled    bool
	tokenRows     []sessionports.ToolTokenHour
	tokenErr      error
	tokenOwner    int64
	tokenStart    time.Time
	tokenUntil    time.Time
}

func (r *sessionActivityStubRepo) ListVisibleActivitySessions(context.Context, bool, int64, string) ([]sessionports.ActivitySessionRow, error) {
	if r.sessionsErr != nil {
		return nil, r.sessionsErr
	}
	return r.sessions, nil
}

func (r *sessionActivityStubRepo) ListSessionLastMessages(context.Context, []int64, bool, int64) (map[int64]time.Time, error) {
	r.lastMsgCalled = true
	if r.lastMsgsErr != nil {
		return nil, r.lastMsgsErr
	}
	return r.lastMsgs, nil
}

func (r *sessionActivityStubRepo) SumSessionActivityMinutesSince(context.Context, []int64, time.Time) (map[int64]sessionports.ActivityHourSummary, error) {
	r.hourCalled = true
	if r.hourSumsErr != nil {
		return nil, r.hourSumsErr
	}
	return r.hourSums, nil
}

func (r *sessionActivityStubRepo) ListActivityHistoryMinutes(context.Context, time.Time, time.Time, int64, string) ([]sessionports.ActivityMinuteRow, error) {
	if r.historyErr != nil {
		return nil, r.historyErr
	}
	return r.historyRows, nil
}

func (r *sessionActivityStubRepo) ListOwnerToolTokenHours(_ context.Context, ownerUserID int64, start, until time.Time) ([]sessionports.ToolTokenHour, error) {
	r.tokenOwner = ownerUserID
	r.tokenStart = start
	r.tokenUntil = until
	if r.tokenErr != nil {
		return nil, r.tokenErr
	}
	return r.tokenRows, nil
}

func TestGetActivitySnapshotWithAndWithoutSessions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 10, 30, 15, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	emptyRepo := &sessionActivityStubRepo{}
	svcEmpty := NewService(nil, Stores{Activity: emptyRepo}, nil, nil, "test")
	snapEmpty, err := svcEmpty.GetActivitySnapshot(context.Background(), actor, "", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snapEmpty.Sessions) != 0 || len(snapEmpty.SessionIDs) != 0 {
		t.Fatalf("expected empty snapshot, got %+v", snapEmpty)
	}
	if emptyRepo.lastMsgCalled || emptyRepo.hourCalled {
		t.Fatalf("expected secondary queries to be skipped when no sessions")
	}

	msgTime := now.Add(-5 * time.Minute)
	repo := &sessionActivityStubRepo{
		sessions: []sessionports.ActivitySessionRow{
			{SessionID: 11, Code: "aaaaa", MachineName: "workstation", OwnerUserID: 7, AgentName: "alice"},
			{SessionID: 22, Code: "bbbbb", MachineName: "laptop", OwnerUserID: 8, AgentName: "bob"},
		},
		lastMsgs: map[int64]time.Time{11: msgTime},
		hourSums: map[int64]sessionports.ActivityHourSummary{11: {WorkingSeconds: 120, Requests: 3}},
	}
	svc := NewService(nil, Stores{Activity: repo}, nil, nil, "test")
	snap, err := svc.GetActivitySnapshot(context.Background(), actor, "", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.SessionIDs) != 2 || snap.SessionIDs[0] != 11 || snap.SessionIDs[1] != 22 {
		t.Fatalf("unexpected session IDs: %v", snap.SessionIDs)
	}
	if !snap.LastMessages[11].Equal(msgTime) || snap.LastHourBySID[11].WorkingSeconds != 120 {
		t.Fatalf("unexpected secondary data: %+v", snap)
	}
}

func TestGetActivitySnapshotBestEffortSecondaryReads(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	repo := &sessionActivityStubRepo{
		sessions:    []sessionports.ActivitySessionRow{{SessionID: 11, Code: "aaaaa", AgentName: "alice"}},
		lastMsgsErr: errors.New("messages unavailable"),
		hourSumsErr: errors.New("activity unavailable"),
	}
	svc := NewService(nil, Stores{Activity: repo}, nil, nil, "test")

	snap, err := svc.GetActivitySnapshot(context.Background(), actor, "", now)
	if err != nil {
		t.Fatalf("expected best-effort secondary reads, got error: %v", err)
	}
	if len(snap.Sessions) != 1 || len(snap.LastMessages) != 0 || len(snap.LastHourBySID) != 0 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}

func TestGetActivityHistoryAggregatesBucketsAndFiltersWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 10, 30, 20, 0, time.UTC)
	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	r1, r2 := 1, 2
	repo := &sessionActivityStubRepo{
		historyRows: []sessionports.ActivityMinuteRow{
			{SessionID: 20, Minute: base.Add(-1 * time.Minute), WorkingSeconds: 99, Code: "old", AgentName: "alice", MachineName: "m1"},
			{SessionID: 20, Minute: now, WorkingSeconds: 99, Code: "future", AgentName: "alice", MachineName: "m1"},
			{SessionID: 20, Minute: base.Add(11 * time.Minute), WorkingSeconds: 30, InputTokens: 100, Requests: &r1, Code: "s20", AgentName: "alice", AgentType: "claude", MachineName: "m1"},
			{SessionID: 20, Minute: base.Add(12 * time.Minute), WorkingSeconds: 45, InputTokens: 50, Requests: &r2, Code: "s20", AgentName: "alice", AgentType: "claude", MachineName: "m1"},
			{SessionID: 20, Minute: base.Add(2 * time.Minute), WorkingSeconds: 15, OutputTokens: 40, Requests: &r1, Code: "s20", AgentName: "alice", AgentType: "claude", MachineName: "m1"},
			{SessionID: 10, Minute: base.Add(6 * time.Minute), WorkingSeconds: 20, Code: "s10", AgentName: "bob", AgentType: "codex", MachineName: "m2", Ended: true},
		},
	}
	svc := NewService(nil, Stores{Activity: repo}, nil, nil, "test")

	sessions, gotStart, err := svc.GetActivityHistory(context.Background(), actor, "", 30, 5, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !gotStart.Equal(base) {
		t.Fatalf("want baseStart %v, got %v", base, gotStart)
	}
	if len(sessions) != 2 || sessions[0].ID != 20 || sessions[1].ID != 10 {
		t.Fatalf("unexpected deterministic order: %+v", sessions)
	}
	if len(sessions[0].Slices) != 2 {
		t.Fatalf("want 2 buckets for session 20, got %+v", sessions[0].Slices)
	}
	if sessions[0].Slices[0].Index != 0 || sessions[0].Slices[0].WorkingSeconds != 15 {
		t.Fatalf("unexpected first bucket: %+v", sessions[0].Slices[0])
	}
	if sessions[0].Slices[1].Index != 2 || sessions[0].Slices[1].WorkingSeconds != 75 || sessions[0].Slices[1].InputTokens != 150 || sessions[0].Slices[1].Requests != 3 {
		t.Fatalf("unexpected aggregated bucket: %+v", sessions[0].Slices[1])
	}
	if !sessions[1].Ended || len(sessions[1].Slices) != 1 || sessions[1].Slices[0].Index != 1 {
		t.Fatalf("unexpected second session: %+v", sessions[1])
	}
}

func TestGetPlanTokenTotalsGroupsByToolAndHour(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 30, 45, 0, time.UTC)
	wantStart := now.Add(-7 * 24 * time.Hour).Truncate(time.Minute)
	repo := &sessionActivityStubRepo{tokenRows: []sessionports.ToolTokenHour{
		{Tool: "zcode", Hour: 5, Tokens: 1000},
		{Tool: "claude-code", Hour: 2, Tokens: 15},
		{Tool: "claude-code", Hour: 0, Tokens: 150},
		{Tool: "claude-code", Hour: 0, Tokens: 50},
		{Tool: "claude-code", Hour: 9, Tokens: 0},
		{Tool: "", Hour: 1, Tokens: 999},
		{Tool: "unknown-tool", Hour: 1, Tokens: 42},
	}}
	svc := NewService(nil, Stores{Activity: repo}, nil, nil, "test")

	totals, start, err := svc.GetPlanTokenTotals(context.Background(), 7, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !start.Equal(wantStart) {
		t.Fatalf("want start %v, got %v", wantStart, start)
	}
	if repo.tokenOwner != 7 || !repo.tokenStart.Equal(wantStart) || !repo.tokenUntil.Equal(now) {
		t.Fatalf("unexpected query window: owner=%d start=%v until=%v", repo.tokenOwner, repo.tokenStart, repo.tokenUntil)
	}
	want := []sessionports.ToolTokenTotal{
		{Tool: "claude-code", Points: []sessionports.ToolTokenPoint{{Hour: 0, Tokens: 200}, {Hour: 2, Tokens: 15}}},
		{Tool: "unknown-tool", Points: []sessionports.ToolTokenPoint{{Hour: 1, Tokens: 42}}},
		{Tool: "zcode", Points: []sessionports.ToolTokenPoint{{Hour: 5, Tokens: 1000}}},
	}
	if len(totals) != len(want) {
		t.Fatalf("want %d tools, got %+v", len(want), totals)
	}
	for i := range want {
		if totals[i].Tool != want[i].Tool || len(totals[i].Points) != len(want[i].Points) {
			t.Fatalf("tool %d: want %+v, got %+v", i, want[i], totals[i])
		}
		for j := range want[i].Points {
			if totals[i].Points[j] != want[i].Points[j] {
				t.Fatalf("tool %s point %d: want %+v, got %+v", want[i].Tool, j, want[i].Points[j], totals[i].Points[j])
			}
		}
	}
}

func TestGetPlanTokenTotalsPropagatesError(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	svc := NewService(nil, Stores{Activity: &sessionActivityStubRepo{tokenErr: errors.New("db down")}}, nil, nil, "test")

	_, _, err := svc.GetPlanTokenTotals(context.Background(), 7, now)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetActivityHistoryPropagatesError(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.UTC)
	svc := NewService(nil, Stores{Activity: &sessionActivityStubRepo{historyErr: errors.New("db down")}}, nil, nil, "test")

	_, _, err := svc.GetActivityHistory(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, "", 30, 5, now)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
