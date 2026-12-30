package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

type encryptedMatchCursor struct {
	at     *time.Time
	kind   string
	id     int64
	negPos int64
	negSub int64
}

type encryptedJoinableCursor struct {
	at       *time.Time
	kind     string
	id       int64
	threadID int64
	negPos   int64
	negSub   int64
}

func (r *MemorySearchRepo) prepareEncryptedSearch(
	ctx context.Context,
	scope memoryports.SearchScope,
	query domain.MemorySearchQuery,
) ([]searchMarkLookup, []any, bool, error) {
	if len(r.secretKeys.Keys) == 0 || len(query.Terms) == 0 || len(scope.ThreadIDs) == 0 {
		return nil, nil, false, nil
	}
	if scope.ByProject && len(scope.ProjectSessionIDs) == 0 {
		return nil, nil, false, nil
	}
	tenantScopes, err := r.loadSearchTenantScopes(ctx, scope, query)
	if err != nil {
		return nil, nil, false, err
	}
	lookups, err := buildSearchMarkLookups(r.secretKeys, tenantScopes, query.Terms)
	if err != nil || len(lookups) == 0 {
		return nil, nil, false, err
	}
	sessions := scope.ProjectSessionIDs
	if sessions == nil {
		sessions = []int64{}
	}
	baseArgs := []any{scope.ThreadIDs, query.ThreadID, scope.AgentID, scope.SessionID, scope.ByProject, sessions}
	return lookups, baseArgs, true, nil
}

