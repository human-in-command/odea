package postgres

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

// MemorySearchRepo finds threads, messages and documents by their words.
type MemorySearchRepo struct {
	pool       *pgxpool.Pool
	secretKeys domain.SecretKeyRing
}

var _ memoryports.SearchStore = (*MemorySearchRepo)(nil)

// NewMemorySearchRepo creates a MemorySearchRepo bound to pool.
func NewMemorySearchRepo(pool *pgxpool.Pool, secretKeys domain.SecretKeyRing) *MemorySearchRepo {
	return &MemorySearchRepo{pool: pool, secretKeys: secretKeys}
}

// The branches below share their first arguments: $1 the threads, $2 the
// thread filter (0: none), $3 the session's agent, $4 the session (both 0 for a
// human), $5 whether to filter by project, $6 the sessions of that project.
const memorySearchFirstTermArg = 7

// memorySearchReads lists the threads searched with the caller's read point,
// chosen among its participations as FindParticipant does.
const memorySearchReads = `
	SELECT t.id AS thread_id, t.subject, t.content_key_id AS thread_key_id,
	       COALESCE(t.owner_user_id, 0) AS owner_user_id, COALESCE(t.team_id, 0) AS team_id,
	       t.last_activity_at, COALESCE(p.reads_from, 0) AS reads_from
	FROM threads t
	LEFT JOIN LATERAL (
		SELECT tp.reads_from
		FROM thread_participants tp
		WHERE $3::bigint > 0
		  AND tp.thread_id = t.id
		  AND tp.agent_id = $3
		  AND (tp.session_id IS NULL OR tp.session_id = $4)
		ORDER BY (tp.session_id IS NOT NULL) DESC, tp.id ASC
		LIMIT 1
	) p ON TRUE
	WHERE t.id = ANY($1::bigint[])
	  AND ($2::bigint = 0 OR t.id = $2)`

// memorySearchJoinable lists the threads open to all the session is not in. An
// archived thread takes no new participant.
const memorySearchJoinable = `
	SELECT t.id AS thread_id, t.subject, t.content_key_id AS thread_key_id,
	       COALESCE(t.owner_user_id, 0) AS owner_user_id, COALESCE(t.team_id, 0) AS team_id,
	       t.last_activity_at, 0::bigint AS reads_from
	FROM threads t
	WHERE t.id = ANY($1::bigint[])
	  AND ($2::bigint = 0 OR t.id = $2)
	  AND t.access = 'free'
	  AND t.state <> 'archived'
	  AND NOT EXISTS (
		SELECT 1 FROM thread_participants tp
		WHERE tp.thread_id = t.id AND tp.agent_id = $3
		  AND (tp.session_id IS NULL OR tp.session_id = $4)
	  )`

// memorySearchLinks says through which thread each document is reached. The
// results show a document once, under its origin thread when the caller reads
// it; the counts show it in every thread that carries it.
const (
	memorySearchOneLink = `
		SELECT DISTINCT ON (dt.deck_id) dt.deck_id, s.thread_id, s.subject, s.thread_key_id, s.last_activity_at
		FROM deck_threads dt JOIN searched s ON s.thread_id = dt.thread_id
		ORDER BY dt.deck_id, dt.is_origin DESC, dt.thread_id`
	memorySearchEveryLink = `
		SELECT dt.deck_id, s.thread_id, s.subject, s.thread_key_id, s.last_activity_at
		FROM deck_threads dt JOIN searched s ON s.thread_id = dt.thread_id`
)

func memorySearchThreadsSQL(match string) string {
	return `
	SELECT 'thread'::text AS kind, t.id, s.thread_id, s.subject, s.thread_key_id,
	       date_trunc('milliseconds', t.last_activity_at) AS at, t.created_by AS author,
	       ''::text AS title, 0::bigint AS deck_thread_id, NULL::text AS deck_key_id,
	       concat_ws(' — ', NULLIF(t.goal, ''), NULLIF(t.conclusion, ''), t.subject) AS body,
	       ''::text AS deck_state
	FROM searched s
	JOIN threads t ON t.id = s.thread_id
	WHERE t.content_key_id IS NULL
	  AND (t.search_vector || to_tsvector('agora_search', COALESCE(t.conclusion, ''))) @@ ` + match + `
	  AND (NOT $5::boolean OR t.created_session = ANY($6::bigint[]))`
}

