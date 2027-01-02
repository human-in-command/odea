package messaging

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type seatAddresses struct {
	*templateStore
	owner      int64
	sharing    []int64
	isStanding bool
	answered   int64
}

func (store *seatAddresses) FindCrewOwner(_ context.Context, crewID int64) (int64, bool, error) {
	return store.owner, crewID == store.opener.Crew.ID, nil
}

func (store *seatAddresses) ListSharingTeams(context.Context, int64, int64) ([]int64, error) {
	return slices.Clone(store.sharing), nil
}

func (store *seatAddresses) FindAddressedCrew(_ context.Context, _, ownerUserID, writerSessionID int64) (domain.SeatedOpener, bool, error) {
	store.opener.SessionID, store.opener.OwnerUserID = writerSessionID, ownerUserID
	return store.opener, true, nil
}

func (store *seatAddresses) FindStandingCrew(context.Context, int64) (domain.StandingCrew, bool, error) {
	return domain.StandingCrew{CrewID: store.opener.Crew.ID, OwnerUserID: store.owner}, store.isStanding, nil
}

func (store *seatAddresses) FindAuthorSession(context.Context, int64) (int64, error) {
	return store.answered, nil
}

type liaisonTeams struct {
	messagingports.AvailabilityRepository
	messagingports.TeamMembershipRepository
	mayOpen int64
}

func (teams liaisonTeams) HasActiveLiaisonAvailability(_ context.Context, _, teamID int64, _ *int64, direction string) (bool, error) {
	return teamID == teams.mayOpen && direction == "open", nil
}

func (teams liaisonTeams) IsTeamMember(context.Context, int64, int64) (bool, error) { return true, nil }

type threadGrants struct {
	messagingports.ThreadGrantRepository
	given [][2]int64
}

func (grants *threadGrants) GrantThreadAgent(_ context.Context, _, agentID, grantedBy int64, _ time.Time) error {
	grants.given = append(grants.given, [2]int64{agentID, grantedBy})
	return nil
}

func deskOpenTo(owner int64, sharing ...int64) *seatAddresses {
	store := reviewTemplateStore()
	plan := &store.opener.Version.Plan
	plan.Seats[1].Above = "dev"
	plan.Seats[1].OpensThreads = &domain.SeatThreadOpening{
		Total: &domain.PlanCount{Unlimited: true}, Templates: []domain.SeatThreadTemplate{{Template: "review"}},
		OnRequestOf: domain.AllSeatThreadRequesters(),
	}
	plan.Templates[0].Participants = append(plan.Templates[0].Participants, domain.PlanParticipant{Party: domain.PlanPartyOutside}, domain.PlanParticipant{Party: domain.PlanPartyOwnerAgents})
	store.opener.Seated["reader"] = []domain.SeatedSession{{SessionID: 221, AgentID: 21, Address: "bob@m"}}
	return &seatAddresses{templateStore: store, owner: owner, sharing: sharing}
}

func openAtSeat(store *seatAddresses, input CreateThreadInput) (*createWithoutMeRepo, *threadGrants, error) {
	repo, grants := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}, &threadGrants{}
	svc := serviceFor(repo, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	teams := liaisonTeams{mayOpen: 52}
	svc.stores.CrewTemplates, svc.stores.SeatAddresses = store.templateStore, store
	svc.stores.Availability, svc.stores.TeamMembership, svc.stores.ThreadGrants = teams, teams, grants
	input.Subject = "A refund to check"
	_, err := svc.CreateThread(context.Background(), creatorActor(), input)
	return repo, grants, err
}

func TestAnOutsideAgentOpensAThreadAtTheAddressOfASeat(t *testing.T) {
	store := deskOpenTo(9, 51, 52)
	repo, grants, err := openAtSeat(store, CreateThreadInput{Participants: []string{"crew:4/reader"}})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	thread := repo.thread
	if thread.Scope != domain.ThreadScopeTeam || thread.TeamID == nil || *thread.TeamID != 52 || thread.TeamVisibility != "participants" || thread.Access != domain.ThreadAccessInvitation {
		t.Errorf("thread = %+v, want one on invitation in the shared team, for its participants", thread)
	}
	if len(repo.participants) != 2 || repo.participants[1].SessionID == nil || *repo.participants[1].SessionID != 221 {
		t.Errorf("participants = %+v, want the writer and the session of the seat", repo.participants)
	}
	if !slices.Equal(grants.given, [][2]int64{{21, 9}}) || len(store.entered) != 0 {
		t.Errorf("granted %v, owner entered %v, want the agent of the seat, granted by the owner who stays out", grants.given, store.entered)
	}
	for _, message := range repo.createdMessages {
		if message.TeamID == nil {
			t.Errorf("message %q carries no team", message.Content)
		}
	}
}

