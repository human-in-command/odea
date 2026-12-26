package postgres

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

const encryptedSearchBatchMin = 64
const encryptedSearchBatchMax = 200

type searchTenantScope struct {
	ownerUserID int64
	teamID      int64
}

type searchMarkLookup struct {
	ownerUserID int64
	teamID      int64
	keyID       string
	marks       []int64
}

type encryptedSearchCandidate struct {
	kind            domain.MemoryResultKind
	id              int64
	subID           int64
	subPos          int
	threadID        int64
	contentThreadID int64
	threadSubject   string
	threadKeyID     *string
	at              time.Time
	lastActivityAt  time.Time
	author          int64
	title           string
	deckState       domain.DeckState
	rowKeyID        string
	field1          *string
	field2          *string
	field3          *string
}

type joinableThreadStat struct {
	threadID       int64
	subject        string
	lastActivityAt time.Time
	matches        int
}

func (s searchTenantScope) toDomain() (domain.SearchMarkScope, bool) {
	if s.ownerUserID > 0 {
		return domain.OwnerSearchMarkScope(s.ownerUserID), true
	}
	if s.teamID > 0 {
		return domain.TeamSearchMarkScope(s.teamID), true
	}
	return domain.SearchMarkScope{}, false
}

func buildSearchMarkLookups(ring domain.SecretKeyRing, scopes []searchTenantScope, terms []domain.MemorySearchTerm) ([]searchMarkLookup, error) {
	if len(ring.Keys) == 0 || len(scopes) == 0 || len(terms) == 0 {
		return nil, nil
	}
	keyIDs := make([]string, 0, len(ring.Keys))
	for id := range ring.Keys {
		keyIDs = append(keyIDs, id)
	}
	slices.Sort(keyIDs)

	lookups := make([]searchMarkLookup, 0, len(scopes)*len(keyIDs))
	for _, sc := range scopes {
		domScope, ok := sc.toDomain()
		if !ok {
			continue
		}
		for _, keyID := range keyIDs {
			marks, err := domain.QuerySearchMarks(ring, keyID, domScope, terms)
			if err != nil {
				return nil, fmt.Errorf("compute search marks for key %q: %w", keyID, err)
			}
			if len(marks) == 0 {
				continue
			}
			lookups = append(lookups, searchMarkLookup{
				ownerUserID: sc.ownerUserID,
				teamID:      sc.teamID,
				keyID:       keyID,
				marks:       marks,
			})
		}
	}
	return lookups, nil
}

func searchMarkLookupArgs(lookups []searchMarkLookup) []any {
	args := make([]any, 0, len(lookups)*4)
	for _, l := range lookups {
		args = append(args, l.keyID, l.ownerUserID, l.teamID, l.marks)
	}
	return args
}

func searchMarkPredicateSQL(keyCol, marksCol, ownerCol, teamCol string, firstArg, count int) string {
	parts := make([]string, 0, count)
	for i := range count {
		base := firstArg + i*4
		parts = append(parts, fmt.Sprintf(
			"(%s = $%d::text AND COALESCE(%s, 0) = $%d::bigint AND COALESCE(%s, 0) = $%d::bigint AND %s @> $%d::bigint[])",
			keyCol, base, ownerCol, base+1, teamCol, base+2, marksCol, base+3,
		))
	}
	return fmt.Sprintf("(%s IS NOT NULL AND %s IS NOT NULL AND (%s))", keyCol, marksCol, strings.Join(parts, " OR "))
}

func decryptOptionalContent(ring domain.SecretKeyRing, scope domain.ContentScope, keyID, stored *string) (string, error) {
	if stored == nil {
		return "", nil
	}
	return domain.ReadStoredContent(ring, scope, keyID, *stored)
}

func joinSearchBody(parts ...string) string {
	nonEmpty := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, " — ")
}

