package messaging

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

const (
	caseOwner   = int64(7)
	caseThread  = int64(100)
	caseSession = int64(42)
)

var (
	caseHuman = domain.Actor{Kind: domain.ActorOperator, UserID: caseOwner, UserLogin: "owner"}
	caseAgent = domain.Actor{Kind: domain.ActorSession, UserID: caseOwner, AgentID: 11, SessionID: caseSession, AgentName: "a", MachineName: "m", SessionCode: "c1"}
)

type threadStateRepo struct {
	*stubLifecycleLeaveRepo
	messagingports.ThreadReadRepository
	messagingports.ThreadEntryRepository
	messagingports.ThreadEntryRequestsRepository
	messagingports.ThreadStateRepository
	*stubThreadActionsRepo

	pending       int
	decisions     []domain.Decision
	grantsRevoked bool
	participates  bool
	openedToTeam  bool
	dismissedBy   int64
	note          *string
	signal        string
}

func (r *threadStateRepo) LoadVisibleThread(context.Context, int64, int64) (messagingports.VisibleThreadMeta, error) {
	thread := r.thread
	return messagingports.VisibleThreadMeta{
		ID: thread.ID, Subject: thread.Subject, State: thread.State, Scope: thread.Scope, OwnerUserID: thread.OwnerUserID,
		TeamID: thread.TeamID, TeamVisibility: thread.TeamVisibility, Access: thread.Access, CreatedBy: thread.CreatedBy,
	}, nil
}
func (r *threadStateRepo) CountPendingRequests(context.Context, int64) (int, error) {
	return r.pending, nil
}
func (r *threadStateRepo) ListPendingRequestRecipients(context.Context, int64) ([]messagingports.PendingRecipientRow, error) {
	if r.pending == 0 {
		return nil, nil
	}
	return []messagingports.PendingRecipientRow{{RequestID: 5, Handle: "b@m", SessionCode: "c2"}, {RequestID: 5, Handle: "c@m"}}, nil
}
func (r *threadStateRepo) ReopenThread(context.Context, int64, time.Time) (domain.Thread, error) {
	r.thread.State = domain.ThreadStateOpen
	return r.thread, nil
}
func (r *threadStateRepo) CreateDecision(_ context.Context, d domain.Decision) (domain.Decision, error) {
	r.decisions = append(r.decisions, d)
	return d, nil
}
func (r *threadStateRepo) RevokeThreadAgentGrants(context.Context, int64, *int64, time.Time) error {
	r.grantsRevoked = true
	return nil
}
func (r *threadStateRepo) EnsureHumanAgent(context.Context, domain.User, time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 90}, nil
}
func (r *threadStateRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return domain.User{ID: caseOwner, Login: "owner"}, nil
}
func (r *threadStateRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}
func (r *threadStateRepo) IsAgentThreadParticipant(context.Context, int64, int64) (bool, error) {
	return r.participates, nil
}
func (r *threadStateRepo) OpenThreadToTeam(context.Context, int64) error {
	r.openedToTeam = true
	return nil
}
func (r *threadStateRepo) GetPendingEntryRequest(context.Context, int64) (messagingports.EntryRequestRow, error) {
	return messagingports.EntryRequestRow{ID: 3, ThreadID: caseThread, AgentID: 22, SessionID: 8, MachineID: 2}, nil
}
func (r *threadStateRepo) ListPendingEntryRequests(context.Context, int64) ([]messagingports.PendingEntryRequestRow, error) {
	return []messagingports.PendingEntryRequestRow{{ID: 3, AgentID: 22, SessionID: 8}}, nil
}
func (r *threadStateRepo) RejectPendingEntryRequest(_ context.Context, _ int64, _ *int64, note *string) (bool, error) {
	r.note = note
	return true, nil
}
func (r *threadStateRepo) DismissPendingEntryRequest(_ context.Context, _, userID int64) (bool, error) {
	r.dismissedBy = userID
	return true, nil
}
func (r *threadStateRepo) InsertSignalBreadcrumb(_ context.Context, _, _ int64, line string, _ *int64, _ time.Time, _ *int64) (int64, error) {
	r.signal = line
	return 1, nil
}