func TestAnAddressAnswersTheSameWithoutSharingAsWhenItDoesNotExist(t *testing.T) {
	address := "crew:4/reader"
	absent := deskOpenTo(9, 52)
	absent.opener.Crew.ID = 5
	_, _, missing := openAtSeat(absent, CreateThreadInput{Participants: []string{address}})
	other := int64(77)
	for name, tried := range map[string]struct {
		store *seatAddresses
		team  *int64
	}{
		"no sharing":                        {deskOpenTo(9), nil},
		"a team where nothing is shared":    {deskOpenTo(9, 52), &other},
		"no sharing and nobody in the crew": {&seatAddresses{templateStore: &templateStore{opener: domain.SeatedOpener{Crew: domain.Crew{ID: 4}}}, owner: 9}, nil},
	} {
		repo, _, err := openAtSeat(tried.store, CreateThreadInput{Participants: []string{address}, TeamID: tried.team})
		if err == nil || missing == nil || err.Error() != missing.Error() || repo.thread.ID != 0 {
			t.Errorf("%s: %v, want %v", name, err, missing)
		}
	}
	if want := domain.RefuseUnknownAgent(address); missing.Error() != want.Error() {
		t.Errorf("an unknown crew answers %v, want %v", missing, want)
	}
}

func TestAnotherAgentOfTheOwnerOpensAPersonalThreadAtASeat(t *testing.T) {
	store := deskOpenTo(7)
	repo, grants, err := openAtSeat(store, CreateThreadInput{Participants: []string{"crew:4/reader"}})
	if err != nil || repo.thread.Scope != domain.ThreadScopePersonal || repo.thread.TeamVisibility != "team" || len(store.origins) != 1 || len(grants.given) != 0 {
		t.Errorf("thread = %+v, origins %+v, grants %v, %v", repo.thread, store.origins, grants.given, err)
	}
	store = deskOpenTo(7)
	store.opener.IsInside = true
	if repo, _, err := openAtSeat(store, CreateThreadInput{Participants: []string{"crew:4/reader"}}); err != nil || len(store.origins) != 0 || len(repo.participants) != 2 {
		t.Errorf("who works in the crew opens %+v, %v, want an ordinary thread", repo.participants, err)
	}
}

func TestWhatTheAddressOfASeatRefuses(t *testing.T) {
	team := int64(52)
	for name, tried := range map[string]struct {
		store *seatAddresses
		input CreateThreadInput
		code  apiv3.RefusalCode
	}{
		"someone else named":    {deskOpenTo(7), CreateThreadInput{Participants: []string{"crew:4/reader", "bob@m"}}, apiv3.CodeInvalidField},
		"a free thread":         {deskOpenTo(7), CreateThreadInput{Participants: []string{"crew:4/reader"}, Access: "free"}, apiv3.CodeInvalidField},
		"a template":            {deskOpenTo(7), CreateThreadInput{Participants: []string{"crew:4/reader"}, Template: "review"}, apiv3.CodeInvalidField},
		"a team of one account": {deskOpenTo(7), CreateThreadInput{Participants: []string{"crew:4/reader"}, TeamID: &team}, apiv3.CodeInvalidField},
		"a closed seat":         {deskOpenTo(9, 52), CreateThreadInput{Participants: []string{"crew:4/night"}}, apiv3.CodeUnknownAgent},
		"no open liaison":       {deskOpenTo(9, 51), CreateThreadInput{Participants: []string{"crew:4/reader"}}, apiv3.CodeTeamAccess},
	} {
		_, _, err := openAtSeat(tried.store, tried.input)
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != tried.code {
			t.Errorf("%s: %v, want %s", name, err, tried.code)
		}
	}
}

type crewAudiences struct {
	messagingports.StructureOriginRepository
	owner int64
}

func (audiences crewAudiences) GetThreadCrewAudience(context.Context, int64, int64) (*domain.CrewAudience, error) {
	if audiences.owner == 0 {
		return nil, nil
	}
	return &domain.CrewAudience{OwnerUserID: audiences.owner}, nil
}

type listeningSession struct {
	messagingports.AvailabilityRepository
	session int64
}

func (listening listeningSession) HasActiveLiaisonAvailability(_ context.Context, _, _ int64, session *int64, direction string) (bool, error) {
	return session != nil && *session == listening.session && direction == "listen", nil
}

func TestTheOutsideInvitesOnlyASharedSessionOfTheCrew(t *testing.T) {
	team, other, liaison := int64(52), int64(222), int64(230)
	thread := domain.Thread{ID: 3, Scope: domain.ThreadScopeTeam, TeamID: &team}
	for name, tried := range map[string]struct {
		crewOwner, targetOwner int64
		session                *int64
		isRefused              bool
	}{
		"another session of the crew":  {9, 9, &other, true},
		"no session at all":            {9, 9, nil, true},
		"the shared liaison":           {9, 9, &liaison, false},
		"an agent of the writer":       {9, 7, &other, false},
		"an agent of a third account":  {9, 8, &other, false},
		"a thread that is not of crew": {0, 9, &other, false},
	} {
		svc := &Service{stores: Stores{StructureOrigins: crewAudiences{owner: tried.crewOwner}, Availability: listeningSession{session: liaison}}}
		err := svc.refuseOtherSessionOfCrew(context.Background(), domain.Actor{UserID: 7}, "bob@m", thread, resolvedTarget{agentID: 21, ownerUserID: tried.targetOwner, sessionID: tried.session})
		if (err != nil) != tried.isRefused || (err != nil && err.Error() != domain.RefuseUnknownAgent("bob@m").Error()) {
			t.Errorf("%s: %v, want refused %v", name, err, tried.isRefused)
		}
	}
}