func memorySearchMessagesSQL(match string) string {
	return `
	SELECT 'message'::text AS kind, m.id, s.thread_id, s.subject, s.thread_key_id,
	       date_trunc('milliseconds', m.created_at) AS at, m.author_agent AS author,
	       ''::text AS title, 0::bigint AS deck_thread_id, NULL::text AS deck_key_id,
	       concat_ws(' — ', NULLIF(m.summary, ''), m.content) AS body,
	       ''::text AS deck_state
	FROM searched s
	JOIN messages m ON m.thread_id = s.thread_id AND m.id >= s.reads_from
	WHERE m.content_key_id IS NULL
	  AND m.search_vector @@ ` + match + `
	  AND m.kind <> 'system'
	  AND m.deleted_at IS NULL
	  AND m.archived_at IS NULL
	  AND (NOT $5::boolean OR m.author_session = ANY($6::bigint[]))`
}

func memorySearchDocumentsSQL(match, links string) string {
	return `
	SELECT 'document'::text AS kind, dk.id, link.thread_id, link.subject, link.thread_key_id,
	       date_trunc('milliseconds', COALESCE(
	           (SELECT max(b.updated_at) FROM blocks b WHERE b.deck_id = dk.id AND b.archived_at IS NULL),
	           dk.created_at)) AS at,
	       dk.owner_agent AS author, dk.title, dk.thread_id AS deck_thread_id, dk.content_key_id AS deck_key_id,
	       COALESCE(hit.body, '') AS body, dk.state AS deck_state
	FROM (` + links + `) link
	JOIN decks dk ON dk.id = link.deck_id AND dk.archived_at IS NULL
	LEFT JOIN (
		SELECT DISTINCT ON (b.deck_id) b.deck_id, concat_ws(' — ', b.content, b.caption) AS body
		FROM blocks b
		WHERE b.archived_at IS NULL AND b.content_key_id IS NULL AND b.search_vector @@ ` + match + `
		ORDER BY b.deck_id, b.position, b.id
	) hit ON hit.deck_id = dk.id
	WHERE (hit.deck_id IS NOT NULL OR (dk.content_key_id IS NULL AND to_tsvector('agora_search', dk.title) @@ ` + match + `))
	  AND (NOT $5::boolean OR dk.created_session = ANY($6::bigint[]))`
}

// memorySearchBranches unites the kinds of objects scope asks for.
func memorySearchBranches(scope domain.MemorySearchScope, match, links string) string {
	var branches []string
	if scope == "" || scope == domain.MemorySearchScopeThreads {
		branches = append(branches, memorySearchThreadsSQL(match))
	}
	if scope == "" || scope == domain.MemorySearchScopeMessages {
		branches = append(branches, memorySearchMessagesSQL(match))
	}
	if scope == "" || scope == domain.MemorySearchScopeDocuments {
		branches = append(branches, memorySearchDocumentsSQL(match, links))
	}
	return strings.Join(branches, "\n\tUNION ALL")
}

// memorySearchArgs returns the condition words must match and the arguments
// the branches share, or false when the search can find nothing.
func memorySearchArgs(scope memoryports.SearchScope, query domain.MemorySearchQuery) (match string, args []any, ok bool) {
	match, terms := memoryTSQuerySQL(query.Terms, memorySearchFirstTermArg)
	if match == "" || len(scope.ThreadIDs) == 0 || (scope.ByProject && len(scope.ProjectSessionIDs) == 0) {
		return "", nil, false
	}
	sessions := scope.ProjectSessionIDs
	if sessions == nil {
		sessions = []int64{}
	}
	args = []any{scope.ThreadIDs, query.ThreadID, scope.AgentID, scope.SessionID, scope.ByProject, sessions}
	return match, append(args, terms...), true
}

