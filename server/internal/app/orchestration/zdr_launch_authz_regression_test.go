package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type lot1aOrchRepo struct {
	memoryMachineAccess
	levelChoices []domain.LevelModelChoice
	hidden       []domain.HiddenNewerModel
	orchestrationports.ActionRepository
	orchestrationports.SpawnActionRepository
	orchestrationports.LaunchRepository
	orchestrationports.ConnectorConfigRepository
	orchestrationports.ToolAccountRepository
	orchestrationports.QuotaArbitrationRepository
	orchestrationports.ToolConnectionRepository
	orchestrationports.OrchestrationLevelRepository
	orchestrationports.InstallationRepository

	installations []domain.Installation
	choices       []domain.InventoryChoice
	toolAccounts  []domain.ToolAccount
	quotas        []domain.QuotaWindow
	liaisonIDs    map[int64]bool
	postedThreads []int64
	lineages      map[int64][]int64
	termStates    map[int64]domain.SessionTerminationState
	spawnActions  map[int64]domain.Action
	// aliveChainLaunch, when set, is the alive chain launch FindAliveChainLaunch
	// returns (#1007 C tests).
	aliveChainLaunch *domain.Action
	handoffs         map[int64]domain.Handoff

	createdActions  []domain.Action
	removedSessions []int64
	nextActionID    int64
}

var _ orchestrationports.AuthzRepository = (*lot1aOrchRepo)(nil)

