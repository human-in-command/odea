package worker

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

type parentOutageBreadcrumb struct {
	toAgent   int64
	toSession *int64
	threadID  *int64
	kind      string
	line      string
	fromAgent *int64
}

type parentOutageEventBus struct {
	events []ports.Event
}

func (b *parentOutageEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *parentOutageEventBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

type parentOutageRepoStub struct {
	*failoverStubWorkerRepo
	targets     map[int64]*workerports.ParentOutageTarget
	episodes    map[int64]string
	breadcrumbs []parentOutageBreadcrumb
	clearCalls  int
}

func (r *parentOutageRepoStub) ResolveLiveParentSession(_ context.Context, parentSessionID int64) (*workerports.ParentOutageTarget, error) {
	return r.targets[parentSessionID], nil
}

func (r *parentOutageRepoStub) ClaimParentOutageEpisode(_ context.Context, childSessionID int64, episodeKey string) (bool, error) {
	if r.episodes == nil {
		r.episodes = make(map[int64]string)
	}
	if r.episodes[childSessionID] == episodeKey {
		return false, nil
	}
	r.episodes[childSessionID] = episodeKey
	return true, nil
}

func (r *parentOutageRepoStub) ClearRecoveredParentOutageEpisodes(_ context.Context, ownerUserID int64, stillBlockedSessionIDs []int64) error {
	r.clearCalls++
	keep := make(map[int64]bool, len(stillBlockedSessionIDs))
	for _, id := range stillBlockedSessionIDs {
		keep[id] = true
	}
	for _, sess := range r.creditSess[ownerUserID] {
		if !keep[sess.SessionID] {
			delete(r.episodes, sess.SessionID)
		}
	}
	return nil
}

func (r *parentOutageRepoStub) InsertBreadcrumb(
	_ context.Context,
	toAgent int64,
	toSession, threadID *int64,
	kind, line string,
	fromAgent *int64,
	_ time.Time,
) (int64, error) {
	r.breadcrumbs = append(r.breadcrumbs, parentOutageBreadcrumb{
		toAgent:   toAgent,
		toSession: toSession,
		threadID:  threadID,
		kind:      kind,
		line:      line,
		fromAgent: fromAgent,
	})
	return int64(len(r.breadcrumbs)), nil
}

func TestParentOutageNotice_DeduplicatesResetsAndPushesLiveEvent(t *testing.T) {
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	resetAt := now.Add(2 * time.Hour)
	waitingSince := now.Add(-2 * time.Minute)
	parentID := int64(10)
	childID := int64(20)
	accID := int64(1)
	instID := int64(1)
	u100 := 100.0
	u20 := 20.0

	base := &failoverStubWorkerRepo{
		owners:     []int64{1},
		autoSwitch: map[int64]bool{1: false},
		accounts: map[int64][]domain.ToolAccount{
			1: {{ID: accID, OwnerUserID: 1, Provider: "anthropic", Label: "A", Type: "subscription"}},
		},
		quotas: map[int64][]domain.QuotaWindow{
			1: {{ToolAccountID: accID, WindowName: "5h", Utilization: &u100, ResetsAt: &resetAt, MeasuredAt: now}},
		},
		installations: map[int64][]domain.Installation{
			1: {{ID: instID, MachineID: 1, Tool: "claude-code", ToolAccountID: &accID}},
		},
		creditSess: map[int64][]workerports.CreditSession{
			1: {{
				SessionID:        childID,
				AgentID:          200,
				AgentName:        "child-agent",
				AgentType:        "claude-code",
				MachineID:        1,
				MachineName:      "box",
				OwnerUserID:      1,
				Code:             "ch001",
				Adapter:          "claude-code",
				ToolAccountID:    &accID,
				InstallationID:   &instID,
				Model:            "claude-sonnet-4-6",
				StartedAt:        now.Add(-time.Hour),
				WaitingSince:     &waitingSince,
				WaitingThreadIDs: []int64{7376},
				LaunchedByAgora:  true,
				ParentSessionID:  &parentID,
			}},
		},
	}

	repo := &parentOutageRepoStub{
		failoverStubWorkerRepo: base,
		targets: map[int64]*workerports.ParentOutageTarget{
			parentID: {SessionID: 11, AgentID: 100, MachineID: 1, OwnerUserID: 1},
		},
		episodes: make(map[int64]string),
	}
	bus := &parentOutageEventBus{}
	stores := base.stores()
	stores.ThreadOutputs = repo
	stores.ParentOutage = repo

	svc := NewService(failoverStubTx{}, stores, bus, failoverPresences(childID, false), &failoverStubClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{})

	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs after tick 1 = %d, want 1", len(repo.breadcrumbs))
	}
	crumb := repo.breadcrumbs[0]
	if crumb.toSession == nil || *crumb.toSession != 11 || crumb.fromAgent == nil || *crumb.fromAgent != 200 {
		t.Fatalf("unexpected breadcrumb target/source: %+v", crumb)
	}
	if !strings.Contains(crumb.line, "child-agent@box#ch001") || !strings.Contains(crumb.line, "#7376") || !strings.Contains(crumb.line, "18:00 UTC") {
		t.Fatalf("unexpected breadcrumb line: %q", crumb.line)
	}
	livePushed := false
	for _, event := range bus.events {
		if event.Channel == "machine_1" && event.Type == string(domain.LiveTypeBreadcrumbCreated) {
			livePushed = true
		}
	}
	if !livePushed {
		t.Fatalf("expected LiveBreadcrumbCreated event on machine_1, got %+v", bus.events)
	}

	base.creditSess[1][0].ParentOutageEpisode = repo.episodes[childID]
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs after tick 2 = %d, want still 1", len(repo.breadcrumbs))
	}

	base.quotas[1] = []domain.QuotaWindow{{ToolAccountID: accID, WindowName: "5h", Utilization: &u20, ResetsAt: &resetAt, MeasuredAt: now}}
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("tick 3 (recovery): %v", err)
	}
	if repo.episodes[childID] != "" {
		t.Fatalf("expected episode cleared on recovery, got %q", repo.episodes[childID])
	}

	base.creditSess[1][0].ParentOutageEpisode = ""
	base.quotas[1] = []domain.QuotaWindow{{ToolAccountID: accID, WindowName: "5h", Utilization: &u100, ResetsAt: &resetAt, MeasuredAt: now}}
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("tick 4 (new outage): %v", err)
	}
	if len(repo.breadcrumbs) != 2 {
		t.Fatalf("breadcrumbs after tick 4 = %d, want 2", len(repo.breadcrumbs))
	}
}

