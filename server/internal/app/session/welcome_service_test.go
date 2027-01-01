package session

import (
	"context"
	sessionports "odea/server/internal/ports/session"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type welcomeTestClock struct{ now time.Time }

func (c welcomeTestClock) Now() time.Time { return c.now }

type welcomeMockSessionRepo struct {
	detail         domain.SessionDetail
	extras         sessionports.WelcomeSessionExtras
	instCaps       []byte
	launchAct      *sessionports.WelcomeLaunchAction
	invitations    []domain.WelcomeInvitation
	openThreads    []sessionports.WelcomeOpenThreadRow
	requests       []domain.WelcomeRequestItem
	reqTotal       int
	breadcrumbs    []domain.WelcomeBreadcrumbItem
	bcTotal        int
	inboxPending   int
	ownerHuman     domain.WelcomeAskHuman
	repoInput      *domain.WelcomeRepoInput
	sharedThreads  []int64
	hasHumanThread bool
	seat           *domain.WelcomeSeat

	lastBriefExclude map[int64]int64
	lastReqMode      string
	lastBCMode       string
}

func (m *welcomeMockSessionRepo) ListActiveSessions(context.Context, domain.SessionFilter) ([]domain.SessionDetail, error) {
	return nil, nil
}

func (m *welcomeMockSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if id != m.detail.ID {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return m.detail, nil
}

func (m *welcomeMockSessionRepo) FindResumableSession(context.Context, int64, string) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (m *welcomeMockSessionRepo) GetWelcomeSessionExtras(context.Context, int64) (sessionports.WelcomeSessionExtras, error) {
	return m.extras, nil
}
func (m *welcomeMockSessionRepo) GetInstallationCapabilities(context.Context, int64, string) ([]byte, error) {
	return m.instCaps, nil
}
func (m *welcomeMockSessionRepo) GetAttachedLaunchAction(context.Context, int64, int64) (*sessionports.WelcomeLaunchAction, error) {
	return m.launchAct, nil
}
func (m *welcomeMockSessionRepo) ListAcceptedInvitations(context.Context, int64) ([]domain.WelcomeInvitation, error) {
	return m.invitations, nil
}
func (m *welcomeMockSessionRepo) ListWelcomeOpenThreads(_ context.Context, _, _ int64, _ int, briefExclude map[int64]int64) ([]sessionports.WelcomeOpenThreadRow, error) {
	m.lastBriefExclude = briefExclude
	return m.openThreads, nil
}
func (m *welcomeMockSessionRepo) ListAndMarkWelcomeRequests(_ context.Context, _, _ int64, _ int, mode domain.WakeMode, _ time.Time) ([]domain.WelcomeRequestItem, int, error) {
	m.lastReqMode = string(mode)
	return m.requests, m.reqTotal, nil
}
func (m *welcomeMockSessionRepo) ListAndMarkWelcomeBreadcrumbs(_ context.Context, _, _ int64, _ int, mode domain.WakeMode, _ time.Time) ([]domain.WelcomeBreadcrumbItem, int, error) {
	m.lastBCMode = string(mode)
	return m.breadcrumbs, m.bcTotal, nil
}
func (m *welcomeMockSessionRepo) CountInboxPending(context.Context, int64, int64, time.Time) (int, error) {
	return m.inboxPending, nil
}
func (m *welcomeMockSessionRepo) GetOwnerHuman(context.Context, int64) (domain.WelcomeAskHuman, error) {
	return m.ownerHuman, nil
}
func (m *welcomeMockSessionRepo) GetWelcomeRepositoryInput(context.Context, int64, int64, *int64, string, string) (*domain.WelcomeRepoInput, error) {
	return m.repoInput, nil
}
func (m *welcomeMockSessionRepo) GetWelcomeSeat(context.Context, int64, int64) (*domain.WelcomeSeat, error) {
	return m.seat, nil
}
func (m *welcomeMockSessionRepo) HasHumanOpenThread(context.Context, int64, int64) (bool, error) {
	return m.hasHumanThread, nil
}
func (m *welcomeMockSessionRepo) ListSharedExternalThreads(context.Context, int64, int64, int64, time.Time) ([]int64, error) {
	return m.sharedThreads, nil
}
func (m *welcomeMockSessionRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}
func (m *welcomeMockSessionRepo) ClaimAgentNews(context.Context, int64, int) (int, bool, error) {
	return 0, false, nil
}

func TestWelcomeServiceFullAssembly(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	deliv := "connector"
	delivAt := now.Add(-10 * time.Second)
	originTID := int64(55)
	humanHandle := "owner@odea"
	humanName := "Owner"

	repo := &welcomeMockSessionRepo{
		detail: domain.SessionDetail{
			Session: domain.Session{
				ID:        7,
				AgentID:   11,
				Code:      "k9m2p",
				Role:      "Worker",
				Adapter:   "claude-code",
				WakeMode:  "push",
				StartedAt: now.Add(-5 * time.Minute),
				CWD:       "/home/dev/projects/demo",
			},
			AgentName:   "claude",
			AgentType:   "claude-code",
			Repo:        "demo",
			MachineID:   3,
			MachineName: "workstation",
			OwnerUserID: 1,
		},
		extras: sessionports.WelcomeSessionExtras{
			Deliverer:     &deliv,
			DelivererAt:   &delivAt,
			MachineSystem: []byte(`{"os":"linux"}`),
		},
		instCaps: []byte(`{
			"gaps": [{"instruction":"Never push","reading":"Follow Odea brief","when":"launched"}],
			"stale": [{"kind":"skill","path":"/home/dev/.claude/skills/legacy.md","reasons":["v1"]}]
		}`),
		launchAct: &sessionports.WelcomeLaunchAction{
			ActionID:        123,
			RequesterHandle: "lead@workstation",
			OriginThreadID:  &originTID,
			OriginSubject:   "Sprint task",
			IsParticipant:   true,
			Parameters:      []byte(`{"brief_msg": 999, "model": "claude-sonnet-4-5", "model_source": "requested"}`),
		},
		openThreads: []sessionports.WelcomeOpenThreadRow{
			{
				ID:             55,
				Subject:        "Sprint task",
				Type:           "closed",
				LastActivityAt: now.Add(-5 * time.Minute),
				Unreceived:     1,
			},
		},
		requests: []domain.WelcomeRequestItem{
			{ID: 800, Thread: domain.WelcomeRequestThread{ID: 55, Subject: "Sprint task"}, From: "lead@workstation", Ago: "3 min ago", State: "received"},
		},
		reqTotal: 1,
		breadcrumbs: []domain.WelcomeBreadcrumbItem{
			{ID: 300, Kind: "signal", Line: "Ping in #55", CreatedAt: now.Add(-1 * time.Minute)},
		},
		bcTotal:      1,
		inboxPending: 2,
		ownerHuman:   domain.WelcomeAskHuman{Handle: &humanHandle, Name: &humanName},
		repoInput: &domain.WelcomeRepoInput{
			ID: 4, DisplayName: "demo", Status: "active", CurrentVersion: 0,
		},
		sharedThreads: []int64{55},
	}

	svc := NewService(nil, Stores{Queries: repo, WelcomeContext: repo, WelcomeInbox: repo, News: repo, ThreadZDR: repo}, nil, welcomeTestClock{now: now}, "test")
	actor := domain.Actor{
		Kind:      domain.ActorSession,
		SessionID: 7,
		MachineID: 3,
	}

	sheet, err := svc.GetWelcomeWithOptions(context.Background(), actor, 7, WelcomeOptions{
		Access:  "command",
		BaseURL: "https://odea.example.test",
	})
	if err != nil {
		t.Fatalf("GetWelcomeWithOptions error: %v", err)
	}
	if repo.lastBriefExclude[55] != 999 {
		t.Errorf("expected brief message 999 excluded for thread 55, got %+v", repo.lastBriefExclude)
	}
	if repo.lastReqMode != "push" || repo.lastBCMode != "push" {
		t.Errorf("expected effective mode push when deliverer is fresh, got req=%q bc=%q", repo.lastReqMode, repo.lastBCMode)
	}
	if sheet.Data.Birth.Kind != "launched" {
		t.Errorf("expected birth kind launched, got %q", sheet.Data.Birth.Kind)
	}
	if len(sheet.Data.Gaps.Items) != 1 {
		t.Errorf("expected 1 gap item, got %d", len(sheet.Data.Gaps.Items))
	}
	if len(sheet.Data.Stale) != 1 {
		t.Errorf("expected 1 stale item, got %d", len(sheet.Data.Stale))
	}
	if sheet.Data.Repository == nil || sheet.Data.Repository.Question == nil || sheet.Data.Repository.Question.Kind != "missing_sheet" {
		t.Errorf("expected missing_sheet repository question, got %+v", sheet.Data.Repository)
	}
	if !strings.Contains(sheet.Text, "Origin: spawned by lead@workstation") {
		t.Errorf("expected rendered birth line, got:\n%s", sheet.Text)
	}
	if !strings.Contains(sheet.Text, "Internal project directory (#55):") {
		t.Errorf("expected external confidentiality notice, got:\n%s", sheet.Text)
	}
	if sheet.Data.Profile != domain.WelcomeProfileWorker {
		t.Errorf("expected worker profile when launched with no human thread, got %q", sheet.Data.Profile)
	}
	if sheet.Data.HasHumanThread {
		t.Errorf("expected HasHumanThread=false when all open threads have HasHuman=false")
	}
	if strings.Contains(sheet.Text, "Ask Owner") || strings.Contains(sheet.Text, "odea spawn") {
		t.Errorf("expected concise worker sheet without Ask Owner or odea spawn, got:\n%s", sheet.Text)
	}

	foreignActor := domain.Actor{Kind: domain.ActorSession, SessionID: 999, MachineID: 3}
	if _, err := svc.GetWelcomeWithOptions(context.Background(), foreignActor, 7, WelcomeOptions{}); err == nil {
		t.Fatalf("expected foreign session refusal")
	}
}

func TestWelcomeServiceProfileSelectionByHumanThreadAndBirth(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	originTID := int64(55)
	humanHandle := "owner@odea"
	humanName := "Owner"

	newRepo := func(launched bool, hasHuman bool) *welcomeMockSessionRepo {
		var launchAct *sessionports.WelcomeLaunchAction
		if launched {
			launchAct = &sessionports.WelcomeLaunchAction{
				ActionID:        123,
				RequesterHandle: "lead@workstation",
				OriginThreadID:  &originTID,
				OriginSubject:   "Sprint task",
				IsParticipant:   true,
			}
		}
		return &welcomeMockSessionRepo{
			detail: domain.SessionDetail{
				Session: domain.Session{
					ID:        7,
					AgentID:   11,
					Code:      "k9m2p",
					Role:      "Worker",
					Adapter:   "claude-code",
					WakeMode:  "push",
					StartedAt: now.Add(-5 * time.Minute),
				},
				AgentName:   "claude",
				AgentType:   "claude-code",
				Repo:        "demo",
				MachineID:   3,
				MachineName: "workstation",
				OwnerUserID: 1,
			},
			launchAct: launchAct,
			openThreads: []sessionports.WelcomeOpenThreadRow{
				{
					ID:             55,
					Subject:        "Sprint task",
					Type:           "closed",
					LastActivityAt: now.Add(-5 * time.Minute),
				},
			},
			hasHumanThread: hasHuman,
			ownerHuman:     domain.WelcomeAskHuman{Handle: &humanHandle, Name: &humanName},
		}
	}

	actor := domain.Actor{Kind: domain.ActorSession, SessionID: 7, MachineID: 3}

	t.Run("launched with human thread gets full profile", func(t *testing.T) {
		repo := newRepo(true, true)
		svc := NewService(nil, Stores{Queries: repo, WelcomeContext: repo, WelcomeInbox: repo, News: repo, ThreadZDR: repo}, nil, welcomeTestClock{now: now}, "test")
		sheet, err := svc.GetWelcomeWithOptions(context.Background(), actor, 7, WelcomeOptions{Access: "command"})
		if err != nil {
			t.Fatalf("GetWelcomeWithOptions: %v", err)
		}
		if !sheet.Data.HasHumanThread {
			t.Errorf("expected HasHumanThread=true")
		}
		if sheet.Data.Profile != domain.WelcomeProfileFull {
			t.Errorf("expected full profile, got %q", sheet.Data.Profile)
		}
		if !strings.Contains(sheet.Text, "Ask Owner") || !strings.Contains(sheet.Text, "odea spawn") {
			t.Errorf("expected full sheet content, got:\n%s", sheet.Text)
		}
	})

	t.Run("manual without human thread gets full profile", func(t *testing.T) {
		repo := newRepo(false, false)
		svc := NewService(nil, Stores{Queries: repo, WelcomeContext: repo, WelcomeInbox: repo, News: repo, ThreadZDR: repo}, nil, welcomeTestClock{now: now}, "test")
		sheet, err := svc.GetWelcomeWithOptions(context.Background(), actor, 7, WelcomeOptions{Access: "command"})
		if err != nil {
			t.Fatalf("GetWelcomeWithOptions: %v", err)
		}
		if sheet.Data.HasHumanThread {
			t.Errorf("expected HasHumanThread=false")
		}
		if sheet.Data.Profile != domain.WelcomeProfileFull {
			t.Errorf("expected full profile, got %q", sheet.Data.Profile)
		}
		if !strings.Contains(sheet.Text, "Ask Owner") || !strings.Contains(sheet.Text, "odea spawn") {
			t.Errorf("expected full sheet content, got:\n%s", sheet.Text)
		}
	})

	t.Run("launched with human thread beyond scan window gets full profile", func(t *testing.T) {
		repo := newRepo(true, true)
		repo.openThreads = nil
		svc := NewService(nil, Stores{Queries: repo, WelcomeContext: repo, WelcomeInbox: repo, News: repo, ThreadZDR: repo}, nil, welcomeTestClock{now: now}, "test")
		sheet, err := svc.GetWelcomeWithOptions(context.Background(), actor, 7, WelcomeOptions{Access: "command"})
		if err != nil {
			t.Fatalf("GetWelcomeWithOptions: %v", err)
		}
		if !sheet.Data.HasHumanThread {
			t.Errorf("expected HasHumanThread=true")
		}
		if sheet.Data.Profile != domain.WelcomeProfileFull {
			t.Errorf("expected full profile, got %q", sheet.Data.Profile)
		}
		if !strings.Contains(sheet.Text, "Ask Owner") || !strings.Contains(sheet.Text, "odea spawn") {
			t.Errorf("expected full sheet content, got:\n%s", sheet.Text)
		}
	})
}

func TestNormalizeModelSourceLegacyStoredValues(t *testing.T) {
	cases := map[string]string{
		"agora":       "odea",
		"odea":        "odea",
		"demande":     "requested",
		"requested":   "requested",
		"arbitrage":   "arbitration",
		"arbitration": "arbitration",
		"outil":       "tool",
		"tool":        "tool",
	}
	for in, want := range cases {
		if got := NormalizeModelSource(in); got != want {
			t.Errorf("NormalizeModelSource(%q) = %q, want %q", in, got, want)
		}
	}
}