func encryptedMatchesBatchSQL(branches string, n int) string {
	return fmt.Sprintf(`
		WITH searched AS (%s)
		SELECT f.kind, f.id, f.sub_id, f.sub_pos, f.thread_id, f.content_thread_id, f.subject, f.thread_key_id,
		       f.at, f.last_activity_at, f.author, f.title, f.deck_key_id, f.deck_state, f.row_key_id, f.field1, f.field2, f.field3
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
}

func (r *MemorySearchRepo) appendVerifiedMatches(
	ctx context.Context,
	batch []encryptedSearchCandidate,
	terms []domain.MemorySearchTerm,
	seenDecks map[int64]bool,
	verified []domain.MemoryMatch,
	limit int,
) ([]domain.MemoryMatch, bool, error) {
	for _, cand := range batch {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if cand.kind == domain.MemoryResultKindDocument && seenDecks[cand.id] {
			continue
		}
		m, ok, err := r.decryptAndVerifyCandidate(cand, terms)
		if err != nil {
			return nil, false, fmt.Errorf("verify encrypted memory %s %d: %w", cand.kind, cand.id, err)
		}
		if !ok {
			continue
		}
		if cand.kind == domain.MemoryResultKindDocument {
			seenDecks[cand.id] = true
		}
		verified = append(verified, m)
		if len(verified) >= limit {
			return verified, true, nil
		}
	}
	return verified, false, nil
}

func (r *MemorySearchRepo) findEncryptedMatches(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error) {
	lookups, baseArgs, ok, err := r.prepareEncryptedSearch(ctx, scope, query)
	if err != nil || !ok {
		return nil, err
	}
	branches := memorySearchEncryptedBranches(query.Scope, memorySearchOneLink, memorySearchFirstTermArg, len(lookups), "")
	if branches == "" {
		return nil, nil
	}
	baseArgs = append(baseArgs, searchMarkLookupArgs(lookups)...)
	batchSize := min(max(query.Limit*4, encryptedSearchBatchMin), encryptedSearchBatchMax)
	sql := encryptedMatchesBatchSQL(branches, len(baseArgs))

	var beforeAt *time.Time
	var beforeKind string
	var beforeID int64
	if query.Before != nil {
		beforeAt, beforeKind, beforeID = &query.Before.At, string(query.Before.Kind), query.Before.ID
	}

	var cur encryptedMatchCursor
	seenDecks := map[int64]bool{}
	var verified []domain.MemoryMatch
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		args := append(slices.Clone(baseArgs), beforeAt, beforeKind, beforeID, cur.at, cur.kind, cur.id, cur.negPos, cur.negSub, batchSize)
		batch, err := queryEncryptedCandidates(ctx, QuerierFromContext(ctx, r.pool), sql, args...)
		if err != nil {
			return nil, fmt.Errorf("search encrypted memory: %w", err)
		}
		var reachedLimit bool
		verified, reachedLimit, err = r.appendVerifiedMatches(ctx, batch, query.Terms, seenDecks, verified, query.Limit)
		if err != nil || reachedLimit || len(batch) < batchSize {
			return verified, err
		}
		last := batch[len(batch)-1]
		t := last.at
		cur = encryptedMatchCursor{at: &t, kind: string(last.kind), id: last.id, negPos: -int64(last.subPos), negSub: -last.subID}
	}
}

func plainDocumentExcludeSQL(scope domain.MemorySearchScope, plainMatch string) string {
	if plainMatch == "" || (scope != "" && scope != domain.MemorySearchScopeDocuments) {
		return ""
	}
	return `
		  AND NOT (dk.content_key_id IS NULL AND to_tsvector('agora_search', dk.title) @@ ` + plainMatch + `)
		  AND NOT EXISTS (
			  SELECT 1 FROM blocks pb
			  WHERE pb.deck_id = dk.id AND pb.archived_at IS NULL
			    AND pb.content_key_id IS NULL AND pb.search_vector @@ ` + plainMatch + `
		  )`
}

func encryptedJoinableBatchSQL(branches string, n int) string {
	return fmt.Sprintf(`
		WITH searched AS (%s)
		SELECT f.kind, f.id, f.sub_id, f.sub_pos, f.thread_id, f.content_thread_id, f.subject, f.thread_key_id,
		       f.at, f.last_activity_at, f.author, f.title, f.deck_key_id, f.deck_state, f.row_key_id, f.field1, f.field2, f.field3
		FROM (%s) f
		WHERE $%d::timestamptz IS NULL
		   OR (f.at, f.kind COLLATE "C", f.id, f.thread_id, -f.sub_pos::bigint, -f.sub_id) < ($%d::timestamptz, $%d::text COLLATE "C", $%d::bigint, $%d::bigint, $%d::bigint, $%d::bigint)
		ORDER BY f.at DESC, f.kind COLLATE "C" DESC, f.id DESC, f.thread_id DESC, f.sub_pos ASC, f.sub_id ASC
		LIMIT $%d`,
		memorySearchJoinable, branches,
		n+1, n+1, n+2, n+3, n+4, n+5, n+6, n+7,
	)
}

func (r *MemorySearchRepo) accumulateJoinableBatch(
	ctx context.Context,
	batch []encryptedSearchCandidate,
	terms []domain.MemorySearchTerm,
	seenThreadDecks map[[2]int64]bool,
	stats map[int64]*joinableThreadStat,
) error {
	for _, cand := range batch {
		if err := ctx.Err(); err != nil {
			return err
		}
		if cand.kind == domain.MemoryResultKindDocument && seenThreadDecks[[2]int64{cand.threadID, cand.id}] {
			continue
		}
		m, ok, err := r.decryptAndVerifyCandidate(cand, terms)
		if err != nil {
			return fmt.Errorf("verify encrypted joinable %s %d: %w", cand.kind, cand.id, err)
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
	return nil
}

func (r *MemorySearchRepo) countEncryptedJoinable(ctx context.Context, scope memoryports.SearchScope, query domain.MemorySearchQuery, plainMatch string, plainArgs []any) (map[int64]*joinableThreadStat, error) {
	lookups, baseArgs, ok, err := r.prepareEncryptedSearch(ctx, scope, query)
	if err != nil || !ok {
		return nil, err
	}
	plainExclude := plainDocumentExcludeSQL(query.Scope, plainMatch)
	if plainExclude != "" {
		baseArgs = append(baseArgs, plainArgs...)
	}
	firstLookupArg := len(baseArgs) + 1
	baseArgs = append(baseArgs, searchMarkLookupArgs(lookups)...)
	branches := memorySearchEncryptedBranches(query.Scope, memorySearchEveryLink, firstLookupArg, len(lookups), plainExclude)
	if branches == "" {
		return nil, nil
	}
	sql := encryptedJoinableBatchSQL(branches, len(baseArgs))

	var cur encryptedJoinableCursor
	seenThreadDecks := map[[2]int64]bool{}
	stats := map[int64]*joinableThreadStat{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		args := append(slices.Clone(baseArgs), cur.at, cur.kind, cur.id, cur.threadID, cur.negPos, cur.negSub, encryptedSearchBatchMax)
		batch, err := queryEncryptedCandidates(ctx, QuerierFromContext(ctx, r.pool), sql, args...)
		if err != nil {
			return nil, fmt.Errorf("count encrypted joinable matches: %w", err)
		}
		if err := r.accumulateJoinableBatch(ctx, batch, query.Terms, seenThreadDecks, stats); err != nil {
			return nil, err
		}
		if len(batch) < encryptedSearchBatchMax {
			return stats, nil
		}
		last := batch[len(batch)-1]
		t := last.at
		cur = encryptedJoinableCursor{at: &t, kind: string(last.kind), id: last.id, threadID: last.threadID, negPos: -int64(last.subPos), negSub: -last.subID}
	}
}

func queryEncryptedCandidates(ctx context.Context, q Querier, sql string, args ...any) ([]encryptedSearchCandidate, error) {
	rows, err := queryWithCacheDescribe(ctx, q, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (encryptedSearchCandidate, error) {
		var c encryptedSearchCandidate
		err := row.Scan(
			&c.kind, &c.id, &c.subID, &c.subPos, &c.threadID, &c.contentThreadID,
			&c.threadSubject, &c.threadKeyID, &c.at, &c.lastActivityAt, &c.author,
			&c.title, &c.deckKeyID, &c.deckState, &c.rowKeyID, &c.field1, &c.field2, &c.field3,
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
