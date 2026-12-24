package ui

import (
	"context"
	"errors"
	"odea/shared/apiv3"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIThreadContextRepo struct {
	uiports.UIProjectIndexRepository
	index           *domain.ProjectIndex
	indexErr        error
	threadRows      []uiports.ThreadSessionProjectRow
	threadRowsErr   error
	awaitingIDs     []int64
	awaitingErr     error
	wakeupIDs       []int64
	wakeupErr       error
	spaceExists     bool
	spaceExistsErr  error
	overviewRows    []uiports.OverviewSessionExtraRow
	overviewRowsErr error
}

func (s *stubUIThreadContextRepo) LoadProjectIndex(context.Context, int64) (*domain.ProjectIndex, error) {
	if s.indexErr != nil {
		return domain.NewProjectIndex(nil, nil, nil, nil), s.indexErr
	}
	if s.index != nil {
		return s.index, nil
	}
	return domain.NewProjectIndex(nil, nil, nil, nil), nil
}
func (s *stubUIThreadContextRepo) ListThreadSessionProjectRows(context.Context, []int64) ([]uiports.ThreadSessionProjectRow, error) {
	return s.threadRows, s.threadRowsErr
}
func (s *stubUIThreadContextRepo) ListThreadsAwaitingUser(context.Context, []int64, int64) ([]int64, error) {
	return s.awaitingIDs, s.awaitingErr
}
func (s *stubUIThreadContextRepo) ListThreadsWithUserWakeup(context.Context, []int64, int64) ([]int64, error) {
	return s.wakeupIDs, s.wakeupErr
}
func (s *stubUIThreadContextRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return s.spaceExists, s.spaceExistsErr
}
func (s *stubUIThreadContextRepo) ListOverviewSessionExtras(context.Context, []int64) ([]uiports.OverviewSessionExtraRow, error) {
	return s.overviewRows, s.overviewRowsErr
}

func TestUIThreadContextLoadAndOverviewSpaces(t *testing.T) {
	workID := int64(11)
	persoID := int64(12)
	idx := domain.NewProjectIndex([]domain.ProjectIndexRepo{
		{ID: workID, CanonicalKey: "work-repo", DisplayName: "work-repo", Spaces: []string{"work"}},
		{ID: persoID, CanonicalKey: "perso-repo", DisplayName: "perso-repo", Spaces: []string{"personal"}},
	}, nil, nil, nil)

	repo := &stubUIThreadContextRepo{
		index: idx,
		threadRows: []uiports.ThreadSessionProjectRow{
			// Thread 10: active non-human session on own machine overrides ended history.
			{ThreadID: 10, IsCurrent: false, IsHuman: false, Input: domain.SessionProjectInput{RepositoryID: &persoID}, MachineOwner: 7},
			{ThreadID: 10, IsCurrent: true, IsHuman: false, Input: domain.SessionProjectInput{RepositoryID: &workID}, MachineOwner: 7},
			// Thread 20: active human session does not set hasCurrent; historical non-human sessions decide.
			{ThreadID: 20, IsCurrent: true, IsHuman: true, Input: domain.SessionProjectInput{}, MachineOwner: 7},
			{ThreadID: 20, IsCurrent: false, IsHuman: false, Input: domain.SessionProjectInput{RepositoryID: &workID}, MachineOwner: 7},
			{ThreadID: 20, IsCurrent: false, IsHuman: false, Input: domain.SessionProjectInput{RepositoryID: &persoID}, MachineOwner: 7},
			// Thread 30: foreign machine unlinked session is ignored even if agent_repo matches.
			{ThreadID: 30, IsCurrent: true, IsHuman: false, Input: domain.SessionProjectInput{AgentRepo: "work-repo"}, MachineOwner: 9},
		},
		awaitingIDs: []int64{20},
		wakeupIDs:   []int64{30},
		overviewRows: []uiports.OverviewSessionExtraRow{
			{SessionID: 100, Input: domain.SessionProjectInput{RepositoryID: &workID}, MachineOwner: 7, Parameters: []byte(`{"level":"expert"}`)},
			// A session without spawn action has NULL parameters: no requested level, as before.
			{SessionID: 101, Input: domain.SessionProjectInput{AgentRepo: "work-repo"}, MachineOwner: 9, Parameters: nil},
		},
	}

	svc := NewService(Stores{ThreadContext: repo, ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	contexts := svc.LoadThreadContexts(context.Background(), 7, []int64{10, 20, 30})
	if len(contexts) != 3 {
		t.Fatalf("len(contexts) = %d, want 3", len(contexts))
	}
	if got := contexts[10]; len(got.Spaces.Keys) != 1 || got.Spaces.Keys[0] != "work" || got.AwaitsMe || got.MyWakeup {
		t.Fatalf("thread 10 context = %+v, want spaces=[work]", got)
	}
	if got := contexts[20]; len(got.Spaces.Keys) != 2 || !got.AwaitsMe || got.MyWakeup {
		t.Fatalf("thread 20 context = %+v, want 2 spaces and awaitsMe=true", got)
	}
	if got := contexts[30]; len(got.Spaces.Keys) != 0 || len(got.Projects) != 0 || got.AwaitsMe || !got.MyWakeup {
		t.Fatalf("thread 30 context = %+v, want empty spaces and myWakeup=true", got)
	}

	spaces, unread := svc.LoadOverviewSessionSpaces(context.Background(), 7, []int64{100, 101})
	if unread != nil {
		t.Fatalf("unread = %v, want none", unread)
	}
	if set, ok := spaces[100]; !ok || len(set.Keys) != 1 || set.Keys[0] != "work" {
		t.Fatalf("session 100 spaces = %+v (present=%v), want [work]", set, ok)
	}
	if _, ok := spaces[101]; ok {
		t.Fatalf("foreign unlinked session 101 classified: %+v", spaces[101])
	}

	// The requested levels come from the same read as the spaces.
	wantLevel := domain.ParseActionLaunchLevel([]byte(`{"level":"expert"}`))
	if wantLevel == "" {
		t.Fatal("test parameters name no level")
	}
	levels := svc.LoadOverviewRequestedLevels(context.Background(), []int64{100, 101})
	if levels[100] != wantLevel {
		t.Fatalf("session 100 level = %q, want %q", levels[100], wantLevel)
	}
	if lvl, ok := levels[101]; ok {
		t.Fatalf("session 101 without spawn parameters got level %q", lvl)
	}
}

func TestUIThreadContextBestEffortOnErrorsAndSpaceExists(t *testing.T) {
	boom := errors.New("db unavailable")
	repo := &stubUIThreadContextRepo{
		threadRowsErr:   boom,
		awaitingErr:     boom,
		wakeupErr:       boom,
		overviewRowsErr: boom,
		spaceExists:     true,
	}
	svc := NewService(Stores{ThreadContext: repo, ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")

	contexts := svc.LoadThreadContexts(context.Background(), 7, []int64{1})
	if len(contexts) != 1 || contexts[1].AwaitsMe || contexts[1].MyWakeup || len(contexts[1].Spaces.Keys) != 0 {
		t.Fatalf("expected empty best-effort context on repo errors, got %+v", contexts)
	}
	// a failed read hides the session under a space filter: its spaces are unreadable, not
	// unclassified, and the failed part is named
	spaces, unread := svc.LoadOverviewSessionSpaces(context.Background(), 7, []int64{1})
	if !spaces[1].Unreadable {
		t.Fatalf("expected unreadable session spaces on repo error, got %+v", spaces)
	}
	if len(unread) != 1 || unread[0] != apiv3.UnreadPartSessionProjects {
		t.Fatalf("unread = %v, want [session_projects]", unread)
	}
	if levels := svc.LoadOverviewRequestedLevels(context.Background(), []int64{1}); len(levels) != 0 {
		t.Fatalf("expected empty requested levels on repo error, got %+v", levels)
	}
	ok, err := svc.UserSpaceExists(context.Background(), 7, "work")
	if err != nil || !ok {
		t.Fatalf("UserSpaceExists = (%v, %v), want (true, nil)", ok, err)
	}
	repo.spaceExistsErr = boom
	if _, err := svc.UserSpaceExists(context.Background(), 7, "work"); !errors.Is(err, boom) {
		t.Fatalf("UserSpaceExists error = %v, want %v", err, boom)
	}
}

func TestLoadOverviewSessionSpacesFoldedChainUnion(t *testing.T) {
	repo := &stubUIThreadContextRepo{
		index: domain.NewProjectIndex(
			[]domain.ProjectIndexRepo{
				{ID: 1, CanonicalKey: "github.com/u/perso", DisplayName: "perso", Spaces: []string{"personal"}},
				{ID: 2, CanonicalKey: "github.com/u/def", DisplayName: "def", Spaces: []string{domain.SpaceKeyDefault}},
			},
			nil, nil,
			[]domain.ProjectIndexPresence{
				{RepositoryID: 1, MachineID: 10, Path: "/home/u/perso"},
				{RepositoryID: 2, MachineID: 10, Path: "/home/u/def"},
			},
		),
		overviewRows: []uiports.OverviewSessionExtraRow{
			{SessionID: 100, MachineOwner: 7, Input: domain.SessionProjectInput{MachineID: 10, CWD: "/home/u/def"}},
			{SessionID: 101, MachineOwner: 7, Input: domain.SessionProjectInput{MachineID: 10, CWD: "/home/u/perso"}},
		},
	}
	svc := NewService(Stores{ThreadContext: repo, ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	spaces, _ := svc.LoadOverviewSessionSpaces(context.Background(), 7, []int64{100, 101})
	combined := domain.ThreadSpaceSet([]domain.SpaceSet{spaces[100], spaces[101]})
	if !domain.SpaceSetVisible(combined, "personal") {
		t.Fatalf("folded chain union %+v should be visible under personal", combined)
	}
}

func TestLoadOverviewSessionProjects(t *testing.T) {
	repo := &stubUIThreadContextRepo{
		index: domain.NewProjectIndex(
			[]domain.ProjectIndexRepo{
				{ID: 1, CanonicalKey: "github.com/u/perso", DisplayName: "perso", Spaces: []string{"personal"}},
			},
			nil, nil,
			[]domain.ProjectIndexPresence{
				{RepositoryID: 1, MachineID: 10, Path: "/home/u/perso"},
			},
		),
		overviewRows: []uiports.OverviewSessionExtraRow{
			{SessionID: 100, MachineOwner: 7, Input: domain.SessionProjectInput{MachineID: 10, Remote: "git@github.com:u/perso.git", CWD: "/home/u/wt/feat-1459"}},
			{SessionID: 101, MachineOwner: 7, Input: domain.SessionProjectInput{MachineID: 10, CWD: "/home/u/unknown"}},
		},
	}
	svc := NewService(Stores{ThreadContext: repo, ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	projects := svc.LoadOverviewSessionProjects(context.Background(), 7, []int64{100, 101})
	if got := projects[100]; got.DisplayName != "perso" {
		t.Fatalf("worktree session 100 = %+v, want DisplayName perso", got)
	}
	if gotKey := domain.ProjectIslandKey(projects[100]); gotKey != "perso" {
		t.Fatalf("worktree session 100 island key = %q, want perso", gotKey)
	}
	if _, ok := projects[101]; ok {
		t.Fatalf("unmatched session 101 should not be in projects map, got %+v", projects[101])
	}
}