func (r *lot1aOrchRepo) ListInstallationsByMachine(_ context.Context, _ int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func (r *lot1aOrchRepo) ListInventoryChoicesByMachine(_ context.Context, _ int64) ([]domain.InventoryChoice, error) {
	return r.choices, nil
}

func (r *lot1aOrchRepo) ListInventoryChoicesByMachines(context.Context, []int64) (map[int64][]domain.InventoryChoice, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListToolAccountsByOwner(_ context.Context, _ int64) ([]domain.ToolAccount, error) {
	return r.toolAccounts, nil
}

func (r *lot1aOrchRepo) ListQuotasByOwner(_ context.Context, _ int64) ([]domain.QuotaWindow, error) {
	return r.quotas, nil
}

func (r *lot1aOrchRepo) FindInstallationByMachineAndTool(_ context.Context, _ int64, tool string) (domain.Installation, error) {
	for _, inst := range r.installations {
		if inst.Tool == tool {
			return inst, nil
		}
	}
	return domain.Installation{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) UpsertInstallation(_ context.Context, inst domain.Installation) (domain.Installation, error) {
	if inst.ID == 0 {
		inst.ID = 900
	}
	return inst, nil
}

func (r *lot1aOrchRepo) CreateAction(_ context.Context, a domain.Action) (domain.Action, error) {
	r.nextActionID++
	if a.ID == 0 {
		a.ID = r.nextActionID
	}
	r.createdActions = append(r.createdActions, a)
	return a, nil
}

func (r *lot1aOrchRepo) PostLaunchBriefMessage(_ context.Context, _, _ int64, _ domain.Actor, _, _ string, _ time.Time) (int64, error) {
	return 0, nil
}

func (r *lot1aOrchRepo) PostThreadSystemMessage(_ context.Context, threadID int64, _, _ string, _ []byte, _ time.Time) (int64, error) {
	r.postedThreads = append(r.postedThreads, threadID)
	return 0, nil
}

func (r *lot1aOrchRepo) FindSpawnActionForSession(_ context.Context, sessionID, _ int64, _ string) (domain.Action, error) {
	if act, ok := r.spawnActions[sessionID]; ok {
		return act, nil
	}
	return domain.Action{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) IsLiaisonSession(_ context.Context, sessionID int64) (bool, error) {
	return r.liaisonIDs[sessionID], nil
}

func (r *lot1aOrchRepo) TakesPartInTeamThread(_ context.Context, _ int64) (bool, error) {
	return false, nil
}

func (r *lot1aOrchRepo) GetSessionLineage(_ context.Context, sessionID int64) ([]int64, error) {
	if lin, ok := r.lineages[sessionID]; ok {
		return lin, nil
	}
	return []int64{sessionID}, nil
}

func (r *lot1aOrchRepo) GetSessionTerminationState(_ context.Context, sessionID int64) (domain.SessionTerminationState, error) {
	if st, ok := r.termStates[sessionID]; ok {
		return st, nil
	}
	return domain.SessionTerminationState{}, domain.ErrNotFound
}

func (r *lot1aOrchRepo) RemoveSessionFromOpenThreads(_ context.Context, sessionID int64) error {
	r.removedSessions = append(r.removedSessions, sessionID)
	return nil
}

type lot1aMachineRepo struct {
	machines map[string]domain.Machine
}

func (r *lot1aMachineRepo) GetMachineByOwnerAndName(_ context.Context, _ int64, name string) (domain.Machine, error) {
	if m, ok := r.machines[name]; ok {
		return m, nil
	}
	return domain.Machine{}, domain.ErrNotFound
}

func (r *lot1aMachineRepo) ListMachines(_ context.Context, _ int64, _ bool) ([]domain.Machine, error) {
	return nil, nil
}

type lot1aMsgRepo struct {
	messagingports.ThreadQueryRepository
	messagingports.TeamMembershipRepository
	messagingports.MessageReadRepository
	messagingports.MessageWriteRepository
	messagingports.ParticipantReadRepository
	threads      map[int64]domain.Thread
	messages     map[int64]domain.Message
	participants map[[3]int64]bool
	teamMembers  map[int64]bool
	nextMsgID    int64
}

func (r *lot1aMsgRepo) GetThread(_ context.Context, threadID int64) (domain.Thread, error) {
	if th, ok := r.threads[threadID]; ok {
		return th, nil
	}
	return domain.Thread{}, domain.ErrNotFound
}

func (r *lot1aMsgRepo) IsTeamMember(_ context.Context, _, userID int64) (bool, error) {
	return r.teamMembers[userID], nil
}

func (r *lot1aMsgRepo) ListThreads(_ context.Context, _ domain.ThreadFilter) ([]domain.Thread, int, error) {
	return nil, 0, nil
}

func (r *lot1aMsgRepo) GetMessage(_ context.Context, msgID int64) (domain.Message, error) {
	if m, ok := r.messages[msgID]; ok {
		return m, nil
	}
	return domain.Message{}, domain.ErrNotFound
}

func (r *lot1aMsgRepo) FindParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	sid := int64(0)
	if sessionID != nil {
		sid = *sessionID
	}
	if r.participants[[3]int64{threadID, agentID, sid}] {
		return domain.ThreadParticipant{ThreadID: threadID, AgentID: agentID, SessionID: sessionID}, true, nil
	}
	return domain.ThreadParticipant{}, false, nil
}

func (r *lot1aMsgRepo) CreateMessage(_ context.Context, m domain.Message) (domain.Message, error) {
	r.nextMsgID++
	m.ID = r.nextMsgID
	return m, nil
}

type lot1aSessionRepo struct {
	orchestrationports.SessionStore
	sessions map[int64]domain.SessionDetail
	closed   map[int64]apiv3.SessionEndReason
}

func (r *lot1aSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if s, ok := r.sessions[id]; ok {
		return s, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (r *lot1aSessionRepo) CloseSession(_ context.Context, id int64, reason apiv3.SessionEndReason, now time.Time) (domain.SessionDetail, error) {
	if r.closed == nil {
		r.closed = make(map[int64]apiv3.SessionEndReason)
	}
	r.closed[id] = reason
	s := r.sessions[id]
	s.EndedAt = &now
	s.EndReason = reason
	r.sessions[id] = s
	return s, nil
}

func assertRefusal(t *testing.T, err error, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected refusal %d/%s, got nil", wantStatus, wantCode)
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal (%d/%s), got %T: %v", wantStatus, wantCode, err, err)
	}
	if ref.HTTPStatus() != wantStatus || ref.Code != wantCode {
		t.Fatalf("got refusal %d/%s (%s), want %d/%s", ref.HTTPStatus(), ref.Code, ref.Why, wantStatus, wantCode)
	}
}

func TestLaunchAuthZGuards(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	bus := &recordingEventBus{}

	teamID, owner := int64(42), int64(1)
	msgRepo := &lot1aMsgRepo{
		threads: map[int64]domain.Thread{
			10: {ID: 10, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner},
			11: {ID: 11, State: domain.ThreadStateArchived, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner},
			12: {ID: 12, State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &teamID},
		},
		participants: map[[3]int64]bool{
			{10, 5, 50}: true, // session 50 (agent 5) participates in thread 10
			{12, 5, 50}: true, // and in team thread 12
		},
		teamMembers: map[int64]bool{1: true},
	}
	msgSvc := newTestMessagingService(nil, msgRepo, nil, nil, nil)

	orchRepo := &lot1aOrchRepo{
		installations: []domain.Installation{
			{
				ID: 1, MachineID: 10, MachineName: "devbox", Tool: "claude-code",
				Capabilities: []byte(`{"repositories":[{"name":"unapproved-repo","path":"/home/dev/unapproved-repo"}]}`),
			},
		},
		liaisonIDs: map[int64]bool{99: true},
	}
	machRepo := &lot1aMachineRepo{
		machines: map[string]domain.Machine{
			"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"},
		},
	}
	svc := NewService(stubTxManager{}, lot1aStores(orchRepo), machRepo, nil, msgSvc, bus, clk)

	// 2a. Liaison session refused 403 liaison_cannot_launch.
	liaisonActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 9, SessionID: 99, MachineName: "devbox"}
	_, err := svc.LaunchSession(ctx, liaisonActor, LaunchSessionInput{ThreadID: 10, Machine: "devbox", Tool: "claude-code"})
	assertRefusal(t, err, 403, domain.CodeLiaisonCannotLaunch)

	// 2b. Archived thread refused 409 thread_archived.
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
	_, err = svc.LaunchSession(ctx, op, LaunchSessionInput{ThreadID: 11, Machine: "devbox", Tool: "claude-code"})
	assertRefusal(t, err, 409, apiv3.CodeThreadArchived)

	// 2c. Team thread: a member launches there from the interface, on their own machine;
	// nobody else does, and no launch creates one.
	orchRepo.postedThreads = nil
	agent := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 5, SessionID: 50, MachineName: "devbox"}
	_, err = svc.LaunchSession(ctx, agent, LaunchSessionInput{ThreadID: 12, Machine: "devbox", Tool: "claude-code", Because: "test"})
	assertRefusal(t, err, 409, domain.CodeTeamThreadLaunch)
	if len(orchRepo.postedThreads) > 0 {
		t.Fatalf("a refused launch wrote in threads %v", orchRepo.postedThreads)
	}
	// Elsewhere it launches, and the team thread it comes from is no part of it.
	elsewhere, err := svc.LaunchSession(ctx, agent, LaunchSessionInput{ThreadID: 10, OriginThreadID: 12, Machine: "devbox", Tool: "claude-code", Because: "test"})
	if err != nil {
		t.Fatalf("launch out of the team thread: %v", err)
	}
	if strings.Contains(string(elsewhere.Action.Parameters), "origin_thread_id") ||
		elsewhere.Action.OriginThreadID == nil || *elsewhere.Action.OriginThreadID != 10 {
		t.Fatalf("launch tied to the team thread: %s", elsewhere.Action.Parameters)
	}
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	_, err = svc.LaunchSession(ctx, machine, LaunchSessionInput{ThreadID: 12, Machine: "devbox", Tool: "claude-code"})
	assertRefusal(t, err, 403, apiv3.CodeSessionRequired)
	guest := domain.Actor{Kind: domain.ActorGateway, GatewayID: 1, GatewayThreadID: 12}
	_, err = svc.LaunchSession(ctx, guest, LaunchSessionInput{ThreadID: 12, Machine: "devbox", Tool: "claude-code"})
	assertRefusal(t, err, 403, apiv3.CodeAccessDenied)
	stranger := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "stranger"}
	_, err = svc.LaunchSession(ctx, stranger, LaunchSessionInput{ThreadID: 12, Machine: "devbox", Tool: "claude-code"})
	assertRefusal(t, err, 403, apiv3.CodeTeamAccess)
	_, err = svc.LaunchSession(ctx, op, LaunchSessionInput{ThreadID: 12, Machine: "not-mine", Tool: "claude-code"})
	assertRefusal(t, err, 404, apiv3.CodeNoMachine)
	_, err = svc.LaunchSession(ctx, op, LaunchSessionInput{ThreadID: 12, Machine: "devbox", Tool: "claude-code", Repo: "unapproved-repo"})
	assertRefusal(t, err, 409, apiv3.CodeRepositoryNeedsApproval)
	res, err := svc.LaunchSession(ctx, op, LaunchSessionInput{ThreadID: 12, Machine: "devbox", Tool: "claude-code", Brief: "private words"})
	if err != nil {
		t.Fatalf("owner launch into a team thread: %v", err)
	}
	var params map[string]any
	_ = json.Unmarshal(res.Action.Parameters, &params)
	instruction, _ := params["instruction"].(string)
	if params[domain.ActionParamTeamThread] != true || !strings.HasPrefix(instruction, domain.TeamSessionNotice) ||
		!strings.HasSuffix(instruction, "private words") {
		t.Fatalf("team launch parameters: %v", params)
	}
	_, err = svc.LaunchSession(ctx, op, LaunchSessionInput{
		Machine:   "devbox",
		Tool:      "claude-code",
		NewThread: &NewThreadSpec{Subject: "Team launch", TeamID: &teamID},
	})
	assertRefusal(t, err, 409, domain.CodeTeamThreadLaunch)

	// 2d. Non-participant session refused 403 not_participant.
	outsider := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 6, SessionID: 60, MachineName: "devbox"}
	_, err = svc.LaunchSession(ctx, outsider, LaunchSessionInput{ThreadID: 10, Machine: "devbox", Tool: "claude-code"})
	assertRefusal(t, err, 403, apiv3.CodeNotParticipant)

	// 2e. Unapproved repository: operator gets 409 repository_needs_approval; agent session gets 403 repository_not_approved.
	_, err = svc.LaunchSession(ctx, op, LaunchSessionInput{ThreadID: 10, Machine: "devbox", Tool: "claude-code", Repo: "unapproved-repo"})
	assertRefusal(t, err, 409, apiv3.CodeRepositoryNeedsApproval)

	participant := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 5, SessionID: 50, MachineName: "devbox"}
	_, err = svc.LaunchSession(ctx, participant, LaunchSessionInput{ThreadID: 10, Machine: "devbox", Tool: "claude-code", Repo: "unapproved-repo", Because: "test"})
	assertRefusal(t, err, 403, apiv3.CodeRepositoryNotApproved)

	// Confirm repository -> participant session launch succeeds.
	orchRepo.choices = []domain.InventoryChoice{
		{MachineID: 10, Kind: "repository", Key: "/home/dev/unapproved-repo", State: "confirmed"},
	}
	if _, err := svc.LaunchSession(ctx, participant, LaunchSessionInput{ThreadID: 10, Machine: "devbox", Tool: "claude-code", Repo: "unapproved-repo", Because: "test"}); err != nil {
		t.Fatalf("LaunchSession after repo approval failed: %v", err)
	}
}

