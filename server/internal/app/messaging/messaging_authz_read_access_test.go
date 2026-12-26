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

type readAccessThreads struct {
	messagingports.ThreadQueryRepository
	threads map[int64]domain.Thread
	err     error
}

func (r readAccessThreads) GetThread(_ context.Context, id int64) (domain.Thread, error) {
	if r.err != nil {
		return domain.Thread{}, r.err
	}
	th, ok := r.threads[id]
	if !ok {
		return domain.Thread{}, domain.ErrNotFound
	}
	return th, nil
}

type readAccessParticipants struct {
	messagingports.ParticipantReadRepository
	parts map[int64]domain.ThreadParticipant // by thread, for agent 7 session 70
	err   error
}

func (r readAccessParticipants) FindParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	if r.err != nil {
		return domain.ThreadParticipant{}, false, r.err
	}
	p, ok := r.parts[threadID]
	if !ok || agentID != 7 || sessionID == nil || *sessionID != 70 {
		return domain.ThreadParticipant{}, false, nil
	}
	return p, true, nil
}

type readAccessGrants struct {
	messagingports.ThreadGrantRepository
}

func (readAccessGrants) HasActiveThreadAgentGrant(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (readAccessGrants) UserIsHumanParticipantInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (readAccessGrants) UserHasAdmittedAgentInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}

type readAccessAvailability struct {
	messagingports.AvailabilityRepository
}

func (readAccessAvailability) HasActiveLiaisonAvailability(context.Context, int64, int64, *int64, string) (bool, error) {
	return true, nil
}

type readAccessTeams struct {
	messagingports.TeamMembershipRepository
}

func (readAccessTeams) IsTeamMember(_ context.Context, teamID, userID int64) (bool, error) {
	return teamID == 5 && userID == 1, nil
}

func newReadAccessService(threads readAccessThreads, parts readAccessParticipants) *Service {
	return NewService(nil, Stores{
		ThreadQueries:    threads,
		ParticipantReads: parts,
		ThreadGrants:     readAccessGrants{},
		Availability:     readAccessAvailability{},
		TeamMembership:   readAccessTeams{},
	}, nil, nil, ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)))
}

func readAccessFixture() (readAccessThreads, readAccessParticipants) {
	owner, other, team := int64(1), int64(2), int64(5)
	threads := map[int64]domain.Thread{
		10: {ID: 10, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, Access: domain.ThreadAccessInvitation},
		11: {ID: 11, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, Access: domain.ThreadAccessFree},
		12: {ID: 12, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, Access: domain.ThreadAccessInvitation},
		13: {ID: 13, Scope: domain.ThreadScopePersonal, OwnerUserID: &other, Access: domain.ThreadAccessFree},
		14: {ID: 14, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "participants", Access: domain.ThreadAccessFree},
		15: {ID: 15, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner, Access: domain.ThreadAccessFree},
	}
	parts := map[int64]domain.ThreadParticipant{
		10: {ThreadID: 10, AgentID: 7, ReadsFrom: 250},
		15: {ThreadID: 15, AgentID: 7, ReadsFrom: 0},
	}
	return readAccessThreads{threads: threads}, readAccessParticipants{parts: parts}
}

func TestThreadReadAccessLevels(t *testing.T) {
	t.Parallel()
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	cases := []struct {
		name   string
		actor  domain.Actor
		thread int64
		want   domain.ThreadReadAccess
	}{
		{"participant with reading point", session, 10, domain.ThreadReadAccess{Level: domain.ThreadReadParticipant, ReadsFrom: 250}},
		{"participant of a free thread stays participant", session, 15, domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}},
		{"free thread not joined", session, 11, domain.ThreadReadAccess{Level: domain.ThreadReadFree}},
		{"invitation thread not joined", session, 12, domain.NoThreadReadAccess()},
		{"free thread of another owner", session, 13, domain.NoThreadReadAccess()},
		{"team thread for participants only", session, 14, domain.NoThreadReadAccess()},
		{"unknown thread", session, 99, domain.NoThreadReadAccess()},
		{"operator who sees the thread", operator, 12, domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}},
		{"operator of another owner", operator, 13, domain.NoThreadReadAccess()},
		{"machine without session", domain.Actor{Kind: domain.ActorMachine, UserID: 1, AgentID: 7}, 11, domain.NoThreadReadAccess()},
		{"gateway", domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: 11}, 11, domain.NoThreadReadAccess()},
		{"anonymous", domain.Actor{}, 11, domain.NoThreadReadAccess()},
	}
	threads, parts := readAccessFixture()
	svc := newReadAccessService(threads, parts)
	for _, tc := range cases {
		got, err := svc.ThreadReadAccess(context.Background(), tc.actor, tc.thread)
		if err != nil || got != tc.want {
			t.Errorf("%s: ThreadReadAccess = (%+v, %v), want %+v", tc.name, got, err, tc.want)
		}
	}
}

