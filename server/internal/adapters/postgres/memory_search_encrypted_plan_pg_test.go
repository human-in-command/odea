package postgres_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/server/internal/testpg"
)

const planThreads = 3000
const planMessages = 36000
const planDecisions = 3000
const planKeys = 2
const planScopes = 3
const planViewerScopes = 2

type recordedQuery struct {
	sql  string
	args []any
}

type markQueryRecorder struct {
	mu      sync.Mutex
	queries []recordedQuery
}

func (rec *markQueryRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if (strings.Contains(data.SQL, "search_marks @>") || strings.Contains(data.SQL, ".search_marks IS NOT NULL")) && !strings.HasPrefix(data.SQL, "EXPLAIN") {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		rec.queries = append(rec.queries, recordedQuery{sql: data.SQL, args: slices.Clone(data.Args)})
	}
	return ctx
}

func (rec *markQueryRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type planNode struct {
	IndexName string     `json:"Index Name"`
	Loops     float64    `json:"Actual Loops"`
	Plans     []planNode `json:"Plans"`
}

func (node planNode) addIndexLoops(loops map[string]float64) {
	if strings.HasSuffix(node.IndexName, "_search_marks") {
		loops[node.IndexName] += node.Loops
	}
	for _, child := range node.Plans {
		child.addIndexLoops(loops)
	}
}

type halfEncryptedSeed struct {
	userID         int64
	agentID        int64
	threadIDs      []int64
	zebraMessages  []int64
	zebraJoinable  map[int64]int
	zebraDecisions int
}

func seedHalfEncrypted(ctx context.Context, t *testing.T, pool *pgxpool.Pool, ring, formerRing domain.SecretKeyRing) halfEncryptedSeed {
	t.Helper()
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	auth := postgres.NewAuthRepo(pool)
	var userIDs []int64
	for _, login := range []string{"alice_plan", "bob_plan"} {
		user, err := auth.CreateUser(ctx, domain.User{Login: login, DisplayName: "Alice", Email: login + "@example.test", State: "active"})
		if err != nil {
			t.Fatalf("create user: %v", err)
		}
		userIDs = append(userIDs, user.ID)
	}
	var orgID, teamID int64
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Plan Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatalf("create org: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO teams (organization_id, name) VALUES ($1, 'Plan Team') RETURNING id`, orgID).Scan(&teamID); err != nil {
		t.Fatalf("create team: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, userIDs[0]); err != nil {
		t.Fatalf("add team member: %v", err)
	}
	machine, err := postgres.NewMachineRepo(pool).CreateMachine(ctx, domain.Machine{OwnerUserID: userIDs[0], Name: "plan-box", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	agent, err := postgres.NewSessionRepo(pool).GetOrCreateAgent(ctx, machine.ID, "claude", "plan-agent", "odea", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}

	seed := halfEncryptedSeed{userID: userIDs[0], agentID: agent.ID, zebraJoinable: map[int64]int{}}
	scopes := make([]domain.SearchMarkScope, planThreads)
	owners := make([]*int64, planThreads)
	teams := make([]*int64, planThreads)
	for i := range planThreads {
		scopeName, access := "personal", "invitation"
		switch i % 500 {
		case 1:
			owners[i], scopes[i] = &userIDs[1], domain.OwnerSearchMarkScope(userIDs[1])
		case 2:
			scopeName, teams[i], scopes[i] = "team", &teamID, domain.TeamSearchMarkScope(teamID)
		default:
			owners[i], scopes[i] = &userIDs[0], domain.OwnerSearchMarkScope(userIDs[0])
		}
		if i%100 == 0 {
			access = "free"
		}
		var threadID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO threads (subject, created_by, scope, owner_user_id, team_id, access, last_activity_at)
			VALUES ('Plan thread', $1, $2, $3, $4, $5, $6) RETURNING id
		`, agent.ID, scopeName, owners[i], teams[i], access, now).Scan(&threadID); err != nil {
			t.Fatalf("insert thread: %v", err)
		}
		seed.threadIDs = append(seed.threadIDs, threadID)
	}

	rows := make([][]any, 0, planMessages)
	zebraRows := map[time.Time]bool{}
	for i := range planMessages {
		threadIdx := i % planThreads
		threadID, content := seed.threadIDs[threadIdx], "ordinary giraffe note"
		createdAt := now.Add(time.Duration(i) * time.Second)
		if i%97 == 0 || i%1200 == 1 || i%1200 == 2 {
			content = "the zebra crossed"
			zebraRows[createdAt] = true
			if threadIdx%100 == 0 {
				seed.zebraJoinable[threadID]++
			}
		}
		var keyID *string
		var marks []int64
		if i%3 != 0 {
			sealing := ring
			if i%3 == 1 {
				sealing = formerRing
			}
			sealed := mustSealText(t, sealing, domain.ThreadContentScope("messages", "content", threadID), content)
			marks = mustMarks(t, sealing, scopes[threadIdx], content)
			content, keyID = sealed.Value, &sealed.KeyID
		}
		rows = append(rows, []any{threadID, owners[threadIdx], teams[threadIdx], "message", agent.ID, content, keyID, marks, createdAt})
	}
	columns := []string{"thread_id", "owner_user_id", "team_id", "kind", "author_agent", "content", "content_key_id", "search_marks", "created_at"}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"messages"}, columns, pgx.CopyFromRows(rows)); err != nil {
		t.Fatalf("copy messages: %v", err)
	}
	found, err := pool.Query(ctx, `SELECT id, created_at FROM messages ORDER BY created_at DESC`)
	if err != nil {
		t.Fatalf("read messages: %v", err)
	}
	var messageID int64
	var createdAt time.Time
	if _, err := pgx.ForEachRow(found, []any{&messageID, &createdAt}, func() error {
		if zebraRows[createdAt.UTC()] {
			seed.zebraMessages = append(seed.zebraMessages, messageID)
		}
		return nil
	}); err != nil {
		t.Fatalf("read messages: %v", err)
	}
	seedEncryptedDecisions(ctx, t, pool, ring, formerRing, &seed, owners, teams, scopes)
	if _, err := pool.Exec(ctx, `VACUUM ANALYZE`); err != nil {
		t.Fatalf("analyze: %v", err)
	}
	return seed
}

func seedEncryptedDecisions(
	ctx context.Context, t *testing.T, pool *pgxpool.Pool, ring, formerRing domain.SecretKeyRing,
	seed *halfEncryptedSeed, owners, teams []*int64, scopes []domain.SearchMarkScope,
) {
	t.Helper()
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	for i := range planDecisions {
		threadIdx := i % planThreads
		threadID := seed.threadIDs[threadIdx]
		sealing := ring
		if i%2 == 0 {
			sealing = formerRing
		}
		text := "keep the giraffe"
		if i%300 < 3 {
			text = "keep the zebra"
		}
		sealed := mustSealText(t, sealing, domain.ThreadContentScope("decisions", "text", threadID), text)
		if _, err := pool.Exec(ctx, `
			INSERT INTO decisions (thread_id, kind, text, content_key_id, search_marks, author_agent, created_at)
			VALUES ($1, 'decision', $2, $3, $4, $5, $6)
		`, threadID, sealed.Value, sealed.KeyID, mustMarks(t, sealing, scopes[threadIdx], text), seed.agentID, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("insert decision: %v", err)
		}
		question := mustSealText(t, sealing, domain.ThreadContentScope("messages", "content", threadID), "which animal")
		answer := mustSealText(t, sealing, domain.ThreadContentScope("messages", "answer_text", threadID), text)
		if _, err := pool.Exec(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, answer_text, answered_at, content_key_id, search_marks, created_at)
			VALUES ($1, $2, $3, 'request', $4, $5, $6, $7, $8, $9, $7)
		`, threadID, owners[threadIdx], teams[threadIdx], seed.agentID, question.Value, answer.Value, now.Add(-time.Duration(i+1)*time.Second),
			question.KeyID, mustMarks(t, sealing, scopes[threadIdx], "which animal", text)); err != nil {
			t.Fatalf("insert card: %v", err)
		}
		if i%300 < 3 && (teams[threadIdx] != nil || *owners[threadIdx] == seed.userID) {
			seed.zebraDecisions += 2
		}
	}
}

func TestMemorySearchEncryptedReadsMarksOncePerScope(t *testing.T) {
	base := testpg.NewDatabase(t)
	ctx := context.Background()
	recorder := &markQueryRecorder{}
	config := base.Config()
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("open traced pool: %v", err)
	}
	t.Cleanup(pool.Close)

	ring := mustRing(t, "v2", 0x22, map[string]byte{"v1": 0x11})
	seed := seedHalfEncrypted(ctx, t, pool, ring, mustRing(t, "v1", 0x11, nil))
	searchRepo := postgres.NewMemorySearchRepo(pool, ring)
	scope := memoryports.SearchScope{ThreadIDs: seed.threadIDs, AgentID: seed.agentID}

	query := mustQuery(t, domain.MemorySearchInput{Text: "zebra", Scope: "messages", Limit: 50})
	var paged []int64
	for range planMessages {
		page, err := searchRepo.FindMatches(ctx, scope, query)
		if err != nil {
			t.Fatalf("FindMatches: %v", err)
		}
		for _, match := range page {
			paged = append(paged, match.ID)
		}
		if len(page) < query.Limit {
			break
		}
		cursor := page[len(page)-1].Cursor()
		query.Before = &cursor
	}
	if !slices.Equal(paged, seed.zebraMessages) {
		t.Fatalf("half-encrypted search returned %d messages, want %d in the same order", len(paged), len(seed.zebraMessages))
	}

	joinable, err := searchRepo.CountJoinable(ctx, scope, mustQuery(t, domain.MemorySearchInput{Text: "zebra", Limit: 10}))
	if err != nil {
		t.Fatalf("CountJoinable: %v", err)
	}
	counted := map[int64]int{}
	for _, thread := range joinable {
		counted[thread.ThreadID] = thread.Matches
	}
	if len(counted) != len(seed.zebraJoinable) {
		t.Fatalf("joinable threads = %v, want %v", counted, seed.zebraJoinable)
	}
	for threadID, want := range seed.zebraJoinable {
		if counted[threadID] != want {
			t.Fatalf("joinable thread %d = %d matches, want %d", threadID, counted[threadID], want)
		}
	}

	if _, err := searchRepo.FindMatches(ctx, scope, mustQuery(t, domain.MemorySearchInput{Text: "zebra", Limit: 10})); err != nil {
		t.Fatalf("FindMatches(all): %v", err)
	}
	records, err := postgres.NewMemoryDecisionsRepo(pool, ring).ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID: seed.userID, ViewerAgentID: seed.agentID, Limit: planDecisions,
		Terms: mustQuery(t, domain.MemorySearchInput{Text: "zebra"}).Terms,
	})
	if err != nil || len(records) != seed.zebraDecisions {
		t.Fatalf("decisions = %d records, err = %v, want %d", len(records), err, seed.zebraDecisions)
	}

	if len(recorder.queries) == 0 {
		t.Fatal("no encrypted search query was recorded")
	}
	for _, recorded := range recorder.queries {
		assertMarkIndexesReadOncePerScope(ctx, t, pool, recorded)
	}
}

