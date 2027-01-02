package messaging

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type entryReceiptKey struct {
	sessionID int64
	threadID  int64
}

type stubEntryReceiptRepo struct {
	messagingports.ThreadQueryRepository
	messagingports.ThreadWriteRepository
	messagingports.ThreadLifecycleRepository
	messagingports.ParticipantReadRepository
	messagingports.ParticipantWriteRepository
	messagingports.MessageWriteRepository
	messagingports.ReceiptRepository
	messagingports.AgentResolutionRepository
	messagingports.AgentIdentityRepository
	messagingports.TeamMembershipRepository
	messagingports.ThreadGrantRepository
	messagingports.AvailabilityRepository
	messagingports.PendingAgentInviteRepository
	messagingports.OfflineInvitationRepository
	messagingports.GovernanceConductRepository
	messagingports.ThreadViewRepository
	messagingports.ThreadMessagesContextRepository
	messagingports.RequestRepository
	messagingports.WakeupRepository

	thread         domain.Thread
	participants   []domain.ThreadParticipant
	nextPartID     int64
	receipts       map[entryReceiptKey]domain.ThreadReceipt
	messages       []domain.Message
	nextMsgID      int64
	breadcrumbs    []domain.Breadcrumb
	agents         map[string]domain.Agent
	handles        map[int64]string
	liveSessions   map[int64][]domain.SessionDetail
	successors     map[int64]domain.SessionDetail
	pendingInvites map[int64]domain.PendingAgentInvite
	teamMembers    map[int64]bool
}

func newStubEntryReceiptRepo(th domain.Thread) *stubEntryReceiptRepo {
	return &stubEntryReceiptRepo{
		thread:         th,
		nextPartID:     10,
		receipts:       make(map[entryReceiptKey]domain.ThreadReceipt),
		agents:         make(map[string]domain.Agent),
		handles:        make(map[int64]string),
		liveSessions:   make(map[int64][]domain.SessionDetail),
		successors:     make(map[int64]domain.SessionDetail),
		pendingInvites: make(map[int64]domain.PendingAgentInvite),
		teamMembers:    make(map[int64]bool),
	}
}

func (r *stubEntryReceiptRepo) ResolveHandoffSuccessor(_ context.Context, _ int64, sessionID int64) (domain.SessionDetail, bool, error) {
	detail, ok := r.successors[sessionID]
	return detail, ok, nil
}