func TestThreadReadAccessFreeIsNeverParticipant(t *testing.T) {
	t.Parallel()
	threads, parts := readAccessFixture()
	svc := newReadAccessService(threads, parts)
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	free, err := svc.ThreadReadAccess(context.Background(), session, 11)
	if err != nil || free.Level != domain.ThreadReadFree || free.ReadsContent() {
		t.Fatalf("free thread not joined = (%+v, %v): must be free, without content", free, err)
	}
	invited, err := svc.ThreadReadAccess(context.Background(), session, 12)
	if err != nil || invited.Level != domain.ThreadReadNone {
		t.Fatalf("invitation thread not joined = (%+v, %v): must be none, not free", invited, err)
	}
}

func TestThreadReadAccessReturnsStorageErrors(t *testing.T) {
	t.Parallel()
	boom := errors.New("storage down")
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	threads, parts := readAccessFixture()
	for name, svc := range map[string]*Service{
		"thread":      newReadAccessService(readAccessThreads{err: boom}, parts),
		"participant": newReadAccessService(threads, readAccessParticipants{err: boom}),
	} {
		got, err := svc.ThreadReadAccess(context.Background(), session, 10)
		if !errors.Is(err, boom) || got.Level != domain.ThreadReadNone {
			t.Errorf("%s error: ThreadReadAccess = (%+v, %v), want none with the error", name, got, err)
		}
	}
}

func TestAuthorizeThreadContent(t *testing.T) {
	t.Parallel()
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	threads, parts := readAccessFixture()
	svc := newReadAccessService(threads, parts)
	_, got, err := svc.AuthorizeThreadContent(context.Background(), session, 10)
	if want := (domain.ThreadReadAccess{Level: domain.ThreadReadParticipant, ReadsFrom: 250}); err != nil || got != want {
		t.Errorf("participant: (%+v, %v), want %+v", got, err, want)
	}
	th, got, err := svc.AuthorizeThreadContent(context.Background(), operator, 12)
	if err != nil || th.ID != 12 || !got.ReadsContent() {
		t.Errorf("operator: thread %d, (%+v, %v)", th.ID, got, err)
	}
	refused := []struct {
		name   string
		actor  domain.Actor
		thread int64
		code   apiv3.RefusalCode
	}{
		{"free thread not joined", session, 11, apiv3.CodeNotParticipant},
		{"invitation thread not joined", session, 12, apiv3.CodeNotParticipant},
		{"free thread of another owner", session, 13, apiv3.CodeNotFound},
		{"team thread for participants only", session, 14, apiv3.CodeNotFound},
		{"unknown thread", session, 99, apiv3.CodeNotFound},
		{"operator of another owner", operator, 13, apiv3.CodeNotFound},
		{"machine without session", domain.Actor{Kind: domain.ActorMachine, UserID: 1, AgentID: 7}, 11, apiv3.CodeSessionRequired},
		{"gateway", domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: 11}, 11, apiv3.CodeOutOfScope},
		{"anonymous", domain.Actor{}, 11, apiv3.CodeOutOfScope},
	}
	for _, tc := range refused {
		_, got, err := svc.AuthorizeThreadContent(context.Background(), tc.actor, tc.thread)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != tc.code || got.ReadsContent() {
			t.Errorf("%s: (%+v, %v), want refusal %s", tc.name, got, err, tc.code)
		}
	}
}