func TestTerminateAuthZAndAgoraSeulMode(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	bus := &recordingEventBus{}

	launcherSID := int64(100)
	sessRepo := &lot1aSessionRepo{
		sessions: map[int64]domain.SessionDetail{
			100: {Session: domain.Session{ID: 100, AgentID: 1, Code: "coord", Adapter: "claude-code", LastSeenAt: now}, AgentName: "coord", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			200: {Session: domain.Session{ID: 200, AgentID: 2, Code: "work1", Adapter: "claude-code", LastSeenAt: now}, AgentName: "worker", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			300: {Session: domain.Session{ID: 300, AgentID: 3, Code: "dead1", Adapter: "claude-code", LastSeenAt: now.Add(-30 * time.Minute)}, AgentName: "stale", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
		},
	}
	orchRepo := &lot1aOrchRepo{
		spawnActions: map[int64]domain.Action{
			200: {ID: 55, RequesterSessionID: &launcherSID},
		},
		lineages: map[int64][]int64{
			101: {101, 100}, // handoff successor of coordinator 100
		},
		termStates: map[int64]domain.SessionTerminationState{
			100: {LastSeenAt: now},
			200: {LastSeenAt: now},
			300: {LastSeenAt: now.Add(-30 * time.Minute)},
		},
	}

	svc := NewService(stubTxManager{}, lot1aStores(orchRepo), nil, sessRepo, nil, bus, clk)

	// Unrelated session 999 cannot kill worker 200 or coordinator 100.
	outsider := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 9, SessionID: 999}
	_, err := svc.TerminateSession(ctx, outsider, 200, "nope")
	assertRefusal(t, err, 403, domain.CodeNotLauncher)
	_, err = svc.TerminateSession(ctx, outsider, 100, "nope")
	assertRefusal(t, err, 403, domain.CodeNotLauncher)

	// Worker 200 cannot kill its launcher (coordinator 100).
	worker := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 2, SessionID: 200}
	_, err = svc.TerminateSession(ctx, worker, 100, "mutiny")
	assertRefusal(t, err, 403, domain.CodeNotLauncher)

	// Successor 101 of launcher 100 CAN kill worker 200.
	successor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 1, SessionID: 101}
	act, err := svc.TerminateSession(ctx, successor, 200, "batch done")
	if err != nil {
		t.Fatalf("successor terminate worker failed: %v", err)
	}
	if act.State != domain.ActionStateRequested {
		t.Fatalf("live session terminate state = %q, want requested", act.State)
	}

	// Dead session 300 closes immediately in agora_seul mode.
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
	deadAct, err := svc.TerminateSession(ctx, op, 300, "cleanup")
	if err != nil {
		t.Fatalf("dead session terminate failed: %v", err)
	}
	if deadAct.State != domain.ActionStateDone || deadAct.FinishedAt == nil {
		t.Fatalf("expected agora_seul action state=done with FinishedAt, got state=%q finished=%v", deadAct.State, deadAct.FinishedAt)
	}
	var params map[string]any
	_ = json.Unmarshal(deadAct.Parameters, &params)
	if params["mode"] != string(domain.TerminateModeAgoraOnly) {
		t.Fatalf("expected mode=%q, got %v", domain.TerminateModeAgoraOnly, params["mode"])
	}
	if sessRepo.closed[300] != apiv3.SessionEndStopRequested {
		t.Fatalf("expected session 300 closed as stop_requested, got %q", sessRepo.closed[300])
	}
	if len(orchRepo.removedSessions) != 1 || orchRepo.removedSessions[0] != 300 {
		t.Fatalf("expected session 300 removed from open threads, got %v", orchRepo.removedSessions)
	}
}