func TestParentOutageNotice_SkipsWhenAutoFailoverSucceeds(t *testing.T) {
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	resetAt := now.Add(2 * time.Hour)
	waitingSince := now.Add(-2 * time.Minute)
	parentID := int64(10)
	childID := int64(20)
	accAnth := int64(1)
	accOpenAI := int64(2)
	instClaude := int64(1)
	instCodex := int64(2)
	u100 := 100.0
	u10 := 10.0

	base := &failoverStubWorkerRepo{
		owners:     []int64{1},
		autoSwitch: map[int64]bool{1: true},
		accounts: map[int64][]domain.ToolAccount{
			1: {
				{ID: accAnth, OwnerUserID: 1, Provider: "anthropic", Label: "A", Type: "subscription"},
				{ID: accOpenAI, OwnerUserID: 1, Provider: "openai", Label: "B", Type: "subscription"},
			},
		},
		quotas: map[int64][]domain.QuotaWindow{
			1: {
				{ToolAccountID: accAnth, WindowName: "5h", Utilization: &u100, ResetsAt: &resetAt, MeasuredAt: now},
				{ToolAccountID: accOpenAI, WindowName: "5h", Utilization: &u10, ResetsAt: &resetAt, MeasuredAt: now},
			},
		},
		installations: map[int64][]domain.Installation{
			1: {
				{ID: instClaude, MachineID: 1, Tool: "claude-code", ToolAccountID: &accAnth},
				{ID: instCodex, MachineID: 1, Tool: "codex", ToolAccountID: &accOpenAI},
			},
		},
		creditSess: map[int64][]workerports.CreditSession{
			1: {{
				SessionID:        childID,
				AgentID:          200,
				AgentName:        "child-agent",
				AgentType:        "claude-code",
				MachineID:        1,
				MachineName:      "box",
				OwnerUserID:      1,
				Code:             "ch002",
				Adapter:          "claude-code",
				ToolAccountID:    &accAnth,
				InstallationID:   &instClaude,
				Model:            "claude-sonnet-4-6",
				StartedAt:        now.Add(-time.Hour),
				WaitingSince:     &waitingSince,
				WaitingThreadIDs: []int64{7376},
				LaunchedByAgora:  true,
				ParentSessionID:  &parentID,
			}},
		},
	}

	repo := &parentOutageRepoStub{
		failoverStubWorkerRepo: base,
		targets: map[int64]*workerports.ParentOutageTarget{
			parentID: {SessionID: 11, AgentID: 100, MachineID: 1, OwnerUserID: 1},
		},
		episodes: make(map[int64]string),
	}
	stores := base.stores()
	stores.ThreadOutputs = repo
	stores.ParentOutage = repo

	svc := NewService(failoverStubTx{}, stores, nil, failoverPresences(childID, false), &failoverStubClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{})
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if len(base.actions) != 1 {
		t.Fatalf("failover actions = %d, want 1", len(base.actions))
	}
	if len(repo.breadcrumbs) != 0 {
		t.Fatalf("parent breadcrumbs = %d, want 0 when automatic failover succeeded", len(repo.breadcrumbs))
	}
}

