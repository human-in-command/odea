package postgres_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func linkedThreeSeatPlan(parties ...domain.PlanParticipant) domain.StructurePlan {
	plan := presentPlan(parties...)
	plan.Threads[0].Documents = nil
	till := plan.Seats[1]
	till.Key, till.Name, till.Above = "till", "Till", "night"
	plan.Seats = append(plan.Seats, till)
	plan.Threads[1].Participants = append(plan.Threads[1].Participants, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "till", Entry: domain.PlanParticipantPresent})
	return plan
}

func TestAPastRequestSkipsUnapprovedSeatsWithoutDelayPG(t *testing.T) {
	_, links := newLinkBenchOn(t, linkedThreeSeatPlan(ownerThere, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter}))
	desk, night, till, asker := links.declare("aaaaa"), links.declare("bbbbb"), links.declare("ccccc"), links.declare("ddddd")
	links.join(till, links.now)
	links.hold(links.crew, "desk", desk)
	links.hold(links.crew, "night", night)
	links.hold(links.crew, "till", till)
	early := links.asked(links.thread, asker, till)
	links.link()

	if followed := links.followWaits(links.now.Add(2 * time.Hour)); followed != 1 {
		t.Fatalf("reminder: followed %d, want 1", followed)
	}
	if followed := links.followWaits(links.now.Add(4 * time.Hour)); followed != 1 {
		t.Fatalf("move up: followed %d, want 1", followed)
	}
	links.openAt("unapproved night is skipped directly to approved desk", early, desk, true)
	links.reads("approved desk reads the early request", desk, early, true)
	links.reads("approved desk reads the past", desk, links.past, true)
	links.reads("unapproved night still cannot read the past", night, early, false)

	neighbour := links.declare("eeeee")
	links.join(neighbour, links.now)
	links.hold(links.crew, "night", neighbour)
	earlyWithNeighbour := links.asked(links.thread, asker, till)
	links.close(till, apiv3.SessionEndStopRequested)
	links.openAt("a session already reading the thread takes it over", earlyWithNeighbour, neighbour, true)
	links.reads("the neighbour reads the early request", neighbour, earlyWithNeighbour, true)
}

func TestAPastRequestOfAnAgentGoesToTheOwnerWhenNoSeatIsApprovedPG(t *testing.T) {
	_, links := newLinkBenchOn(t, linkedThreeSeatPlan(ownerThere))
	desk, night, till, asker := links.declare("aaaaa"), links.declare("bbbbb"), links.declare("ccccc"), links.declare("ddddd")
	links.join(till, links.now)
	links.hold(links.crew, "desk", desk)
	links.hold(links.crew, "night", night)
	links.hold(links.crew, "till", till)
	byTimeout := links.asked(links.thread, asker, till)
	links.link()

	if followed := links.followWaits(links.now.Add(2 * time.Hour)); followed != 1 {
		t.Fatalf("reminder: followed %d, want 1", followed)
	}
	if followed := links.followWaits(links.now.Add(4 * time.Hour)); followed != 1 {
		t.Fatalf("move up: followed %d, want 1", followed)
	}
	links.openAt("unanswered agent request skips unapproved seats to the owner", byTimeout, 0, true)

	onEnd := links.asked(links.thread, asker, till)
	links.close(till, apiv3.SessionEndStopRequested)
	links.openAt("ended session hands unapproved past agent request to the owner", onEnd, 0, true)
	links.reads("unapproved desk cannot read it", desk, onEnd, false)
	links.reads("unapproved night cannot read it", night, onEnd, false)
}

func TestAPastRequestOfTheOwnerWaitsAtTheApprovedSeatPG(t *testing.T) {
	ctx, links := newLinkBenchOn(t, linkedThreeSeatPlan(ownerThere, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter}))
	night, till := links.declare("bbbbb"), links.declare("ccccc")
	links.join(till, links.now)
	links.hold(links.crew, "night", night)
	links.hold(links.crew, "till", till)
	early := links.ownerAsked(links.thread, till)
	links.link()

	links.close(till, apiv3.SessionEndStopRequested)
	links.openAt("stays open while approved desk is empty", early, till, true)
	links.closedLines(links.thread, 0)
	if left := links.leftRequests(links.crew); len(left) != 1 || left[0].MessageID != early || left[0].Seat != "desk" {
		t.Fatalf("left requests = %+v, want request %d waiting for desk", left, early)
	}
	facts, err := links.crews.ReadAttentionFacts(ctx, links.user, links.crew, links.now)
	if err != nil {
		t.Fatalf("read attention: %v", err)
	}
	facts.Crew = domain.Crew{ID: links.crew, Name: "Shop"}
	facts.Plan = linkedThreeSeatPlan(ownerThere, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter})
	attention := facts.Attention(links.now)
	if !slices.ContainsFunc(attention, func(item domain.Attention) bool { return item.Kind == domain.AttentionSeatEmpty && item.Seat == "desk" }) {
		t.Errorf("attention = %+v, want empty approved seat desk", attention)
	}

	newTill := links.declare("ddddd")
	links.hold(links.crew, "till", newTill)
	if followed := links.followWaits(links.now.Add(40 * time.Hour)); followed != 0 {
		t.Errorf("unapproved new till took it: followed %d", followed)
	}
	links.openAt("still waits for approved desk", early, till, true)

	desk := links.declare("aaaaa")
	links.hold(links.crew, "desk", desk)
	if followed := links.followWaits(links.now.Add(41 * time.Hour)); followed != 1 {
		t.Fatalf("once approved desk is held: followed %d, want 1", followed)
	}
	links.openAt("placed session on approved desk receives it", early, desk, true)
	links.reads("placed session reads the request", desk, early, true)
	links.reads("placed session reads the past", desk, links.past, true)
	if left := links.leftRequests(links.crew); len(left) != 0 {
		t.Errorf("left requests after handover = %+v, want none", left)
	}
}