func (r *MemorySearchRepo) loadSearchTenantScopes(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery) ([]searchTenantScope, error) {
	sql := `
		SELECT DISTINCT COALESCE(t.owner_user_id, 0), COALESCE(t.team_id, 0)
		FROM threads t
		WHERE t.id = ANY($1::bigint[])
		  AND ($2::bigint = 0 OR t.id = $2)`
	if query.Scope == "" || query.Scope == domain.MemorySearchScopeDocuments {
		sql += `
		UNION
		SELECT DISTINCT COALESCE(ot.owner_user_id, 0), COALESCE(ot.team_id, 0)
		FROM deck_threads dt
		JOIN decks dk ON dk.id = dt.deck_id AND dk.archived_at IS NULL
		JOIN threads ot ON ot.id = dk.thread_id
		WHERE dt.thread_id = ANY($1::bigint[])
		  AND ($2::bigint = 0 OR dt.thread_id = $2)`
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, sql, scope.ThreadIDs, query.ThreadID)
	if err != nil {
		return nil, fmt.Errorf("load search tenant scopes: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (searchTenantScope, error) {
		var s searchTenantScope
		err := row.Scan(&s.ownerUserID, &s.teamID)
		return s, err
	})
}

func memorySearchEncryptedThreadsSQL(firstArg, lookupCount int) string {
	pred := searchMarkPredicateSQL("t.content_key_id", "t.search_marks", "t.owner_user_id", "t.team_id", firstArg, lookupCount)
	return `
	SELECT 'thread'::text AS kind, t.id, 0::bigint AS sub_id, 0::int AS sub_pos,
	       s.thread_id, t.id AS content_thread_id, s.subject, s.thread_key_id,
	       date_trunc('milliseconds', t.last_activity_at) AS at, s.last_activity_at,
	       COALESCE(t.created_by, 0) AS author, ''::text AS title, ''::text AS deck_state,
	       t.content_key_id AS row_key_id, t.subject AS field1, t.goal AS field2, t.conclusion AS field3
	FROM searched s
	JOIN threads t ON t.id = s.thread_id
	WHERE ` + pred + `
	  AND (NOT $5::boolean OR t.created_session = ANY($6::bigint[]))`
}

func memorySearchEncryptedMessagesSQL(firstArg, lookupCount int) string {
	pred := searchMarkPredicateSQL("m.content_key_id", "m.search_marks", "s.owner_user_id", "s.team_id", firstArg, lookupCount)
	return `
	SELECT 'message'::text AS kind, m.id, 0::bigint AS sub_id, 0::int AS sub_pos,
	       s.thread_id, m.thread_id AS content_thread_id, s.subject, s.thread_key_id,
	       date_trunc('milliseconds', m.created_at) AS at, s.last_activity_at,
	       COALESCE(m.author_agent, 0) AS author, ''::text AS title, ''::text AS deck_state,
	       m.content_key_id AS row_key_id, m.content AS field1, m.summary AS field2, NULL::text AS field3
	FROM searched s
	JOIN messages m ON m.thread_id = s.thread_id AND m.id >= s.reads_from
	WHERE ` + pred + `
	  AND m.kind <> 'system'
	  AND m.deleted_at IS NULL
	  AND m.archived_at IS NULL
	  AND (NOT $5::boolean OR m.author_session = ANY($6::bigint[]))`
}

func memorySearchEncryptedDocumentsSQL(links string, firstArg, lookupCount int, plainExclude string) string {
	pred := searchMarkPredicateSQL("b.content_key_id", "b.search_marks", "ot.owner_user_id", "ot.team_id", firstArg, lookupCount)
	return `
	SELECT 'document'::text AS kind, dk.id, b.id AS sub_id, b.position AS sub_pos,
	       link.thread_id, b.thread_id AS content_thread_id, link.subject, link.thread_key_id,
	       date_trunc('milliseconds', COALESCE(
	           (SELECT max(ab.updated_at) FROM blocks ab WHERE ab.deck_id = dk.id AND ab.archived_at IS NULL),
	           dk.created_at)) AS at,
	       link.last_activity_at,
	       COALESCE(dk.owner_agent, 0) AS author, dk.title, dk.state AS deck_state,
	       b.content_key_id AS row_key_id, b.content AS field1, b.caption AS field2, NULL::text AS field3
	FROM (` + links + `) link
	JOIN decks dk ON dk.id = link.deck_id AND dk.archived_at IS NULL
	JOIN blocks b ON b.deck_id = dk.id AND b.archived_at IS NULL
	JOIN threads ot ON ot.id = b.thread_id
	WHERE ` + pred + plainExclude + `
	  AND (NOT $5::boolean OR dk.created_session = ANY($6::bigint[]))`
}

