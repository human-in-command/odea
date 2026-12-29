package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	sessionapp "odea/server/internal/app/session"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type pulseTestSessionRepo struct {
	sessionports.SessionPulseRepository
	sessionports.SessionSupportRepository
	agents                   []sessionports.PulseAgentRow
	openSessions             []sessionports.PulseOpenSessionRow
	ancestors                []sessionports.PulseSessionAncestorRow
	threads                  map[int64]sessionports.PulseLaunchThreadRow
	callerOpenThreadSessions []int64
	mu                       sync.Mutex
	queriedThreadID          []int64
	threadFilters            []int64
	lineageSeeds             []int64
}

func (r *pulseTestSessionRepo) ListPulseAgents(_ context.Context, _, threadID int64) ([]sessionports.PulseAgentRow, error) {
	r.mu.Lock()
	r.threadFilters = append(r.threadFilters, threadID)
	r.mu.Unlock()
	return r.agents, nil
}
func (r *pulseTestSessionRepo) ListPulseAgentThreadPairs(context.Context, []int64, int64) ([]sessionports.PulseAgentThreadPair, error) {
	return nil, nil
}
func (r *pulseTestSessionRepo) ListPulseEndedSessionPairs(context.Context, []int64, int64) ([]sessionports.PulseAgentSessionPair, error) {
	return nil, nil
}
func (r *pulseTestSessionRepo) ListPulseOpenSessions(_ context.Context, _ []int64, _, threadID int64) ([]sessionports.PulseOpenSessionRow, error) {
	r.mu.Lock()
	r.threadFilters = append(r.threadFilters, threadID)
	r.mu.Unlock()
	return r.openSessions, nil
}
func (r *pulseTestSessionRepo) ListPulseSessionAncestors(_ context.Context, sessionIDs []int64, _ int64) ([]sessionports.PulseSessionAncestorRow, error) {
	r.mu.Lock()
	r.lineageSeeds = append(r.lineageSeeds, sessionIDs...)
	r.mu.Unlock()
	return r.ancestors, nil
}
func (r *pulseTestSessionRepo) ListPulseLaunchThreads(_ context.Context, threadIDs []int64) ([]sessionports.PulseLaunchThreadRow, error) {
	r.mu.Lock()
	r.queriedThreadID = append(r.queriedThreadID, threadIDs...)
	r.mu.Unlock()
	var out []sessionports.PulseLaunchThreadRow
	for _, tid := range threadIDs {
		if row, ok := r.threads[tid]; ok {
			out = append(out, row)
		}
	}
	return out, nil
}
func (r *pulseTestSessionRepo) ListInstallationsDeclaredModels(context.Context, []int64) ([]sessionports.MachineDeclaredModelsRow, error) {
	return nil, nil
}
func (r *pulseTestSessionRepo) ListActiveToolOutages(context.Context, []int64) ([]sessionports.ActiveToolOutageRow, error) {
	return nil, nil
}
func (r *pulseTestSessionRepo) ListPulseCallerOpenThreadSessionIDs(context.Context, int64, int64, int64, []int64) ([]int64, error) {
	return r.callerOpenThreadSessions, nil
}

type pulseTestContentRepo struct {
	contentports.ThreadScopeRepository
	userMember    map[int64]bool
	summaries     map[int64]domain.ThreadSummary
	teamScope     map[int64]bool
	participantIn map[int64]bool
}

func (r *pulseTestContentRepo) IsUserThreadMember(_ context.Context, threadID, _ int64) (bool, error) {
	return r.userMember[threadID], nil
}
func (r *pulseTestContentRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	if s, ok := r.summaries[threadID]; ok {
		return s, nil
	}
	return domain.ThreadSummary{}, domain.ErrNotFound
}
func (r *pulseTestContentRepo) HasSessionTeamThreadScope(_ context.Context, threadID, _, _ int64, _ *int64) (bool, error) {
	return r.teamScope[threadID], nil
}
func (r *pulseTestContentRepo) IsThreadParticipant(_ context.Context, threadID, _ int64) (bool, error) {
	return r.participantIn[threadID], nil
}

type pulseTestUIRepo struct {
	index *domain.ProjectIndex
	rows  []httpx.SessionProjectRow
}