func newThreadStateCase(state string) (*Service, *threadStateRepo) {
	owner := caseOwner
	session := caseSession
	repo := &threadStateRepo{
		stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
			thread: domain.Thread{ID: caseThread, Subject: "Work", State: state, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, CreatedBy: 11, Access: domain.ThreadAccessInvitation},
			participants: []domain.ThreadParticipant{
				{ID: 1, ThreadID: caseThread, AgentID: 11, SessionID: &session, Role: string(domain.ParticipantRoleCreator), OwnerUserID: owner},
			},
		},
		stubThreadActionsRepo: &stubThreadActionsRepo{renameInfo: messagingports.ThreadRenameInfo{CreatedBy: 11}},
	}
	svc := NewService(stubInlineTx{}, Stores{
		ThreadQueries: repo, ThreadWrites: repo, ThreadLifecycle: repo, ParticipantReads: repo, ParticipantWrites: repo,
		MessageWrites: repo, Requests: repo, PendingInvites: repo, Wakeups: repo, ThreadGrants: repo, Conduct: repo,
		ThreadView: repo, ThreadMessagesContext: repo, AgentIdentity: repo, ThreadRead: repo, ThreadEntry: repo,
		ThreadEntryRequests: repo, ThreadState: repo, ThreadMetadataActions: repo,
	}, repo, nil, stubFixedClock{now: time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)})
	return svc, repo
}

func refusalCode(err error) apiv3.RefusalCode {
	var ref *domain.Refusal
	if errors.As(err, &ref) {
		return ref.Code
	}
	if err != nil {
		return apiv3.RefusalCode(err.Error())
	}
	return ""
}

func TestThreadCloseAndReopenByHumanAndAgent(t *testing.T) {
	t.Parallel()
	type outcome struct {
		refusal  apiv3.RefusalCode
		line     string
		decision string
	}
	cases := []struct {
		name, verb, state, text string
		pending                 int
		human, agent            outcome
	}{
		{name: "close with a conclusion", verb: "close", state: "open", text: "Done",
			human: outcome{line: "Thread closed by operator: Done", decision: "Done"},
			agent: outcome{line: "Thread closed: Done", decision: "Done"}},
		{name: "close without a conclusion", verb: "close", state: "open",
			human: outcome{line: "Thread closed by operator.", decision: "Thread closed by operator"},
			agent: outcome{refusal: apiv3.CodeInvalidField}},
		{name: "close with open requests", verb: "close", state: "open", text: "Done", pending: 1,
			human: outcome{refusal: apiv3.CodePendingRequests},
			agent: outcome{refusal: apiv3.CodePendingRequests}},
		{name: "close a closed thread", verb: "close", state: "closed", text: "Done",
			human: outcome{refusal: apiv3.CodeThreadClosed},
			agent: outcome{refusal: apiv3.CodeAlreadyClosed}},
		{name: "reopen with a reason", verb: "reopen", state: "closed", text: "More work",
			human: outcome{line: "Thread reopened by operator: More work", decision: "More work"},
			agent: outcome{line: "Thread reopened: More work", decision: "More work"}},
		{name: "reopen with a long reason", verb: "reopen", state: "closed", text: strings.Repeat("r", apiv3.LineMaxLen+1),
			human: outcome{line: "Thread reopened by operator: " + strings.Repeat("r", apiv3.LineMaxLen+1), decision: strings.Repeat("r", apiv3.LineMaxLen+1)},
			agent: outcome{refusal: apiv3.CodeLineTooLong}},
		{name: "reopen an open thread", verb: "reopen", state: "open",
			human: outcome{refusal: apiv3.CodeAlreadyOpen},
			agent: outcome{refusal: apiv3.CodeAlreadyOpen}},
		{name: "reopen an archived thread", verb: "reopen", state: "archived",
			human: outcome{refusal: apiv3.CodeThreadArchived},
			agent: outcome{refusal: apiv3.CodeThreadArchived}},
	}
	for _, tc := range cases {
		for who, want := range map[string]outcome{"human": tc.human, "agent": tc.agent} {
			t.Run(tc.name+"/"+who, func(t *testing.T) {
				svc, repo := newThreadStateCase(tc.state)
				repo.pending = tc.pending
				ctx := context.Background()
				var err error
				var pending []domain.PendingRequest
				switch {
				case tc.verb == "close" && who == "human":
					_, pending, err = svc.CloseThreadFromInterface(ctx, caseHuman, caseThread, tc.text, false)
				case tc.verb == "close":
					_, err = svc.CloseThread(ctx, caseAgent, CloseThreadInput{ThreadID: caseThread, Conclusion: tc.text})
				case who == "human":
					_, err = svc.ReopenThreadFromInterface(ctx, caseHuman, caseThread, tc.text)
				default:
					_, err = svc.ReopenThread(ctx, caseAgent, ReopenThreadInput{ThreadID: caseThread, Reason: tc.text})
				}
				if len(pending) > 0 {
					if who != "human" || want.refusal != apiv3.CodePendingRequests || !slices.Equal(pending[0].Recipients, []string{"b@m#c2", "c@m"}) {
						t.Fatalf("pending = %+v", pending)
					}
				} else if got := refusalCode(err); got != want.refusal {
					t.Fatalf("refusal = %q, want %q", got, want.refusal)
				}
				if want.line == "" {
					if len(repo.createdMessages) != 0 || len(repo.decisions) != 0 {
						t.Fatalf("a refused change wrote %+v %+v", repo.createdMessages, repo.decisions)
					}
					return
				}
				if len(repo.createdMessages) != 1 || repo.createdMessages[0].Content != want.line {
					t.Fatalf("lines = %+v, want %q", repo.createdMessages, want.line)
				}
				if len(repo.decisions) != 1 || repo.decisions[0].Text != want.decision || repo.decisions[0].SaidByHuman != (who == "human") {
					t.Fatalf("decisions = %+v, want %q", repo.decisions, want.decision)
				}
				if tc.verb == "close" && (!repo.grantsRevoked || repo.stoppedReason != "thread_closed") {
					t.Fatalf("close kept the grants or the wake-ups")
				}
			})
		}
	}
}

