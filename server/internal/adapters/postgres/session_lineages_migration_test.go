package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

const expectedLineagesBeforeMigration = `
WITH owned AS (
    SELECT s.id, s.agent_id, s.relaunch_of, s.session_key,
           a.machine_id, btrim(a.repo) AS repo,
           COALESCE(m.owner_user_id, a.user_id, 0) AS owner_user_id
    FROM sessions s JOIN agents a ON a.id = s.agent_id LEFT JOIN machines m ON m.id = a.machine_id
), first_by_predecessor AS (
    SELECT DISTINCT ON (p.id) p.id AS pred, c.id AS succ, h.done_at, h.id AS handoff_id
    FROM handoffs h
    JOIN owned p ON p.id = h.session_id
    JOIN owned c ON c.id = h.successor_session_id
    WHERE h.state = 'done' AND c.id > p.id AND c.owner_user_id = p.owner_user_id
      AND (c.agent_id = p.agent_id OR (c.machine_id = p.machine_id AND c.repo = p.repo))
    ORDER BY p.id, h.done_at, h.id
), handoff_link AS (
    SELECT DISTINCT ON (succ) pred, succ FROM first_by_predecessor ORDER BY succ, done_at, handoff_id
), resume_link AS (
    SELECT DISTINCT ON (p.id) p.id AS pred, c.id AS succ
    FROM owned c JOIN owned p ON p.id = c.relaunch_of
    WHERE c.id > p.id AND c.agent_id = p.agent_id AND c.session_key = p.session_key
      AND NOT EXISTS (SELECT 1 FROM handoff_link h WHERE h.pred = p.id)
      AND NOT EXISTS (SELECT 1 FROM handoff_link h WHERE h.succ = c.id)
    ORDER BY p.id, c.id
)
SELECT (SELECT count(*) FROM sessions)
     - (SELECT count(*) FROM handoff_link)
     - (SELECT count(*) FROM resume_link)`

type lineageSeed struct {
	t                  *testing.T
	ctx                context.Context
	pool               *pgxpool.Pool
	now                time.Time
	user, machine      int64
	claude, gemini     int64
	elsewhere          int64
	sessions, handoffs int
}

func newLineageSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *lineageSeed {
	t.Helper()
	seed := &lineageSeed{t: t, ctx: ctx, pool: pool, now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	seed.user = seed.id(`INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	seed.machine = seed.id(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('laptop', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, seed.user, seed.now)
	agent := func(name, tool, repo string) int64 {
		return seed.id(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`, seed.machine, name, tool, repo, seed.now)
	}
	seed.claude = agent("web-claude", "claude-code", "web")
	seed.gemini = agent("web-gemini", "gemini", "web")
	seed.elsewhere = agent("docs-claude", "claude-code", "docs")
	return seed
}

func (seed *lineageSeed) id(query string, args ...any) int64 {
	seed.t.Helper()
	var id int64
	if err := seed.pool.QueryRow(seed.ctx, query, args...).Scan(&id); err != nil {
		seed.t.Fatalf("seed %q: %v", query, err)
	}
	return id
}

func (seed *lineageSeed) session(agent int64, key string, relaunchOf *int64) int64 {
	seed.t.Helper()
	seed.sessions++
	code := []byte("saaaa")
	code[3] += byte(seed.sessions / 26)
	code[4] += byte(seed.sessions % 26)
	return seed.id(`INSERT INTO sessions (agent_id, code, session_key, adapter, wake_mode, started_at, last_seen_at, relaunch_of)
		VALUES ($1, $2, NULLIF($3, ''), 'claude-code', 'push', $4, $4, $5) RETURNING id`, agent, string(code), key, seed.now, relaunchOf)
}

func (seed *lineageSeed) end(session int64, reason string) {
	seed.t.Helper()
	seed.id(`UPDATE sessions SET ended_at = $2, end_reason = $3 WHERE id = $1 RETURNING id`, session, seed.now, reason)
}

func (seed *lineageSeed) handoff(pred, succ int64, state string) {
	seed.t.Helper()
	seed.handoffs++
	moment := seed.now.Add(time.Duration(seed.handoffs) * time.Minute)
	var done, abandoned *time.Time
	if state == "done" {
		done = &moment
	} else {
		abandoned = &moment
	}
	seed.id(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, handoff_note, successor_session_id, done_at, abandoned_at)
		SELECT id, agent_id, $3::text, 'human', 'alice', 'note', $2::bigint, $4::timestamptz, $5::timestamptz FROM sessions WHERE id = $1 RETURNING id`, pred, succ, state, done, abandoned)
}

func lineagesBySession(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[int64][2]int64 {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT s.id, COALESCE(l.id, 0), COALESCE(l.current_session_id, 0)
		FROM sessions s LEFT JOIN session_lineages l ON l.id = s.lineage_id`)
	if err != nil {
		t.Fatalf("read lineages: %v", err)
	}
	defer rows.Close()
	out := map[int64][2]int64{}
	for rows.Next() {
		var id int64
		var pair [2]int64
		if err := rows.Scan(&id, &pair[0], &pair[1]); err != nil {
			t.Fatalf("scan lineage: %v", err)
		}
		out[id] = pair
	}
	return out
}