func (r *pulseTestUIRepo) LoadProjectIndex(context.Context, int64) (*domain.ProjectIndex, error) {
	if r.index == nil {
		return domain.NewProjectIndex(nil, nil, nil, nil), nil
	}
	return r.index, nil
}
func (r *pulseTestUIRepo) ListSessionProjectRows(context.Context, []int64) ([]httpx.SessionProjectRow, error) {
	return r.rows, nil
}

type pulseTestPubNames struct {
	names map[int64]domain.PublicAgentName
}

func (r *pulseTestPubNames) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return r.names
}
func (r *pulseTestPubNames) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

func newPulseTestHandler(clk ports.Clock, repo *pulseTestSessionRepo) *Handler {
	return NewHandler(Deps{
		Clock:                       clk,
		Reads:                       &httpx.ReadModel{Clock: clk},
		Sessions:                    sessionapp.NewService(nil, sessionapp.Stores{Pulse: repo, Support: repo}, nil, clk, "test"),
		LoadSessionSpaces:           noSessionSpaces,
		PulseForeignSessionsVisible: allForeignSessionsVisible,
	})
}

func callPulseHandler(t *testing.T, rt *Handler, actor domain.Actor, path string) (int, pulseResponseJSON, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	rt.handlePulseParity(rec, req)
	var body pulseResponseJSON
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal pulse response: %v (raw=%s)", err, rec.Body.String())
		}
	}
	return rec.Code, body, rec.Body.String()
}

func TestHandlePulseTrees_RedactsUnreadableThreadsAndLaunchers(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	goal10 := "Ship pulse trees"
	secretGoal := "Secret Goal"
	tid10 := int64(10)
	tid99 := int64(99)
	unreadableLauncherSess := int64(888)

	sessRepo := &pulseTestSessionRepo{
		agents: []sessionports.PulseAgentRow{
			{ID: 1, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev1", Machine: "box", AgentType: "claude-code", Handle: "dev1@box", CreatedAt: now, LastSeenAt: now},
			{ID: 2, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev2", Machine: "box", AgentType: "claude-code", Handle: "dev2@box", CreatedAt: now, LastSeenAt: now},
		},
		openSessions: []sessionports.PulseOpenSessionRow{
			{
				AgentID: 1, SessionID: 101, Code: "c101", Role: "Builder", StartedAt: now, LastSeenAt: now,
				WakeMode: domain.WakeModePush, LaunchRequesterKind: "human", LaunchRequesterHandle: "louis@odea",
				LaunchThreadID: &tid10,
			},
			{
				AgentID: 2, SessionID: 102, Code: "c102", Role: "Worker", StartedAt: now, LastSeenAt: now,
				WakeMode: domain.WakeModePush, LaunchRequesterKind: "agent",
				LaunchRequesterSessID: &unreadableLauncherSess,
				LaunchRequesterHandle: "priv@secret-box",
				LaunchThreadID:        &tid99,
			},
		},
		threads: map[int64]sessionports.PulseLaunchThreadRow{
			10: {ThreadID: 10, Subject: "Build #1276", Goal: &goal10},
			99: {ThreadID: 99, Subject: "Secret Thread", Goal: &secretGoal},
		},
	}
	contentRepo := &pulseTestContentRepo{
		userMember: map[int64]bool{10: true, 99: false},
	}
	clk := ports.NewFakeClock(now)
	content := contentapp.NewService(nil, contentapp.Stores{Threads: contentRepo}, nil, clk, domain.SecretKeyRing{})
	rt := newPulseTestHandler(clk, sessRepo)
	rt.deps.FilterReadableThreadIDs = content.FilterReadableThreadIDs

	code, body, raw := callPulseHandler(t, rt, domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "louis"}, "/api/v3/pulse")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	for _, tid := range sessRepo.queriedThreadID {
		if tid == 99 {
			t.Fatalf("ListPulseLaunchThreads queried unreadable thread 99: %v", sessRepo.queriedThreadID)
		}
	}
	for _, forbidden := range []string{"Secret Thread", "Secret Goal", "priv@secret-box", "secret-box", "888"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("pulse response leaked forbidden %q: %s", forbidden, raw)
		}
	}
	if len(body.Trees) != 1 || len(body.Trees[0].Roots) != 2 {
		t.Fatalf("unexpected trees: %+v", body.Trees)
	}
	n101 := body.Trees[0].Roots[0]
	if n101.LaunchThread == nil || n101.LaunchThread.ThreadID != 10 || n101.LaunchThread.Goal == nil || *n101.LaunchThread.Goal != goal10 {
		t.Fatalf("expected readable thread 10 with goal on 101, got %+v", n101.LaunchThread)
	}
	n102 := body.Trees[0].Roots[1]
	if n102.Launcher != nil || n102.LaunchThread != nil {
		t.Fatalf("expected unreadable launcher and thread omitted on 102, got launcher=%v thread=%+v", n102.Launcher, n102.LaunchThread)
	}
}