// FindMatches implements memoryports.SearchStore. The cursor compares times to
// the millisecond, which is all it holds.
func (r *MemorySearchRepo) FindMatches(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error) {
	match, args, ok := memorySearchArgs(scope, query)
	branches := memorySearchBranches(query.Scope, match, memorySearchOneLink)
	if !ok || branches == "" {
		return nil, nil
	}
	var (
		beforeAt   *time.Time
		beforeKind string
		beforeID   int64
	)
	if query.Before != nil {
		beforeAt, beforeKind, beforeID = &query.Before.At, string(query.Before.Kind), query.Before.ID
	}
	n := len(args)
	args = append(args, beforeAt, beforeKind, beforeID, query.Limit)
	rows, err := queryWithCacheDescribe(ctx, QuerierFromContext(ctx, r.pool), fmt.Sprintf(`
		WITH searched AS (%s)
		SELECT f.kind, f.id, f.thread_id, f.subject, f.thread_key_id, f.at, COALESCE(f.author, 0), f.title, f.deck_thread_id, f.deck_key_id, f.body, f.deck_state
		FROM (%s) f
		WHERE $%d::timestamptz IS NULL
		   OR (f.at, f.kind COLLATE "C", f.id) < ($%d::timestamptz, $%d::text COLLATE "C", $%d::bigint)
		ORDER BY f.at DESC, f.kind COLLATE "C" DESC, f.id DESC
		LIMIT $%d`, memorySearchReads, branches, n+1, n+1, n+2, n+3, n+4), args...)
	if err != nil {
		return nil, fmt.Errorf("search memory: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.MemoryMatch, error) {
		var (
			m            domain.MemoryMatch
			threadKeyID  *string
			deckThreadID int64
			deckKeyID    *string
		)
		if err := row.Scan(&m.Kind, &m.ID, &m.ThreadID, &m.ThreadSubject, &threadKeyID, &m.At, &m.AuthorAgentID,
			&m.Title, &deckThreadID, &deckKeyID, &m.Text, &m.DeckState); err != nil {
			return m, err
		}
		subject, err := domain.ReadStoredContent(r.secretKeys, domain.ThreadContentScope("threads", "subject", m.ThreadID), threadKeyID, m.ThreadSubject)
		if err != nil {
			return m, err
		}
		m.ThreadSubject = subject
		if m.Kind == domain.MemoryResultKindDocument && deckKeyID != nil {
			title, err := domain.ReadStoredContent(r.secretKeys, domain.ThreadContentScope("decks", "title", deckThreadID), deckKeyID, m.Title)
			if err != nil {
				return m, err
			}
			m.Title = title
		}
		return m, nil
	})
	if err != nil {
		return nil, fmt.Errorf("search memory: %w", err)
	}
	encrypted, err := r.findEncryptedMatches(ctx, scope, query)
	if err != nil {
		return nil, err
	}
	return mergeMemoryMatches(found, encrypted, query.Limit), nil
}

