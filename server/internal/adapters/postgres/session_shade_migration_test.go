package postgres_test

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestSessionShadeMigration000110(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000110_")); err != nil {
		t.Fatalf("migrate pre-000110: %v", err)
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	insert := func(query string, args ...any) int64 {
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	seedOwner := func(login string) (int64, int64) {
		user := insert(`INSERT INTO users (login, display_name, email)
			VALUES ($1, $1, $1 || '@example.test') RETURNING id`, login)
		machine := insert(`INSERT INTO machines (owner_user_id, name, kind)
			VALUES ($1, 'box-shade', 'machine') RETURNING id`, user)
		return user, insert(`INSERT INTO agents (machine_id, name, agent_type, repo)
			VALUES ($1, 'worker', 'gemini', 'example/repo') RETURNING id`, machine)
	}
	user, agent := seedOwner("shade-owner")
	otherUser, otherAgent := seedOwner("shade-other")
	sessionOf := func(agentID int64, code string) int64 {
		return insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'gemini', 'push', $3, $3) RETURNING id`, agentID, code, now)
	}
	const links = 120
	chain := make([]int64, 0, links+1)
	codes := make([]string, 0, links+1)
	for i := range links + 1 {
		codes = append(codes, fmt.Sprintf("c%04d", i))
		chain = append(chain, sessionOf(agent, codes[i]))
		if i == 0 {
			continue
		}
		insert(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id,
				handoff_note, successor_session_id, requested_at, done_at)
			VALUES ($1, $2, 'done', 'operator', 'shade@box-shade', $3, 'note', $4, $5, $5) RETURNING id`,
			chain[i-1], agent, user, chain[i], now)
		if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'detached' WHERE id = $1`,
			chain[i-1], now); err != nil {
			t.Fatalf("end predecessor: %v", err)
		}
	}
	foreign := sessionOf(otherAgent, "fffff")
	busyAgent := insert(`INSERT INTO agents (machine_id, name, agent_type, repo)
		SELECT machine_id, 'busy', 'gemini', 'example/busy' FROM agents WHERE id = $1 RETURNING id`, agent)
	busy := make([]int64, 0, 12)
	for i := range 12 {
		busy = append(busy, sessionOf(busyAgent, fmt.Sprintf("b%04d", i)))
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000110: %v", err)
	}
	sessions := postgres.NewSessionRepo(pool)
	read := func(owner int64, ids ...int64) map[string]int {
		t.Helper()
		shades, err := sessions.ListSessionShades(ctx, owner, ids)
		if err != nil {
			t.Fatalf("shades of %v: %v", ids, err)
		}
		return shades
	}
	old := read(user, chain...)
	if len(old) != links+1 {
		t.Fatalf("%d sessions have a shade, want %d", len(old), links+1)
	}
	for _, code := range codes {
		if shade := old[code]; shade != old[codes[0]] || shade < 0 || shade >= 12 {
			t.Fatalf("shade of %s = %d, want %d along the chain", code, shade, old[codes[0]])
		}
	}
	distinct := map[int]bool{}
	for _, shade := range read(user, busy...) {
		distinct[shade] = true
	}
	if len(distinct) != 12 {
		t.Fatalf("12 open sessions of a project share shades: %v", read(user, busy...))
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	if again := read(user, chain...); !maps.Equal(again, old) {
		t.Fatal("running the migration again changed shades")
	}

	thread := insert(`INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('shades', $1, 'personal', $2) RETURNING id`, agent, user)
	seeds := []int64{chain[0], foreign}
	byID := read(user, seeds...)
	byCode, err := sessions.ListSessionShadesByCode(ctx, user, []string{codes[0], "fffff"})
	if err != nil {
		t.Fatalf("by code: %v", err)
	}
	byThread, err := postgres.NewMessagingRepo(pool).ListThreadShades(ctx, user, thread, seeds)
	if err != nil {
		t.Fatalf("by thread: %v", err)
	}
	want := map[string]int{codes[0]: old[codes[0]]}
	for name, got := range map[string]map[string]int{"id": byID, "code": byCode, "thread": byThread} {
		if !maps.Equal(got, want) {
			t.Fatalf("shades by %s = %v, want %v", name, got, want)
		}
	}
	if theirs := read(otherUser, seeds...); len(theirs) != 1 {
		t.Fatalf("other owner reads %v, want its own session", theirs)
	}

	successor := sessionOf(agent, "sssss")
	if err := sessions.AssignSessionShade(ctx, successor); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if got := read(user, successor)["sssss"]; got == old[codes[0]] {
		t.Fatalf("new session shade = %d, already taken", got)
	}
	handoff := insert(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
			owner_user_id, handoff_note, requested_at, due_at)
		VALUES ($1, $2, 'launch', 'operator', 'shade@box-shade', $3, 'note', $4, $4) RETURNING id`,
		chain[links], agent, user, now)
	done, _, err := postgres.NewOrchestrationRepo(pool).CompleteHandoffAttachment(ctx, handoff, chain[links], agent, successor, "relay", nil, now)
	if err != nil || !done {
		t.Fatalf("complete handoff: done=%v err=%v", done, err)
	}
	if got, ok := read(user, successor)[codes[links]]; !ok || got != old[codes[0]] {
		t.Fatalf("successor shade = %d, want %d", got, old[codes[0]])
	}

	bare := sessionOf(agent, "bbbbb")
	resumed := sessionOf(agent, "rrrrr")
	if err := sessions.AssignSessionShade(ctx, resumed); err != nil {
		t.Fatalf("assign resumed: %v", err)
	}
	kept := read(user, resumed)["rrrrr"]
	if err := sessions.LinkResumedSession(ctx, bare, resumed, now); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got, ok := read(user, resumed)["bbbbb"]; !ok || got != kept {
		t.Fatalf("resumed shade = %d (%v), want %d", got, ok, kept)
	}
	if _, ok := read(user, bare)["bbbbb"]; ok {
		t.Fatal("a session without a shade must be absent")
	}
}