func TestHandlePulseTrees_MasksForeignTeamAgentsLike1371(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	sessLead := int64(200)

	sessRepo := &pulseTestSessionRepo{
		agents: []sessionports.PulseAgentRow{
			{ID: 50, MachineID: 5, OwnerUserID: 2, OwnerName: "Alice", Name: "alice-bot", Machine: "secret-laptop", AgentType: "codex", Handle: "alice-bot@secret-laptop", CreatedAt: now, LastSeenAt: now},
			{ID: 51, MachineID: 5, OwnerUserID: 2, OwnerName: "Alice", Name: "alice-lead", Machine: "secret-laptop", AgentType: "claude-code", Handle: "alice-lead@secret-laptop", CreatedAt: now, LastSeenAt: now},
		},
		openSessions: []sessionports.PulseOpenSessionRow{
			{
				AgentID: 51, SessionID: 200, Code: "l111z", Role: "Lead", StartedAt: now, LastSeenAt: now,
				WakeMode: domain.WakeModePush, LaunchRequesterKind: "human", LaunchRequesterHandle: "alice_secret_login@odea",
			},
			{
				AgentID: 50, SessionID: 201, Code: "x999z", Role: "Worker", StartedAt: now, LastSeenAt: now,
				WakeMode: domain.WakeModePush, LaunchRequesterKind: "agent", LaunchRequesterSessID: &sessLead,
			},
		},
	}
	clk := ports.NewFakeClock(now)
	rt := newPulseTestHandler(clk, sessRepo)
	rt.deps.Reads.PublicAgentNames = &pulseTestPubNames{
		names: map[int64]domain.PublicAgentName{
			50: {Name: "Alice · Codex", Source: domain.PublicNameSourceFallback},
			51: {Name: "Alice · Claude Code", Source: domain.PublicNameSourceFallback},
		},
	}

	code, body, _ := callPulseHandler(t, rt, domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "louis"}, "/api/v3/pulse")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	treesJSON, err := json.Marshal(body.Trees)
	if err != nil {
		t.Fatal(err)
	}
	treesStr := string(treesJSON)
	for _, forbidden := range []string{"secret-laptop", "x999z", "l111z", "alice_secret_login", "alice-bot", "alice-lead"} {
		if strings.Contains(treesStr, forbidden) {
			t.Fatalf("trees leaked foreign detail %q: %s", forbidden, treesStr)
		}
	}
	if len(body.Trees) != 1 || len(body.Trees[0].Roots) != 1 {
		t.Fatalf("unexpected trees: %+v", body.Trees)
	}
	root := body.Trees[0].Roots[0]
	if root.Handle != "Alice · Claude Code" || root.Code != "" || root.Launcher == nil || *root.Launcher != "human" {
		t.Fatalf("unexpected masked root: %+v", root)
	}
	if len(root.Children) != 1 || root.Children[0].Handle != "Alice · Codex" || root.Children[0].Code != "" {
		t.Fatalf("unexpected masked child: %+v", root.Children)
	}
}

