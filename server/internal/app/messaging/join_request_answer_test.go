package messaging

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type standingRepo struct {
	*threadStateRepo
	messagingports.TeamMembershipRepository
	messagingports.AvailabilityRepository

	hidden           bool
	member           bool
	humanParticipant bool
}

func (r *standingRepo) LoadVisibleThread(ctx context.Context, threadID, userID int64) (messagingports.VisibleThreadMeta, error) {
	if r.hidden {
		return messagingports.VisibleThreadMeta{}, domain.ErrNotFound
	}
	return r.threadStateRepo.LoadVisibleThread(ctx, threadID, userID)
}
func (r *standingRepo) IsNonGuestTeamMember(context.Context, int64, int64) (bool, error) {
	return r.member, nil
}
func (r *standingRepo) IsTeamMember(context.Context, int64, int64) (bool, error) {
	return r.member, nil
}
func (r *standingRepo) UserIsHumanParticipantInThread(context.Context, int64, int64) (bool, error) {
	return r.humanParticipant, nil
}
func (r *standingRepo) UserHasAdmittedAgentInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (r *standingRepo) HasActiveLiaisonAvailability(context.Context, int64, int64, *int64, string) (bool, error) {
	return true, nil
}

type standing struct {
	name       string
	actor      domain.Actor
	team       bool
	visibility string
	access     string
	owner      bool
	member     bool
	human      bool
	hidden     bool
	refusal    apiv3.RefusalCode
}

func newStandingCase(who standing) (*Service, *standingRepo) {
	svc, repo := newThreadStateCase(domain.ThreadStateOpen)
	if who.team {
		team := int64(5)
		repo.thread.Scope, repo.thread.TeamID, repo.thread.TeamVisibility = domain.ThreadScopeTeam, &team, who.visibility
	}
	if who.access != "" {
		repo.thread.Access = who.access
	}
	if !who.owner {
		other := caseOwner + 1
		repo.thread.OwnerUserID = &other
	}
	view := &standingRepo{threadStateRepo: repo, hidden: who.hidden, member: who.member, humanParticipant: who.human}
	svc.stores.ThreadRead, svc.stores.ThreadEntry = view, view
	svc.stores.TeamMembership, svc.stores.ThreadGrants, svc.stores.Availability = view, view, view
	return svc, view
}

func TestJoinRequestAnswersAndAccessFromInterface(t *testing.T) {
	t.Parallel()
	cases := []standing{
		{name: "owner of a personal thread", owner: true},
		{name: "owner of a team thread", team: true, visibility: "team", owner: true},
		{name: "team member", team: true, visibility: "team", member: true},
		{name: "participant of a participants-only thread", team: true, visibility: "participants", member: true},
		{name: "invited guest", team: true, visibility: "team", human: true, refusal: apiv3.CodeThreadNotOperable},
		{name: "outside a participants-only thread", team: true, visibility: "participants", member: true, hidden: true, refusal: apiv3.CodeNotFound},
		{name: "another personal thread", hidden: true, refusal: apiv3.CodeNotFound},
	}
	gestures := map[string]func(*Service) error{
		"reject": func(svc *Service) error {
			_, err := svc.RejectJoinRequestByID(context.Background(), caseHuman, 3, "full")
			return err
		},
		"dismiss": func(svc *Service) error {
			return svc.DismissJoinRequestByID(context.Background(), caseHuman, 3)
		},
		"access": func(svc *Service) error {
			_, err := svc.SetThreadAccessFromInterface(context.Background(), caseHuman, caseThread, domain.ThreadAccessInvitation)
			return err
		},
	}
	for _, tc := range cases {
		for gesture, run := range gestures {
			t.Run(tc.name+"/"+gesture, func(t *testing.T) {
				t.Parallel()
				svc, repo := newStandingCase(tc)
				if got := refusalCode(run(svc)); got != tc.refusal {
					t.Fatalf("refusal = %q, want %q", got, tc.refusal)
				}
				wantRejected := tc.refusal == "" && gesture == "reject"
				wantDismissed := tc.refusal == "" && gesture == "dismiss"
				if (repo.signal != "") != wantRejected || (repo.note != nil) != wantRejected || (repo.dismissedBy == caseOwner) != wantDismissed {
					t.Fatalf("signal %q, note %v, dismissed by %d", repo.signal, repo.note, repo.dismissedBy)
				}
			})
		}
	}
}

func TestRejectJoinAndInviteShareOneCondition(t *testing.T) {
	t.Parallel()
	reader := caseAgent
	reader.SessionID = caseSession + 1
	cases := []standing{
		{name: "owner", actor: caseHuman, owner: true},
		{name: "team member", actor: caseHuman, team: true, visibility: "team", member: true},
		{name: "participant of a participants-only thread", actor: caseHuman, team: true, visibility: "participants", member: true, human: true},
		{name: "invited guest", actor: caseHuman, team: true, visibility: "team", human: true},
		{name: "participating agent", actor: caseAgent, owner: true},
		{name: "participating agent of a participants-only thread", actor: caseAgent, team: true, visibility: "participants"},
		{name: "agent reading without taking part", actor: reader, team: true, visibility: "team", access: domain.ThreadAccessFree, refusal: apiv3.CodeNotParticipant},
		{name: "outside a participants-only thread", actor: caseHuman, team: true, visibility: "participants", member: true, refusal: apiv3.CodeNotFound},
		{name: "another personal thread", actor: caseHuman, refusal: apiv3.CodeNotFound},
		{name: "machine without a session", actor: domain.Actor{Kind: domain.ActorMachine, UserID: caseOwner}, owner: true, refusal: apiv3.CodeSessionRequired},
		{name: "gateway", actor: domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: caseThread}, owner: true, refusal: apiv3.CodeSessionRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			svc, repo := newStandingCase(tc)
			_, err := svc.RejectJoinRequest(ctx, tc.actor, caseThread, "", "full")
			if got := refusalCode(err); got != tc.refusal {
				t.Fatalf("reject refusal = %q, want %q", got, tc.refusal)
			}
			if (repo.signal != "") != (tc.refusal == "") {
				t.Fatalf("signal %q", repo.signal)
			}
			if tc.refusal == "" {
				return
			}
			svc, _ = newStandingCase(tc)
			_, err = svc.InviteParticipant(ctx, tc.actor, InviteParticipantInput{ThreadID: caseThread, AgentRef: "b@m", Reason: "help"})
			if got := refusalCode(err); got != tc.refusal {
				t.Fatalf("invite refusal = %q, want %q", got, tc.refusal)
			}
		})
	}
}
