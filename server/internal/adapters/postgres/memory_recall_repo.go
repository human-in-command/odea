package postgres

// The reads of a thread recall. Only SELECT statements: a recall never moves a
// read receipt.

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

var _ memoryports.RecallSource = (*MemoryRecallRepo)(nil)

// memoryRecallIDLimit bounds the ids of a recall header, far above what its
// budget can show.
const memoryRecallIDLimit = 200

// MemoryRecallRepo reads what a thread recall shows besides the decisions.
type MemoryRecallRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
}

// NewMemoryRecallRepo creates a MemoryRecallRepo on pool.
func NewMemoryRecallRepo(pool *pgxpool.Pool) *MemoryRecallRepo {
	return &MemoryRecallRepo{pool: pool}
}

func (r *MemoryRecallRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *MemoryRecallRepo {
	if r == nil {
		return nil
	}
	r.crypto.configure(mode, ring)
	return r
}

// OpenCards returns the cards of the thread still waiting for a human.
func (r *MemoryRecallRepo) OpenCards(ctx context.Context, threadID, readsFrom int64) ([]int64, error) {
	return r.messageIDs(ctx, "list open cards", `
		SELECT DISTINCT m.id
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents ta ON ta.id = rs.agent_id AND ta.agent_type = 'human'
		WHERE m.thread_id = $1 AND m.id >= $2 AND m.kind = 'request'
		  AND m.deleted_at IS NULL AND m.archived_at IS NULL
		  AND m.withdrawn_at IS NULL AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id DESC
		LIMIT $3
	`, threadID, readsFrom, memoryRecallIDLimit)
}

// WaitingRequests returns the requests waiting for the calling session, or for
// the signed-in human.
func (r *MemoryRecallRepo) WaitingRequests(ctx context.Context, actor domain.Actor, threadID, readsFrom int64) ([]int64, error) {
	target := `rs.agent_id = $3 AND (rs.session_id IS NULL OR rs.session_id = $4)`
	args := []any{threadID, readsFrom, actor.AgentID, actor.SessionID}
	if actor.Kind == domain.ActorOperator {
		target = `rs.agent_id IN (SELECT id FROM agents WHERE user_id = $3 AND agent_type = 'human')`
		args = []any{threadID, readsFrom, actor.UserID}
	}
	return r.messageIDs(ctx, "list waiting requests", `
		SELECT DISTINCT m.id
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		WHERE m.thread_id = $1 AND m.id >= $2 AND m.kind = 'request'
		  AND m.deleted_at IS NULL AND m.archived_at IS NULL AND m.withdrawn_at IS NULL
		  AND `+target+`
		  AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id DESC
		LIMIT `+fmt.Sprint(memoryRecallIDLimit), args...)
}

func (r *MemoryRecallRepo) messageIDs(ctx context.Context, what, query string, args ...any) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return ids, nil
}