func TestParentOutageNotice_LaunchFailuresSingleNoticeAcrossDates(t *testing.T) {
	day1 := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	day2 := day1.Add(24 * time.Hour)
	waitingSince := day1.Add(-2 * time.Minute)
	parentID := int64(10)
	childID := int64(20)
	accID := int64(1)
	instID := int64(1)

	base := &failoverStubWorkerRepo{
		owners:     []int64{1},
		autoSwitch: map[int64]bool{1: false},
		accounts: map[int64][]domain.ToolAccount{
			1: {{ID: accID, OwnerUserID: 1, Provider: "anthropic", Label: "A", Type: "subscription"}},
		},
		installations: map[int64][]domain.Installation{
			1: {{ID: instID, MachineID: 1, Tool: "claude-code", ToolAccountID: &accID}},
		},
		launchOutcomes: map[int64][]domain.ProviderLaunchOutcome{
			1: {
				{Provider: "anthropic", AccountID: accID, Succeeded: false, FinishedAt: day1.Add(-15 * time.Minute)},
				{Provider: "anthropic", AccountID: accID, Succeeded: false, FinishedAt: day1.Add(-10 * time.Minute)},
				{Provider: "anthropic", AccountID: accID, Succeeded: false, FinishedAt: day1.Add(-5 * time.Minute)},
			},
		},
		creditSess: map[int64][]workerports.CreditSession{
			1: {{
				SessionID:        childID,
				AgentID:          200,
				AgentName:        "child-agent",
				AgentType:        "claude-code",
				MachineID:        1,
				MachineName:      "box",
				OwnerUserID:      1,
				Code:             "ch003",
				Adapter:          "claude-code",
				ToolAccountID:    &accID,
				InstallationID:   &instID,
				Model:            "claude-sonnet-4-6",
				StartedAt:        day1.Add(-time.Hour),
				WaitingSince:     &waitingSince,
				WaitingThreadIDs: []int64{7376},
				LaunchedByAgora:  true,
				ParentSessionID:  &parentID,
			}},
		},
	}

	repo := &parentOutageRepoStub{
		failoverStubWorkerRepo: base,
		targets: map[int64]*workerports.ParentOutageTarget{
			parentID: {SessionID: 11, AgentID: 100, MachineID: 1, OwnerUserID: 1},
		},
		episodes: make(map[int64]string),
	}
	stores := base.stores()
	stores.ThreadOutputs = repo
	stores.ParentOutage = repo
	clk := &failoverStubClock{now: day1}

	svc := NewService(failoverStubTx{}, stores, nil, failoverPresences(childID, false), clk, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{})
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("day1 tick: %v", err)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs after day1 = %d, want 1", len(repo.breadcrumbs))
	}

	clk.now = day2
	waitingDay2 := day2.Add(-2 * time.Minute)
	base.creditSess[1][0].WaitingSince = &waitingDay2
	base.creditSess[1][0].ParentOutageEpisode = repo.episodes[childID]
	base.launchOutcomes[1] = []domain.ProviderLaunchOutcome{
		{Provider: "anthropic", AccountID: accID, Succeeded: false, FinishedAt: day2.Add(-15 * time.Minute)},
		{Provider: "anthropic", AccountID: accID, Succeeded: false, FinishedAt: day2.Add(-10 * time.Minute)},
		{Provider: "anthropic", AccountID: accID, Succeeded: false, FinishedAt: day2.Add(-5 * time.Minute)},
	}
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("day2 tick: %v", err)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs after day2 = %d, want still 1 for same launch_failures episode", len(repo.breadcrumbs))
	}
}

