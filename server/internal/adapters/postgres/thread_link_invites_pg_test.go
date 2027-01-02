package postgres_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (links *linkBench) invite(actor domain.Actor, ref string) messagingapp.InviteParticipantResult {
	links.t.Helper()
	invited, err := links.messaging().InviteParticipant(links.ctx, actor, messagingapp.InviteParticipantInput{ThreadID: links.thread, AgentRef: ref, History: true, Reason: "to help"})
	if err != nil {
		links.t.Fatalf("invite %s: %v", ref, err)
	}
	return invited
}

func TestWhoInvitesIntoALinkedThreadDecidesThePastPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter})
	inviter := links.declare("aaaaa")
	pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		links.thread, links.claude, inviter, time.Now().Add(-time.Minute))
	before := links.attachPair("Tariff")
	byAgent, byOwner, seated := links.declare("bbbbb"), links.declare("ccccc"), links.declare("ddddd")
	links.hold(links.crew, "desk", seated)
	links.link()

	says := func(invited messagingapp.InviteParticipantResult) bool {
		return strings.Contains(invited.Warning, domain.InviteHistoryWithheld)
	}
	if invited := links.invite(links.agent(inviter), "web-claude@laptop#bbbbb"); !says(invited) || !invited.Added {
		t.Errorf("the inviter is not told that the past stays closed: %+v", invited)
	}
	links.reads("invited by an agent", byAgent, links.past, false)
	links.opens("invited by an agent", byAgent, before, false)
	if invited := links.invite(links.agent(inviter), "web-claude@laptop#ddddd"); says(invited) {
		t.Errorf("the past of an approved seat is said to be closed: %q", invited.Warning)
	}
	links.reads("an approved seat invited by an agent", seated, links.past, true)
	if invited := links.invite(links.owner(), "web-claude@laptop#ccccc"); says(invited) {
		t.Errorf("the owner is told that the past stays closed: %q", invited.Warning)
	}
	links.reads("invited by the owner", byOwner, links.past, true)
	links.opens("invited by the owner", byOwner, before, true)

	if invited := links.invite(links.owner(), "web-claude@laptop#bbbbb"); invited.Added || says(invited) || !strings.Contains(invited.Warning, domain.InviteAlreadyThere) {
		t.Errorf("invited again: %+v", invited)
	}
	links.reads("invited again", byAgent, links.past, false)
	links.reads("invited again", byAgent, links.say(links.thread, "Since then"), true)
	if _, err := links.messaging().RemoveParticipant(ctx, links.owner(), links.thread, "web-claude@laptop#bbbbb"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if invited := links.invite(links.owner(), "web-claude@laptop#bbbbb"); !invited.Added || says(invited) {
		t.Errorf("removed, then invited by the owner: %+v", invited)
	}
	links.reads("removed, then invited by the owner", byAgent, links.past, true)
}

func TestAWaitingInvitationKeepsThePastOnlyFromTheOwnerPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	inviter := links.declare("aaaaa")
	pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		links.thread, links.claude, inviter, time.Now().Add(-time.Minute))
	agent, owner := links.agent(inviter), links.owner()
	cases := map[string]struct {
		before, after []domain.Actor
		want          bool
	}{
		"agent-early":      {[]domain.Actor{agent}, nil, false},
		"agent-late":       {nil, []domain.Actor{agent}, false},
		"owner-early":      {[]domain.Actor{owner}, nil, false},
		"owner-late":       {nil, []domain.Actor{owner}, true},
		"owner-after-it":   {nil, []domain.Actor{agent, owner}, true},
		"owner-once-again": {[]domain.Actor{owner}, []domain.Actor{owner}, true},
		"agent-once-again": {[]domain.Actor{agent}, []domain.Actor{agent}, false},
		"agent-after-it":   {nil, []domain.Actor{owner, agent}, true},
	}
	boxes := map[string]accountBox{}
	for name, tc := range cases {
		boxes[name] = accountBox{user: links.user, machine: links.machine, agent: links.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, $2, 'codex', 'example/repo') RETURNING id`, links.machine, name)}
		for _, actor := range tc.before {
			links.invite(actor, name+"@laptop")
		}
	}
	links.link()
	for name, tc := range cases {
		isGiven := false
		for _, actor := range tc.after {
			isGiven = isGiven || actor.Kind == domain.ActorOperator
			invited := links.invite(actor, name+"@laptop")
			if isWithheld := strings.Contains(invited.Warning, domain.InviteHistoryWithheld); isWithheld == isGiven {
				t.Errorf("%s: the inviter reads %q, and the history is given: %v", name, invited.Warning, isGiven)
			}
		}
		if waiting := links.id(`SELECT count(*) FROM pending_invitations WHERE thread_id = $1 AND agent_id = $2`, links.thread, boxes[name].agent); waiting != 1 {
			t.Errorf("%s: %d invitations wait, want one", name, waiting)
		}
	}
	code := 'b'
	for name, tc := range cases {
		session := links.declareOn(boxes[name], strings.Repeat(string(code), 5))
		code++
		if accepted, err := links.sessionRepo().AcceptPendingInvitations(ctx, boxes[name].agent, session, nil, time.Now()); err != nil || accepted != 1 {
			t.Errorf("%s: %d invitations accepted, %v", name, accepted, err)
			continue
		}
		from := links.id(`SELECT reads_from FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, links.thread, session)
		if (from == 0) != tc.want || (!tc.want && from <= links.past) {
			t.Errorf("%s: reads from %d, past at %d, want the past %v", name, from, links.past, tc.want)
		}
	}
}

func TestNobodyReopensALinkedThreadToAllPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	links.link()
	creator := domain.Actor{Kind: domain.ActorSession, UserID: links.user, AgentID: links.gemini, AgentName: "web-gemini", MachineName: "laptop", MachineID: links.machine}
	thread := domain.ThreadSummary{ID: links.thread, State: domain.ThreadStateOpen, OwnerUserID: &links.user}
	_, byCreator := links.messaging().SetThreadAccessParity(ctx, creator, thread, links.thread, string(domain.ThreadAccessFree))
	_, byOwner := links.messaging().SetThreadAccessFromInterface(ctx, links.owner(), links.thread, string(domain.ThreadAccessFree))
	for name, err := range map[string]error{"its creator": byCreator, "its owner": byOwner} {
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeThreadInviteOnly {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
	linked, err := links.messages().GetThread(ctx, links.thread)
	if err != nil || linked.Access != domain.ThreadAccessInvitation {
		t.Errorf("access = %q, %v", linked.Access, err)
	}
	free := links.declare("aaaaa")
	if _, err := links.messaging().JoinThread(ctx, links.agent(free), links.thread, "to help"); err == nil {
		t.Error("an agent without a seat enters")
	}
	links.reads("without a seat", free, links.past, false)
}

func TestASessionOfABoundedAgentJoinsWithItsBoundPG(t *testing.T) {
	for name, isRemoved := range map[string]bool{"in the plan": false, "once the crew is removed": true} {
		ctx, links := newLinkBench(t, ownerThere, deskThere)
		links.link()
		pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, role, joined_at, reads_from) VALUES ($1, $2, 'member', $3, $4)`,
			links.thread, links.claude, time.Now(), links.past+1)
		if isRemoved {
			links.removeCrew()
		}
		session := links.declare("aaaaa")
		if _, err := links.messaging().JoinThread(ctx, links.agent(session), links.thread, "to help"); err != nil {
			t.Fatalf("%s: join: %v", name, err)
		}
		links.reads(name, session, links.past, false)
	}
}

func (links *linkBench) removeCrew() {
	links.t.Helper()
	if _, err := links.service().Remove(links.ctx, links.owner(), links.crew, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		links.t.Fatalf("remove the crew: %v", err)
	}
}

func (links *linkBench) replaceThread() {
	links.t.Helper()
	former := links.thread
	links.thread = links.id(`INSERT INTO threads (subject, created_by, scope, access, owner_user_id) VALUES ('Orders again', $1, 'personal', 'free', $2) RETURNING id`, links.gemini, links.user)
	links.link()
	links.thread = former
}

func TestABoundHoldsOnceTheThreadLeftItsPlanPG(t *testing.T) {
	for name, leave := range map[string]func(*linkBench){"the crew is removed": (*linkBench).removeCrew, "another thread takes its place": (*linkBench).replaceThread} {
		t.Run(name, func(t *testing.T) { checkBoundOnceLeft(t, leave, name == "another thread takes its place") })
	}
}

func checkBoundOnceLeft(t *testing.T, leave func(*linkBench), isGuarded bool) {
	t.Helper()
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	box := links.strangerBox()
	helper := accountBox{user: links.user, machine: links.machine, agent: links.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'helper', 'codex', 'example/repo') RETURNING id`, links.machine)}
	actorOn := func(from accountBox, name, machine, code string) domain.Actor {
		return domain.Actor{Kind: domain.ActorSession, UserID: from.user, AgentID: from.agent, AgentName: name, MachineName: machine, MachineID: from.machine, SessionID: links.declareOn(from, code)}
	}
	enter := func(actor domain.Actor, moment time.Time, readsFrom int64) {
		pgExec(t, ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from) VALUES ($1, $2, $3, 'member', $4, $5)`,
			links.thread, actor.AgentID, actor.SessionID, moment, readsFrom)
	}
	early, earlyOut := actorOn(helper, "helper", "laptop", "aaaaa"), actorOn(helper, "helper", "laptop", "bbbbb")
	enter(early, time.Now().Add(-time.Minute), 0)
	before := links.attachPair("Tariff")
	links.link()
	firstNew := links.say(links.thread, "Linked") + 1
	theirs, theirsOut := actorOn(box, "codex-bob", "box-bob", "ccccc"), actorOn(box, "codex-bob", "box-bob", "ddddd")
	own, ownOut, invited := links.agent(links.declare("eeeee")), links.agent(links.declare("fffff")), links.declare("ggggg")
	enter(theirs, time.Now(), firstNew)
	enter(own, time.Now(), firstNew)
	after := links.attachPair("Planning")
	links.opensAs("another session, in the plan", theirsOut, after, false)
	leave(links)

	for name, tc := range map[string]struct {
		actor     domain.Actor
		readsPast bool
	}{
		"bounded, of another account":           {theirs, false},
		"out of the thread, of another account": {theirsOut, false},
		"out of the thread, of the owner":       {ownOut, false},
		"its agent was there before the link":   {earlyOut, true},
		"there before the link":                 {early, true},
	} {
		isThere := tc.actor.SessionID == theirs.SessionID || tc.actor.SessionID == early.SessionID
		links.opensAs(name, tc.actor, before, tc.readsPast && (isThere || !isGuarded))
		links.opensAs(name, tc.actor, after, isThere || !isGuarded)
	}
	if isGuarded {
		links.freeRefused("once replaced, the crew still at work")
		pgExec(t, ctx, links.pool, `UPDATE threads SET access = 'free' WHERE id = $1`, links.thread)
		joined, err := links.messaging().JoinThread(ctx, ownOut, links.thread, "to help")
		if err != nil || !joined.Added || joined.Participant.ReadsFrom != firstNew {
			t.Errorf("a bounded agent joins: %+v, %v, want to read from %d", joined.Participant, err, firstNew)
		}
		links.reads("a bounded agent, once joined", ownOut.SessionID, links.past, false)
		unbounded, err := links.messaging().JoinThread(ctx, earlyOut, links.thread, "to help")
		if err != nil || !unbounded.Added || unbounded.Participant.ReadsFrom < firstNew {
			t.Errorf("an unapproved agent without a bound joins: %+v, %v, want to read from at least %d", unbounded.Participant, err, firstNew)
		}
		links.opensAs("an unapproved agent without a bound, once joined", earlyOut, before, false)
		links.invite(links.owner(), "web-claude@laptop#ggggg")
		links.reads("invited again by the owner", invited, links.past, true)
		return
	}

	pgExec(t, ctx, links.pool, `UPDATE threads SET access = 'free' WHERE id = $1`, links.thread)
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  int64
	}{"a bounded agent": {ownOut, firstNew}, "an agent there before the link": {earlyOut, 0}} {
		joined, err := links.messaging().JoinThread(ctx, tc.actor, links.thread, "to help")
		if err != nil || !joined.Added || joined.Participant.ReadsFrom != tc.want {
			t.Errorf("%s joins: %+v, %v, want to read from %d", name, joined.Participant, err, tc.want)
		}
		links.opensAs(name+", once joined", tc.actor, before, tc.want == 0)
	}
	links.reads("a bounded agent, once joined", ownOut.SessionID, links.past, false)
	if _, err := links.messaging().JoinThread(ctx, theirsOut, links.thread, "to help"); err == nil {
		t.Error("an agent of another account enters a personal thread")
	}
	links.invite(links.owner(), "web-claude@laptop#ggggg")
	links.reads("invited again by the owner", invited, links.past, true)
}

func TestWhoIsAwaitedReadsTheRequestThatBringsItInPG(t *testing.T) {
	for name, isInvitedBefore := range map[string]bool{"invited since the link": false, "invited before the link, then again": true} {
		ctx, links := newLinkBench(t, ownerThere, deskThere)
		inviter := links.declare("aaaaa")
		links.join(inviter, time.Now().Add(-time.Minute))
		absent := accountBox{user: links.user, machine: links.machine, agent: links.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'helper', 'codex', 'example/repo') RETURNING id`, links.machine)}
		if isInvitedBefore {
			links.invite(links.agent(inviter), "helper@laptop")
		}
		links.link()
		links.invite(links.agent(inviter), "helper@laptop")
		request := links.say(links.thread, "Please check the till")
		session := links.declareOn(absent, "bbbbb")
		if accepted, err := links.sessionRepo().AcceptPendingInvitations(ctx, absent.agent, session, nil, time.Now()); err != nil || accepted != 1 {
			t.Fatalf("%s: %d invitations accepted, %v", name, accepted, err)
		}
		from := links.id(`SELECT reads_from FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, links.thread, session)
		if from <= links.past || from > request {
			t.Errorf("%s: reads from %d, want after the past %d and up to the request %d", name, from, links.past, request)
		}
	}
}