func TestThreadRenameAccessAndJoinRejectionByHumanAndAgent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rename := func(state, subject string) (human, agent apiv3.RefusalCode) {
		svc, repo := newThreadStateCase(state)
		_, errHuman := svc.RenameThreadFromInterface(ctx, caseHuman, caseThread, subject)
		_, errAgent := svc.RenameThreadParity(ctx, caseAgent, domain.ThreadSummary{ID: caseThread, Subject: repo.thread.Subject, State: state}, caseThread, subject)
		return refusalCode(errHuman), refusalCode(errAgent)
	}
	if human, agent := rename("open", "New subject"); human != "" || agent != "" {
		t.Fatalf("rename = %q, %q", human, agent)
	}
	if human, agent := rename("archived", "New subject"); human != apiv3.CodeThreadArchived || agent != apiv3.CodeThreadArchived {
		t.Fatalf("archived rename = %q, %q", human, agent)
	}

	access := func(state, scope, word string) (human, agent string) {
		svc, repo := newThreadStateCase(state)
		repo.thread.Scope = scope
		repo.accessInfo = messagingports.ThreadAccessInfo{Scope: scope, Access: domain.ThreadAccessInvitation, State: state, CreatedBy: 11}
		_, errHuman := svc.SetThreadAccessFromInterface(ctx, caseHuman, caseThread, word)
		acc, errAgent := NormalizeThreadAccessMode(word)
		if errAgent == nil {
			_, errAgent = svc.SetThreadAccessParity(ctx, caseAgent, domain.ThreadSummary{ID: caseThread, State: state}, caseThread, acc)
		}
		why := func(err error) string {
			var ref *domain.Refusal
			if errors.As(err, &ref) {
				return ref.Why
			}
			return ""
		}
		return why(errHuman), why(errAgent)
	}
	for _, same := range []struct{ state, scope, word string }{
		{"open", "personal", "free"}, {"open", "personal", "secret"}, {"archived", "personal", "free"},
	} {
		if human, agent := access(same.state, same.scope, same.word); human != agent {
			t.Fatalf("access %+v: human %q, agent %q", same, human, agent)
		}
	}
	if _, agent := access("archived", "personal", "free"); agent != "Archived threads cannot change access." {
		t.Fatalf("archived access refusal = %q", agent)
	}
	for _, alias := range []string{"open", "libre"} {
		if human, agent := access("open", "personal", alias); human == "" || agent != "" {
			t.Fatalf("alias %q: human %q, agent %q", alias, human, agent)
		}
	}

	wantSignal := "Join request for thread #100 was rejected: full"
	svc, repo := newThreadStateCase("open")
	res, err := svc.RejectJoinRequestByID(ctx, caseHuman, 3, "full")
	if err != nil || res.MachineID != 2 || repo.signal != wantSignal || repo.note == nil || *repo.note != "full" {
		t.Fatalf("human rejection = %+v %v, signal %q", res, err, repo.signal)
	}
	svc, repo = newThreadStateCase("open")
	if _, err := svc.RejectJoinRequest(ctx, caseAgent, caseThread, "", "full"); err != nil || repo.signal != wantSignal || repo.note == nil || *repo.note != "full" {
		t.Fatalf("agent rejection = %v, signal %q", err, repo.signal)
	}
}