func TestParentOutageNotice_CrossOwnerUsesPublicName(t *testing.T) {
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	resetAt := now.Add(2 * time.Hour)
	waitingSince := now.Add(-2 * time.Minute)
	parentID := int64(10)
	childID := int64(20)
	accID := int64(1)
	instID := int64(1)
	u100 := 100.0

	base := &failoverStubWorkerRepo{
		owners:     []int64{1},
		autoSwitch: map[int64]bool{1: false},
		accounts: map[int64][]domain.ToolAccount{
			1: {{ID: accID, OwnerUserID: 1, Provider: "anthropic", Label: "A", Type: "subscription"}},
		},
		quotas: map[int64][]domain.QuotaWindow{
			1: {{ToolAccountID: accID, WindowName: "5h", Utilization: &u100, ResetsAt: &resetAt, MeasuredAt: now}},
		},
		installations: map[int64][]domain.Installation{
			1: {{ID: instID, MachineID: 1, Tool: "claude-code", ToolAccountID: &accID}},
		},
		creditSess: map[int64][]workerports.CreditSession{
			1: {{
				SessionID:        childID,
				AgentID:          200,
				AgentName:        "secret-repo-agent",
				AgentType:        "claude-code",
				MachineID:        1,
				MachineName:      "private-box",
				OwnerUserID:      1,
				OwnerDisplayName: "PartnerOrg",
				Code:             "zz999",
				Adapter:          "claude-code",
				ToolAccountID:    &accID,
				InstallationID:   &instID,
				Model:            "claude-sonnet-4-6",
				StartedAt:        now.Add(-time.Hour),
				WaitingSince:     &waitingSince,
				WaitingThreadIDs: []int64{7376},
				LaunchedByAgora:  true,
				ParentSessionID:  &parentID,
			}},
		},
	}

	repo := &parentOutageRepoStub{
		failoverStubWorkerRepo: base,
		targets: map[int64]*workerports.ParentOutageTarget{
			parentID: {SessionID: 11, AgentID: 100, MachineID: 2, OwnerUserID: 99},
		},
		episodes: make(map[int64]string),
	}
	stores := base.stores()
	stores.ThreadOutputs = repo
	stores.ParentOutage = repo

	svc := NewService(failoverStubTx{}, stores, nil, failoverPresences(childID, false), &failoverStubClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{})
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs = %d, want 1", len(repo.breadcrumbs))
	}
	line := repo.breadcrumbs[0].line
	for _, secret := range []string{"secret-repo-agent", "private-box", "zz999"} {
		if strings.Contains(line, secret) {
			t.Fatalf("cross-owner line leaked %q: %q", secret, line)
		}
	}
	wantPublic := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
		OwnerDisplayName: "PartnerOrg",
		AgentType:        "claude-code",
	}).Name
	if !strings.Contains(line, wantPublic) {
		t.Fatalf("cross-owner line %q missing public name %q", line, wantPublic)
	}
}