type orderedCrewLocks struct {
	messagingports.ParticipantWriteRepository
	owner   int64
	openers map[int64]domain.SeatedOpener
	events  []string
}

func (store *orderedCrewLocks) FindCrewOwner(_ context.Context, crewID int64) (int64, bool, error) {
	_, found := store.openers[crewID]
	return store.owner, found, nil
}

func (store *orderedCrewLocks) ListSharingTeams(context.Context, int64, int64) ([]int64, error) {
	return nil, nil
}

func (store *orderedCrewLocks) FindAddressedCrew(_ context.Context, crewID, ownerUserID, writerSessionID int64) (domain.SeatedOpener, bool, error) {
	store.events = append(store.events, fmt.Sprintf("lock:%d", crewID))
	opener, found := store.openers[crewID]
	opener.SessionID, opener.OwnerUserID = writerSessionID, ownerUserID
	return opener, found, nil
}

func (store *orderedCrewLocks) FindStandingCrew(context.Context, int64) (domain.StandingCrew, bool, error) {
	return domain.StandingCrew{}, false, nil
}

func (store *orderedCrewLocks) FindAuthorSession(context.Context, int64) (int64, error) {
	return 0, nil
}

func (store *orderedCrewLocks) AddParticipant(_ context.Context, part domain.ThreadParticipant) (domain.ThreadParticipant, bool, error) {
	store.events = append(store.events, fmt.Sprintf("add:%d", part.AgentID))
	return part, true, nil
}

func TestNamedPostRecipientsLockCrewsInOrderBeforeAddingParticipants(t *testing.T) {
	t.Parallel()
	owner, authorSess, sessFour, sessNineReader, sessNineDev := int64(7), int64(101), int64(221), int64(222), int64(223)
	crewFour := deskOpenTo(owner).opener
	crewFour.Crew.ID = 4
	crewFour.Seated["reader"] = []domain.SeatedSession{{SessionID: sessFour, AgentID: 21, Address: "bob@m"}}
	crewNine := deskOpenTo(owner).opener
	crewNine.Crew.ID = 9
	crewNine.Seated["reader"] = []domain.SeatedSession{{SessionID: sessNineReader, AgentID: 22, Address: "carol@m"}}
	crewNine.Seated["dev"] = []domain.SeatedSession{{SessionID: sessNineDev, AgentID: 23, Address: "dave@m"}}
	locks := &orderedCrewLocks{owner: owner, openers: map[int64]domain.SeatedOpener{4: crewFour, 9: crewNine}}
	repo := &stubSelfRequestRepo{
		agents: map[string]domain.Agent{
			"alice@odea": {ID: 30, Name: "alice", AgentType: "human", UserID: &owner},
		},
		parts: []domain.ThreadParticipant{
			{ThreadID: 77, AgentID: 10, SessionID: &authorSess, AgentName: "sender", AgentType: "gemini"},
			{ThreadID: 77, AgentID: 21, SessionID: &sessFour, AgentName: "bob", AgentType: "claude"},
			{ThreadID: 77, AgentID: 22, SessionID: &sessNineReader, AgentName: "carol", AgentType: "claude"},
			{ThreadID: 77, AgentID: 23, SessionID: &sessNineDev, AgentName: "dave", AgentType: "claude"},
		},
	}
	svc := NewService(nil, Stores{AgentResolution: repo, ParticipantReads: repo, ParticipantWrites: locks, SeatAddresses: locks}, nil, nil, nil)
	loader := &lazyPostParts{service: svc, threadID: 77}
	actor := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 10, SessionID: authorSess}
	author := resolvedActorIdentity{agentID: 10, sessionID: &authorSess}
	thread := domain.Thread{ID: 77, OwnerUserID: &owner}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	got, _, err := svc.resolveNamedPostRecipients(context.Background(), actor, thread, author, PostMessageInput{
		RequestRecipients: []string{"alice@odea", "crew:9/reader", "crew:4/reader", "crew:9/dev"},
	}, now, loader)
	if err != nil {
		t.Fatalf("resolve recipients: %v", err)
	}
	if len(got) != 4 || got[0].agentID != 30 || *got[1].sessionID != sessNineReader || *got[2].sessionID != sessFour || *got[3].sessionID != sessNineDev {
		t.Errorf("recipients = %+v", got)
	}
	if want := []string{"lock:4", "lock:9", "add:30"}; !slices.Equal(locks.events, want) {
		t.Errorf("lock/add order = %v, want %v", locks.events, want)
	}
}
