package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type fakeThreadStepsRepo struct {
	messagingports.ThreadQueryRepository
	messagingports.ThreadWriteRepository
	messagingports.ParticipantReadRepository
	messagingports.MessageWriteRepository
	messagingports.AgentIdentityRepository
	messagingports.UserLookup

	thread       domain.Thread
	participants map[int64]domain.ThreadParticipant
	steps        []domain.ThreadStep
	nextStepID   int64
	nextMsgID    int64
	messages     []domain.Message
	lastActivity *int64
	humanAgent   domain.Agent
	user         domain.User
}

func (r *fakeThreadStepsRepo) LockThread(context.Context, int64) error {
	if r.thread.ID == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *fakeThreadStepsRepo) GetThread(_ context.Context, id int64) (domain.Thread, error) {
	if r.thread.ID != id {
		return domain.Thread{}, domain.ErrNotFound
	}
	return r.thread, nil
}

func (r *fakeThreadStepsRepo) UpdateThreadLastActivity(_ context.Context, _ int64, lastMsgID *int64, _ time.Time) error {
	r.lastActivity = lastMsgID
	return nil
}

func (r *fakeThreadStepsRepo) FindParticipant(_ context.Context, _ int64, agentID int64, _ *int64) (domain.ThreadParticipant, bool, error) {
	p, ok := r.participants[agentID]
	return p, ok, nil
}

func (r *fakeThreadStepsRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	out := make([]domain.ThreadParticipant, 0, len(r.participants))
	for _, p := range r.participants {
		out = append(out, p)
	}
	return out, nil
}

func (r *fakeThreadStepsRepo) ListThreadSteps(_ context.Context, _ int64) ([]domain.ThreadStep, error) {
	out := make([]domain.ThreadStep, len(r.steps))
	copy(out, r.steps)
	return out, nil
}

func (r *fakeThreadStepsRepo) ReplaceThreadSteps(_ context.Context, threadID int64, plan domain.ThreadStepsPlan) ([]domain.ThreadStep, error) {
	out := make([]domain.ThreadStep, len(plan.Final))
	copy(out, plan.Final)
	for i := plan.ReinsertFrom; i < len(out); i++ {
		r.nextStepID++
		out[i].ID = r.nextStepID
		out[i].ThreadID = threadID
	}
	r.steps = out
	res := make([]domain.ThreadStep, len(out))
	copy(res, out)
	return res, nil
}

func (r *fakeThreadStepsRepo) CreateMessage(_ context.Context, msg domain.Message) (domain.Message, error) {
	r.nextMsgID++
	msg.ID = r.nextMsgID
	r.messages = append(r.messages, msg)
	return msg, nil
}

func (r *fakeThreadStepsRepo) GetAgentHandle(context.Context, int64) (string, error) {
	return "alice-dev@box", nil
}

func (r *fakeThreadStepsRepo) EnsureHumanAgent(context.Context, domain.User, time.Time) (domain.Agent, error) {
	return r.humanAgent, nil
}

func (r *fakeThreadStepsRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return r.user, nil
}

func newTestStepsService(repo *fakeThreadStepsRepo, clk ports.Clock) *Service {
	return NewService(stubInlineTx{}, Stores{
		ThreadQueries:    repo,
		ThreadWrites:     repo,
		ParticipantReads: repo,
		ThreadSteps:      repo,
		MessageWrites:    repo,
		AgentIdentity:    repo,
	}, repo, nil, clk)
}

func TestReplaceThreadStepsLifecycleAndGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ownerID := int64(1)
	sessID := int64(50)
	repo := &fakeThreadStepsRepo{
		thread: domain.Thread{
			ID:          10,
			Subject:     "Long feature",
			Scope:       domain.ThreadScopePersonal,
			OwnerUserID: &ownerID,
			State:       domain.ThreadStateOpen,
			Access:      domain.ThreadAccessFree,
		},
		participants: map[int64]domain.ThreadParticipant{
			20: {ID: 1, ThreadID: 10, AgentID: 20, SessionID: &sessID, Role: "member"},
		},
		humanAgent: domain.Agent{ID: 5, Name: "alice", AgentType: domain.AgentTypeHuman},
		user:       domain.User{ID: ownerID, Login: "alice", DisplayName: "Alice"},
	}
	svc := newTestStepsService(repo, clk)
	sessionActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 20, SessionID: sessID, AgentName: "alice-dev", MachineName: "box"}
	humanActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "alice"}

	res1, err := svc.ReplaceThreadSteps(context.Background(), sessionActor, ReplaceThreadStepsInput{
		ThreadID: 10,
		Version:  "0",
		Steps: []domain.ThreadStepInput{
			{Body: "Write domain rules", Status: domain.ThreadStepStatusInProgress},
			{Body: "Add migration", Status: domain.ThreadStepStatusToDiscuss},
		},
	})
	if err != nil {
		t.Fatalf("first replace: %v", err)
	}
	if len(res1.Steps) != 2 || len(res1.SystemMessageIDs) != 2 || repo.lastActivity == nil {
		t.Fatalf("unexpected first result: %+v", res1)
	}
	if repo.messages[0].Event != "step_added" || repo.messages[1].Event != "step_added" {
		t.Fatalf("expected step_added events, got %+v", repo.messages)
	}

	_, err = svc.ReplaceThreadSteps(context.Background(), humanActor, ReplaceThreadStepsInput{
		ThreadID: 10,
		Version:  "0",
		Steps:    []domain.ThreadStepInput{{Body: "Overwrite", Status: domain.ThreadStepStatusToDiscuss}},
	})
	var staleErr *domain.StaleThreadStepsError
	if !errors.As(err, &staleErr) || staleErr.CurrentVersion != res1.Version || len(staleErr.CurrentSteps) != 2 {
		t.Fatalf("expected StaleThreadStepsError with current list, got %v", err)
	}

	clk.Advance(time.Hour)
	step1ID := res1.Steps[0].ID
	res2, err := svc.ReplaceThreadSteps(context.Background(), humanActor, ReplaceThreadStepsInput{
		ThreadID: 10,
		Version:  res1.Version,
		Steps: []domain.ThreadStepInput{
			{ID: &step1ID, Body: "Write domain rules", Status: domain.ThreadStepStatusDone},
		},
	})
	if err != nil {
		t.Fatalf("human replace: %v", err)
	}
	if len(res2.Steps) != 1 || res2.Steps[0].Status != domain.ThreadStepStatusDone || len(res2.SystemMessageIDs) != 2 {
		t.Fatalf("unexpected second result: %+v", res2)
	}
	if repo.messages[2].Event != "step_removed" || repo.messages[3].Event != "step_status" {
		t.Fatalf("expected step_removed + step_status, got %q and %q", repo.messages[2].Event, repo.messages[3].Event)
	}

	outsider := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 99, SessionID: 99, AgentName: "bob-dev", MachineName: "box"}
	_, err = svc.ReplaceThreadSteps(context.Background(), outsider, ReplaceThreadStepsInput{
		ThreadID: 10,
		Version:  res2.Version,
		Steps:    nil,
	})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.HTTPStatus() != 403 {
		t.Fatalf("outsider session: got %v, want 403 refusal", err)
	}

	repo.thread.State = domain.ThreadStateClosed
	_, err = svc.ReplaceThreadSteps(context.Background(), humanActor, ReplaceThreadStepsInput{
		ThreadID: 10,
		Version:  res2.Version,
		Steps:    nil,
	})
	if !errors.As(err, &ref) || ref.HTTPStatus() != 409 || ref.Code != apiv3.CodeThreadClosed {
		t.Fatalf("closed thread: got %v, want 409 thread_closed", err)
	}
}