// CountJoinable implements memoryports.SearchStore.
func (r *MemorySearchRepo) CountJoinable(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryJoinable, error) {
	match, args, ok := memorySearchArgs(scope, query)
	branches := memorySearchBranches(query.Scope, match, memorySearchEveryLink)
	if !ok || branches == "" {
		return nil, nil
	}
	plainArgs := args[memorySearchFirstTermArg-1:]
	rows, err := queryWithCacheDescribe(ctx, QuerierFromContext(ctx, r.pool), fmt.Sprintf(`
		WITH searched AS (%s)
		SELECT s.thread_id, s.subject, s.thread_key_id, s.last_activity_at, count(*)
		FROM (%s) f
		JOIN searched s ON s.thread_id = f.thread_id
		GROUP BY s.thread_id, s.subject, s.thread_key_id, s.last_activity_at
		ORDER BY s.last_activity_at DESC, s.thread_id DESC`, memorySearchJoinable, branches), args...)
	if err != nil {
		return nil, fmt.Errorf("count joinable matches: %w", err)
	}
	byThread := map[int64]*joinableThreadStat{}
	for rows.Next() {
		var (
			st          joinableThreadStat
			threadKeyID *string
		)
		if err := rows.Scan(&st.threadID, &st.subject, &threadKeyID, &st.lastActivityAt, &st.matches); err != nil {
			rows.Close()
			return nil, fmt.Errorf("count joinable matches: %w", err)
		}
		subject, err := domain.ReadStoredContent(r.secretKeys, domain.ThreadContentScope("threads", "subject", st.threadID), threadKeyID, st.subject)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("count joinable matches: %w", err)
		}
		st.subject = subject
		cp := st
		byThread[st.threadID] = &cp
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count joinable matches: %w", err)
	}
	encStats, err := r.countEncryptedJoinable(ctx, scope, query, match, plainArgs)
	if err != nil {
		return nil, err
	}
	for tid, st := range encStats {
		if existing, ok := byThread[tid]; ok {
			existing.matches += st.matches
		} else {
			byThread[tid] = st
		}
	}
	all := make([]*joinableThreadStat, 0, len(byThread))
	for _, st := range byThread {
		all = append(all, st)
	}
	slices.SortFunc(all, func(a, b *joinableThreadStat) int {
		return cmp.Or(
			b.lastActivityAt.Compare(a.lastActivityAt),
			cmp.Compare(b.threadID, a.threadID),
		)
	})
	if len(all) > query.Limit {
		all = all[:query.Limit]
	}
	counted := make([]domain.MemoryJoinable, 0, len(all))
	for _, st := range all {
		counted = append(counted, domain.MemoryJoinable{
			ThreadID: st.threadID,
			Subject:  st.subject,
			Matches:  st.matches,
		})
	}
	return counted, nil
}

// ThreadSubjects implements memoryports.SearchStore.
func (r *MemorySearchRepo) ThreadSubjects(ctx context.Context, threadIDs []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(threadIDs))
	var (
		id      int64
		subject string
		keyID   *string
	)
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `SELECT id, subject, content_key_id FROM threads WHERE id = ANY($1::bigint[])`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("thread subjects: %w", err)
	}
	if _, err := pgx.ForEachRow(rows, []any{&id, &subject, &keyID}, func() error {
		plain, err := domain.ReadStoredContent(r.secretKeys, domain.ThreadContentScope("threads", "subject", id), keyID, subject)
		if err != nil {
			return err
		}
		out[id] = plain
		return nil
	}); err != nil {
		return nil, fmt.Errorf("thread subjects: %w", err)
	}
	return out, nil
}

// ProjectSessionIDs implements memoryports.SearchStore. The project of a
// session is resolved here, among the user's projects: none is stored.
func (r *MemorySearchRepo) ProjectSessionIDs(ctx context.Context, userID int64, project string) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	index, err := loadOwnerProjects(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	var (
		id    int64
		in    domain.SessionProjectInput
		owner int64
		out   []int64
	)
	rows, err := q.Query(ctx, `
		SELECT s.id, `+sessionProjectColumnsSQL+`
		FROM sessions s
		`+sessionProjectJoinsSQL+`
		WHERE spm.owner_user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("sessions of user %d: %w", userID, err)
	}
	if _, err := pgx.ForEachRow(rows, []any{&id, &in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD, &in.AgentRepo, &in.MachineID, &owner}, func() error {
		if repo, ok := index.Resolve(in); ok && domain.MemoryProjectMatches(repo, project) {
			out = append(out, id)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("sessions of user %d: %w", userID, err)
	}
	return out, nil
}

func queryWithCacheDescribe(ctx context.Context, querier Querier, sql string, args ...any) (pgx.Rows, error) {
	queryArgs := append([]any{pgx.QueryExecModeCacheDescribe}, args...)
	return querier.Query(ctx, sql, queryArgs...)
}