// PinnedDocuments returns the pinned documents of the thread with their size. A
// human does not see a document they were never handed.
func (r *MemoryRecallRepo) PinnedDocuments(ctx context.Context, actor domain.Actor, threadID int64) ([]domain.MemoryPinnedDocument, error) {
	handed := ""
	if actor.Kind == domain.ActorOperator {
		handed = " AND " + handedDeckSQL
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT d.id, d.thread_id, COALESCE(doc.id, d.id), d.title, d.content_key_id, GREATEST(d.round, 1),
		       doc.thread_id, doc.content, doc.content_key_id
		FROM deck_threads dt
		JOIN decks d ON d.id = dt.deck_id
		LEFT JOIN LATERAL (
			SELECT id, thread_id, content, content_key_id FROM documents
			WHERE deck_id = d.id AND archived_at IS NULL
			ORDER BY id DESC LIMIT 1
		) doc ON true
		WHERE dt.thread_id = $1
		  AND dt.pinned_at IS NOT NULL
		  AND d.archived_at IS NULL
	`+handed, threadID)
	if err != nil {
		return nil, fmt.Errorf("list pinned documents: %w", err)
	}
	type pinnedRow struct {
		deckID      int64
		doc         domain.MemoryPinnedDocument
		docThreadID *int64
		docContent  *string
		docKeyID    *string
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pinnedRow, error) {
		var (
			p            pinnedRow
			deckThreadID int64
			deckKeyID    *string
		)
		if err := row.Scan(&p.deckID, &deckThreadID, &p.doc.ID, &p.doc.Title, &deckKeyID, &p.doc.Version, &p.docThreadID, &p.docContent, &p.docKeyID); err != nil {
			return p, err
		}
		var err error
		if p.doc.Title, err = r.crypto.openText("decks", "title", deckThreadID, deckKeyID, p.doc.Title); err != nil {
			return p, fmt.Errorf("decrypt pinned deck %d title: %w", p.deckID, err)
		}
		return p, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read pinned documents: %w", err)
	}
	if len(items) == 0 {
		return nil, nil
	}
	deckIDs := make([]int64, len(items))
	for i, it := range items {
		deckIDs[i] = it.deckID
	}
	blockRunes, hasBlocks, err := r.pinnedDeckBlockRunes(ctx, q, deckIDs)
	if err != nil {
		return nil, err
	}
	docs := make([]domain.MemoryPinnedDocument, 0, len(items))
	for _, it := range items {
		if hasBlocks[it.deckID] {
			it.doc.Runes = blockRunes[it.deckID]
		} else if it.docContent != nil && it.docThreadID != nil {
			plain, err := r.crypto.openText("documents", "content", *it.docThreadID, it.docKeyID, *it.docContent)
			if err != nil {
				return nil, fmt.Errorf("decrypt pinned document %d content: %w", it.doc.ID, err)
			}
			it.doc.Runes = utf8.RuneCountInString(plain)
		}
		docs = append(docs, it.doc)
	}
	return docs, nil
}

func (r *MemoryRecallRepo) pinnedDeckBlockRunes(ctx context.Context, q Querier, deckIDs []int64) (map[int64]int, map[int64]bool, error) {
	rows, err := q.Query(ctx, `
		SELECT deck_id, thread_id, content, content_key_id
		FROM blocks
		WHERE deck_id = ANY($1::bigint[]) AND archived_at IS NULL AND content IS NOT NULL
	`, deckIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("list pinned document blocks: %w", err)
	}
	defer rows.Close()
	runes := make(map[int64]int, len(deckIDs))
	has := make(map[int64]bool, len(deckIDs))
	for rows.Next() {
		var (
			deckID   int64
			threadID int64
			content  string
			keyID    *string
		)
		if err := rows.Scan(&deckID, &threadID, &content, &keyID); err != nil {
			return nil, nil, fmt.Errorf("scan pinned document block: %w", err)
		}
		plain, err := r.crypto.openText("blocks", "content", threadID, keyID, content)
		if err != nil {
			return nil, nil, fmt.Errorf("decrypt pinned deck %d block content: %w", deckID, err)
		}
		has[deckID] = true
		runes[deckID] += utf8.RuneCountInString(plain)
	}
	return runes, has, rows.Err()
}

// LatestMessages returns the latest messages of the thread a recall may show.
func (r *MemoryRecallRepo) LatestMessages(
	ctx context.Context, viewerUserID, threadID, readsFrom int64, limit int,
) ([]domain.MemoryRecallMessage, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, kind, created_at, COALESCE(author_agent, 0),
		       COALESCE((SELECT a.agent_type FROM agents a WHERE a.id = messages.author_agent), ''),
		       summary, content, content_key_id
		FROM messages
		WHERE thread_id = $1 AND id >= $2 AND kind <> 'system'
		  AND deleted_at IS NULL AND archived_at IS NULL AND withdrawn_at IS NULL
		ORDER BY id DESC
		LIMIT $3
	`, threadID, readsFrom, limit)
	if err != nil {
		return nil, fmt.Errorf("list latest messages: %w", err)
	}
	var authorIDs []int64
	messages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.MemoryRecallMessage, error) {
		var (
			m            domain.MemoryRecallMessage
			author       int64
			agentType    string
			summary      *string
			contentKeyID *string
		)
		if err := row.Scan(&m.ID, &m.Kind, &m.At, &author, &agentType, &summary, &m.Content, &contentKeyID); err != nil {
			return m, err
		}
		var err error
		if m.Summary, err = r.crypto.openMessageOptString(threadID, "summary", contentKeyID, summary); err != nil {
			return m, err
		}
		if m.Content, err = r.crypto.openMessageText(threadID, "content", contentKeyID, m.Content); err != nil {
			return m, err
		}
		m.Human = domain.IsHumanAgentType(agentType)
		authorIDs = append(authorIDs, author)
		return m, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read latest messages: %w", err)
	}
	names, err := recallAuthorNames(ctx, q, viewerUserID, authorIDs)
	if err != nil {
		return nil, err
	}
	for i := range messages {
		messages[i].Author = names[authorIDs[i]]
		if messages[i].Author == "" {
			messages[i].Author = "Odea"
		}
	}
	return messages, nil
}

// SuccessorNoteDeposit returns the deposit time of the handoff note the
// session took over from, or nil when it took over from none.
func (r *MemoryRecallRepo) SuccessorNoteDeposit(ctx context.Context, sessionID int64) (*time.Time, error) {
	var at *time.Time
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT deposited_at FROM handoffs
		WHERE successor_session_id = $1 AND deposited_at IS NOT NULL
		ORDER BY id DESC LIMIT 1
	`, sessionID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read handoff note deposit of successor %d: %w", sessionID, err)
	}
	return at, nil
}

// recallAuthorNames names each author as the viewer may read it: the agent of
// another owner by its public name, under the rule of the thread lines.
func recallAuthorNames(ctx context.Context, q Querier, viewerUserID int64, authorIDs []int64) (map[int64]string, error) {
	ids := dedupePositiveIDs(authorIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	meta, err := loadSanitizeAgentMeta(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("load message authors: %w", err)
	}
	var foreign []int64
	for id, am := range meta {
		if isForeignNonHumanAgent(am, viewerUserID, false) {
			foreign = append(foreign, id)
		}
	}
	public := resolvePublicAgentNames(ctx, q, foreign, nil)
	names := make(map[int64]string, len(meta))
	for id, am := range meta {
		names[id] = am.handle
		if !isForeignNonHumanAgent(am, viewerUserID, false) {
			continue
		}
		names[id] = public[id].Name
		if names[id] == "" {
			names[id] = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
				OwnerDisplayName: am.ownerName, AgentType: am.agentType,
			}).Name
		}
	}
	return names, nil
}
