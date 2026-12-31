package postgres

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

const encryptedSearchBatchMin = 64
const encryptedSearchBatchMax = 200
const titleCandidateSubID = 0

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
	deckKeyID       *string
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

func searchMarkHitsSQL(table, threadCol, filter string, firstArg, count int) string {
	parts := make([]string, 0, count)
	for i := range count {
		base := firstArg + i*4
		parts = append(parts, fmt.Sprintf(`
		SELECT hit.id, hit.%s AS thread_id, $%d::bigint AS owner_user_id, $%d::bigint AS team_id
		FROM %s hit
		WHERE hit.search_marks IS NOT NULL AND hit.search_marks @> $%d::bigint[]
		  AND hit.content_key_id = $%d::text%s`, threadCol, base+1, base+2, table, base+3, base, filter))
	}
	return "(WITH hits AS MATERIALIZED (" + strings.Join(parts, " UNION ALL ") + ") SELECT * FROM hits) h"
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
	rows, err := queryWithCacheDescribe(ctx, QuerierFromContext(ctx, r.pool), sql, scope.ThreadIDs, query.ThreadID)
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
	hits := searchMarkHitsSQL("threads", "id", `
		  AND ($2::bigint = 0 OR hit.id = $2)`, firstArg, lookupCount)
	return `
	SELECT 'thread'::text AS kind, t.id, 0::bigint AS sub_id, 0::int AS sub_pos,
	       s.thread_id, t.id AS content_thread_id, s.subject, s.thread_key_id,
	       date_trunc('milliseconds', t.last_activity_at) AS at, s.last_activity_at,
	       COALESCE(t.created_by, 0) AS author, ''::text AS title, NULL::text AS deck_key_id, ''::text AS deck_state,
	       t.content_key_id AS row_key_id, t.subject AS field1, t.goal AS field2, t.conclusion AS field3
	FROM ` + hits + `
	JOIN searched s ON s.thread_id = h.thread_id AND s.owner_user_id = h.owner_user_id AND s.team_id = h.team_id
	JOIN threads t ON t.id = h.id
	WHERE (NOT $5::boolean OR t.created_session = ANY($6::bigint[]))`
}

func memorySearchEncryptedMessagesSQL(firstArg, lookupCount int) string {
	hits := searchMarkHitsSQL("messages", "thread_id", `
		  AND ($2::bigint = 0 OR hit.thread_id = $2)
		  AND hit.kind <> 'system'
		  AND hit.deleted_at IS NULL
		  AND hit.archived_at IS NULL
		  AND (NOT $5::boolean OR hit.author_session = ANY($6::bigint[]))`, firstArg, lookupCount)
	return `
	SELECT 'message'::text AS kind, m.id, 0::bigint AS sub_id, 0::int AS sub_pos,
	       s.thread_id, m.thread_id AS content_thread_id, s.subject, s.thread_key_id,
	       date_trunc('milliseconds', m.created_at) AS at, s.last_activity_at,
	       COALESCE(m.author_agent, 0) AS author, ''::text AS title, NULL::text AS deck_key_id, ''::text AS deck_state,
	       m.content_key_id AS row_key_id, m.content AS field1, m.summary AS field2, NULL::text AS field3
	FROM ` + hits + `
	JOIN searched s ON s.thread_id = h.thread_id AND s.owner_user_id = h.owner_user_id AND s.team_id = h.team_id
	JOIN messages m ON m.id = h.id
	WHERE m.id >= s.reads_from`
}

func encryptedDocumentSQL(subColumns, textColumns, from, links, plainExclude string) string {
	return `
	SELECT 'document'::text AS kind, dk.id, ` + subColumns + `,
	       link.thread_id, ot.id AS content_thread_id, link.subject, link.thread_key_id,
	       date_trunc('milliseconds', COALESCE(
	           (SELECT max(ab.updated_at) FROM blocks ab WHERE ab.deck_id = dk.id AND ab.archived_at IS NULL),
	           dk.created_at)) AS at,
	       link.last_activity_at,
	       COALESCE(dk.owner_agent, 0) AS author, dk.title, dk.content_key_id AS deck_key_id, dk.state AS deck_state,
	       ` + textColumns + `, NULL::text AS field3
	FROM ` + from + `
	JOIN (` + links + `) link ON link.deck_id = dk.id
	WHERE (NOT $5::boolean OR dk.created_session = ANY($6::bigint[]))` + plainExclude
}

