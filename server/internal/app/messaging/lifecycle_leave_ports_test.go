package messaging

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type stubInlineTx struct{}

func (stubInlineTx) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (stubInlineTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubFixedClock struct {
	now time.Time
}

func (c stubFixedClock) Now() time.Time { return c.now }

type stubLifecycleLeaveRepo struct {
	unblocked []domain.QuestionUnblocked
	messagingports.ThreadQueryRepository
	messagingports.ThreadWriteRepository
	messagingports.ThreadLifecycleRepository
	messagingports.ParticipantReadRepository
	messagingports.ParticipantWriteRepository
	messagingports.MessageWriteRepository
	messagingports.RequestRepository
	messagingports.PendingAgentInviteRepository
	messagingports.WakeupRepository
	messagingports.ThreadGrantRepository
	messagingports.GovernanceConductRepository
	messagingports.ThreadViewRepository
	messagingports.ThreadMessagesContextRepository
	messagingports.AgentIdentityRepository
	thread           domain.Thread
	participants     []domain.ThreadParticipant
	stoppedWakeups   []int
	stoppedThreadID  int64
	stoppedReason    string
	listedWakeups    []domain.Wakeup
	withdrawnWakeup  domain.Wakeup
	transferredTo    int64
	transferredSess  *int64
	mandateClearedID int64
	createdMessages  []domain.Message
	nextMsgID        int64
}

func (r *stubLifecycleLeaveRepo) LockThread(context.Context, int64) error { return nil }
func (r *stubLifecycleLeaveRepo) GetThread(context.Context, int64) (domain.Thread, error) {
	return r.thread, nil
}
func (r *stubLifecycleLeaveRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return r.participants, nil
}
func (r *stubLifecycleLeaveRepo) FindParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	for _, p := range r.participants {
		if p.ThreadID == threadID && p.AgentID == agentID && ((p.SessionID == nil && sessionID == nil) || (p.SessionID != nil && sessionID != nil && *p.SessionID == *sessionID)) {
			return p, true, nil
		}
	}
	return domain.ThreadParticipant{}, false, nil
}
func (r *stubLifecycleLeaveRepo) CountPendingRequests(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *stubLifecycleLeaveRepo) CloseThread(_ context.Context, _ int64, closedBy int64, reason, conclusion string, at time.Time) (domain.Thread, error) {
	out := r.thread
	out.State = domain.ThreadStateClosed
	out.ClosedBy = &closedBy
	out.ClosedReason = reason
	out.Conclusion = conclusion
	out.ClosedAt = &at
	r.thread = out
	return out, nil
}
func (r *stubLifecycleLeaveRepo) RevokeThreadAgentGrants(context.Context, int64, *int64, time.Time) error {
	return nil
}
func (r *stubLifecycleLeaveRepo) CancelPendingAgentInvitesForThread(context.Context, int64, time.Time) error {
	return nil
}
func (r *stubLifecycleLeaveRepo) StopActiveWakeupsForThread(_ context.Context, threadID int64, reason string, _ time.Time) ([]int, error) {
	r.stoppedThreadID = threadID
	r.stoppedReason = reason
	return r.stoppedWakeups, nil
}
func (r *stubLifecycleLeaveRepo) WithdrawWakeup(_ context.Context, threadID int64, number int, reason string, _ time.Time) (domain.Wakeup, error) {
	return r.withdrawnWakeup, nil
}
func (r *stubLifecycleLeaveRepo) CreateWakeup(_ context.Context, w domain.Wakeup) (domain.Wakeup, error) {
	w.Number = 1
	return w, nil
}
func (r *stubLifecycleLeaveRepo) ListWakeups(_ context.Context, threadID int64, includeAll bool) ([]domain.Wakeup, error) {
	return r.listedWakeups, nil
}
func (r *stubLifecycleLeaveRepo) ResolveSessionLineageID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *stubLifecycleLeaveRepo) FindThreadCrewPlan(context.Context, int64) (domain.CrewThreadOrigin, domain.StructurePlan, bool, bool, error) {
	return domain.CrewThreadOrigin{}, domain.StructurePlan{}, false, false, nil
}
func (r *stubLifecycleLeaveRepo) CreateMessage(_ context.Context, m domain.Message) (domain.Message, error) {
	r.nextMsgID++
	m.ID = r.nextMsgID
	r.createdMessages = append(r.createdMessages, m)
	return m, nil
}
func (r *stubLifecycleLeaveRepo) UpdateThreadLastActivity(context.Context, int64, *int64, time.Time) error {
	return nil
}
func (r *stubLifecycleLeaveRepo) CreateDecision(_ context.Context, d domain.Decision) (domain.Decision, error) {
	return d, nil
}
func (r *stubLifecycleLeaveRepo) RemoveParticipant(context.Context, int64, int64, *int64) (int64, error) {
	return 1, nil
}
func (r *stubLifecycleLeaveRepo) UnblockQuestionsOnParticipantLeave(context.Context, int64, int64, *int64, time.Time) ([]domain.QuestionUnblocked, error) {
	return r.unblocked, nil
}
func (r *stubLifecycleLeaveRepo) TransferThreadCreator(_ context.Context, _ int64, newAgentID int64, newSessionID *int64) error {
	r.transferredTo = newAgentID
	r.transferredSess = newSessionID
	return nil
}
func (r *stubLifecycleLeaveRepo) ClearThreadMandate(_ context.Context, threadID int64) error {
	r.mandateClearedID = threadID
	return nil
}
func (r *stubLifecycleLeaveRepo) ListAnnouncementsForMessages(context.Context, []int64) ([]messagingports.AnnouncementRow, error) {
	return nil, nil
}
func (r *stubLifecycleLeaveRepo) ListThreadWakeupsRaw(context.Context, int64) ([]messagingports.RawThreadWakeup, error) {
	return nil, nil
}
func (r *stubLifecycleLeaveRepo) ListOpenHumanQuestions(context.Context, int64, []int64) ([]domain.OpenHumanQuestion, error) {
	return nil, nil
}
func (r *stubLifecycleLeaveRepo) GetThreadTeamID(context.Context, int64) (*int64, error) {
	return r.thread.TeamID, nil
}
func (r *stubLifecycleLeaveRepo) GetAgentHandle(context.Context, int64) (string, error) {
	return "a@m", nil
}
func (r *stubLifecycleLeaveRepo) GetAgentHandles(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}