func memorySearchEncryptedBranches(scope domain.MemorySearchScope, links string, firstArg, lookupCount int, plainExclude string) string {
	var branches []string
	if scope == "" || scope == domain.MemorySearchScopeThreads {
		branches = append(branches, memorySearchEncryptedThreadsSQL(firstArg, lookupCount))
	}
	if scope == "" || scope == domain.MemorySearchScopeMessages {
		branches = append(branches, memorySearchEncryptedMessagesSQL(firstArg, lookupCount))
	}
	if scope == "" || scope == domain.MemorySearchScopeDocuments {
		branches = append(branches, memorySearchEncryptedDocumentsSQL(links, firstArg, lookupCount, plainExclude))
	}
	return strings.Join(branches, "\n\tUNION ALL")
}

func (r *MemorySearchRepo) decryptAndVerifyCandidate(c encryptedSearchCandidate, terms []domain.MemorySearchTerm) (domain.MemoryMatch, bool, error) {
	rowKey := c.rowKeyID
	var body, searchText string
	switch c.kind {
	case domain.MemoryResultKindThread:
		subject, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("threads", "subject", c.contentThreadID), &rowKey, c.field1)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		goal, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("threads", "goal", c.contentThreadID), &rowKey, c.field2)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		conclusion, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("threads", "conclusion", c.contentThreadID), &rowKey, c.field3)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		body = joinSearchBody(goal, conclusion, subject)
		searchText = strings.Join([]string{subject, goal, conclusion}, " ")
	case domain.MemoryResultKindMessage:
		content, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("messages", "content", c.contentThreadID), &rowKey, c.field1)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		summary, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("messages", "summary", c.contentThreadID), &rowKey, c.field2)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		body = joinSearchBody(summary, content)
		searchText = strings.Join([]string{content, summary}, " ")
	case domain.MemoryResultKindDocument:
		content, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("blocks", "content", c.contentThreadID), &rowKey, c.field1)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		caption, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("blocks", "caption", c.contentThreadID), &rowKey, c.field2)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
		body = joinSearchBody(content, caption)
		searchText = strings.Join([]string{content, caption}, " ")
	default:
		return domain.MemoryMatch{}, false, nil
	}

	if !domain.MatchMemorySearchTerms(searchText, terms) {
		return domain.MemoryMatch{}, false, nil
	}
	threadSubject, err := domain.ReadStoredContent(r.secretKeys, domain.ThreadContentScope("threads", "subject", c.threadID), c.threadKeyID, c.threadSubject)
	if err != nil {
		return domain.MemoryMatch{}, false, err
	}
	return domain.MemoryMatch{
		Kind:          c.kind,
		ID:            c.id,
		ThreadID:      c.threadID,
		ThreadSubject: threadSubject,
		At:            c.at,
		AuthorAgentID: c.author,
		Title:         c.title,
		Text:          body,
		DeckState:     c.deckState,
	}, true, nil
}