func TestAPastRequestOfTheOwnerClosesWhenNoSeatIsApprovedPG(t *testing.T) {
	ctx, links := newLinkBenchOn(t, linkedThreeSeatPlan(ownerThere))
	desk, night, till := links.declare("aaaaa"), links.declare("bbbbb"), links.declare("ccccc")
	links.join(till, links.now)
	links.hold(links.crew, "desk", desk)
	links.hold(links.crew, "night", night)
	links.hold(links.crew, "till", till)
	early := links.ownerAsked(links.thread, till)
	links.link()

	if followed := links.followWaits(links.now.Add(2 * time.Hour)); followed != 1 {
		t.Fatalf("reminder: followed %d, want 1", followed)
	}
	if followed := links.followWaits(links.now.Add(4 * time.Hour)); followed != 1 {
		t.Fatalf("move up while alive: followed %d, want 1", followed)
	}
	links.openAt("alive holder still keeps owner request", early, till, true)
	links.closedLines(links.thread, 0)
	if _, err := links.crews.ClaimSeatWakes(ctx); err != nil {
		t.Fatalf("claim reminder wake: %v", err)
	}

	links.close(till, apiv3.SessionEndStopRequested)
	links.openAt("closed when no seat is approved", early, till, false)
	links.openAt("not handed to the owner as a card", early, 0, false)
	links.wakesDue("closing wakes nobody")
	if got := links.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'request_unanswered' AND silent AND event_data->>'cause' = 'past_closed'`, links.thread); got != 1 {
		t.Errorf("%d silent past_closed lines, want 1", got)
	}
	want := fmt.Sprintf("Request #%d is closed without an answer: no seat that could take it over may read the past of this thread. Ask again, and the new request goes to the crew.", early)
	page, err := links.messaging().ListMessages(ctx, links.owner(), messagingapp.ListMessagesInput{ThreadID: links.thread, IncludeHidden: true, Limit: 50})
	if err != nil {
		t.Fatalf("list thread messages: %v", err)
	}
	if !slices.ContainsFunc(page.Items, func(msg domain.Message) bool {
		return msg.Content == want && msg.Event == string(domain.EventKindRequestUnanswered)
	}) {
		t.Errorf("want exact silent closing line %q in %+v", want, page.Items)
	}
	links.reads("unapproved desk cannot read it", desk, early, false)
	links.reads("unapproved night cannot read it", night, early, false)
}

func TestAPastRequestOfAnotherCrewFollowsOwnerAgentsApprovalPG(t *testing.T) {
	open := domain.PlanParticipant{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantMayEnter}
	_, links := newLinkBench(t, ownerThere, open)
	other := links.install(ledPlan(true), nil)
	lead, desk, asker := links.declare("aaaaa"), links.declare("bbbbb"), links.declare("ccccc")
	links.join(desk, links.now)
	links.hold(other, "lead", lead)
	links.hold(other, "desk", desk)
	fromAgent := links.asked(links.thread, asker, desk)
	links.link()

	if followed := links.followWaits(links.now.Add(2 * time.Hour)); followed != 1 {
		t.Fatalf("reminder: followed %d, want 1", followed)
	}
	if followed := links.followWaits(links.now.Add(4 * time.Hour)); followed != 1 {
		t.Fatalf("move up: followed %d, want 1", followed)
	}
	links.openAt("other crew lead takes agent past request when owner_agents is approved", fromAgent, lead, true)
	links.reads("other crew lead reads agent past request", lead, fromAgent, true)

	links.close(lead, apiv3.SessionEndStopRequested)
	freshLead := links.declare("ddddd")
	links.hold(other, "lead", freshLead)
	fromOwner := links.ownerAsked(links.thread, desk)
	links.close(desk, apiv3.SessionEndStopRequested)
	links.openAt("other crew lead takes owner past request when owner_agents is approved", fromOwner, freshLead, true)
	links.closedLines(links.thread, 0)
	links.reads("other crew lead reads owner past request", freshLead, fromOwner, true)

	_, closed := newLinkBench(t, ownerThere)
	otherClosed := closed.install(ledPlan(true), nil)
	otherLead, otherDesk, otherAsker := closed.declare("aaaaa"), closed.declare("bbbbb"), closed.declare("ccccc")
	closed.join(otherDesk, closed.now)
	closed.hold(otherClosed, "lead", otherLead)
	closed.hold(otherClosed, "desk", otherDesk)
	closedAgent := closed.asked(closed.thread, otherAsker, otherDesk)
	closedOwner := closed.ownerAsked(closed.thread, otherDesk)
	closed.link()

	closed.close(otherDesk, apiv3.SessionEndStopRequested)
	closed.openAt("without owner_agents, agent past request skips other crew lead to the owner", closedAgent, 0, true)
	closed.openAt("without owner_agents, owner past request closes instead of going to other crew lead", closedOwner, otherDesk, false)
	closed.openAt("without owner_agents, owner past request is not handed to the owner", closedOwner, 0, false)
	closed.closedLines(closed.thread, 1)
	closed.reads("without owner_agents, other crew lead cannot read agent request", otherLead, closedAgent, false)
	closed.reads("without owner_agents, other crew lead cannot read owner request", otherLead, closedOwner, false)
}