func (r *stubEntryReceiptRepo) GetThread(context.Context, int64) (domain.Thread, error) {
	return r.thread, nil
}
func (r *stubEntryReceiptRepo) LockThread(context.Context, int64) error { return nil }
func (r *stubEntryReceiptRepo) UpdateThreadLastActivity(_ context.Context, _ int64, msgID *int64, at time.Time) error {
	r.thread.LastMessageID = msgID
	r.thread.LastActivityAt = at
	return nil
}
func (r *stubEntryReceiptRepo) ListParticipants(_ context.Context, threadID int64) ([]domain.ThreadParticipant, error) {
	var out []domain.ThreadParticipant
	for _, p := range r.participants {
		if p.ThreadID == threadID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (r *stubEntryReceiptRepo) FindParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	var fallback *domain.ThreadParticipant
	for i := range r.participants {
		p := r.participants[i]
		if p.ThreadID != threadID || p.AgentID != agentID {
			continue
		}
		if sessionID != nil && p.SessionID != nil && *p.SessionID == *sessionID {
			return p, true, nil
		}
		if p.SessionID == nil {
			cp := p
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, true, nil
	}
	return domain.ThreadParticipant{}, false, nil
}
func (r *stubEntryReceiptRepo) AddParticipant(_ context.Context, p domain.ThreadParticipant) (domain.ThreadParticipant, bool, error) {
	for _, existing := range r.participants {
		sameSess := (existing.SessionID == nil && p.SessionID == nil) ||
			(existing.SessionID != nil && p.SessionID != nil && *existing.SessionID == *p.SessionID)
		if existing.ThreadID == p.ThreadID && existing.AgentID == p.AgentID && sameSess {
			return existing, false, nil
		}
	}
	r.nextPartID++
	p.ID = r.nextPartID
	r.participants = append(r.participants, p)
	return p, true, nil
}
func (r *stubEntryReceiptRepo) RemoveParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (int64, error) {
	var kept []domain.ThreadParticipant
	var removed int64
	for _, p := range r.participants {
		match := p.ThreadID == threadID && p.AgentID == agentID &&
			(sessionID == nil || (p.SessionID != nil && *p.SessionID == *sessionID))
		if match {
			removed++
			continue
		}
		kept = append(kept, p)
	}
	if removed == 0 && sessionID != nil {
		kept = kept[:0]
		for _, p := range r.participants {
			if p.ThreadID == threadID && p.AgentID == agentID && p.SessionID == nil {
				removed++
				continue
			}
			kept = append(kept, p)
		}
	}
	r.participants = kept
	return removed, nil
}
func (r *stubEntryReceiptRepo) UnblockQuestionsOnParticipantLeave(context.Context, int64, int64, *int64, time.Time) ([]domain.QuestionUnblocked, error) {
	return nil, nil
}
func (r *stubEntryReceiptRepo) GetThreadMaxMessageID(_ context.Context, threadID int64) (int64, error) {
	var maxID int64
	for _, m := range r.messages {
		if m.ThreadID == threadID && m.ID > maxID {
			maxID = m.ID
		}
	}
	return maxID, nil
}
func (r *stubEntryReceiptRepo) CreateMessage(_ context.Context, m domain.Message) (domain.Message, error) {
	r.nextMsgID++
	m.ID = r.nextMsgID
	r.messages = append(r.messages, m)
	return m, nil
}
func (r *stubEntryReceiptRepo) SeedThreadReceipt(_ context.Context, rec domain.ThreadReceipt) error {
	k := entryReceiptKey{sessionID: rec.SessionID, threadID: rec.ThreadID}
	prev, ok := r.receipts[k]
	if !ok {
		r.receipts[k] = rec
		return nil
	}
	prev.ReceivedUpto = domain.AdvanceReceiptUpto(prev.ReceivedUpto, rec.ReceivedUpto)
	r.receipts[k] = prev
	return nil
}
func (r *stubEntryReceiptRepo) UpsertThreadReceipt(ctx context.Context, rec domain.ThreadReceipt) error {
	return r.SeedThreadReceipt(ctx, rec)
}
func (r *stubEntryReceiptRepo) GetThreadReceiptUpto(_ context.Context, sessionID, threadID int64) (int64, error) {
	return r.receipts[entryReceiptKey{sessionID: sessionID, threadID: threadID}].ReceivedUpto, nil
}
func (r *stubEntryReceiptRepo) GetAgentHandle(_ context.Context, agentID int64) (string, error) {
	if h, ok := r.handles[agentID]; ok {
		return h, nil
	}
	return "agent@host", nil
}
func (r *stubEntryReceiptRepo) GetAgentHandles(context.Context, []int64) (map[int64]string, error) {
	return r.handles, nil
}
func (r *stubEntryReceiptRepo) ResolveAgentByHandle(_ context.Context, _ int64, agentName, machineName string) (domain.Agent, string, error) {
	if ag, ok := r.agents[agentName+"@"+machineName]; ok {
		return ag, machineName, nil
	}
	return domain.Agent{}, "", domain.ErrNotFound
}
func (r *stubEntryReceiptRepo) ListLiveSessionsByAgent(_ context.Context, _, agentID int64) ([]domain.SessionDetail, error) {
	return r.liveSessions[agentID], nil
}
func (r *stubEntryReceiptRepo) ResolveRelayToWrite(context.Context, int64, int64, string) (domain.SessionDetail, bool, bool, error) {
	return domain.SessionDetail{}, false, false, nil
}

func (r *stubEntryReceiptRepo) AgentHasLiveSession(_ context.Context, agentID int64) (bool, error) {
	return len(r.liveSessions[agentID]) > 0, nil
}
func (r *stubEntryReceiptRepo) CreateBreadcrumb(_ context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error) {
	b.ID = int64(len(r.breadcrumbs) + 1)
	r.breadcrumbs = append(r.breadcrumbs, b)
	return b, nil
}
func (r *stubEntryReceiptRepo) GetPendingAgentInvite(_ context.Context, inviteID int64) (domain.PendingAgentInvite, error) {
	inv, ok := r.pendingInvites[inviteID]
	if !ok {
		return domain.PendingAgentInvite{}, domain.ErrNotFound
	}
	return inv, nil
}
func (r *stubEntryReceiptRepo) DecidePendingAgentInvite(_ context.Context, inviteID int64, newState string, decidedBy int64, at time.Time) (bool, error) {
	inv, ok := r.pendingInvites[inviteID]
	if !ok || inv.State != domain.PendingInviteStatePending {
		return false, nil
	}
	inv.State = domain.PendingInviteState(newState)
	inv.DecidedBy = &decidedBy
	inv.DecidedAt = &at
	r.pendingInvites[inviteID] = inv
	return true, nil
}
func (r *stubEntryReceiptRepo) GrantThreadAgent(context.Context, int64, int64, int64, time.Time) error {
	return nil
}
func (r *stubEntryReceiptRepo) UpsertTeamAvailability(context.Context, int64, int64, string, int64, *int64, time.Time) error {
	return nil
}
func (r *stubEntryReceiptRepo) CountPendingRequests(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *stubEntryReceiptRepo) ListThreadWakeupsRaw(context.Context, int64) ([]messagingports.RawThreadWakeup, error) {
	return nil, nil
}
func (r *stubEntryReceiptRepo) ListOpenHumanQuestions(context.Context, int64, []int64) ([]domain.OpenHumanQuestion, error) {
	return nil, nil
}
func (r *stubEntryReceiptRepo) IsTeamMember(_ context.Context, _ int64, userID int64) (bool, error) {
	return r.teamMembers[userID], nil
}
func (r *stubEntryReceiptRepo) HasActiveThreadAgentGrant(context.Context, int64, int64) (bool, error) {
	return true, nil
}
func (r *stubEntryReceiptRepo) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	return domain.User{ID: id, Login: "bob", DisplayName: "Bob", State: "active"}, nil
}
func (r *stubEntryReceiptRepo) GetUserByLogin(_ context.Context, login string) (domain.User, error) {
	return domain.User{ID: 2, Login: login, DisplayName: "Bob", State: "active"}, nil
}
func (r *stubEntryReceiptRepo) EnsureHumanAgent(_ context.Context, u domain.User, _ time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 1, Name: u.Login, AgentType: "human", UserID: &u.ID}, nil
}

