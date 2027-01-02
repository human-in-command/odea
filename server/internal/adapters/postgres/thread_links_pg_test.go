package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	messagingapp "odea/server/internal/app/messaging"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/shared/apiv3"
)

var (
	ownerThere = domain.PlanParticipant{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}
	deskThere  = domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent}
	nightThere = domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "night", Entry: domain.PlanParticipantPresent}
)

type linkBench struct {
	*structureBench
	crew, structure, thread, past int64
}

func newLinkBench(t *testing.T, parties ...domain.PlanParticipant) (context.Context, *linkBench) {
	t.Helper()
	return newLinkBenchOn(t, presentPlan(parties...))
}

func newLinkBenchOn(t *testing.T, plan domain.StructurePlan) (context.Context, *linkBench) {
	t.Helper()
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	structure := bench.create(plan, nil)
	view, err := bench.service().Install(ctx, bench.owner(), structuresapp.CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	links := &linkBench{structureBench: bench, crew: view.Crews[0].ID, structure: structure}
	links.thread = bench.id(`INSERT INTO threads (subject, goal, created_by, scope, access, owner_user_id) VALUES ('Orders', 'Ship them', $1, 'personal', 'free', $2) RETURNING id`, bench.gemini, bench.user)
	links.past = bench.say(links.thread, "The invoice of Monday")
	return ctx, links
}

func (links *linkBench) card() domain.ThreadLinkCard {
	links.t.Helper()
	card, err := links.service().ReadThreadLinkCard(links.ctx, links.owner(), links.crew, "daily", links.thread)
	if err != nil {
		links.t.Fatalf("read the card: %v", err)
	}
	return card
}

func approvalOf(card domain.ThreadLinkCard) domain.ThreadLinkApproval {
	approval := domain.ThreadLinkApproval{ThreadID: card.ThreadID, StructureID: card.StructureID, Version: card.Version, Readers: card.PastReaders(), LostInvitations: card.LostInvitations}
	for _, participant := range card.Participants {
		approval.Participants = append(approval.Participants, participant.ID)
	}
	return approval
}

func (links *linkBench) link() {
	links.t.Helper()
	if _, err := links.service().LinkThread(links.ctx, links.owner(), links.crew, "daily", approvalOf(links.card())); err != nil {
		links.t.Fatalf("link: %v", err)
	}
}

func (links *linkBench) reads(moment string, session, message int64, want bool) {
	links.t.Helper()
	page, err := links.messaging().ListMessages(links.ctx, links.agent(session), messagingapp.ListMessagesInput{ThreadID: links.thread, IncludeHidden: true, Limit: 50})
	isRead := err == nil && slices.ContainsFunc(page.Items, func(read domain.Message) bool { return read.ID == message })
	if isRead != want {
		links.t.Errorf("%s: session %d reads message %d: %v (%v), want %v", moment, session, message, isRead, err, want)
	}
}

func (links *linkBench) finds(moment string, session int64, want bool) {
	links.t.Helper()
	matches, err := postgres.NewMemorySearchRepo(links.pool, links.ring).FindMatches(links.ctx,
		memoryports.SearchScope{ThreadIDs: []int64{links.thread}, AgentID: links.claude, SessionID: session},
		mustQuery(links.t, domain.MemorySearchInput{Text: "invoice"}))
	isFound := slices.ContainsFunc(matches, func(match domain.MemoryMatch) bool { return match.ID == links.past })
	if err != nil || isFound != want {
		links.t.Errorf("%s: session %d finds the past: %v (%v), want %v", moment, session, isFound, err, want)
	}
}

func (links *linkBench) addNightDesk() {
	links.t.Helper()
	draft := structuresapp.Draft{Name: "Support", Purpose: "Answers customers", Plan: presentPlan(ownerThere, deskThere, nightThere), Reason: "Nights"}
	if _, err := links.service().Save(links.ctx, links.owner(), links.structure, 1, draft, true); err != nil {
		links.t.Fatalf("save version 2: %v", err)
	}
	if _, err := links.service().Validate(links.ctx, links.owner(), links.structure, 2, 0, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		links.t.Fatalf("validate version 2: %v", err)
	}
}

func TestNobodyReadsALinkedThreadBeforeTheApprovalPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	pgExec(t, ctx, links.pool, `UPDATE threads SET access = 'invitation' WHERE id = $1`, links.thread)
	seated := links.declare("aaaaa")
	links.hold(links.crew, "desk", seated)
	card := links.card()
	links.reads("once the card is shown", seated, links.past, false)
	stale := approvalOf(card)
	stale.Readers = nil
	if _, err := links.service().LinkThread(ctx, links.owner(), links.crew, "daily", stale); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("an unapproved list: %v", err)
	}
	links.reads("after a refusal", seated, links.past, false)
	links.present(links.thread)
	if rows := links.id(`SELECT (SELECT count(*) FROM crew_threads WHERE thread_id = $1) + (SELECT count(*) FROM crew_thread_readers)`, links.thread); rows != 0 {
		t.Errorf("a refusal wrote %d rows", rows)
	}

	former := links.daily(links.crew)
	links.link()
	links.reads("once approved", seated, links.past, true)
	links.finds("once approved", seated, true)
	heir := links.declare("bbbbb")
	links.handOver(seated, heir)
	links.reads("after a handoff", heir, links.past, true)
	next := links.declare("ccccc")
	links.hold(links.crew, "desk", next)
	links.reads("the next agent of the seat", next, links.past, true)

	if links.daily(links.crew) != links.thread || links.owners(links.thread) != 1 {
		t.Error("the thread does not stand for its key, or the owner is not in it")
	}
	if closed, err := links.messages().GetThread(ctx, former); err != nil || closed.State != domain.ThreadStateClosed {
		t.Errorf("the empty thread it replaces = %+v, %v", closed, err)
	}
	linked, err := links.messages().GetThread(ctx, links.thread)
	if err != nil || linked.Subject != "Orders" || linked.Goal != "Ship them" || linked.ReservedTo != links.user || linked.Access != domain.ThreadAccessInvitation {
		t.Errorf("the linked thread = %+v, %v", linked, err)
	}
	origins, err := links.messaging().ListStructureOrigins(ctx, links.owner(), links.thread)
	if err != nil || origins.Thread != nil || origins.Link == nil || origins.Link.CrewID != links.crew || origins.Link.Version != 1 || origins.Link.Key != "daily" {
		t.Errorf("origins = %+v, %v", origins, err)
	}
	var refusal *domain.Refusal
	if _, err := links.service().ReadThreadLinkCard(ctx, links.owner(), links.crew, "everyone", links.thread); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeAlreadyTaken {
		t.Errorf("a second link: %v", err)
	}
}