func newLifecycleLeaveTestService(repo *stubLifecycleLeaveRepo, now time.Time) *Service {
	return NewService(stubInlineTx{}, Stores{
		ThreadQueries:         repo,
		ThreadWrites:          repo,
		ThreadLifecycle:       repo,
		ParticipantReads:      repo,
		ParticipantWrites:     repo,
		MessageWrites:         repo,
		Requests:              repo,
		PendingInvites:        repo,
		Wakeups:               repo,
		ThreadGrants:          repo,
		Conduct:               repo,
		ThreadView:            repo,
		ThreadMessagesContext: repo,
		AgentIdentity:         repo,
	}, nil, nil, stubFixedClock{now: now})
}

func TestCloseThreadStopsActiveWakeupsViaWakeupPort(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	sessID := int64(42)
	repo := &stubLifecycleLeaveRepo{
		thread: domain.Thread{
			ID:          100,
			Subject:     "Work",
			State:       domain.ThreadStateOpen,
			Scope:       domain.ThreadScopePersonal,
			OwnerUserID: &ownerID,
			CreatedBy:   11,
		},
		participants: []domain.ThreadParticipant{
			{ID: 1, ThreadID: 100, AgentID: 11, SessionID: &sessID, Role: string(domain.ParticipantRoleCreator), OwnerUserID: ownerID, AgentName: "a", MachineName: "m", SessionCode: "c1"},
		},
		stoppedWakeups: []int{1, 3},
	}
	svc := newLifecycleLeaveTestService(repo, now)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m", SessionCode: "c1"}

	if _, err := svc.CloseThread(context.Background(), actor, CloseThreadInput{ThreadID: 100, Conclusion: "Done cleanly"}); err != nil {
		t.Fatalf("CloseThread: %v", err)
	}
	if repo.stoppedThreadID != 100 || repo.stoppedReason != "thread_closed" {
		t.Fatalf("StopActiveWakeupsForThread called with (%d, %q), want (100, %q)", repo.stoppedThreadID, repo.stoppedReason, "thread_closed")
	}
	if len(repo.createdMessages) != 3 {
		t.Fatalf("createdMessages len = %d, want 3 (2 stopped wakeups + 1 closed line)", len(repo.createdMessages))
	}
}

