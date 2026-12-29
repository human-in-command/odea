package messaging

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type leaveReqStubRepo struct {
	*stubLifecycleLeaveRepo
	openRequestIDs []int64
	closedRows     []messagingports.ClosedSessionRequest
	closedCause    domain.RequestClosedCause
	breadcrumbs    []domain.Breadcrumb
}

func (r *leaveReqStubRepo) ListOpenRequestsForLeavingSession(_ context.Context, _, _ int64, _ *int64, _ bool) ([]int64, error) {
	return append([]int64(nil), r.openRequestIDs...), nil
}

func (r *leaveReqStubRepo) CloseOpenRequestsOnLeave(_ context.Context, _, _ int64, _ *int64, _ bool, cause domain.RequestClosedCause, _ time.Time) ([]messagingports.ClosedSessionRequest, error) {
	r.closedCause = cause
	return append([]messagingports.ClosedSessionRequest(nil), r.closedRows...), nil
}

func (r *leaveReqStubRepo) CreateBreadcrumb(_ context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error) {
	b.ID = int64(len(r.breadcrumbs) + 1)
	r.breadcrumbs = append(r.breadcrumbs, b)
	return b, nil
}

func newLeaveRequestsTestService(repo *leaveReqStubRepo, bus ports.EventBus, now time.Time) *Service {
	return NewService(stubInlineTx{}, Stores{
		ThreadQueries:     repo,
		ThreadWrites:      repo,
		ThreadLifecycle:   repo,
		ParticipantReads:  repo,
		ParticipantWrites: repo,
		MessageWrites:     repo,
		Requests:          repo,
		RequestLeave:      repo,
		Conduct:           repo,
		AgentIdentity:     repo,
	}, nil, bus, stubFixedClock{now: now})
}

func TestLeaveThreadGuardrailAndConfirm(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	leavingSess := int64(50)
	otherSess := int64(60)
	authorSess := int64(70)

	t.Run("refuses with 409 pending_requests when confirm is false", func(t *testing.T) {
		repo := &leaveReqStubRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
				thread: domain.Thread{ID: 400, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 22},
				participants: []domain.ThreadParticipant{
					{ID: 1, ThreadID: 400, AgentID: 11, SessionID: &leavingSess, Role: string(domain.ParticipantRoleMember), OwnerUserID: ownerID, AgentName: "a1", MachineName: "m", SessionCode: "c1"},
					{ID: 2, ThreadID: 400, AgentID: 22, SessionID: &otherSess, Role: string(domain.ParticipantRoleCreator), OwnerUserID: ownerID, AgentName: "a2", MachineName: "m", SessionCode: "c2"},
				},
			},
			openRequestIDs: []int64{901, 902},
		}
		svc := newLeaveRequestsTestService(repo, nil, now)
		actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: leavingSess, AgentName: "a1", MachineName: "m", SessionCode: "c1"}

		_, err := svc.LeaveThread(context.Background(), actor, 400, "done", false)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 || ref.Code != apiv3.CodePendingRequests {
			t.Fatalf("LeaveThread err = %v, want 409 pending_requests", err)
		}
		if !strings.Contains(ref.Why, "901, 902") {
			t.Fatalf("refusal Why = %q, want open request IDs", ref.Why)
		}
		if len(repo.createdMessages) != 0 {
			t.Fatalf("expected no leave system message on refusal, got %d", len(repo.createdMessages))
		}
	})

	t.Run("confirm=true closes open requests and notifies non-human authors", func(t *testing.T) {
		repo := &leaveReqStubRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
				thread: domain.Thread{ID: 400, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: 22},
				participants: []domain.ThreadParticipant{
					{ID: 1, ThreadID: 400, AgentID: 11, SessionID: &leavingSess, Role: string(domain.ParticipantRoleMember), OwnerUserID: ownerID, AgentName: "a1", MachineName: "m", SessionCode: "c1"},
					{ID: 2, ThreadID: 400, AgentID: 22, SessionID: &otherSess, Role: string(domain.ParticipantRoleCreator), OwnerUserID: ownerID, AgentName: "a2", MachineName: "m", SessionCode: "c2"},
				},
			},
			closedRows: []messagingports.ClosedSessionRequest{
				{MessageID: 901, AuthorAgentID: 22, AuthorSessionID: &authorSess, AuthorAgentType: "gemini"},
				{MessageID: 902, AuthorAgentID: 33, AuthorAgentType: "human"},
				{MessageID: 903, AuthorAgentID: 11, AuthorSessionID: &otherSess, AuthorAgentType: "gemini"},
				{MessageID: 904, AuthorAgentID: 11, AuthorSessionID: &leavingSess, AuthorAgentType: "gemini"},
			},
		}
		svc := newLeaveRequestsTestService(repo, nil, now)
		actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: leavingSess, AgentName: "a1", MachineName: "m", SessionCode: "c1"}

		res, err := svc.LeaveThread(context.Background(), actor, 400, "moving on", true)
		if err != nil {
			t.Fatalf("LeaveThread(confirm=true): %v", err)
		}
		if repo.closedCause != domain.RequestClosedCauseLeftThread {
			t.Fatalf("closedCause = %q, want %q", repo.closedCause, domain.RequestClosedCauseLeftThread)
		}
		if len(res.ClosedRequests) != 4 || res.ClosedRequests[0] != 901 || res.ClosedRequests[3] != 904 {
			t.Fatalf("ClosedRequests = %v, want [901 902 903 904]", res.ClosedRequests)
		}
		if len(repo.breadcrumbs) != 2 || repo.breadcrumbs[0].ToAgent != 22 || repo.breadcrumbs[1].ToAgent != 11 || *repo.breadcrumbs[1].ToSession != otherSess {
			t.Fatalf("breadcrumbs = %+v, want 2 signal breadcrumbs (agent 22 + sibling session %d)", repo.breadcrumbs, otherSess)
		}
		lastMsg := repo.createdMessages[len(repo.createdMessages)-1]
		if !strings.Contains(lastMsg.Content, "Closed 4 open request(s) without answer") {
			t.Fatalf("leave system message = %q, want closed requests note", lastMsg.Content)
		}
	})
}