func newEntryReceiptTestService(repo *stubEntryReceiptRepo, now time.Time) *Service {
	return NewService(stubInlineTx{}, Stores{
		ThreadQueries:         repo,
		ThreadWrites:          repo,
		ThreadLifecycle:       repo,
		ParticipantReads:      repo,
		ParticipantWrites:     repo,
		MessageWrites:         repo,
		Receipts:              repo,
		AgentResolution:       repo,
		AgentIdentity:         repo,
		TeamMembership:        repo,
		ThreadGrants:          repo,
		Availability:          repo,
		PendingInvites:        repo,
		OfflineInvitations:    repo,
		Conduct:               repo,
		ThreadView:            repo,
		ThreadMessagesContext: repo,
		Requests:              repo,
		Wakeups:               repo,
	}, repo, nil, stubFixedClock{now: now})
}

func TestJoinThreadReturnAfterLeaveAndAlreadyPresent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ownerID := int64(1)
	peerSess := int64(10)
	joinerSess := int64(20)

	repo := newStubEntryReceiptRepo(domain.Thread{
		ID:          100,
		Subject:     "Return check",
		State:       domain.ThreadStateOpen,
		Scope:       domain.ThreadScopePersonal,
		Access:      domain.ThreadAccessFree,
		OwnerUserID: &ownerID,
		CreatedBy:   1,
	})
	repo.handles[1] = "peer@host"
	repo.handles[2] = "joiner@host"
	repo.participants = append(repo.participants, domain.ThreadParticipant{
		ID: 1, ThreadID: 100, AgentID: 1, SessionID: &peerSess, Role: "creator",
	})
	msgBefore, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 100, Kind: domain.MessageKindMessage, Content: "before join"})

	svc := newEntryReceiptTestService(repo, now)
	joiner := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 2, SessionID: joinerSess, AgentName: "joiner", MachineName: "host"}

	res1, err := svc.JoinThread(ctx, joiner, 100, "first entry")
	if err != nil || !res1.Added {
		t.Fatalf("first JoinThread = (%+v, %v)", res1, err)
	}
	gotUpto := repo.receipts[entryReceiptKey{sessionID: joinerSess, threadID: 100}].ReceivedUpto
	if gotUpto != msgBefore.ID {
		t.Fatalf("first JoinThread received_upto = %d, want %d (before joined sysMsg)", gotUpto, msgBefore.ID)
	}

	msgWhileIn, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 100, Kind: domain.MessageKindMessage, Content: "pending while in"})
	resDup, err := svc.JoinThread(ctx, joiner, 100, "re-enter without leaving")
	if err != nil || resDup.Added {
		t.Fatalf("duplicate JoinThread = (%+v, %v)", resDup, err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: joinerSess, threadID: 100}].ReceivedUpto; got != msgBefore.ID {
		t.Fatalf("JoinThread without leaving moved receipt to %d, want %d (keep pending %d)", got, msgBefore.ID, msgWhileIn.ID)
	}

	if _, err := svc.LeaveThread(ctx, joiner, 100, "stepping out", false); err != nil {
		t.Fatalf("LeaveThread: %v", err)
	}
	_, _ = repo.CreateMessage(ctx, domain.Message{ThreadID: 100, Kind: domain.MessageKindMessage, Content: "away 1"})
	msgAway2, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 100, Kind: domain.MessageKindMessage, Content: "away 2"})

	resReturn, err := svc.JoinThread(ctx, joiner, 100, "coming back")
	if err != nil || !resReturn.Added {
		t.Fatalf("return JoinThread = (%+v, %v)", resReturn, err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: joinerSess, threadID: 100}].ReceivedUpto; got != msgAway2.ID {
		t.Fatalf("return JoinThread received_upto = %d, want %d", got, msgAway2.ID)
	}

	otherSess := int64(21)
	repo.receipts[entryReceiptKey{sessionID: otherSess, threadID: 100}] = domain.ThreadReceipt{SessionID: otherSess, ThreadID: 100, ReceivedUpto: msgBefore.ID}
	repo.participants = append(repo.participants, domain.ThreadParticipant{ID: 99, ThreadID: 100, AgentID: 3, SessionID: nil, Role: "member"})
	otherActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 3, SessionID: otherSess, AgentName: "ag", MachineName: "host"}
	if _, err := svc.JoinThread(ctx, otherActor, 100, "already in via agent row"); err != nil {
		t.Fatalf("agent-row JoinThread: %v", err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: otherSess, threadID: 100}].ReceivedUpto; got != msgBefore.ID {
		t.Fatalf("agent-level participant JoinThread moved receipt to %d, want %d", got, msgBefore.ID)
	}
}