func TestLeaveThreadTransfersCreatorAndClearsMandateViaThreadPort(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	leavingSess := int64(42)
	succSess := int64(99)
	mandateHolder := int64(11)
	repo := &stubLifecycleLeaveRepo{
		thread: domain.Thread{
			ID:             200,
			Subject:        "Handoff",
			State:          domain.ThreadStateOpen,
			Scope:          domain.ThreadScopePersonal,
			OwnerUserID:    &ownerID,
			CreatedBy:      11,
			CreatedSession: &leavingSess,
			MandateHolder:  &mandateHolder,
			MandateSession: &leavingSess,
		},
		participants: []domain.ThreadParticipant{
			{ID: 1, ThreadID: 200, AgentID: 11, SessionID: &leavingSess, Role: string(domain.ParticipantRoleCreator), OwnerUserID: ownerID, AgentName: "a1", MachineName: "m", SessionCode: "c1"},
			{ID: 2, ThreadID: 200, AgentID: 22, SessionID: &succSess, Role: string(domain.ParticipantRoleMember), OwnerUserID: ownerID, AgentName: "a2", MachineName: "m", SessionCode: "c2"},
		},
	}
	svc := newLifecycleLeaveTestService(repo, now)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: leavingSess, AgentName: "a1", MachineName: "m", SessionCode: "c1"}

	res, err := svc.LeaveThread(context.Background(), actor, 200, "handing over", false)
	if err != nil {
		t.Fatalf("LeaveThread: %v", err)
	}
	if repo.transferredTo != 22 || repo.transferredSess == nil || *repo.transferredSess != succSess {
		t.Fatalf("TransferThreadCreator = (%d, %v), want (22, %d)", repo.transferredTo, repo.transferredSess, succSess)
	}
	if repo.mandateClearedID != 200 || !res.MandateLifted {
		t.Fatalf("ClearThreadMandate = %d, MandateLifted = %v, want (200, true)", repo.mandateClearedID, res.MandateLifted)
	}
}

func TestLeaveThreadTellsTheAgentWhichQuestionsItUnblocks(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	session := int64(5)
	repo := &stubLifecycleLeaveRepo{
		thread: domain.Thread{ID: 300, Subject: "Ask", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 22},
		participants: []domain.ThreadParticipant{
			{ID: 1, ThreadID: 300, AgentID: 11, SessionID: &session, Role: string(domain.ParticipantRoleMember), OwnerUserID: ownerID, AgentName: "op"},
			{ID: 2, ThreadID: 300, AgentID: 22, Role: string(domain.ParticipantRoleCreator), OwnerUserID: ownerID, AgentName: "a", MachineName: "m"},
		},
		unblocked: []domain.QuestionUnblocked{{RequestID: 41, Settled: true, AnsweredCount: 1, ExpectedCount: 1}},
	}
	svc := newLifecycleLeaveTestService(repo, now)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: 5, AgentName: "op", MachineName: "m"}

	if _, err := svc.LeaveThread(context.Background(), actor, 300, "done here", false); err != nil {
		t.Fatalf("LeaveThread: %v", err)
	}
	line := repo.createdMessages[len(repo.createdMessages)-1]
	if !strings.Contains(line.Content, "Question #41 unblocked") || !domain.CarriesSystemAnswer(line.Event, []byte(line.EventData)) {
		t.Fatalf("left line = %q %s", line.Content, line.EventData)
	}
}
