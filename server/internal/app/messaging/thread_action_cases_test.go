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
	notCreator bool

	answer  apiv3.RefusalCode
	setting apiv3.RefusalCode
	opening apiv3.RefusalCode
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
	if who.notCreator {
		repo.thread.CreatedBy = 99
		repo.renameInfo.CreatedBy = 99
	}
	repo.participates = who.refusesNothingToParticipant()
	repo.accessInfo = messagingports.ThreadAccessInfo{Scope: repo.thread.Scope, Access: repo.thread.Access, State: repo.thread.State, CreatedBy: repo.thread.CreatedBy}
	view := &standingRepo{threadStateRepo: repo, hidden: who.hidden, member: who.member, humanParticipant: who.human}
	svc.stores.ThreadRead, svc.stores.ThreadEntry = view, view
	svc.stores.TeamMembership, svc.stores.ThreadGrants, svc.stores.Availability = view, view, view
	return svc, view
}

func (who standing) refusesNothingToParticipant() bool {
	return who.actor.Kind == domain.ActorSession && who.actor.SessionID == caseSession
}

func operatorStandings() []standing {
	const (
		missing     = apiv3.CodeNotFound
		notOperable = apiv3.CodeThreadNotOperable
		notTeam     = apiv3.CodeInvalidField
	)
	return []standing{
		{name: "owner of a personal thread", owner: true, opening: notTeam},
		{name: "owner of a team thread", team: true, visibility: "team", owner: true, member: true},
		{name: "team member", team: true, visibility: "team", member: true},
		{name: "participant of a participants-only thread", team: true, visibility: "participants", member: true, human: true},
		{name: "invited guest", team: true, visibility: "team", human: true, answer: notOperable, setting: notOperable, opening: notOperable},
		{name: "outside a participants-only thread", team: true, visibility: "participants", member: true, hidden: true, answer: missing, setting: missing, opening: missing},
		{name: "another personal thread", hidden: true, answer: missing, setting: missing, opening: missing},
	}
}

func publicStandings() []standing {
	const (
		missing    = apiv3.CodeNotFound
		notCreator = apiv3.CodeNotOwner
		noSession  = apiv3.CodeSessionRequired
	)
	reader := caseAgent
	reader.SessionID = caseSession + 1
	cases := operatorStandings()
	for i := range cases {
		cases[i].actor = caseHuman
	}
	return append(cases,
		standing{name: "creating agent", actor: caseAgent, team: true, visibility: "team", member: true},
		standing{name: "participating agent", actor: caseAgent, team: true, visibility: "participants", member: true, notCreator: true, setting: notCreator},
		standing{name: "participating agent of a guest", actor: caseAgent, team: true, visibility: "team", notCreator: true, setting: notCreator, opening: apiv3.CodeThreadNotOperable},
		standing{name: "agent reading without taking part", actor: reader, team: true, visibility: "team", member: true, access: domain.ThreadAccessFree, notCreator: true, answer: apiv3.CodeNotParticipant, setting: notCreator, opening: missing},
		standing{name: "machine without a session", actor: domain.Actor{Kind: domain.ActorMachine, UserID: caseOwner}, owner: true, answer: noSession},
		standing{name: "gateway", actor: domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: caseThread}, owner: true, answer: noSession},
	)
}

type threadGesture struct {
	name string
	want func(standing) apiv3.RefusalCode
	run  func(*Service, standing) error
}

func answerOf(who standing) apiv3.RefusalCode  { return who.answer }
func settingOf(who standing) apiv3.RefusalCode { return who.setting }
func openingOf(who standing) apiv3.RefusalCode { return who.opening }

func runThreadGestures(t *testing.T, cases []standing, gestures []threadGesture) {
	t.Helper()
	for _, who := range cases {
		for _, gesture := range gestures {
			if who.actor.Kind == domain.ActorMachine || who.actor.Kind == domain.ActorGateway {
				if gesture.name != "reject" && gesture.name != "invite" {
					continue
				}
			}
			t.Run(who.name+"/"+gesture.name, func(t *testing.T) {
				t.Parallel()
				svc, repo := newStandingCase(who)
				want := gesture.want(who)
				if got := refusalCode(gesture.run(svc, who)); got != want {
					t.Fatalf("refusal = %q, want %q", got, want)
				}
				if want != "" && (repo.signal != "" || repo.note != nil || repo.dismissedBy != 0 || repo.openedToTeam || repo.renamedTo != "") {
					t.Fatalf("a refused gesture wrote: signal %q, dismissed by %d, opened %t", repo.signal, repo.dismissedBy, repo.openedToTeam)
				}
			})
		}
	}
}

func openToTeam(svc *Service, actor domain.Actor) error {
	return svc.OpenThreadToTeam(context.Background(), actor, caseThread, true)
}

func TestThreadGesturesFromInterface(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	runThreadGestures(t, operatorStandings(), []threadGesture{
		{name: "reject", want: answerOf, run: func(svc *Service, _ standing) error {
			_, err := svc.RejectJoinRequestByID(ctx, caseHuman, 3, "full")
			return err
		}},
		{name: "dismiss", want: answerOf, run: func(svc *Service, _ standing) error {
			return svc.DismissJoinRequestByID(ctx, caseHuman, 3)
		}},
		{name: "access", want: answerOf, run: func(svc *Service, _ standing) error {
			_, err := svc.SetThreadAccessFromInterface(ctx, caseHuman, caseThread, domain.ThreadAccessInvitation)
			return err
		}},
		{name: "open to team", want: openingOf, run: func(svc *Service, _ standing) error {
			return openToTeam(svc, caseHuman)
		}},
	})
}

func TestThreadGesturesFromPublicRoutes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	runThreadGestures(t, publicStandings(), []threadGesture{
		{name: "reject", want: answerOf, run: func(svc *Service, who standing) error {
			_, err := svc.RejectJoinRequest(ctx, who.actor, caseThread, "", "full")
			return err
		}},
		{name: "invite", want: answerOf, run: func(svc *Service, who standing) error {
			if who.answer == "" {
				_, err := svc.loadThreadForParticipantChange(ctx, who.actor, caseThread)
				return err
			}
			_, err := svc.InviteParticipant(ctx, who.actor, InviteParticipantInput{ThreadID: caseThread, AgentRef: "b@m", Reason: "help"})
			return err
		}},
		{name: "rename", want: settingOf, run: func(svc *Service, who standing) error {
			summary := domain.ThreadSummary{ID: caseThread, Subject: "Work", State: domain.ThreadStateOpen}
			_, err := svc.RenameThreadParity(ctx, who.actor, summary, caseThread, "Plan")
			return err
		}},
		{name: "access", want: settingOf, run: func(svc *Service, who standing) error {
			summary := domain.ThreadSummary{ID: caseThread, State: domain.ThreadStateOpen}
			_, err := svc.SetThreadAccessParity(ctx, who.actor, summary, caseThread, domain.ThreadAccessInvitation)
			return err
		}},
		{name: "open to team", want: openingOf, run: func(svc *Service, who standing) error {
			return openToTeam(svc, who.actor)
		}},
	})
}