func TestRejectJoinRequestReasonLimitsByActor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	limitReason := strings.Repeat("é", domain.OperatorEntryRequestDecisionNoteMax)
	tooLongReason := strings.Repeat("é", domain.OperatorEntryRequestDecisionNoteMax+1)

	svc, repo := newThreadStateCase("open")
	if _, err := svc.RejectJoinRequestByID(ctx, caseHuman, 3, tooLongReason); refusalCode(err) != apiv3.CodeInvalidField {
		t.Fatalf("human RejectJoinRequestByID >4000 = %v, want invalid_field", err)
	}
	if _, err := svc.RejectJoinRequestByID(ctx, caseHuman, 3, limitReason); err != nil || repo.note == nil || *repo.note != limitReason {
		t.Fatalf("human RejectJoinRequestByID 4000 = %v, note len %v", err, repo.note)
	}

	svc, repo = newThreadStateCase("open")
	if _, err := svc.RejectJoinRequest(ctx, caseHuman, caseThread, "", tooLongReason); refusalCode(err) != apiv3.CodeInvalidField {
		t.Fatalf("human RejectJoinRequest >4000 = %v, want invalid_field", err)
	}
	if _, err := svc.RejectJoinRequest(ctx, caseHuman, caseThread, "", limitReason); err != nil || repo.note == nil || *repo.note != limitReason {
		t.Fatalf("human RejectJoinRequest 4000 = %v", err)
	}

	svc, repo = newThreadStateCase("open")
	agentLongReason := strings.Repeat("é", domain.EntryRequestDecisionNoteMax+50)
	if _, err := svc.RejectJoinRequest(ctx, caseAgent, caseThread, "", agentLongReason); err != nil || repo.note == nil || len([]rune(*repo.note)) != domain.EntryRequestDecisionNoteMax {
		t.Fatalf("agent RejectJoinRequest compatibility = %v, note %v", err, repo.note)
	}
}

func TestOpenThreadToTeam(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, repo := newThreadStateCase("open")
	if got := refusalCode(svc.OpenThreadToTeam(ctx, caseHuman, caseThread, false)); got != apiv3.CodeInvalidField {
		t.Fatalf("unconfirmed = %q", got)
	}
	if got := refusalCode(svc.OpenThreadToTeam(ctx, caseHuman, caseThread, true)); got != apiv3.CodeInvalidField {
		t.Fatalf("personal thread = %q", got)
	}
	repo.thread.Scope = domain.ThreadScopeTeam
	if got := refusalCode(svc.OpenThreadToTeam(ctx, caseAgent, caseThread, true)); got != apiv3.CodeNotFound {
		t.Fatalf("outside session = %q", got)
	}
	repo.participates = true
	team := int64(5)
	repo.thread.TeamID = &team
	svc.stores.ThreadEntry = &standingRepo{threadStateRepo: repo, member: true}
	svc.stores.StructureOrigins = threadCrewStub{audience: &domain.CrewAudience{IsForOutside: true}}
	if got := refusalCode(svc.OpenThreadToTeam(ctx, caseAgent, caseThread, true)); got != apiv3.CodeNotOwner || repo.openedToTeam {
		t.Fatalf("an agent in a thread opened from outside at a seat = %q, opened %v", got, repo.openedToTeam)
	}
	if err := svc.OpenThreadToTeam(ctx, caseHuman, caseThread, true); err != nil || !repo.openedToTeam {
		t.Fatalf("a person in a thread opened from outside at a seat = %v", err)
	}
	for name, audience := range map[string]*domain.CrewAudience{"ordinary": nil, "standing": {}} {
		repo.openedToTeam = false
		svc.stores.StructureOrigins = threadCrewStub{audience: audience}
		if err := svc.OpenThreadToTeam(ctx, caseAgent, caseThread, true); err != nil || !repo.openedToTeam {
			t.Fatalf("participant of an %s team thread = %v", name, err)
		}
	}
}