func (r *MemorySearchRepo) findEncryptedMatches(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error) {
	if len(r.secretKeys.Keys) == 0 || len(query.Terms) == 0 || len(scope.ThreadIDs) == 0 || (scope.ByProject && len(scope.ProjectSessionIDs) == 0) {
		return nil, nil
	}
	tenantScopes, err := r.loadSearchTenantScopes(ctx, scope, query)
	if err != nil {
		return nil, err
	}
	lookups, err := buildSearchMarkLookups(r.secretKeys, tenantScopes, query.Terms)
	if err != nil || len(lookups) == 0 {
		return nil, err
	}
	branches := memorySearchEncryptedBranches(query.Scope, memorySearchOneLink, memorySearchFirstTermArg, len(lookups), "")
	if branches == "" {
		return nil, nil
	}
	sessions := scope.ProjectSessionIDs
	if sessions == nil {
		sessions = []int64{}
	}
	baseArgs := append([]any{scope.ThreadIDs, query.ThreadID, scope.AgentID, scope.SessionID, scope.ByProject, sessions}, searchMarkLookupArgs(lookups)...)
	n := len(baseArgs)
	batchSize := min(max(query.Limit*4, encryptedSearchBatchMin), encryptedSearchBatchMax)

	sql := fmt.Sprintf(`
		WITH searched AS (%s)
		SELECT f.kind, f.id, f.sub_id, f.sub_pos, f.thread_id, f.content_thread_id, f.subject, f.thread_key_id,
		       f.at, f.last_activity_at, f.author, f.title, f.deck_state, f.row_key_id, f.field1, f.field2, f.field3
		FROM (%s) f
		WHERE ($%d::timestamptz IS NULL OR (f.at, f.kind COLLATE "C", f.id) < ($%d::timestamptz, $%d::text COLLATE "C", $%d::bigint))
		  AND ($%d::timestamptz IS NULL OR (f.at, f.kind COLLATE "C", f.id, -f.sub_pos::bigint, -f.sub_id) < ($%d::timestamptz, $%d::text COLLATE "C", $%d::bigint, $%d::bigint, $%d::bigint))
		ORDER BY f.at DESC, f.kind COLLATE "C" DESC, f.id DESC, f.sub_pos ASC, f.sub_id ASC
		LIMIT $%d`,
		memorySearchReads, branches,
		n+1, n+1, n+2, n+3,
		n+4, n+4, n+5, n+6, n+7, n+8,
		n+9,
	)

	var beforeAt *time.Time
	var beforeKind string
	var beforeID int64
	if query.Before != nil {
		beforeAt, beforeKind, beforeID = &query.Before.At, string(query.Before.Kind), query.Before.ID
	}
	var afterAt *time.Time
	var afterKind string
	var afterID, afterNegPos, afterNegSub int64

	seenDecks := map[int64]bool{}
	var verified []domain.MemoryMatch
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		args := append(slices.Clone(baseArgs), beforeAt, beforeKind, beforeID, afterAt, afterKind, afterID, afterNegPos, afterNegSub, batchSize)
		batch, err := queryEncryptedCandidates(ctx, QuerierFromContext(ctx, r.pool), sql, args...)
		if err != nil {
			return nil, fmt.Errorf("search encrypted memory: %w", err)
		}
		for _, cand := range batch {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if cand.kind == domain.MemoryResultKindDocument && seenDecks[cand.id] {
				continue
			}
			m, ok, err := r.decryptAndVerifyCandidate(cand, query.Terms)
			if err != nil {
				return nil, fmt.Errorf("verify encrypted memory %s %d: %w", cand.kind, cand.id, err)
			}
			if !ok {
				continue
			}
			if cand.kind == domain.MemoryResultKindDocument {
				seenDecks[cand.id] = true
			}
			verified = append(verified, m)
			if len(verified) >= query.Limit {
				return verified, nil
			}
		}
		if len(batch) < batchSize {
			return verified, nil
		}
		last := batch[len(batch)-1]
		t := last.at
		afterAt, afterKind, afterID = &t, string(last.kind), last.id
		afterNegPos, afterNegSub = -int64(last.subPos), -last.subID
	}
}