func TestInviteParticipantDirectInviteAndReinvite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ownerID := int64(1)
	inviterSess := int64(10)
	targetSess := int64(30)

	repo := newStubEntryReceiptRepo(domain.Thread{
		ID:          200,
		Subject:     "Direct invite",
		State:       domain.ThreadStateOpen,
		Scope:       domain.ThreadScopePersonal,
		Access:      domain.ThreadAccessInvitation,
		OwnerUserID: &ownerID,
		CreatedBy:   1,
	})
	repo.handles[1] = "inviter@host"
	repo.handles[2] = "target@host"
	repo.agents["target@host"] = domain.Agent{ID: 2, Name: "target", MachineID: 1, UserID: &ownerID, AgentType: "gemini"}
	repo.liveSessions[2] = []domain.SessionDetail{{ID: targetSess, AgentID: 2, Code: "t30", AgentName: "target", MachineName: "host", AgentType: "gemini", OwnerUserID: ownerID}}
	repo.participants = append(repo.participants, domain.ThreadParticipant{
		ID: 1, ThreadID: 200, AgentID: 1, SessionID: &inviterSess, Role: "creator",
	})
	msg1, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 200, Kind: domain.MessageKindMessage, Content: "old message"})

	svc := newEntryReceiptTestService(repo, now)
	inviter := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 1, SessionID: inviterSess, AgentName: "inviter", MachineName: "host"}
	targetActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 2, SessionID: targetSess, AgentName: "target", MachineName: "host"}

	res, err := svc.InviteParticipant(ctx, inviter, InviteParticipantInput{
		ThreadID: 200, AgentRef: "target@host", Reason: "check the bug", History: true,
	})
	if err != nil || !res.Added {
		t.Fatalf("InviteParticipant = (%+v, %v)", res, err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: targetSess, threadID: 200}].ReceivedUpto; got != msg1.ID {
		t.Fatalf("direct invite received_upto = %d, want %d", got, msg1.ID)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs = %d, want 1", len(repo.breadcrumbs))
	}
	bc := repo.breadcrumbs[0]
	if bc.Kind != domain.BreadcrumbKindInvitation || bc.FromAgent == nil || *bc.FromAgent != 1 || !strings.Contains(bc.Line, "check the bug") {
		t.Fatalf("unexpected invitation breadcrumb: %+v", bc)
	}

	_, _ = repo.CreateMessage(ctx, domain.Message{ThreadID: 200, Kind: domain.MessageKindMessage, Content: "pending after invite"})
	resDup, err := svc.InviteParticipant(ctx, inviter, InviteParticipantInput{
		ThreadID: 200, AgentRef: "target@host", Reason: "again", History: true,
	})
	if err != nil || resDup.Added {
		t.Fatalf("duplicate InviteParticipant = (%+v, %v)", resDup, err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: targetSess, threadID: 200}].ReceivedUpto; got != msg1.ID {
		t.Fatalf("re-invite while present moved receipt to %d, want %d", got, msg1.ID)
	}

	if _, err := svc.LeaveThread(ctx, targetActor, 200, "done for now", false); err != nil {
		t.Fatalf("LeaveThread: %v", err)
	}
	msgAway, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 200, Kind: domain.MessageKindMessage, Content: "while target away"})
	resReinvite, err := svc.InviteParticipant(ctx, inviter, InviteParticipantInput{
		ThreadID: 200, AgentRef: "target@host", Reason: "follow-up needed", History: true,
	})
	if err != nil || !resReinvite.Added {
		t.Fatalf("re-invite after leave = (%+v, %v)", resReinvite, err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: targetSess, threadID: 200}].ReceivedUpto; got != msgAway.ID {
		t.Fatalf("re-invite received_upto = %d, want %d", got, msgAway.ID)
	}
}

