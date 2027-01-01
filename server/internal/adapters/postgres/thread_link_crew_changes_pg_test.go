package postgres_test

import (
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (links *linkBench) join(session int64, moment time.Time) {
	links.t.Helper()
	pgExec(links.t, links.ctx, links.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		links.thread, links.claude, session, moment)
}

func (links *linkBench) request(session int64) int64 {
	links.t.Helper()
	asked := links.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, for_agent, for_session, content) VALUES ($1, $2, 'request', $3, $4, $5, 'please') RETURNING id`,
		links.thread, links.user, links.gemini, links.claude, session)
	links.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, asked, links.claude, session)
	return asked
}

func TestAPassedRequestOpensALinkedThreadFromItselfPG(t *testing.T) {
	for name, tc := range map[string]struct {
		seat      domain.SeatKey
		readsPast bool
	}{"a seat nobody approved": {"night", false}, "an approved seat": {"desk", true}} {
		t.Run(name, func(t *testing.T) {
			ctx, links := newLinkBench(t, ownerThere, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter})
			asked, above := links.declare("aaaaa"), links.declare("bbbbb")
			links.join(asked, time.Now().Add(-time.Minute))
			links.hold(links.crew, tc.seat, above)
			links.link()
			justBefore := links.say(links.thread, "Just before the request")
			request := links.request(asked)
			passed, err := links.crews.PassRequests(ctx, domain.SeatRequestPass{OwnerUserID: links.user, MessageIDs: []int64{request}, FromSessions: []int64{asked}, ToSession: above}, time.Now())
			if err != nil || !slices.Equal(passed, []int64{request}) {
				t.Fatalf("pass: %v, %v", passed, err)
			}
			links.reads(name, above, request, true)
			links.reads(name, above, justBefore, tc.readsPast)
			links.reads(name, above, links.past, tc.readsPast)
			links.received(above, links.thread, request-1)
			pulled, _, err := links.messages().ListUnreceivedMessages(ctx, above, links.claude, links.now.Add(-time.Hour), links.thread, request, request-1, 10)
			if err != nil || slices.ContainsFunc(pulled, func(message domain.UnreceivedMessage) bool { return message.ID < request }) {
				t.Errorf("delivered with the request: %+v, %v", pulled, err)
			}
		})
	}
}

func (links *linkBench) linkAnotherInItsPlace() {
	links.t.Helper()
	former := links.thread
	links.thread = links.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Orders of May', $1, 'personal', $2) RETURNING id`, links.gemini, links.user)
	links.link()
	links.thread = former
}

func TestARequestFromBeforeTheLinkOnlyGoesToWhoMayReadItPG(t *testing.T) {
	deskMayEnter := domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantMayEnter}
	for name, tc := range map[string]struct {
		parties          []domain.PlanParticipant
		isNeighbourThere bool
		isReplaced       bool
		want             string
	}{
		"the seat above the next one is approved":               {[]domain.PlanParticipant{ownerThere, deskThere}, false, false, "desk"},
		"an approved seat that is not in the thread":            {[]domain.PlanParticipant{ownerThere, deskMayEnter}, false, false, "desk"},
		"nobody is approved":                                    {[]domain.PlanParticipant{ownerThere}, false, false, "till"},
		"a neighbour was there before the link":                 {[]domain.PlanParticipant{ownerThere}, true, false, "neighbour"},
		"thread replaced, the approved seat never came in":      {[]domain.PlanParticipant{ownerThere, deskMayEnter}, false, true, "till"},
		"thread replaced, a neighbour was there from the start": {[]domain.PlanParticipant{ownerThere}, true, true, "neighbour"},
	} {
		t.Run(name, func(t *testing.T) {
			after := presentPlan(tc.parties...)
			plan := presentPlan(tc.parties...)
			till := plan.Seats[1]
			till.Key, till.Name, till.Above = "till", "Till", "night"
			plan.Seats = append(plan.Seats, till)
			ctx, links := newLinkBenchOn(t, plan)
			sessions := map[string]int64{"desk": links.declare("aaaaa"), "night": links.declare("bbbbb"), "neighbour": links.declare("ccccc"), "till": links.declare("ddddd")}
			links.join(sessions["till"], time.Now().Add(-time.Hour))
			if tc.isNeighbourThere {
				links.join(sessions["neighbour"], time.Now().Add(-time.Hour))
			}
			for _, held := range []struct{ seat, session string }{{"desk", "desk"}, {"night", "night"}, {"night", "neighbour"}, {"till", "till"}} {
				links.hold(links.crew, domain.SeatKey(held.seat), sessions[held.session])
			}
			early := links.request(sessions["till"])
			pgExec(t, ctx, links.pool, `UPDATE messages SET created_at = $2 WHERE id = $1`, early, time.Now().Add(-time.Minute))
			links.link()
			late := links.request(sessions["till"])
			if tc.isReplaced {
				links.linkAnotherInItsPlace()
			}
			open, err := links.crews.ListOpenRequests(ctx, []int64{sessions["till"]}, nil)
			if err != nil || len(open) != 2 || !open[0].IsBeforeLink || open[1].IsBeforeLink {
				t.Fatalf("open requests = %+v, %v", open, err)
			}

			links.follow(links.crew, links.create(after, nil))
			for request, want := range map[int64]int64{early: sessions[tc.want], late: sessions["night"]} {
				if got := links.id(`SELECT session_id FROM request_statuses WHERE message_id = $1`, request); got != want {
					t.Errorf("request %d is with session %d, want %d", request, got, want)
				}
			}
			links.reads(name, sessions["night"], late, true)
			links.reads(name, sessions["night"], early, false)
			links.reads(name, sessions["night"], links.past, false)
			if tc.want != "till" {
				links.reads(name, sessions[tc.want], early, true)
			}
			again, err := links.crews.PassRequests(ctx, domain.SeatRequestPass{
				OwnerUserID: links.user, MessageIDs: []int64{early}, FromSessions: []int64{sessions[tc.want]}, ToSession: sessions["night"],
			}, time.Now())
			if err != nil || len(again) != 0 {
				t.Errorf("passed to the seat that may not read it: %v, %v", again, err)
			}
		})
	}
}