func (r *MemorySearchRepo) countEncryptedJoinable(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery, plainMatch string, plainArgs []any) (map[int64]*joinableThreadStat, error) {
	if len(r.secretKeys.Keys) == 0 || len(query.Terms) == 0 || len(scope.ThreadIDs) == 0 || (scope.ByProject && len(scope.ProjectSessionIDs) == 0) {
		return nil, nil
	}
	tenantScopes, err := r.loadSearchTenantScopes(ctx, scope, query)
	if err != nil {
		return nil, err
	}
	lookups, err := buildSearchMarkLookups(r.secretKeys, tenantScopes, query.Terms)
	if err != nil || len(lookups) == 0 {
		return nil, err
	}
	sessions := scope.ProjectSessionIDs
	if sessions == nil {
		sessions = []int64{}
	}
	baseArgs := []any{scope.ThreadIDs, query.ThreadID, scope.AgentID, scope.SessionID, scope.ByProject, sessions}
	plainExclude := ""
	if plainMatch != "" && (query.Scope == "" || query.Scope == domain.MemorySearchScopeDocuments) {
		baseArgs = append(baseArgs, plainArgs...)
		plainExclude = `
		  AND NOT (to_tsvector('agora_search', dk.title) @@ ` + plainMatch + `)
		  AND NOT EXISTS (
			  SELECT 1 FROM blocks pb
			  WHERE pb.deck_id = dk.id AND pb.archived_at IS NULL
			    AND pb.content_key_id IS NULL AND pb.search_vector @@ ` + plainMatch + `
		  )`
	}
	firstLookupArg := len(baseArgs) + 1
	baseArgs = append(baseArgs, searchMarkLookupArgs(lookups)...)
	branches := memorySearchEncryptedBranches(query.Scope, memorySearchEveryLink, firstLookupArg, len(lookups), plainExclude)
	if branches == "" {
		return nil, nil
	}
	n := len(baseArgs)
	sql := fmt.Sprintf(`
		WITH searched AS (%s)
		SELECT f.kind, f.id, f.sub_id, f.sub_pos, f.thread_id, f.content_thread_id, f.subject, f.thread_key_id,
		       f.at, f.last_activity_at, f.author, f.title, f.deck_state, f.row_key_id, f.field1, f.field2, f.field3
		FROM (%s) f
		WHERE $%d::timestamptz IS NULL
		   OR (f.at, f.kind COLLATE "C", f.id, f.thread_id, -f.sub_pos::bigint, -f.sub_id) < ($%d::timestamptz, $%d::text COLLATE "C", $%d::bigint, $%d::bigint, $%d::bigint, $%d::bigint)
		ORDER BY f.at DESC, f.kind COLLATE "C" DESC, f.id DESC, f.thread_id DESC, f.sub_pos ASC, f.sub_id ASC
		LIMIT $%d`,
		memorySearchJoinable, branches,
		n+1, n+1, n+2, n+3, n+4, n+5, n+6, n+7,
	)

	var afterAt *time.Time
	var afterKind string
	var afterID, afterThreadID, afterNegPos, afterNegSub int64
	seenThreadDecks := map[[2]int64]bool{}
	stats := map[int64]*joinableThreadStat{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		args := append(slices.Clone(baseArgs), afterAt, afterKind, afterID, afterThreadID, afterNegPos, afterNegSub, encryptedSearchBatchMax)
		batch, err := queryEncryptedCandidates(ctx, QuerierFromContext(ctx, r.pool), sql, args...)
		if err != nil {
			return nil, fmt.Errorf("count encrypted joinable matches: %w", err)
		}
		for _, cand := range batch {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if cand.kind == domain.MemoryResultKindDocument && seenThreadDecks[[2]int64{cand.threadID, cand.id}] {
				continue
			}
			m, ok, err := r.decryptAndVerifyCandidate(cand, query.Terms)
			if err != nil {
				return nil, fmt.Errorf("verify encrypted joinable %s %d: %w", cand.kind, cand.id, err)
			}
			if !ok {
				continue
			}
			if cand.kind == domain.MemoryResultKindDocument {
				seenThreadDecks[[2]int64{cand.threadID, cand.id}] = true
			}
			st, exists := stats[cand.threadID]
			if !exists {
				st = &joinableThreadStat{
					threadID:       cand.threadID,
					subject:        m.ThreadSubject,
					lastActivityAt: cand.lastActivityAt,
				}
				stats[cand.threadID] = st
			}
			st.matches++
		}
		if len(batch) < encryptedSearchBatchMax {
			return stats, nil
		}
		last := batch[len(batch)-1]
		t := last.at
		afterAt, afterKind, afterID, afterThreadID = &t, string(last.kind), last.id, last.threadID
		afterNegPos, afterNegSub = -int64(last.subPos), -last.subID
	}
}

func queryEncryptedCandidates(ctx context.Context, q Querier, sql string, args ...any) ([]encryptedSearchCandidate, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (encryptedSearchCandidate, error) {
		var c encryptedSearchCandidate
		err := row.Scan(
			&c.kind, &c.id, &c.subID, &c.subPos, &c.threadID, &c.contentThreadID,
			&c.threadSubject, &c.threadKeyID, &c.at, &c.lastActivityAt, &c.author,
			&c.title, &c.deckState, &c.rowKeyID, &c.field1, &c.field2, &c.field3,
		)
		return c, err
	})
}

func mergeMemoryMatches(plain, encrypted []domain.MemoryMatch, limit int) []domain.MemoryMatch {
	if len(encrypted) == 0 {
		return plain
	}
	if len(plain) == 0 {
		domain.SortMemoryMatches(encrypted)
		if len(encrypted) > limit {
			return encrypted[:limit]
		}
		return encrypted
	}
	byKey := make(map[string]int, len(plain)+len(encrypted))
	merged := make([]domain.MemoryMatch, 0, len(plain)+len(encrypted))
	for _, m := range plain {
		key := fmt.Sprintf("%s:%d", m.Kind, m.ID)
		byKey[key] = len(merged)
		merged = append(merged, m)
	}
	for _, m := range encrypted {
		key := fmt.Sprintf("%s:%d", m.Kind, m.ID)
		if idx, dup := byKey[key]; dup {
			if merged[idx].Text == "" && m.Text != "" {
				merged[idx].Text = m.Text
			}
			continue
		}
		byKey[key] = len(merged)
		merged = append(merged, m)
	}
	domain.SortMemoryMatches(merged)
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}