func TestDecidePendingInviteReturnAndAlreadyPresent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ownerID := int64(2)
	teamID := int64(9)
	targetSess := int64(40)

	repo := newStubEntryReceiptRepo(domain.Thread{
		ID: 300, Subject: "Team invite", State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &teamID,
	})
	repo.handles[1] = "owner@odea"
	repo.handles[2] = "teammate@host"
	msg1, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 300, Kind: domain.MessageKindMessage, Content: "old"})
	msg2, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 300, Kind: domain.MessageKindMessage, Content: "during absence"})
	repo.receipts[entryReceiptKey{sessionID: targetSess, threadID: 300}] = domain.ThreadReceipt{
		SessionID: targetSess, ThreadID: 300, ReceivedUpto: msg1.ID,
	}
	repo.pendingInvites[55] = domain.PendingAgentInvite{
		ID: 55, ThreadID: 300, TeamID: teamID, TargetAgentID: 2, TargetSessionID: &targetSess,
		TargetAgentName: "teammate", OwnerUserID: ownerID, OwnerName: "Bob", Reason: "need review",
		State: domain.PendingInviteStatePending,
	}

	svc := newEntryReceiptTestService(repo, now)
	decider := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID}
	if _, err := svc.DecidePendingInvite(ctx, decider, DecidePendingInviteInput{InviteID: 55, Action: "thread_only"}); err != nil {
		t.Fatalf("DecidePendingInvite: %v", err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: targetSess, threadID: 300}].ReceivedUpto; got != msg2.ID {
		t.Fatalf("DecidePendingInvite returning session received_upto = %d, want %d", got, msg2.ID)
	}

	msg3, _ := repo.CreateMessage(ctx, domain.Message{ThreadID: 300, Kind: domain.MessageKindMessage, Content: "pending"})
	repo.pendingInvites[56] = domain.PendingAgentInvite{
		ID: 56, ThreadID: 300, TeamID: teamID, TargetAgentID: 2, TargetSessionID: &targetSess,
		TargetAgentName: "teammate", OwnerUserID: ownerID, OwnerName: "Bob", Reason: "dup",
		State: domain.PendingInviteStatePending,
	}
	if _, err := svc.DecidePendingInvite(ctx, decider, DecidePendingInviteInput{InviteID: 56, Action: "thread_only"}); err != nil {
		t.Fatalf("DecidePendingInvite already present: %v", err)
	}
	if got := repo.receipts[entryReceiptKey{sessionID: targetSess, threadID: 300}].ReceivedUpto; got != msg2.ID || got == msg3.ID {
		t.Fatalf("DecidePendingInvite already-present session moved receipt to %d, want %d", got, msg2.ID)
	}
}
