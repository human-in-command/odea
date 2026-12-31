package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

// createWithoutMeRepo extends the lifecycle stub with what opening a thread
// needs: the target resolution of agent@machine addresses, the thread and
// participant writes, the receipts, and the opening flag read at close.
type createWithoutMeRepo struct {
	*stubLifecycleLeaveRepo
	nextThreadID  int64
	breadcrumbs   int
	receipts      int
	openedOutside bool
}

// The addressable agents: bob and carol, one live session each, on machine m.
var createWithoutMeAgents = map[string]domain.Agent{
	"bob":   {ID: 21, MachineID: 1, AgentType: "claude-code", Name: "bob", UserID: ptrInt64(7)},
	"carol": {ID: 22, MachineID: 1, AgentType: "claude-code", Name: "carol", UserID: ptrInt64(7)},
}

func ptrInt64(v int64) *int64 { return &v }

func (r *createWithoutMeRepo) ResolveAgentByHandle(_ context.Context, _ int64, agentName, machineName string) (domain.Agent, string, error) {
	agent, ok := createWithoutMeAgents[agentName]
	if !ok || machineName != "m" {
		return domain.Agent{}, "", domain.ErrNotFound
	}
	return agent, machineName, nil
}

func (r *createWithoutMeRepo) ResolveTeamMemberAgentByHandle(context.Context, int64, string, string) (domain.Agent, string, error) {
	return domain.Agent{}, "", domain.ErrNotFound
}

func (r *createWithoutMeRepo) ResolveSessionByCode(context.Context, int64, string) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (r *createWithoutMeRepo) ResolveRelayToWrite(context.Context, int64, int64, string) (domain.SessionDetail, bool, bool, error) {
	return domain.SessionDetail{}, false, false, nil
}

func (r *createWithoutMeRepo) ResolveHandoffSuccessor(context.Context, int64, int64) (domain.SessionDetail, bool, error) {
	return domain.SessionDetail{}, false, nil
}

func (r *createWithoutMeRepo) ListLiveSessionsByAgent(_ context.Context, _, agentID int64) ([]domain.SessionDetail, error) {
	for name, agent := range createWithoutMeAgents {
		if agent.ID != agentID {
			continue
		}
		return []domain.SessionDetail{{
			Session:     domain.Session{ID: agentID + 200, AgentID: agentID, Code: "c" + name},
			AgentName:   name,
			AgentType:   agent.AgentType,
			MachineID:   agent.MachineID,
			MachineName: "m",
			OwnerUserID: 7,
		}}, nil
	}
	return nil, nil
}

func (r *createWithoutMeRepo) CreateThread(_ context.Context, t domain.Thread) (domain.Thread, error) {
	r.nextThreadID = 100
	t.ID = r.nextThreadID
	r.thread = t
	return t, nil
}

func (r *createWithoutMeRepo) AddParticipant(_ context.Context, p domain.ThreadParticipant) (domain.ThreadParticipant, bool, error) {
	r.participants = append(r.participants, p)
	return p, true, nil
}

func (r *createWithoutMeRepo) CreateBreadcrumb(_ context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error) {
	r.breadcrumbs++
	return b, nil
}

type createReceipts struct {
	messagingports.ReceiptRepository
	repo *createWithoutMeRepo
}

func (c createReceipts) UpsertThreadReceipt(_ context.Context, _ domain.ThreadReceipt) error {
	c.repo.receipts++
	return nil
}

func (r *createWithoutMeRepo) OpenedWithoutCreator(context.Context, int64) (bool, error) {
	return r.openedOutside, nil
}

func (r *createWithoutMeRepo) GetAgentHandle(context.Context, int64) (string, error) {
	return "a@m", nil
}

func serviceFor(repo *createWithoutMeRepo, now time.Time) *Service {
	return NewService(stubInlineTx{}, Stores{
		AgentResolution:       repo,
		AgentIdentity:         repo,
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
		Receipts:              createReceipts{repo: repo},
		ThreadMessagesContext: repo,
	}, nil, nil, stubFixedClock{now: now})
}