func TestHandlePulseTrees_FailClosedWhenContentNilAndSessionActorScope(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	tid10, tid20, tid30 := int64(10), int64(20), int64(30)
	owner1, owner2, team5 := int64(1), int64(2), int64(5)
	repoMeta, repoOdea, repoOther := int64(1), int64(2), int64(3)
	sess100 := int64(100)

	newSessionRepo := func() *pulseTestSessionRepo {
		return &pulseTestSessionRepo{
			agents: []sessionports.PulseAgentRow{
				{ID: 1, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "chef", Machine: "box", AgentType: "claude-code", Handle: "chef@box", CreatedAt: now, LastSeenAt: now},
				{ID: 2, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev-odea", Machine: "box", AgentType: "claude-code", Handle: "dev-odea@box", CreatedAt: now, LastSeenAt: now},
				{ID: 3, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev-other", Machine: "box", AgentType: "claude-code", Handle: "dev-other@box", CreatedAt: now, LastSeenAt: now},
			},
			openSessions: []sessionports.PulseOpenSessionRow{
				{
					AgentID: 1, SessionID: 100, Code: "c100", StartedAt: now, LastSeenAt: now,
					WakeMode: domain.WakeModePush, LaunchRequesterKind: "human", LaunchRequesterHandle: "louis@odea",
					LaunchThreadID: &tid10,
				},
				{
					AgentID: 2, SessionID: 101, Code: "c101", StartedAt: now, LastSeenAt: now,
					WakeMode: domain.WakeModePush, Hibernated: true,
					LaunchRequesterKind: "agent", LaunchRequesterSessID: &sess100,
					LaunchThreadID: &tid20,
				},
				{
					AgentID: 3, SessionID: 102, Code: "c102", StartedAt: now, LastSeenAt: now,
					WakeMode:            domain.WakeModePush,
					LaunchRequesterKind: "agent", LaunchRequesterSessID: &sess100,
					LaunchThreadID: &tid30,
				},
			},
			threads: map[int64]sessionports.PulseLaunchThreadRow{
				10: {ThreadID: 10, Subject: "Allowed personal"},
				20: {ThreadID: 20, Subject: "Forbidden team participants-only"},
				30: {ThreadID: 30, Subject: "Forbidden other user"},
			},
		}
	}
	newContentRepo := func() *pulseTestContentRepo {
		return &pulseTestContentRepo{
			summaries: map[int64]domain.ThreadSummary{
				10: {ID: 10, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner1, Access: domain.ThreadAccessFree},
				20: {ID: 20, Scope: domain.ThreadScopeTeam, TeamID: &team5, TeamVisibility: "participants", Access: domain.ThreadAccessFree},
				30: {ID: 30, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner2, Access: domain.ThreadAccessFree},
			},
			teamScope:     map[int64]bool{20: true},
			participantIn: map[int64]bool{10: true, 20: false, 30: false},
		}
	}
	newUIRepo := func() *pulseTestUIRepo {
		return &pulseTestUIRepo{
			index: domain.NewProjectIndex([]domain.ProjectIndexRepo{
				{ID: repoMeta, CanonicalKey: "github.com/org/meta", DisplayName: "Meta"},
				{ID: repoOdea, CanonicalKey: "github.com/org/odea", DisplayName: "Odea"},
				{ID: repoOther, CanonicalKey: "github.com/org/other", DisplayName: "Other"},
			}, nil, nil, nil),
			rows: []httpx.SessionProjectRow{
				{SessionID: 100, Input: domain.SessionProjectInput{RepositoryID: &repoMeta}, MachineOwner: 1},
				{SessionID: 101, Input: domain.SessionProjectInput{RepositoryID: &repoOdea}, MachineOwner: 1},
				{SessionID: 102, Input: domain.SessionProjectInput{RepositoryID: &repoOther}, MachineOwner: 1},
			},
		}
	}
	clk := ports.NewFakeClock(now)
	newRouter := func(withContent bool) *Handler {
		h := newPulseTestHandler(clk, newSessionRepo())
		ui := newUIRepo()
		h.deps.LoadProjectIndex = ui.LoadProjectIndex
		h.deps.ListSessionProjectRows = ui.ListSessionProjectRows
		if withContent {
			h.deps.FilterReadableThreadIDs = contentapp.NewService(nil, contentapp.Stores{Threads: newContentRepo()}, nil, clk, domain.SecretKeyRing{}).FilterReadableThreadIDs
		}
		return h
	}
	caller := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 2, SessionID: 101}

	t.Run("nil Content service fails closed for all launch threads", func(t *testing.T) {
		t.Parallel()
		rtNoContent := newRouter(false)
		code, body, raw := callPulseHandler(t, rtNoContent, caller, "/api/v3/pulse")
		if code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		if strings.Contains(raw, "Allowed personal") || strings.Contains(raw, "Forbidden") {
			t.Fatalf("expected no thread subjects when Content is nil: %s", raw)
		}
		if body.Scope != apiv3.PulseScopeDefault || len(body.Trees) != 1 {
			t.Fatalf("unexpected response: %+v", body)
		}
	})

	t.Run("default scope keeps caller project Odea + ancestor Meta and filters unreadable threads", func(t *testing.T) {
		t.Parallel()
		rt := newRouter(true)
		code, body, raw := callPulseHandler(t, rt, caller, "/api/v3/pulse")
		if code != http.StatusOK || body.Scope != apiv3.PulseScopeDefault {
			t.Fatalf("status=%d scope=%q", code, body.Scope)
		}
		if strings.Contains(raw, "Forbidden") {
			t.Fatalf("leaked unreadable thread: %s", raw)
		}
		if len(body.Trees) != 1 || len(body.Trees[0].Roots) != 1 {
			t.Fatalf("unexpected roots: %+v", body.Trees)
		}
		root := body.Trees[0].Roots[0]
		if root.SessionID != 100 || root.LaunchThread == nil || root.LaunchThread.ThreadID != 10 {
			t.Fatalf("expected ancestor 100 with thread 10, got %+v", root)
		}
		if len(root.Children) != 1 || root.Children[0].SessionID != 101 || !root.Children[0].Hibernated || root.Children[0].LaunchThread != nil {
			t.Fatalf("expected hibernated child 101 with redacted thread 20, got %+v", root.Children)
		}
	})

	t.Run("project and all query parameters control scope", func(t *testing.T) {
		t.Parallel()
		rt := newRouter(true)
		code, bodyProj, _ := callPulseHandler(t, rt, caller, "/api/v3/pulse?project=other")
		if code != http.StatusOK || bodyProj.Scope != apiv3.PulseScopeProject {
			t.Fatalf("status=%d scope=%q", code, bodyProj.Scope)
		}
		if len(bodyProj.Trees) != 1 || len(bodyProj.Trees[0].Roots[0].Children) != 1 || bodyProj.Trees[0].Roots[0].Children[0].SessionID != 102 {
			t.Fatalf("expected only 100 -> 102 for project=other, got %+v", bodyProj.Trees)
		}

		code, bodyAll, _ := callPulseHandler(t, rt, caller, "/api/v3/pulse?all=true")
		if code != http.StatusOK || bodyAll.Scope != apiv3.PulseScopeAll {
			t.Fatalf("status=%d scope=%q", code, bodyAll.Scope)
		}
		if len(bodyAll.Trees) != 1 || len(bodyAll.Trees[0].Roots[0].Children) != 2 {
			t.Fatalf("expected both 101 and 102 for all=true, got %+v", bodyAll.Trees)
		}
	})
}

func TestHandlePulseTrees_ProjectScopeHiddenCountAndOpenThreadParticipants(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	deliverer := "connector"
	hb := now
	repoOdea, repoOther, repoThird := int64(1), int64(2), int64(3)

	newHandler := func(openThreadSessionIDs []int64, includeThird bool) *Handler {
		agents := []sessionports.PulseAgentRow{
			{ID: 1, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev-odea", Machine: "box", AgentType: "claude-code", Handle: "dev-odea@box", CreatedAt: now, LastSeenAt: now},
			{ID: 2, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev-other", Machine: "box", AgentType: "codex", Handle: "dev-other@box", CreatedAt: now, LastSeenAt: now},
		}
		openSessions := []sessionports.PulseOpenSessionRow{
			{AgentID: 1, SessionID: 101, Code: "od1", StartedAt: now, LastSeenAt: now, WakeMode: domain.WakeModePush, Deliverer: &deliverer, HeartbeatAt: &hb},
			{AgentID: 2, SessionID: 102, Code: "ot2", StartedAt: now, LastSeenAt: now, WakeMode: domain.WakeModePush, Deliverer: &deliverer, HeartbeatAt: &hb},
		}
		rows := []httpx.SessionProjectRow{
			{SessionID: 101, Input: domain.SessionProjectInput{RepositoryID: &repoOdea}, MachineOwner: 1},
			{SessionID: 102, Input: domain.SessionProjectInput{RepositoryID: &repoOther}, MachineOwner: 1},
		}
		if includeThird {
			agents = append(agents, sessionports.PulseAgentRow{
				ID: 3, MachineID: 1, OwnerUserID: 1, OwnerName: "Louis", Name: "dev-third", Machine: "box", AgentType: "gemini", Handle: "dev-third@box", CreatedAt: now, LastSeenAt: now,
			})
			openSessions = append(openSessions, sessionports.PulseOpenSessionRow{
				AgentID: 3, SessionID: 103, Code: "th3", StartedAt: now, LastSeenAt: now, WakeMode: domain.WakeModePush, Deliverer: &deliverer, HeartbeatAt: &hb,
			})
			rows = append(rows, httpx.SessionProjectRow{
				SessionID: 103, Input: domain.SessionProjectInput{RepositoryID: &repoThird}, MachineOwner: 1,
			})
		}

		sessRepo := &pulseTestSessionRepo{
			agents:                   agents,
			openSessions:             openSessions,
			callerOpenThreadSessions: openThreadSessionIDs,
		}
		ui := &pulseTestUIRepo{
			index: domain.NewProjectIndex([]domain.ProjectIndexRepo{
				{ID: repoOdea, CanonicalKey: "github.com/org/odea", DisplayName: "Odea"},
				{ID: repoOther, CanonicalKey: "github.com/org/other", DisplayName: "Other"},
				{ID: repoThird, CanonicalKey: "github.com/org/third", DisplayName: "Third"},
			}, nil, nil, nil),
			rows: rows,
		}
		h := newPulseTestHandler(ports.NewFakeClock(now), sessRepo)
		h.deps.LoadProjectIndex = ui.LoadProjectIndex
		h.deps.ListSessionProjectRows = ui.ListSessionProjectRows
		return h
	}

	caller := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 1, SessionID: 101}

	t.Run("includes open-thread participant from another project and counts remaining hidden listening sessions", func(t *testing.T) {
		t.Parallel()
		rt := newHandler([]int64{102}, true)
		code, body, _ := callPulseHandler(t, rt, caller, "/api/v3/pulse")
		if code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		if body.ScopeProject == nil || *body.ScopeProject != "Odea" {
			t.Fatalf("ScopeProject = %v, want Odea", body.ScopeProject)
		}
		if body.HiddenListeningSessions == nil || *body.HiddenListeningSessions != 1 {
			t.Fatalf("HiddenListeningSessions = %v, want 1 (session 103)", body.HiddenListeningSessions)
		}
		if len(body.Trees) != 1 || len(body.Trees[0].Roots) != 2 {
			t.Fatalf("expected 2 roots (101 in Odea + 102 in open thread), got %+v", body.Trees)
		}
	})

	t.Run("reports zero hidden listening sessions when none are left out", func(t *testing.T) {
		t.Parallel()
		rt := newHandler([]int64{102}, false)
		code, body, _ := callPulseHandler(t, rt, caller, "/api/v3/pulse")
		if code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		if body.ScopeProject == nil || *body.ScopeProject != "Odea" {
			t.Fatalf("ScopeProject = %v, want Odea", body.ScopeProject)
		}
		if body.HiddenListeningSessions == nil || *body.HiddenListeningSessions != 0 {
			t.Fatalf("HiddenListeningSessions = %v, want 0", body.HiddenListeningSessions)
		}
	})

	t.Run("omits scope_project and hidden_listening_sessions with all=true", func(t *testing.T) {
		t.Parallel()
		rt := newHandler([]int64{102}, true)
		code, body, _ := callPulseHandler(t, rt, caller, "/api/v3/pulse?all=true")
		if code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		if body.ScopeProject != nil || body.HiddenListeningSessions != nil {
			t.Fatalf("expected nil scope metadata for all=true, got project=%v hidden=%v", body.ScopeProject, body.HiddenListeningSessions)
		}
	})
}