func encryptedHitThreadSQL(table, filter string, firstArg, lookupCount int) string {
	return searchMarkHitsSQL(table, "thread_id", filter, firstArg, lookupCount) + `
	JOIN threads ot ON ot.id = h.thread_id
	  AND COALESCE(ot.owner_user_id, 0) = h.owner_user_id AND COALESCE(ot.team_id, 0) = h.team_id`
}

func memorySearchEncryptedDocumentsSQL(links string, firstArg, lookupCount int, plainExclude string) string {
	from := encryptedHitThreadSQL("blocks", `
		  AND hit.archived_at IS NULL`, firstArg, lookupCount) + `
	JOIN blocks b ON b.id = h.id
	JOIN decks dk ON dk.id = b.deck_id AND dk.archived_at IS NULL`
	return encryptedDocumentSQL("b.id AS sub_id, b.position AS sub_pos",
		"b.content_key_id AS row_key_id, b.content AS field1, b.caption AS field2", from, links, plainExclude)
}

func memorySearchEncryptedTitlesSQL(links string, firstArg, lookupCount int, plainExclude string) string {
	from := encryptedHitThreadSQL("decks", `
		  AND hit.archived_at IS NULL`, firstArg, lookupCount) + `
	JOIN decks dk ON dk.id = h.id`
	return encryptedDocumentSQL(fmt.Sprintf("%d::bigint AS sub_id, %d::int AS sub_pos", titleCandidateSubID, math.MaxInt32),
		"dk.content_key_id AS row_key_id, dk.title AS field1, NULL::text AS field2", from, links, plainExclude)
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
		branches = append(branches,
			memorySearchEncryptedDocumentsSQL(links, firstArg, lookupCount, plainExclude),
			memorySearchEncryptedTitlesSQL(links, firstArg, lookupCount, plainExclude))
	}
	return strings.Join(branches, "\n\tUNION ALL")
}

func (r *MemorySearchRepo) decryptDocumentCandidate(c encryptedSearchCandidate) (body, searchText string, err error) {
	table, column := "blocks", "content"
	if c.subID == titleCandidateSubID {
		table, column = "decks", "title"
	}
	rowKey := c.rowKeyID
	content, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope(table, column, c.contentThreadID), &rowKey, c.field1)
	if err != nil {
		return "", "", err
	}
	if c.subID == titleCandidateSubID {
		return "", content, nil
	}
	caption, err := decryptOptionalContent(r.secretKeys, domain.ThreadContentScope("blocks", "caption", c.contentThreadID), &rowKey, c.field2)
	if err != nil {
		return "", "", err
	}
	return joinSearchBody(content, caption), strings.Join([]string{content, caption}, " "), nil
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
		var err error
		if body, searchText, err = r.decryptDocumentCandidate(c); err != nil {
			return domain.MemoryMatch{}, false, err
		}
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
	title := c.title
	if c.kind == domain.MemoryResultKindDocument && c.deckKeyID != nil {
		title, err = domain.ReadStoredContent(r.secretKeys, domain.ThreadContentScope("decks", "title", c.contentThreadID), c.deckKeyID, c.title)
		if err != nil {
			return domain.MemoryMatch{}, false, err
		}
	}
	return domain.MemoryMatch{
		Kind:          c.kind,
		ID:            c.id,
		ThreadID:      c.threadID,
		ThreadSubject: threadSubject,
		At:            c.at,
		AuthorAgentID: c.author,
		Title:         title,
		Text:          body,
		DeckState:     c.deckState,
	}, true, nil
}