func creatorActor() domain.Actor {
	return domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 11, SessionID: 42, AgentName: "a", MachineName: "m", SessionCode: "c1"}
}

func participantAgentIDs(parts []domain.ThreadParticipant) map[int64]bool {
	ids := map[int64]bool{}
	for _, p := range parts {
		ids[p.AgentID] = true
	}
	return ids
}

func TestCreateThreadWithoutMeLeavesTheCreatorOut(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
	svc := serviceFor(repo, now)

	th, err := svc.CreateThread(context.Background(), creatorActor(), CreateThreadInput{
		Subject:      "Work",
		Participants: []string{"bob@m", "carol@m"},
		WithoutMe:    true,
	})
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	if th.ID != 100 {
		t.Fatalf("thread id = %d, want 100", th.ID)
	}
	ids := participantAgentIDs(repo.participants)
	if ids[11] {
		t.Fatalf("the creator was entered in a thread opened without it: participants %+v", repo.participants)
	}
	if !ids[21] || !ids[22] {
		t.Fatalf("bob and carol must be participants, got %+v", repo.participants)
	}
	if repo.receipts != 0 {
		t.Fatalf("receipts = %d, want 0: the creator is not in the thread", repo.receipts)
	}
	if len(repo.createdMessages) == 0 {
		t.Fatal("no opening event was written")
	}
	opened := repo.createdMessages[0]
	if opened.Event != string(domain.EventKindOpened) {
		t.Fatalf("first message event = %q, want %q", opened.Event, domain.EventKindOpened)
	}
	var data map[string]any
	if err := json.Unmarshal(opened.EventData, &data); err != nil {
		t.Fatalf("opening event data: %v", err)
	}
	if outside, _ := data["outside"].(bool); !outside {
		t.Fatalf("opening event must be flagged outside, got %s", opened.EventData)
	}
}

func TestCreateThreadWithCreatorKeepsTheCreatorAndNoFlag(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
	svc := serviceFor(repo, now)

	if _, err := svc.CreateThread(context.Background(), creatorActor(), CreateThreadInput{
		Subject:      "Work",
		Participants: []string{"bob@m"},
	}); err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	if !participantAgentIDs(repo.participants)[11] {
		t.Fatalf("the creator must be entered without without_me, got %+v", repo.participants)
	}
	if repo.receipts != 1 {
		t.Fatalf("receipts = %d, want 1 for the creating session", repo.receipts)
	}
	var data map[string]any
	if err := json.Unmarshal(repo.createdMessages[0].EventData, &data); err != nil {
		t.Fatalf("opening event data: %v", err)
	}
	if _, flagged := data["outside"]; flagged {
		t.Fatalf("a thread opened with its creator must not be flagged outside: %s", repo.createdMessages[0].EventData)
	}
}

func TestCreateThreadWithoutMeRefusesFewerThanTwoOthers(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
	svc := serviceFor(repo, now)

	_, err := svc.CreateThread(context.Background(), creatorActor(), CreateThreadInput{
		Subject:      "Work",
		Participants: []string{"bob@m"},
		WithoutMe:    true,
	})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotEnoughParticipants {
		t.Fatalf("err = %v, want refusal %q", err, apiv3.CodeNotEnoughParticipants)
	}
	if len(repo.participants) != 0 || len(repo.createdMessages) != 0 || repo.thread.ID != 0 {
		t.Fatalf("a refused opening wrote something: participants=%d messages=%d thread=%d",
			len(repo.participants), len(repo.createdMessages), repo.thread.ID)
	}
}