func assertMarkIndexesReadOncePerScope(ctx context.Context, t *testing.T, pool *pgxpool.Pool, recorded recordedQuery) {
	t.Helper()
	var raw []byte
	if err := pool.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+recorded.sql, recorded.args...).Scan(&raw); err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plans []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plans); err != nil || len(plans) != 1 {
		t.Fatalf("decode plan: %v", err)
	}
	loops := map[string]float64{}
	plans[0].Plan.addIndexLoops(loops)
	for index, got := range loops {
		if got > planScopes*planKeys {
			t.Errorf("%s read %v times, want at most once per scope and key:\n%s", index, got, recorded.sql)
		}
	}
	var driving []string
	if strings.Contains(recorded.sql, "'message'::text AS kind") {
		driving = append(driving, "messages")
		if got := strings.Count(recorded.sql, "FROM messages hit"); got != planScopes*planKeys {
			t.Errorf("message lookups = %d, want %d", got, planScopes*planKeys)
		}
	}
	if strings.Contains(recorded.sql, "FROM decisions hit") {
		driving = append(driving, "decisions")
		if got := strings.Count(recorded.sql, "FROM decisions hit"); got != planViewerScopes*planKeys {
			t.Errorf("decision lookups = %d, want %d", got, planViewerScopes*planKeys)
		}
	}
	for _, table := range driving {
		index, want := "ix_"+table+"_search_marks", float64(strings.Count(recorded.sql, "FROM "+table+" hit"))
		if loops[index] != want {
			t.Errorf("%s read %v times, want %v:\n%s", index, loops[index], want, raw)
		}
	}
}
