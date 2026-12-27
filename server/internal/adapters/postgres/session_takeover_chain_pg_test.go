package postgres_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestTakeoverChains(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	insert := func(query string, args ...any) int64 {
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	ids := map[string]int64{}
	seedOwner := func(login string, codes ...string) (int64, int64) {
		user := insert(`INSERT INTO users (login, display_name, email, created_at)
			VALUES ($1, $1, $1 || '@example.test', $2) RETURNING id`, login, now)
		machine := insert(`INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
			VALUES ($1, 'host', 'machine', FALSE, FALSE, $2) RETURNING id`, user, now)
		agent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, 'gemini', 'worker', $2, $3, $3) RETURNING id`, machine, login+"-repo", now)
		for _, code := range codes {
			ids[code] = insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
				VALUES ($1, $2, 'claude-code', 'push', $3, $3) RETURNING id`, agent, code, now)
		}
		return user, agent
	}
	owner, agent := seedOwner("chain", "aaaaa", "bbbbb", "ccccc", "xxxxx", "yyyyy", "zzzzz", "mmmmm")
	other, _ := seedOwner("other", "ddddd", "eeeee", "nnnnn")
	for _, link := range [][2]string{{"aaaaa", "bbbbb"}, {"bbbbb", "ccccc"}, {"xxxxx", "yyyyy"}, {"yyyyy", "xxxxx"},
		{"ddddd", "eeeee"}, {"mmmmm", "nnnnn"}} {
		insert(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id,
				handoff_note, successor_session_id, requested_at, done_at)
			VALUES ($1, $2, 'done', 'operator', 'chain@odea', $3, 'note', $4, $5, $5) RETURNING id`,
			ids[link[0]], agent, owner, ids[link[1]], now)
	}
	links := func(list []domain.SessionTakeover) []string {
		out := []string{}
		for _, l := range list {
			out = append(out, fmt.Sprintf("%s<%s:%s", l.SuccessorCode, l.PreviousCode, l.PreviousRepo))
		}
		slices.Sort(out)
		return out
	}
	check := func(name string, got []domain.SessionTakeover, err error, want ...string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(links(got), want) {
			t.Fatalf("%s = %v, want %v", name, links(got), want)
		}
	}

	chain := []string{"bbbbb<aaaaa:chain-repo", "ccccc<bbbbb:chain-repo"}
	sessions := postgres.NewSessionRepo(pool)
	got, err := sessions.ListSessionTakeoverSources(ctx, owner, []int64{ids["ccccc"]})
	check("chain of three", got, err, chain...)
	got, err = sessions.ListSessionTakeoverSources(ctx, owner, []int64{ids["xxxxx"]})
	check("cycle", got, err, "xxxxx<yyyyy:chain-repo", "yyyyy<xxxxx:chain-repo")
	got, err = sessions.ListSessionTakeoverSources(ctx, owner, []int64{ids["zzzzz"], ids["aaaaa"]})
	check("unrelated sessions", got, err)
	got, err = sessions.ListSessionTakeoversByCode(ctx, owner, []string{"ccccc", "eeeee", "nnnnn"})
	check("by code", got, err, chain...)

	thread := insert(`INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at)
		VALUES ('shades', $1, $2, 'open', 'personal', $3, $3) RETURNING id`, owner, agent, now)
	for _, code := range []string{"ccccc", "eeeee", "nnnnn"} {
		insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
			SELECT $1, $2, 'message', agent_id, id, 'hello', $3 FROM sessions WHERE code = $4 RETURNING id`,
			thread, owner, now, code)
	}
	messaging := postgres.NewMessagingRepo(pool)
	got, err = messaging.ListThreadTakeovers(ctx, owner, thread, nil)
	check("first owner in a shared thread", got, err, chain...)
	got, err = messaging.ListThreadTakeovers(ctx, other, thread, nil)
	check("second owner in a shared thread", got, err, "eeeee<ddddd:other-repo")
}