// On a ClientZDR project, ForProject + InstallationsForProject exclude unmarked
// installations fail-closed; when a ZDR-marked account is present, only its models remain.
func TestArbitrationBoardZDRFilteringCases(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	repo := &lot1aOrchRepo{
		toolAccounts: []domain.ToolAccount{
			{ID: 1, OwnerUserID: 1, Provider: "anthropic", ZDR: domain.ZDRMarkYes},
		},
	}
	svc := NewService(stubTxManager{}, lot1aStores(repo),
		&lot1aMachineRepo{machines: map[string]domain.Machine{}},
		&lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{}},
		nil, &recordingEventBus{}, clk)

	client := domain.ProjectMarks{ClientZDR: true}
	usable := domain.InstallationsForProject([]domain.Installation{{ID: 1, MachineID: 10, Tool: "codex"}}, repo.toolAccounts, client)
	if len(usable) != 0 {
		t.Fatalf("all-unmarked installations: usable = %+v, want none", usable)
	}

	insts := []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "codex"},
		{ID: 2, MachineID: 10, Tool: "claude-code"},
	}
	board, err := svc.loadArbitrationBoard(ctx, 1, insts, false)
	if err != nil {
		t.Fatal(err)
	}
	usable = domain.InstallationsForProject(insts, board.toolAccounts, client)
	if len(usable) != 1 || usable[0].Tool != "claude-code" {
		t.Fatalf("usable = %+v, want [claude-code]", usable)
	}
	board.arb = board.arb.ForProject(client, board.toolAccounts)
	board.models = domain.ModelsOffered(board.models, usable, board.toolAccounts, client, true)
	if len(board.models) == 0 {
		t.Fatal("want ZDR-marked models on claude-code/anthropic")
	}
	for _, m := range board.models {
		if m.Account != "anthropic" {
			t.Fatalf("offered model %+v is not on the ZDR-marked account", m)
		}
	}
	choice, _ := board.pick(domain.StandardRank)
	if choice == nil || choice.Model.Account != "anthropic" {
		t.Fatalf("pick = %+v, want anthropic ZDR model", choice)
	}
}

func (*lot1aOrchRepo) GetActionByID(context.Context, int64) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}