func assertLineages(t *testing.T, got map[int64][2]int64, chains ...[]int64) {
	t.Helper()
	seen := map[int64]bool{}
	for _, chain := range chains {
		lineage := got[chain[0]][0]
		if lineage == 0 || seen[lineage] {
			t.Errorf("chain %v: lineage %d is missing or shared with another chain", chain, lineage)
		}
		seen[lineage] = true
		for _, id := range chain {
			if got[id] != [2]int64{lineage, chain[len(chain)-1]} {
				t.Errorf("session %d: lineage, current = %v, want %d, %d", id, got[id], lineage, chain[len(chain)-1])
			}
		}
	}
}

func countLineages(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM session_lineages`).Scan(&count); err != nil {
		t.Fatalf("count lineages: %v", err)
	}
	return count
}

func TestSessionLineagesMigration000154(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000154_")); err != nil {
		t.Fatalf("migrate pre-000154: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)

	first := seed.session(seed.claude, "", nil)
	second := seed.session(seed.claude, "", &first)
	third := seed.session(seed.claude, "", &second)
	seed.handoff(first, second, "done")
	seed.handoff(second, third, "done")

	claude := seed.session(seed.claude, "", nil)
	gemini := seed.session(seed.gemini, "", &claude)
	seed.handoff(claude, gemini, "done")

	asleep := seed.session(seed.claude, "key-sleep", nil)
	seed.end(asleep, "hibernated")
	woken := seed.session(seed.claude, "key-sleep", &asleep)
	seed.handoff(asleep, woken, "done")

	forked := seed.session(seed.claude, "", nil)
	leading := seed.session(seed.claude, "", &forked)
	trailing := seed.session(seed.claude, "", &forked)
	seed.handoff(forked, leading, "done")
	seed.handoff(forked, trailing, "done")

	closed := seed.session(seed.claude, "key-resume", nil)
	seed.end(closed, "session_left")
	resumed := seed.session(seed.claude, "key-resume", &closed)

	abandoned := seed.session(seed.claude, "", nil)
	late := seed.session(seed.claude, "", &abandoned)
	seed.handoff(abandoned, late, "abandoned")

	here := seed.session(seed.claude, "", nil)
	away := seed.session(seed.elsewhere, "", &here)
	seed.handoff(here, away, "done")

	var expected int
	if err := pool.QueryRow(ctx, expectedLineagesBeforeMigration).Scan(&expected); err != nil {
		t.Fatalf("count expected lineages: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000154: %v", err)
	}
	chains := [][]int64{
		{first, second, third}, {claude, gemini}, {asleep, woken}, {forked, leading}, {trailing},
		{closed, resumed}, {abandoned}, {late}, {here}, {away},
	}
	migrated := lineagesBySession(t, ctx, pool)
	assertLineages(t, migrated, chains...)
	if count := countLineages(t, ctx, pool); count != len(chains) || expected != len(chains) {
		t.Fatalf("lineages = %d, expected by the query = %d, want %d", count, expected, len(chains))
	}

	body, err := fs.ReadFile(migrations.FS, "000154_session_lineages.sql")
	if err != nil {
		t.Fatalf("read 000154: %v", err)
	}
	replay := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, string(body)); err != nil {
			t.Fatalf("replay 000154: %v", err)
		}
	}
	replay()
	if again := lineagesBySession(t, ctx, pool); !maps.Equal(migrated, again) {
		t.Fatalf("a replay changed a sound base: %v, then %v", migrated, again)
	}

	fourth := seed.session(seed.claude, "", &third)
	fifth := seed.session(seed.claude, "", &fourth)
	seed.handoff(third, fourth, "done")
	seed.handoff(fourth, fifth, "done")
	alone := seed.session(seed.claude, "", nil)
	replay()
	chains[0] = []int64{first, second, third, fourth, fifth}
	assertLineages(t, lineagesBySession(t, ctx, pool), append(chains, []int64{alone})...)
	if count := countLineages(t, ctx, pool); count != len(chains)+1 {
		t.Fatalf("lineages = %d, want %d", count, len(chains)+1)
	}
}

func TestSessionLineagesFollowContinuationsPG(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	sessions := postgres.NewSessionRepo(pool)
	handoffs := postgres.NewOrchestrationRepo(pool)
	tx := postgres.NewTxManager(pool)

	declare := func(code string) int64 {
		t.Helper()
		created, err := sessions.CreateSession(ctx, domain.Session{
			AgentID: seed.claude, Code: code, Adapter: "claude-code", WakeMode: domain.WakeModePush,
			StartedAt: seed.now, LastSeenAt: seed.now,
		})
		if err != nil {
			t.Fatalf("declare %s: %v", code, err)
		}
		return created.ID
	}
	request := func(pred int64) int64 {
		t.Helper()
		due := seed.now.Add(time.Hour)
		created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
			SessionID: pred, AgentID: seed.claude, State: domain.HandoffStateLaunch,
			RequesterKind: "human", RequesterHandle: "alice", OwnerUserID: &seed.user,
			HandoffNote: "note", RequestedAt: seed.now, DueAt: &due, TriggerKind: "manual",
		})
		if err != nil {
			t.Fatalf("request handoff of %d: %v", pred, err)
		}
		return created.ID
	}
	complete := func(txCtx context.Context, handoff, pred, succ int64) (bool, error) {
		done, _, err := handoffs.CompleteHandoffAttachment(txCtx, handoff, pred, seed.claude, succ, "relay", nil, seed.now)
		return done, err
	}
	attach := func(handoff, pred, succ int64) bool {
		t.Helper()
		var done bool
		if err := tx.WithinTx(ctx, func(txCtx context.Context) (err error) {
			done, err = complete(txCtx, handoff, pred, succ)
			return err
		}); err != nil {
			t.Fatalf("complete handoff %d: %v", handoff, err)
		}
		return done
	}

	pred, succ := declare("aaaaa"), declare("bbbbb")
	handoff := request(pred)
	before := lineagesBySession(t, ctx, pool)
	assertLineages(t, before, []int64{pred}, []int64{succ})

	failure := errors.New("halfway")
	if err := tx.WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := complete(txCtx, handoff, pred, succ); err != nil {
			return err
		}
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("halfway handoff: %v", err)
	}
	if after := lineagesBySession(t, ctx, pool); !maps.Equal(before, after) {
		t.Fatalf("a failed handoff moved the lineage: %v, then %v", before, after)
	}

	rival := declare("ccccc")
	contenders := []int64{succ, rival}
	won := make([]bool, len(contenders))
	failed := make([]error, len(contenders))
	var wait sync.WaitGroup
	for i, contender := range contenders {
		wait.Go(func() {
			failed[i] = tx.WithinTx(ctx, func(txCtx context.Context) (err error) {
				won[i], err = complete(txCtx, handoff, pred, contender)
				return err
			})
		})
	}
	wait.Wait()
	if failed[0] != nil || failed[1] != nil || won[0] == won[1] {
		t.Fatalf("concurrent completions: won=%v errors=%v", won, failed)
	}
	winner, loser := succ, rival
	if won[1] {
		winner, loser = rival, succ
	}
	assertLineages(t, lineagesBySession(t, ctx, pool), []int64{pred, winner}, []int64{loser})
	for relay, want := range map[int64]int{pred: 1, winner: 2} {
		if next, err := handoffs.ReadSuccession(ctx, relay, relay); err != nil || next.PredecessorRank != want {
			t.Errorf("rank of relay %d = %d (%v), want %d", relay, next.PredecessorRank, err, want)
		}
	}
	if count := countLineages(t, ctx, pool); count != 2 {
		t.Fatalf("lineages = %d, want 2: the successor's own one is removed", count)
	}

	second := declare("ddddd")
	again := seed.id(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
			owner_user_id, handoff_note, requested_at, due_at)
		VALUES ($1, $2, 'launch', 'human', 'alice', $3, 'note', $4, $4) RETURNING id`, pred, seed.claude, seed.user, seed.now)
	if !attach(again, pred, second) {
		t.Fatal("second handoff of the same predecessor did not complete")
	}
	assertLineages(t, lineagesBySession(t, ctx, pool), []int64{pred, winner}, []int64{loser}, []int64{second})

	resumed := declare("eeeee")
	if err := sessions.LinkResumedSession(ctx, winner, resumed, seed.now); err != nil {
		t.Fatalf("resume the current relay: %v", err)
	}
	stale := declare("fffff")
	if err := sessions.LinkResumedSession(ctx, pred, stale, seed.now); err != nil {
		t.Fatalf("resume a former relay: %v", err)
	}
	assertLineages(t, lineagesBySession(t, ctx, pool), []int64{pred, winner, resumed}, []int64{loser}, []int64{second}, []int64{stale})

	old := seed.session(seed.claude, "", nil)
	heir := declare("ggggg")
	if !attach(request(old), old, heir) {
		t.Fatal("handoff of a session without lineage did not complete")
	}
	assertLineages(t, lineagesBySession(t, ctx, pool), []int64{old, heir})
}