func TestASeatAddedLaterReadsFromItsEntryPG(t *testing.T) {
	_, links := newLinkBench(t, ownerThere, deskThere)
	night := links.declare("aaaaa")
	links.hold(links.crew, "night", night)
	links.link()
	links.reads("a seat out of the plan", night, links.past, false)

	links.addNightDesk()
	links.present(links.thread, night)
	later := links.say(links.thread, "The invoice of Tuesday")
	check := func(moment string, session int64) {
		t.Helper()
		links.reads(moment, session, links.past, false)
		links.reads(moment, session, later, true)
		links.finds(moment, session, false)
	}
	check("added by a version", night)
	heir := links.declare("bbbbb")
	links.handOver(night, heir)
	check("after a handoff", heir)
	links.close(heir, apiv3.SessionEndSessionLeft)
	back := links.resume(heir, "ccccc", links.now.Add(time.Minute))
	links.reads("resumed", back, links.past, false)
	links.finds("resumed", back, false)
	links.reads("resumed", back, links.say(links.thread, "Since it came back"), true)

	placed := links.declare("ddddd")
	links.hold(links.crew, "night", placed)
	links.reads("the next one placed", placed, later, false)
	links.reads("the next one placed", placed, links.say(links.thread, "Once placed"), true)
}

func TestALaunchIntoALinkedThreadReadsFromItsBriefPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, nightThere)
	links.link()
	brief := links.say(links.thread, "Ship the orders")
	launched := links.attachLaunch(links.crew, &links.thread, brief, "aaaaa")
	if pulled, _, err := links.messages().ListUnreceivedMessages(ctx, launched, links.claude, links.now.Add(-time.Hour), links.thread, brief, brief-1, 10); err != nil || len(pulled) == 0 || pulled[0].ID != brief {
		t.Errorf("the brief is not delivered: %+v, %v", pulled, err)
	}
	links.reads("launched in an unapproved seat", launched, links.past, false)
	links.reads("launched in an unapproved seat", launched, brief, true)
}

func TestAnotherStructureDoesNotKeepTheApprovalPG(t *testing.T) {
	_, links := newLinkBench(t, ownerThere, deskThere)
	links.link()
	links.follow(links.crew, links.create(presentPlan(ownerThere, deskThere), nil))
	if links.daily(links.crew) != links.thread {
		t.Fatal("the same key does not keep the linked thread")
	}
	arrived := links.declare("aaaaa")
	links.hold(links.crew, "desk", arrived)
	links.present(links.thread, arrived)
	links.reads("the same seat key under another structure", arrived, links.past, false)
	links.follow(links.crew, links.structure)
	back := links.declare("bbbbb")
	links.hold(links.crew, "desk", back)
	links.reads("back under the first structure", back, links.past, false)
}