// closeOpenedWithoutMe builds a thread opened without its creator, owned by user 7.
func closeOpenedWithoutMe(t *testing.T, opened bool, creatorAgent int64, creatorSession int64, sessionCreated int64) (*Service, *createWithoutMeRepo, domain.Actor) {
	t.Helper()
	now := time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)
	owner := int64(7)
	base := &stubLifecycleLeaveRepo{thread: domain.Thread{
		ID:             100,
		Subject:        "Work",
		State:          domain.ThreadStateOpen,
		Scope:          domain.ThreadScopePersonal,
		OwnerUserID:    &owner,
		CreatedBy:      creatorAgent,
		CreatedSession: ptrInt64(sessionCreated),
		Access:         domain.ThreadAccessInvitation,
	}, participants: []domain.ThreadParticipant{
		{ID: 1, ThreadID: 100, AgentID: 21, SessionID: ptrInt64(221), Role: string(domain.ParticipantRoleMember), OwnerUserID: owner, AgentName: "bob", MachineName: "m", SessionCode: "cbob"},
		{ID: 2, ThreadID: 100, AgentID: 22, SessionID: ptrInt64(222), Role: string(domain.ParticipantRoleMember), OwnerUserID: owner, AgentName: "carol", MachineName: "m", SessionCode: "ccarol"},
	}}
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: base, openedOutside: opened}
	svc := serviceFor(repo, now)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: creatorAgent, SessionID: creatorSession, AgentName: "a", MachineName: "m", SessionCode: "c1"}
	return svc, repo, actor
}

func TestCloseByTheCreatingSessionOfAThreadOpenedWithoutItIsAccepted(t *testing.T) {
	t.Parallel()
	svc, repo, actor := closeOpenedWithoutMe(t, true, 11, 42, 42)
	if _, err := svc.CloseThread(context.Background(), actor, CloseThreadInput{ThreadID: 100, Conclusion: "Done"}); err != nil {
		t.Fatalf("CloseThread by the creating session: %v", err)
	}
	if repo.thread.State != domain.ThreadStateClosed {
		t.Fatalf("thread state = %q, want closed", repo.thread.State)
	}
}

func TestCloseIsRefusedToAnotherSessionOfTheCreatingAgent(t *testing.T) {
	t.Parallel()
	svc, repo, actor := closeOpenedWithoutMe(t, true, 11, 43, 42)
	if _, err := svc.CloseThread(context.Background(), actor, CloseThreadInput{ThreadID: 100, Conclusion: "Done"}); !isRefusal(err) {
		t.Fatal("another session of the creating agent closed a thread it did not open")
	}
	if repo.thread.State == domain.ThreadStateClosed {
		t.Fatal("the thread was closed by a refused session")
	}
}

func TestCloseIsRefusedWhenTheThreadWasNotOpenedWithoutItsCreator(t *testing.T) {
	t.Parallel()
	svc, repo, actor := closeOpenedWithoutMe(t, false, 11, 42, 42)
	if _, err := svc.CloseThread(context.Background(), actor, CloseThreadInput{ThreadID: 100, Conclusion: "Done"}); !isRefusal(err) {
		t.Fatal("the creator of a thread opened with it, having left it, closed it")
	}
	if repo.thread.State == domain.ThreadStateClosed {
		t.Fatal("the thread was closed by a refused creator")
	}
}

func TestCloseIsRefusedToACreatorNoLongerAdmitted(t *testing.T) {
	t.Parallel()
	svc, repo, actor := closeOpenedWithoutMe(t, true, 11, 42, 42)
	actor.UserID = 99 // another owner: the personal thread is no longer theirs to reach
	if _, err := svc.CloseThread(context.Background(), actor, CloseThreadInput{ThreadID: 100, Conclusion: "Done"}); !isRefusal(err) {
		t.Fatal("a creator no longer admitted to the thread closed it")
	}
	if repo.thread.State == domain.ThreadStateClosed {
		t.Fatal("the thread was closed by a creator no longer admitted")
	}
}

// isRefusal tells whether err is a refusal of the domain: the answer a session
// that cannot reach the thread gets, not an internal failure.
func isRefusal(err error) bool {
	var ref *domain.Refusal
	return errors.As(err, &ref)
}
