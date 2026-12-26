package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type ovTestSessionsRepo struct {
	uiports.UIOverviewSessionsRepository
	sessions         []uiports.UIOverviewSessionRow
	ancestors        []uiports.UIOverviewSessionAncestor
	ancestorCalls    [][]int64
	threadCounts     []uiports.UIOverviewSessionThreadCountRow
	listSessionsHook func()
}

func (r *ovTestSessionsRepo) GetOverviewFirstMessageAt(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (r *ovTestSessionsRepo) ListOverviewWindowSeriesBuckets(context.Context, int64, time.Time, int, int) ([]uiports.UIOverviewSeriesBucket, error) {
	return nil, nil
}

func (r *ovTestSessionsRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	return nil, nil
}

func (r *ovTestSessionsRepo) ListOverviewSessions(context.Context, int64, time.Time, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionRow, error) {
	if r.listSessionsHook != nil {
		r.listSessionsHook()
	}
	return r.sessions, nil
}

func (r *ovTestSessionsRepo) ListOverviewSessionAncestors(_ context.Context, sessionIDs []int64) ([]uiports.UIOverviewSessionAncestor, error) {
	cp := append([]int64(nil), sessionIDs...)
	r.ancestorCalls = append(r.ancestorCalls, cp)
	return r.ancestors, nil
}

func (r *ovTestSessionsRepo) ListOverviewSessionThreadCounts(context.Context, int64, []int64, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	return r.threadCounts, nil
}

type ovTestWorkRepo struct {
	uiports.UIOverviewWorkRepository
}

func (r *ovTestWorkRepo) ListOverviewSessionWorkBuckets(context.Context, []int64, time.Time, int) ([]uiports.UIOverviewSessionWorkBucket, error) {
	return nil, nil
}

func (r *ovTestWorkRepo) ListOverviewLauncherNodes(context.Context, []int64) ([]uiports.UIOverviewLauncherNode, error) {
	return nil, nil
}

type ovTestActorsRepo struct {
	uiports.UIOverviewActorsRepository
	guests       []uiports.UIOverviewGuestRow
	guestVolumes []uiports.UIOverviewAgentThreadCountRow
	guestCalls   int
}

func (r *ovTestActorsRepo) ListOverviewHumans(context.Context, int64) ([]uiports.UIOverviewHumanRow, error) {
	return nil, nil
}

func (r *ovTestActorsRepo) ListOverviewHumanThreadCounts(context.Context, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	return nil, nil
}

func (r *ovTestActorsRepo) ListOverviewActiveGuests(context.Context, int64) ([]uiports.UIOverviewGuestRow, error) {
	return r.guests, nil
}

func (r *ovTestActorsRepo) ListHumanThreadParticipations(context.Context, []int64) ([]uiports.UIHumanThreadParticipation, error) {
	return nil, nil
}

func (r *ovTestActorsRepo) ListOverviewGuestVolumes(context.Context, []int64, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	r.guestCalls++
	return r.guestVolumes, nil
}

type ovTestThreadsRepo struct {
	uiports.UIOverviewThreadsRepository
	threads  []uiports.UIOverviewThreadRow
	messages []uiports.UIOverviewThreadMessageRow
}

func (r *ovTestThreadsRepo) ListOverviewThreads(context.Context, int64, time.Time, bool) ([]uiports.UIOverviewThreadRow, error) {
	return r.threads, nil
}

func (r *ovTestThreadsRepo) ListOverviewThreadMessages(context.Context, []int64, time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	return r.messages, nil
}

func (r *ovTestThreadsRepo) ListOverviewThreadLast3(context.Context, []int64) ([]uiports.UIOverviewLast3Row, error) {
	return nil, nil
}

type ovTestThreadMembersRepo struct {
	uiports.UIOverviewThreadMembersRepository
	meta uiports.UIOverviewThreadMeta
}

func (r *ovTestThreadMembersRepo) LoadOverviewThreadMeta(context.Context, []int64) (uiports.UIOverviewThreadMeta, error) {
	return r.meta, nil
}

type ovTestSharingRepo struct {
	uiports.UIOverviewSharingRepository
	avails      []uiports.UIOverviewAvailabilityRow
	userTeams   []uiports.UIOverviewUserTeamRow
	teamMembers []uiports.UIOverviewTeamMemberRow
	orgCounts   []uiports.UIOverviewOrgCountRow
}

func (r *ovTestSharingRepo) ListOverviewAvailabilities(context.Context, int64, time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	return r.avails, nil
}

func (r *ovTestSharingRepo) ListOverviewUserTeams(context.Context, int64) ([]uiports.UIOverviewUserTeamRow, error) {
	return r.userTeams, nil
}

func (r *ovTestSharingRepo) ListOverviewTeamMembers(context.Context, []int64) ([]uiports.UIOverviewTeamMemberRow, error) {
	return r.teamMembers, nil
}

func (r *ovTestSharingRepo) ListOverviewOrgCounts(context.Context, []int64) ([]uiports.UIOverviewOrgCountRow, error) {
	return r.orgCounts, nil
}

type ovTestTeamContexts struct {
	ports.TeamContextRepository
	tags  map[int64][]string
	calls [][]int64
}

func (r *ovTestTeamContexts) TeamContextTagsByIDs(_ context.Context, teamIDs []int64) (map[int64][]string, error) {
	r.calls = append(r.calls, append([]int64(nil), teamIDs...))
	out := make(map[int64][]string)
	for _, id := range teamIDs {
		if t, ok := r.tags[id]; ok {
			out[id] = t
		}
	}
	return out, nil
}

type ovTestViews struct {
	viewsStub
	persistedCalls  [][]int64
	requestedCalls  [][]int64
	requestedLevels map[int64]string
	spacesCalls     [][]int64
	spacesBySession map[int64]domain.SpaceSet
}

func (v *ovTestViews) ListPersistedUserActivity(_ context.Context, userIDs []int64) (map[int64]time.Time, error) {
	v.persistedCalls = append(v.persistedCalls, append([]int64(nil), userIDs...))
	return map[int64]time.Time{}, nil
}

func (v *ovTestViews) LoadOverviewRequestedLevels(_ context.Context, sessionIDs []int64) map[int64]string {
	v.requestedCalls = append(v.requestedCalls, append([]int64(nil), sessionIDs...))
	return v.requestedLevels
}

func (v *ovTestViews) LoadOverviewSessionSpaces(_ context.Context, _ int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	v.spacesCalls = append(v.spacesCalls, append([]int64(nil), sessionIDs...))
	return v.spacesBySession, nil
}

type ovTestInstallations struct {
	declaredCalls [][]int64
	outageCalls   [][]int64
}

func (s *ovTestInstallations) ListInstallationsDeclaredModels(_ context.Context, machineIDs []int64) []httpx.DeclaredModelsRow {
	s.declaredCalls = append(s.declaredCalls, append([]int64(nil), machineIDs...))
	return nil
}

func (s *ovTestInstallations) ListActiveToolOutages(_ context.Context, machineIDs []int64, _ time.Time) ([]domain.ToolOutage, error) {
	s.outageCalls = append(s.outageCalls, append([]int64(nil), machineIDs...))
	return nil, nil
}

type ovTestOrchestration struct {
	answerCalls   [][]int64
	overrideCalls [][]int64
	choiceCalls   [][]int64
}

func (o *ovTestOrchestration) GetDeliverySessionStates(_ context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error) {
	o.answerCalls = append(o.answerCalls, append([]int64(nil), sessionIDs...))
	return map[int64]domain.DeliverySessionState{}, nil
}

func (o *ovTestOrchestration) ListUserLevelOverridesByOwners(_ context.Context, ownerUserIDs []int64) (map[int64][]domain.UserLevelOverride, error) {
	o.overrideCalls = append(o.overrideCalls, append([]int64(nil), ownerUserIDs...))
	return map[int64][]domain.UserLevelOverride{}, nil
}

func (o *ovTestOrchestration) ListUserLevelModelChoicesByOwners(_ context.Context, ownerUserIDs []int64) (map[int64][]domain.LevelModelChoice, error) {
	o.choiceCalls = append(o.choiceCalls, append([]int64(nil), ownerUserIDs...))
	return map[int64][]domain.LevelModelChoice{}, nil
}

func TestOverviewSessionFoldsAndLevelsSkipRedundantReads(t *testing.T) {
	clk := ports.NewFakeClock(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
	sessRepo := &ovTestSessionsRepo{
		ancestors: []uiports.UIOverviewSessionAncestor{{ID: 10, Code: "c10"}},
	}
	svc := uiapp.NewService(uiapp.Stores{OverviewSessions: sessRepo}, clk, "test")
	views := &ovTestViews{requestedLevels: map[int64]string{21: "high"}}
	orch := &ovTestOrchestration{}
	h := NewHandler(Deps{
		Clock: clk,
		UI:    svc,
		Reads: &httpx.ReadModel{Clock: clk, UI: views, Orchestration: orch},
	})

	sList := []overviewSessRow{
		{id: 11, code: "c11", relaunchOf: ptrInt64(10)},
		{id: 20, code: "c20"},
		{id: 21, code: "c21", relaunchOf: ptrInt64(20)},
	}
	codeToHead := make(map[string]string)
	fold, codeByID := h.loadOverviewSessionFolds(context.Background(), sList, []int64{11, 20, 21}, codeToHead)
	if len(sessRepo.ancestorCalls) != 1 || !reflect.DeepEqual(sessRepo.ancestorCalls[0], []int64{10}) {
		t.Fatalf("ancestorCalls = %v, want [[10]]", sessRepo.ancestorCalls)
	}
	if codeByID[10] != "c10" || codeToHead["c20"] != "c21" || fold.Head[20] != 21 {
		t.Fatalf("unexpected fold/codes: codeByID=%v codeToHead=%v fold.Head=%v", codeByID, codeToHead, fold.Head)
	}

	sessRepo.ancestorCalls = nil
	inWindow := []overviewSessRow{{id: 20, code: "c20"}, {id: 21, code: "c21", relaunchOf: ptrInt64(20)}}
	h.loadOverviewSessionFolds(context.Background(), inWindow, []int64{20, 21}, make(map[string]string))
	if len(sessRepo.ancestorCalls) != 0 {
		t.Fatalf("expected zero ancestor calls when all predecessors in sList, got %v", sessRepo.ancestorCalls)
	}

	model := "claude-opus-4-6"
	bNoModel := &overviewSessionBuild{actor: domain.Actor{UserID: 7}, fold: fold}
	h.loadOverviewSessionLevelData(context.Background(), bNoModel, []overviewSessRow{
		{id: 20, ownerUserID: 7, model: &model},
		{id: 11, ownerUserID: 9, model: &model},
		{id: 21, ownerUserID: 7},
	})
	if len(orch.overrideCalls) != 0 || len(orch.choiceCalls) != 0 {
		t.Fatalf("expected no owner level calls without owned head model, got overrides=%v choices=%v", orch.overrideCalls, orch.choiceCalls)
	}
	if len(views.requestedCalls) != 1 || !reflect.DeepEqual(views.requestedCalls[0], []int64{11, 21}) {
		t.Fatalf("requestedCalls = %v, want [[11 21]]", views.requestedCalls)
	}

	bWithModel := &overviewSessionBuild{actor: domain.Actor{UserID: 7}, fold: fold}
	h.loadOverviewSessionLevelData(context.Background(), bWithModel, []overviewSessRow{
		{id: 20, ownerUserID: 7},
		{id: 21, ownerUserID: 7, model: &model},
	})
	if len(orch.overrideCalls) != 1 || !reflect.DeepEqual(orch.overrideCalls[0], []int64{7}) {
		t.Fatalf("overrideCalls = %v, want [[7]]", orch.overrideCalls)
	}
	if len(orch.choiceCalls) != 1 || !reflect.DeepEqual(orch.choiceCalls[0], []int64{7}) {
		t.Fatalf("choiceCalls = %v, want [[7]]", orch.choiceCalls)
	}
}

func TestOverviewSessionSideDataEndedVsHibernated(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	endedAt := now.Add(-15 * time.Minute)
	clk := ports.NewFakeClock(now)
	inst := &ovTestInstallations{}
	orch := &ovTestOrchestration{}
	h := NewHandler(Deps{
		Clock: clk,
		Reads: &httpx.ReadModel{Clock: clk, Sessions: inst, Orchestration: orch},
	})

	var listening, busy, silent int
	b := &overviewSessionBuild{
		actor: domain.Actor{UserID: 7}, now: now,
		listening: &listening, busy: &busy, silent: &silent,
	}
	sList := []overviewSessRow{
		{id: 1, machineID: 101, ownerUserID: 7, code: "ended", endedAt: &endedAt, lastSeenAt: endedAt},
		{id: 2, machineID: 102, ownerUserID: 7, code: "hib", endedAt: &endedAt, hibernated: true, lastSeenAt: endedAt},
		{id: 3, machineID: 103, ownerUserID: 99, code: "foreign", lastSeenAt: now},
	}
	h.loadOverviewSessionSideData(context.Background(), b, sList, []int64{1, 2, 3})

	if !reflect.DeepEqual(inst.declaredCalls, [][]int64{{101, 102}}) {
		t.Fatalf("declaredCalls = %v, want [[101 102]] (owned only)", inst.declaredCalls)
	}
	if !reflect.DeepEqual(inst.outageCalls, [][]int64{{102, 103}}) {
		t.Fatalf("outageCalls = %v, want [[102 103]] (hibernated+live only)", inst.outageCalls)
	}
	if !reflect.DeepEqual(orch.answerCalls, [][]int64{{2, 3}}) {
		t.Fatalf("answerCalls = %v, want [[2 3]] (ended non-hibernated skipped)", orch.answerCalls)
	}

	endedEntry := b.buildOverviewSessionEntry(sList[0])
	if endedEntry.State != domain.SessionStateEnded {
		t.Fatalf("ended session state = %q, want %q", endedEntry.State, domain.SessionStateEnded)
	}
	if listening != 0 || busy != 0 || silent != 0 {
		t.Fatalf("ended/non-live build counters = %d/%d/%d, want 0/0/0", listening, busy, silent)
	}
}

func TestOverviewReadCacheGuestsAndContexts(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	teamCtx := &ovTestTeamContexts{tags: map[int64][]string{10: {"work"}}}
	views := &ovTestViews{
		spacesBySession: map[int64]domain.SpaceSet{1: {Keys: []string{"work"}}},
	}
	actorsRepo := &ovTestActorsRepo{
		guests: []uiports.UIOverviewGuestRow{
			{AgentID: 50, Handle: "g1@box", Name: "g1", Machine: "box", DisplayName: "g1", ThreadID: 100, AgentLastSeenAt: now},
			{AgentID: 51, Handle: "g2@box", Name: "g2", Machine: "box", DisplayName: "g2", ThreadID: 101, AgentLastSeenAt: now},
		},
		guestVolumes: []uiports.UIOverviewAgentThreadCountRow{{AgentID: 50, ThreadID: 100, Count: 4, Recent: 2}},
	}
	svc := uiapp.NewService(uiapp.Stores{OverviewActors: actorsRepo}, clk, "test")
	h := NewHandler(Deps{
		Clock: clk,
		UI:    svc,
		Reads: &httpx.ReadModel{
			Clock:           clk,
			UI:              views,
			Teams:           teamCtx,
			PresenceTracker: httpx.NewUserPresenceTracker(),
		},
	})

	cache := newOverviewReadCache()
	tags1, err := cache.loadTeamTags(context.Background(), h, []int64{10, 10, 20})
	if err != nil {
		t.Fatal(err)
	}
	tags2, err := cache.loadTeamTags(context.Background(), h, []int64{10, 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(teamCtx.calls) != 1 || !reflect.DeepEqual(teamCtx.calls[0], []int64{10, 20}) || len(tags1[10]) != 1 || len(tags2[10]) != 1 {
		t.Fatalf("team tag dedupe failed: calls=%v tags1=%v tags2=%v", teamCtx.calls, tags1, tags2)
	}

	_ = cache.loadUserPresence(context.Background(), h, []int64{7, 7, 8})
	_ = cache.loadUserPresence(context.Background(), h, []int64{7, 8})
	if len(views.persistedCalls) != 1 || !reflect.DeepEqual(views.persistedCalls[0], []int64{7, 8}) {
		t.Fatalf("user presence dedupe failed: calls=%v", views.persistedCalls)
	}

	sessions := []OverviewSession{
		{SessionID: 1, Code: "mine", IsMine: true, handoffSessionIDs: []int64{1}},
		{SessionID: 2, Code: "foreign", IsMine: false, Threads: []overviewSessionThread{{ThreadID: 100}}},
	}
	contexts := map[int64]httpx.ThreadContext{100: {Spaces: domain.SpaceSet{Keys: []string{"work"}}}}
	h.addOverviewSessionContexts(context.Background(), 7, sessions, contexts, map[string][]int64{}, uiapp.NewUnreadParts(nil))
	if len(views.spacesCalls) != 1 || !reflect.DeepEqual(views.spacesCalls[0], []int64{1, 1}) {
		t.Fatalf("spacesCalls = %v, want only owned session [1 1]", views.spacesCalls)
	}
	if !reflect.DeepEqual(sessions[1].Spaces, []string{"work"}) {
		t.Fatalf("foreign session spaces = %v, want [work]", sessions[1].Spaces)
	}

	guests := []overviewGuest{
		{AgentID: 50, ThreadID: 100},
		{AgentID: 51, ThreadID: 101},
	}
	h.addGuestVolumes(context.Background(), guests, now.Add(-time.Hour), now.Add(-10*time.Minute))
	if actorsRepo.guestCalls != 1 || guests[0].Messages != 4 || guests[0].Recent != 2 || len(guests[0].Threads) != 1 || guests[1].Messages != 0 {
		t.Fatalf("unexpected guest volumes: calls=%d guests=%+v", actorsRepo.guestCalls, guests)
	}
}

func TestOverviewStageTimerMarksEachStageOnce(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	sessRepo := &ovTestSessionsRepo{
		listSessionsHook: func() {
			time.Sleep(httpx.SlowRequestThreshold + 10*time.Millisecond)
		},
	}
	svc := uiapp.NewService(uiapp.Stores{
		OverviewSessions:      sessRepo,
		OverviewWork:          &ovTestWorkRepo{},
		OverviewActors:        &ovTestActorsRepo{},
		OverviewThreads:       &ovTestThreadsRepo{},
		OverviewThreadMembers: &ovTestThreadMembersRepo{},
		OverviewSharing:       &ovTestSharingRepo{},
	}, clk, "test")
	h := NewHandler(Deps{
		Clock:   clk,
		DBReady: true,
		UI:      svc,
		Reads:   &httpx.ReadModel{Clock: clk, UI: &ovTestViews{}, Teams: &ovTestTeamContexts{}, PresenceTracker: httpx.NewUserPresenceTracker()},
	})

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mw := httpx.RequestIDMiddleware(httpx.ObservabilityMiddleware(logger, nil, nil, nil)(http.HandlerFunc(h.handleUIOverview)))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, operatorRequest("/api/v3/ui/overview?window_h=3"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	line := logs.String()
	for _, stage := range []string{"window_series", "repo_colors", "sessions", "threads", "humans", "guests_sharing"} {
		key := "stage_" + stage + "_ms="
		if got := strings.Count(line, key); got != 1 {
			t.Fatalf("stage %s count = %d, want 1 in log:\n%s", stage, got, line)
		}
	}
	if strings.Contains(line, "stage_sessions_ms=0 ") {
		t.Fatalf("stage_sessions_ms was zeroed out in log:\n%s", line)
	}
}

func TestOverviewBuildAssemblyJSONParity(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	endedAt := now.Add(-20 * time.Minute)
	clk := ports.NewFakeClock(now)
	teamID := int64(10)
	model := "claude-opus-4-6"

	sessRepo := &ovTestSessionsRepo{
		sessions: []uiports.UIOverviewSessionRow{
			{ID: 1, AgentID: 11, MachineID: 101, OwnerUserID: 7, OwnerDisplayName: "Owner", Code: "h0", EndedAt: &endedAt, LastSeenAt: endedAt, StartedAt: endedAt.Add(-time.Hour)},
			{ID: 2, AgentID: 11, MachineID: 101, OwnerUserID: 7, OwnerDisplayName: "Owner", Code: "h1", RelaunchOf: ptrInt64(1), Model: &model, LastSeenAt: now, StartedAt: now.Add(-10 * time.Minute)},
			{ID: 3, AgentID: 12, MachineID: 102, OwnerUserID: 7, OwnerDisplayName: "Owner", Code: "hib1", EndedAt: &endedAt, Hibernated: true, HandoffState: string(domain.HandoffStateHibernated), LastSeenAt: endedAt, StartedAt: endedAt.Add(-time.Hour)},
			{ID: 4, AgentID: 13, MachineID: 201, OwnerUserID: 9, OwnerDisplayName: "Ann", Code: "for1", AgentType: "codex", LastSeenAt: now, StartedAt: now.Add(-5 * time.Minute)},
		},
		threadCounts: []uiports.UIOverviewSessionThreadCountRow{{SessionID: 2, ThreadID: 100, Count: 3, Recent: 1}},
	}
	threadsRepo := &ovTestThreadsRepo{
		threads:  []uiports.UIOverviewThreadRow{{ID: 100, Subject: "Shared", State: domain.ThreadStateOpen, Type: "team", Scope: "team", TeamID: &teamID, TeamVisibility: "team", TeamName: "pro", OrgName: "Acme", LastActivityAt: now}},
		messages: []uiports.UIOverviewThreadMessageRow{{ThreadID: 100, CreatedAt: now.Add(-time.Minute), SessionCode: "h1", OwnerUserID: 7, OwnerDisplayName: "Owner"}},
	}
	sharingRepo := &ovTestSharingRepo{
		userTeams:   []uiports.UIOverviewUserTeamRow{{ID: teamID, Name: "pro", OrgID: 1, OrgName: "Acme"}},
		teamMembers: []uiports.UIOverviewTeamMemberRow{{TeamID: teamID, UserID: 7, DisplayName: "Owner", HasMachine: true}},
		orgCounts:   []uiports.UIOverviewOrgCountRow{{ID: 1, Name: "Acme", MemberCount: 1, TeamCount: 1}},
	}
	actorsRepo := &ovTestActorsRepo{
		guests:       []uiports.UIOverviewGuestRow{{AgentID: 50, Handle: "g@box", Name: "g", Machine: "box", DisplayName: "g", ThreadID: 100, AgentLastSeenAt: now}},
		guestVolumes: []uiports.UIOverviewAgentThreadCountRow{{AgentID: 50, ThreadID: 100, Count: 2, Recent: 1}},
	}
	views := &ovTestViews{spacesBySession: map[int64]domain.SpaceSet{1: {Keys: []string{"work"}}, 2: {Keys: []string{"work"}}, 3: {Keys: []string{"personal"}}}}
	teamCtx := &ovTestTeamContexts{tags: map[int64][]string{teamID: {"work"}}}

	svc := uiapp.NewService(uiapp.Stores{
		OverviewSessions:      sessRepo,
		OverviewWork:          &ovTestWorkRepo{},
		OverviewActors:        actorsRepo,
		OverviewThreads:       threadsRepo,
		OverviewThreadMembers: &ovTestThreadMembersRepo{},
		OverviewSharing:       sharingRepo,
	}, clk, "test")
	h := NewHandler(Deps{
		Clock:   clk,
		DBReady: true,
		UI:      svc,
		Reads: &httpx.ReadModel{
			Clock:           clk,
			UI:              views,
			Teams:           teamCtx,
			Orchestration:   &ovTestOrchestration{},
			Sessions:        &ovTestInstallations{},
			PresenceTracker: httpx.NewUserPresenceTracker(),
			LoadContexts: func(context.Context, int64, []int64) map[int64]httpx.ThreadContext {
				return map[int64]httpx.ThreadContext{100: {Spaces: domain.SpaceSet{Keys: []string{"work"}}}}
			},
		},
	})

	resp := h.buildUIOverviewJSON(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 7}, 3)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	win := decoded["window"].(map[string]any)
	sessions := win["sessions"].([]any)
	if len(sessions) != 3 {
		t.Fatalf("sessions len = %d (expected folded h1, hib1, for1), raw=%s", len(sessions), raw)
	}
	s0 := sessions[0].(map[string]any)
	if s0["code"] != "h1" || s0["handed_off"] != float64(1) || s0["chain"] != "h0" || s0["messages"] != float64(3) {
		t.Fatalf("folded session mismatch: %v", s0)
	}
	s1 := sessions[1].(map[string]any)
	if s1["code"] != "hib1" || s1["hibernated"] != true || s1["state"] != string(domain.SessionStateHibernated) {
		t.Fatalf("hibernated session mismatch: %v", s1)
	}
	if len(win["guests"].([]any)) != 1 || !decoded["sharing"].(map[string]any)["active"].(bool) {
		t.Fatalf("guests/sharing mismatch: %s", raw)
	}
}