// The pulse limited to a thread refuses as GET thread does: same code and message.
func TestAuthorizeThreadReadRefusesLikeTheThread(t *testing.T) {
	t.Parallel()
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 70}
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	threads, parts := readAccessFixture()
	svc := newReadAccessService(threads, parts)
	for _, readable := range []struct {
		actor  domain.Actor
		thread int64
	}{{session, 10}, {operator, 12}} {
		if err := svc.AuthorizeThreadRead(context.Background(), readable.actor, readable.thread); err != nil {
			t.Errorf("thread %d: %v", readable.thread, err)
		}
	}
	for _, refused := range []struct {
		name   string
		actor  domain.Actor
		thread int64
	}{{"unknown thread", session, 99}, {"unreadable thread", session, 13}, {"operator of another owner", operator, 13}} {
		err := svc.AuthorizeThreadRead(context.Background(), refused.actor, refused.thread)
		_, want := svc.GetThread(context.Background(), refused.actor, refused.thread)
		var got *domain.Refusal
		if !errors.As(err, &got) || got.Code != apiv3.CodeNotFound || want == nil || err.Error() != want.Error() {
			t.Errorf("%s: %v, want the refusal of GetThread: %v", refused.name, err, want)
		}
	}
}

func TestPlatformAdminOutsideTeamGetsNotFoundLikeAnyNonMember(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	owner, team := int64(1), int64(5)
	threads := readAccessThreads{threads: map[int64]domain.Thread{
		20: {ID: 20, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner},
		21: {ID: 21, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "team"},
		22: {ID: 22, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "participants"},
		23: {ID: 23, Scope: "unknown"},
	}}
	svc := newReadAccessService(threads, readAccessParticipants{})

	nonMemberAdmin := domain.Actor{Kind: domain.ActorOperator, UserID: 99, PlatformAdmin: true}
	nonMemberUser := domain.Actor{Kind: domain.ActorOperator, UserID: 88, PlatformAdmin: false}
	memberAdmin := domain.Actor{Kind: domain.ActorOperator, UserID: 1, PlatformAdmin: true}

	// Non-member platform administrator gets the exact same 404 as any non-member on every thread.
	for _, tid := range []int64{20, 21, 22, 23} {
		errAdmin := svc.AuthorizeThreadRead(ctx, nonMemberAdmin, tid)
		errUser := svc.AuthorizeThreadRead(ctx, nonMemberUser, tid)
		var refAdmin, refUser *domain.Refusal
		if !errors.As(errAdmin, &refAdmin) || refAdmin.HTTPStatus() != 404 || refAdmin.Code != apiv3.CodeNotFound {
			t.Fatalf("thread %d non-member admin: got %v, want 404 not_found", tid, errAdmin)
		}
		if !errors.As(errUser, &refUser) || refAdmin.Code != refUser.Code || refAdmin.HTTPStatus() != refUser.HTTPStatus() {
			t.Fatalf("thread %d admin (%v) differed from non-member (%v)", tid, errAdmin, errUser)
		}
		if acc, err := svc.ThreadReadAccess(ctx, nonMemberAdmin, tid); err != nil || acc.Level != domain.ThreadReadNone {
			t.Fatalf("thread %d ThreadReadAccess(nonMemberAdmin) = (%+v, %v), want none", tid, acc, err)
		}
		if err := svc.verifyRefersToVisible(ctx, nonMemberAdmin, resolvedActorIdentity{}, tid); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("thread %d verifyRefersToVisible(nonMemberAdmin) = %v, want ErrNotFound", tid, err)
		}
	}

	// An administrator who belongs to team 5 reads its open team thread like any other member,
	// and is still denied on a participants-only team thread without participation.
	if err := svc.AuthorizeThreadRead(ctx, memberAdmin, 21); err != nil {
		t.Fatalf("team member admin denied open team thread: %v", err)
	}
	if err := svc.verifyRefersToVisible(ctx, memberAdmin, resolvedActorIdentity{}, 21); err != nil {
		t.Fatalf("team member admin denied refers_to on open team thread: %v", err)
	}
	if err := svc.AuthorizeThreadRead(ctx, memberAdmin, 22); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("non-participating member admin on participants-only thread: got %v, want ErrNotFound", err)
	}
}