func TestASeatTheChangeTakesOutKeepsWhoWasThereBeforeTheLinkPG(t *testing.T) {
	_, links := newLinkBench(t, ownerThere, deskThere)
	silent, speaker := links.declare("aaaaa"), links.declare("bbbbb")
	for _, session := range []int64{silent, speaker} {
		links.join(session, time.Now().Add(-time.Minute))
		links.hold(links.crew, "desk", session)
	}
	links.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content) VALUES ($1, $2, 'message', $3, $4, 'I take it') RETURNING id`,
		links.thread, links.user, links.claude, speaker)
	links.link()
	heir, late := links.declare("ccccc"), links.declare("ddddd")
	links.handOver(speaker, heir)
	links.hold(links.crew, "desk", late)
	links.present(links.thread, silent, heir, late)

	links.follow(links.crew, links.create(presentPlan(ownerThere, nightThere), nil))
	links.present(links.thread, silent, heir)
	if links.daily(links.crew) != links.thread {
		t.Error("the thread no longer stands for its key")
	}
}

func TestWhatComesFromTheMoveAsksForNoAttentionPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	early, late := links.declare("aaaaa"), links.declare("bbbbb")
	links.join(early, time.Now().Add(-time.Minute))
	links.link()
	links.join(late, time.Now())
	for _, isFromMove := range []bool{true, false} {
		links.id(`INSERT INTO structure_observations (crew_id, structure_id, version_number, gesture, verdict, reason, thread_constraint, author_party, is_from_move, created_at)
			VALUES ($1, $2, 1, 'wake', 'agreement', 'not_foreseen', 'participants', 'owner_agents', $3, $4) RETURNING id`, links.crew, links.structure, isFromMove, links.now)
	}
	facts, err := links.crews.ReadAttentionFacts(ctx, links.user, links.crew, links.now)
	if err != nil || len(facts.Observations) != 1 {
		t.Fatalf("gestures of the move count: %+v, %v", facts.Observations, err)
	}
	at := slices.IndexFunc(facts.Threads, func(thread domain.AttentionThread) bool { return thread.ID == links.thread })
	if at < 0 {
		t.Fatalf("the linked thread is not in %+v", facts.Threads)
	}
	were := map[bool]int{}
	for _, listener := range facts.Threads[at].Listeners {
		if listener.Party == domain.PlanPartyOwnerAgents {
			were[listener.WasThereBefore]++
		}
	}
	if were[true] != 1 || were[false] != 1 {
		t.Errorf("who was there before the link: %+v", facts.Threads[at].Listeners)
	}
}

func TestWhoWasThereWritesOnceTheCrewBlocksPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	early, seated := links.declare("aaaaa"), links.declare("bbbbb")
	links.join(early, time.Now().Add(-time.Minute))
	links.hold(links.crew, "desk", seated)
	links.link()
	pgExec(t, ctx, links.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, links.crew, string(domain.CrewBlocks))
	observations := postgres.NewStructureObservationRepo(links.pool).WithContentEncryption(domain.ContentEncryptionOn, links.ring)
	rule := shared.NewGestureObserver(postgres.NewTxManager(links.pool), observations, ports.RealClock{}, slog.New(slog.DiscardHandler))
	rule.SetCrewThreads(links.crews)
	service := links.messaging()
	service.SetGestureObserver(rule)
	writes := func(moment string, session int64) {
		t.Helper()
		in := messagingapp.PostMessageInput{ThreadID: links.thread, Content: "Can you check this, " + moment + "?", IsRequest: true, RequestRecipients: []string{"web-claude@laptop#bbbbb"}}
		if _, err := service.PostMessage(ctx, links.agent(session), in); err != nil {
			t.Errorf("%s: %v", moment, err)
		}
	}
	writes("there before the link", early)
	heir := links.declare("ccccc")
	links.handOver(early, heir)
	writes("once relayed", heir)
}

func TestASecretGivenBeforeTheEntryStaysClosedPG(t *testing.T) {
	ctx, links := newLinkBench(t, ownerThere, deskThere)
	seated, night := links.declare("aaaaa"), links.declare("bbbbb")
	links.hold(links.crew, "desk", seated)
	links.link()
	given, err := links.content().EntrustSecret(ctx, links.owner(), links.thread, contentapp.EntrustSecretInput{Secret: "s3same", Note: "Till", RecipientSessionIDs: []int64{seated}})
	if err != nil {
		t.Fatalf("entrust: %v", err)
	}
	links.addNightDesk()
	links.hold(links.crew, "night", night)
	links.present(links.thread, seated, night)
	for name, secretID := range map[string]int64{"given before the entry": given.Record.ID, "that does not exist": given.Record.ID + 1000} {
		var refusal *domain.Refusal
		if _, err := links.content().ClaimSecret(ctx, links.agent(night), links.thread, secretID); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeAccessDenied {
			t.Errorf("a secret %s: %v, want the same refusal", name, err)
		}
	}
	links.reads("the note of the secret", night, given.Record.MessageID, false)
}
