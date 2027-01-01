package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestSeatLoadFollowsEveryRelayPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.crewOf(1)
	seated, heir, peer, peerHeir, third := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd"), bench.declare("eeeee")
	human := bench.id(`INSERT INTO agents (machine_id, name, agent_type, user_id, repo, created_at, last_seen_at) VALUES ($1, 'alice', 'human', $2, '', $3, $3) RETURNING id`, bench.machine, bench.user, bench.now)
	thread := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	post := func(agent int64, session, forSession, forAgent *int64, at time.Time) int64 {
		t.Helper()
		return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, for_session, for_agent, content, created_at)
			VALUES ($1, $2, 'message', $3, $4, $5, $6, 'hello', $7) RETURNING id`, thread, bench.user, agent, session, forSession, forAgent, at)
	}
	later := bench.now.Add(time.Minute)
	unread := post(bench.claude, &peer, nil, nil, later)
	for _, member := range []struct {
		agent   int64
		session *int64
	}{{bench.claude, &seated}, {bench.claude, &peer}, {human, nil}} {
		bench.id(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from) VALUES ($1, $2, $3, 'member', $4, $5) RETURNING id`, thread, member.agent, member.session, bench.now, unread)
	}
	bench.seat(crew, seated)
	check := func(step string, session int64, want domain.WelcomeSeatLoad) {
		t.Helper()
		held, err := bench.sessionRepo().GetWelcomeSeat(ctx, bench.user, session)
		if err != nil {
			t.Fatalf("%s: read the seat of %d: %v", step, session, err)
		}
		if held == nil || held.Load != want {
			t.Errorf("%s: the seat = %+v, want the load %+v", step, held, want)
		}
	}
	post(bench.claude, &peer, nil, nil, bench.now.Add(-time.Hour))
	check("a new place", seated, domain.WelcomeSeatLoad{})

	post(bench.claude, &peer, nil, nil, later)
	post(human, nil, nil, &bench.claude, later)
	post(bench.claude, &peer, &third, &bench.claude, later)
	post(bench.claude, &seated, nil, nil, later)
	check("before the handoff", seated, domain.WelcomeSeatLoad{Received: 2, Sent: 1, Others: 2})

	bench.handOver(seated, heir)
	bench.handOver(peer, peerHeir)
	post(bench.claude, &peerHeir, nil, nil, later)
	post(bench.claude, &heir, &peerHeir, &bench.claude, later)
	check("after both handoffs", heir, domain.WelcomeSeatLoad{Received: 3, Sent: 2, Others: 2})
}
