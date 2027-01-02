package postgres_test

import (
	"slices"
	"testing"
	"time"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func TestWhatNeedsAttentionIsReadFromTheCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	structure := bench.create(supportPlan("Greet"), nil)
	installed, err := bench.service().Install(ctx, owner, structuresapp.CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, Reason: "Opening"})
	if err != nil || len(installed.Crews) != 1 {
		t.Fatalf("install: %+v, %v", installed.Crews, err)
	}
	crew, session := installed.Crews[0].ID, bench.declare("aaaaa")
	bench.hold(crew, "desk", session)
	daily := bench.daily(crew)
	human := bench.id(`SELECT a.id FROM thread_participants p JOIN agents a ON a.id = p.agent_id
		WHERE p.thread_id = $1 AND a.agent_type = 'human' AND a.user_id = $2`, daily, bench.user)
	if _, err := bench.pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		SELECT $1, $2, $3, 'member', $4 WHERE NOT EXISTS (
			SELECT 1 FROM thread_participants WHERE thread_id = $1 AND session_id = $3)`, daily, bench.claude, session, bench.now); err != nil {
		t.Fatalf("join: %v", err)
	}

	post := func(author int64, authorSession *int64) int64 {
		return bench.id(`INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, author_session, content, created_at)
			SELECT id, owner_user_id, team_id, 'request', $2, $3, 'Can you check this?', $4 FROM threads WHERE id = $1 RETURNING id`,
			daily, author, authorSession, bench.now)
	}
	ask := func(message, agent int64, of *int64) {
		bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, message, agent, of)
	}
	waiting, withdrawn := post(human, nil), post(human, nil)
	ask(waiting, bench.claude, &session)
	ask(withdrawn, bench.claude, &session)
	question := post(bench.claude, &session)
	ask(question, human, nil)
	bench.id(`UPDATE messages SET withdrawn_at = $2 WHERE id = $1 RETURNING id`, withdrawn, bench.now)
	gone := bench.declare("bbbbb")
	hold := bench.hold(crew, "desk", gone)
	before := post(human, nil)
	ask(before, bench.claude, &gone)
	bench.id(`UPDATE seat_holds SET ended_at = $2, end_reason = 'freed_by_owner' WHERE id = $1 RETURNING id`, hold, bench.now)
	ask(post(human, nil), bench.claude, &gone)
	guest := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'visitor', 'guest', '', $2, $2) RETURNING id`, bench.machine, bench.now)
	gateway := bench.id(`INSERT INTO gateways (thread_id, name, agent_id, salt, code_hash, token_hash, created_by, expires_at)
		VALUES ($1, 'Visitor', $2, 'salt', 'code', 'token', 'alice', $3) RETURNING id`, daily, guest, bench.now.Add(time.Hour))
	other := bench.declare("ccccc")
	if _, err := bench.pool.Exec(ctx, `DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, daily, gone); err != nil {
		t.Fatalf("leave: %v", err)
	}
	for agent, of := range map[int64]*int64{guest: nil, bench.claude: &other} {
		if _, err := bench.pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)`, daily, agent, of, bench.now); err != nil {
			t.Fatalf("join: %v", err)
		}
	}
	bench.id(`INSERT INTO structure_observations (crew_id, structure_id, version_number, gesture, verdict, reason, seat_constraint, author_party, author_seat_key, created_at)
		VALUES ($1, $2, 1, 'open_thread', 'no', 'forbidden', 'opens_threads', 'seat', 'desk', $3) RETURNING id`, crew, structure, bench.now)

	read := func() domain.AttentionFacts {
		t.Helper()
		facts, err := bench.crews.ReadAttentionFacts(ctx, bench.user, crew, bench.now)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return facts
	}
	facts := read()
	if len(facts.Holds) != 2 || facts.Holds[0].Seat != domain.SeatKey("desk") || facts.Holds[0].EndedAt != nil || facts.Holds[1].EndedAt == nil {
		t.Errorf("holds = %+v", facts.Holds)
	}
	if len(facts.Requests) != 1 || facts.Requests[0].MessageID != waiting || !facts.Requests[0].WaitsOwner {
		t.Errorf("requests = %+v", facts.Requests)
	}
	if len(facts.Observations) != 1 || facts.Observations[0].StructureID != structure || facts.Observations[0].Ground.Constraint() != "opens_threads" {
		t.Errorf("observations = %+v", facts.Observations)
	}
	var parties []domain.PlanParty
	if len(facts.Threads) == 1 && facts.Threads[0].ID == daily {
		for _, listener := range facts.Threads[0].Listeners {
			parties = append(parties, listener.Party)
		}
	}
	slices.Sort(parties)
	if !slices.Equal(parties, []domain.PlanParty{domain.PlanPartyOutside, domain.PlanPartyOwner, domain.PlanPartyOwnerAgents, domain.PlanPartySeat}) {
		t.Errorf("threads = %+v", facts.Threads)
	}

	bench.id(`UPDATE gateways SET expires_at = $2 WHERE id = $1 RETURNING id`, gateway, bench.now)
	if facts := read(); len(facts.Threads) != 1 || len(facts.Threads[0].Listeners) != 3 {
		t.Errorf("once the access of the guest is over: %+v", facts.Threads)
	}
	bench.id(`UPDATE gateways SET expires_at = $2 WHERE id = $1 RETURNING id`, gateway, bench.now.Add(time.Hour))
	bench.id(`UPDATE gateways SET revoked_at = $2 WHERE id = $1 RETURNING id`, gateway, bench.now)
	if facts := read(); len(facts.Threads) != 1 || len(facts.Threads[0].Listeners) != 3 {
		t.Errorf("once the guest is revoked: %+v", facts.Threads)
	}
	bench.id(`UPDATE messages SET withdrawn_at = $2 WHERE id = $1 RETURNING id`, question, bench.now)
	if facts := read(); len(facts.Requests) != 1 || facts.Requests[0].WaitsOwner {
		t.Errorf("once the question is withdrawn: %+v", facts.Requests)
	}
	bench.id(`UPDATE messages SET deleted_at = $2, deleted_reason = 'test' WHERE id = $1 RETURNING id`, waiting, bench.now)
	if facts := read(); len(facts.Requests) != 0 {
		t.Errorf("once the request is deleted: %+v", facts.Requests)
	}

	if err := bench.crews.StopSeat(ctx, crew, "desk", "lead", bench.now); err != nil {
		t.Fatalf("stop: %v", err)
	}
	facts = read()
	if len(facts.Holds) != 1 || facts.Holds[0].EndedAt == nil {
		t.Errorf("holds while the removed seat finishes its work = %+v", facts.Holds)
	}
	if len(facts.Threads) != 1 || len(facts.Threads[0].Listeners) != 2 || slices.ContainsFunc(facts.Threads[0].Listeners, func(listener domain.AttentionListener) bool {
		return listener.Party == domain.PlanPartySeat
	}) {
		t.Errorf("threads while the removed seat finishes its work = %+v", facts.Threads)
	}
}