func TestAnUnapprovedAgentDoesNotEnterByItselfPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	links.link()
	free := links.declare("aaaaa")
	if _, err := links.messaging().JoinThread(ctx, links.agent(free), links.thread, "to help"); err == nil {
		t.Error("an agent without a seat enters a thread that was open to all")
	}
	links.reads("without a seat", free, links.past, false)

	open := domain.PlanParticipant{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantMayEnter}
	ctx, links = newLinkBench(t, ownerThere, open)
	links.link()
	welcome := links.declare("bbbbb")
	if _, err := links.messaging().JoinThread(ctx, links.agent(welcome), links.thread, "to help"); err != nil {
		t.Errorf("an approved agent: %v", err)
	}
	links.reads("approved", welcome, links.past, true)
	links.follow(links.crew, links.create(presentPlan(ownerThere, open), nil))
	other := links.declare("ccccc")
	if _, err := links.messaging().JoinThread(ctx, links.agent(other), links.thread, "to help"); err == nil {
		t.Error("an agent enters although the approval ended")
	}
	links.reads("once the approval ended", other, links.past, false)
}

func TestAnApprovalThatIsNoLongerTrueIsRefusedPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	beforeVersion := approvalOf(links.card())
	links.addNightDesk()
	beforeArrival := approvalOf(links.card())
	pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, links.thread, links.claude, links.declare("aaaaa"))
	for name, approval := range map[string]domain.ThreadLinkApproval{"the version changed": beforeVersion, "somebody came in": beforeArrival} {
		var refusal *domain.Refusal
		if _, err := links.service().LinkThread(ctx, links.owner(), links.crew, "daily", approval); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeConfirmationRequired {
			t.Errorf("%s: %v, want a new confirmation", name, err)
		}
	}

	approval, results := approvalOf(links.card()), make(chan error, 2)
	for range 2 {
		go func() {
			_, err := links.service().LinkThread(ctx, links.owner(), links.crew, "daily", approval)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Errorf("two approvals at once: %v and %v, want one of them", first, second)
	}
	if rows := links.id(`SELECT count(*) FROM crew_threads WHERE thread_id = $1`, links.thread); rows != 1 {
		t.Errorf("the thread is linked %d times", rows)
	}
}

func TestTheOutsideAlreadyThereStaysPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	content := links.content()
	invite := func(name string) contentapp.CreateGatewayResult {
		t.Helper()
		made, err := content.CreateGateway(ctx, links.owner(), links.thread, contentapp.CreateGatewayInput{Name: name})
		if err != nil {
			t.Fatalf("invite %s: %v", name, err)
		}
		return made
	}
	active, waiting := invite("Visitor"), invite("Later")
	if _, err := content.ActivateGateway(ctx, active.Code); err != nil {
		t.Fatalf("let the guest in: %v", err)
	}
	box := links.strangerBox()
	visit := links.declareOn(box, "zzzzz")
	pgExec(t, ctx, links.pool, `INSERT INTO pending_invitations (thread_id, agent_id, invited_by_kind, invited_by_label, include_history, reads_from, created_at, expires_at)
		VALUES ($1, $2, 'human', 'alice', true, 0, $3, $4)`, links.thread, box.agent, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))

	card := links.card()
	if card.LostInvitations != 2 || len(card.Participants) != 1 || card.Participants[0].Party != domain.PlanPartyOutside || card.Participants[0].IsForeseen {
		t.Errorf("card = %+v, want one guest and two lost invitations", card)
	}
	links.link()
	guest := domain.Actor{Kind: domain.ActorGateway, GatewayID: active.Gateway.ID, GatewayThreadID: links.thread}
	if _, err := content.GetGatewayThread(ctx, guest, 0); err != nil {
		t.Errorf("the guest no longer reads: %v", err)
	}
	if _, _, err := content.PostGatewayMessage(ctx, guest, "Still here", nil); err != nil {
		t.Errorf("the guest no longer writes: %v", err)
	}
	if _, err := content.ActivateGateway(ctx, waiting.Code); err == nil {
		t.Error("a code from before the link still works")
	}
	if accepted, err := links.sessionRepo().AcceptPendingInvitations(ctx, box.agent, visit, nil, time.Now()); err != nil || accepted != 0 {
		t.Errorf("an invitation from before the link lets %d in, %v", accepted, err)
	}
	if kept := links.id(`SELECT (SELECT count(*) FROM pending_invitations WHERE thread_id = $1 AND state = 'pending') + (SELECT count(*) FROM gateways WHERE thread_id = $1 AND revoked_at IS NULL)`, links.thread); kept != 3 {
		t.Errorf("%d invitations are kept, want three", kept)
	}
	if exits := links.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'removed'`, links.thread); exits != 0 {
		t.Errorf("%d people were sent away", exits)
	}
}

func TestAnInvitationEntersWhenTheOutsideIsApprovedPG(t *testing.T) {
	ctx, links := newLinkBench(t, deskThere, domain.PlanParticipant{Party: domain.PlanPartyOutside, Entry: domain.PlanParticipantMayEnter})
	waiting, err := links.content().CreateGateway(ctx, links.owner(), links.thread, contentapp.CreateGatewayInput{Name: "Later"})
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if card := links.card(); card.LostInvitations != 0 {
		t.Errorf("%d invitations are lost", card.LostInvitations)
	}
	links.link()
	if _, err := links.content().ActivateGateway(ctx, waiting.Code); err != nil {
		t.Errorf("the code of a guest the owner approved: %v", err)
	}
}

func TestAReplacedThreadInUseStaysOpenPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	former := links.daily(links.crew)
	links.say(former, "Already at work")
	if card := links.card(); card.Replaced == nil || card.Replaced.ID != former || card.Replaced.Closes {
		t.Errorf("replaced = %+v", card.Replaced)
	}
	links.link()
	left, err := links.messages().GetThread(ctx, former)
	if err != nil || left.State != domain.ThreadStateOpen || left.ReservedTo != 0 {
		t.Errorf("the thread in use = %+v, %v", left, err)
	}
}

func TestSomeoneElsesCrewAndThreadAreNotFoundPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	approval := approvalOf(links.card())
	stranger := domain.Actor{Kind: domain.ActorOperator, UserID: links.stranger}
	session := links.agent(links.declare("aaaaa"))
	foreign := links.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Elsewhere', $1, 'personal', $2) RETURNING id`, links.gemini, links.stranger)
	for name, tc := range map[string]struct {
		actor        domain.Actor
		crew, thread int64
		want         error
	}{
		"the crew of someone else":   {stranger, links.crew, foreign, domain.ErrNotFound},
		"a crew that does not exist": {stranger, 99999, foreign, domain.ErrNotFound},
		"the thread of someone else": {links.owner(), links.crew, foreign, domain.ErrNotFound},
		"a session of the owner":     {session, links.crew, links.thread, domain.ErrForbidden},
	} {
		approval.ThreadID = tc.thread
		if _, err := links.service().ReadThreadLinkCard(ctx, tc.actor, tc.crew, "daily", tc.thread); !errors.Is(err, tc.want) {
			t.Errorf("%s reads the card: %v", name, err)
		}
		if _, err := links.service().LinkThread(ctx, tc.actor, tc.crew, "daily", approval); !errors.Is(err, tc.want) {
			t.Errorf("%s links: %v", name, err)
		}
	}
}

func TestTheGapsOfTheMoveAreStoredApartPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, session := bench.install(presentPlan(ownerThere, deskThere), nil), bench.declare("aaaaa")
	bench.hold(crew, session, "night")
	older, newer := bench.thread("Before the crew", session, session), bench.thread("After the crew", session, session)
	pgExec(t, ctx, bench.pool, `UPDATE crews SET created_at = $2 WHERE id = $1`, crew, bench.now)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET created_at = $2 WHERE id = $1`, older, bench.now.Add(-time.Hour))
	pgExec(t, ctx, bench.pool, `UPDATE threads SET created_at = $2 WHERE id = $1`, newer, bench.now.Add(time.Hour))
	bench.service.SetCrewThreads(bench.crews)
	for _, thread := range []int64{older, newer} {
		bench.service.ObserveGesture(ctx, bench.ask(domain.StructureGestureRenameThread, thread, session))
	}
	marked := func(thread int64, isFromMove bool) int64 {
		return bench.id(`SELECT count(*) FROM structure_observations WHERE thread_id = $1 AND is_from_move = $2`, thread, isFromMove)
	}
	if marked(older, true) != 1 || marked(older, false) != 0 || marked(newer, true) != 0 || marked(newer, false) != 1 {
		t.Errorf("gaps of the older thread: %d of the move, %d ordinary; of the newer: %d and %d; log %s",
			marked(older, true), marked(older, false), marked(newer, true), marked(newer, false), bench.log)
	}
}
