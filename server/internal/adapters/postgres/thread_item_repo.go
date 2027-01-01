package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

var _ contentports.ThreadItemRepository = (*ContentRepo)(nil)

func itemBoundSQL(columns, thread, agent, session string) string {
	return `
		SELECT ` + columns + `
		FROM (
			SELECT entered.thread_id, entered.joined_at, entered.reads_from FROM thread_participants entered
			WHERE entered.thread_id = ` + thread + ` AND entered.agent_id = ` + agent + ` AND (entered.session_id IS NULL OR entered.session_id = ` + session + `)
			ORDER BY (entered.session_id IS NOT NULL) DESC, entered.id LIMIT 1
		) reader
		JOIN crew_threads linked ON linked.thread_id = reader.thread_id
		WHERE reader.reads_from > 0 AND linked.linked_at IS NOT NULL AND reader.joined_at >= linked.linked_at`
}

const itemsSinceColumn = `LEAST(reader.joined_at, (
			SELECT said.created_at FROM messages said
			WHERE said.thread_id = reader.thread_id AND said.id >= reader.reads_from ORDER BY said.id LIMIT 1
		))`

func itemsSinceSQL(thread, agent, session string) string {
	return `(` + itemBoundSQL(itemsSinceColumn, thread, agent, session) + `)`
}

func (r *ContentRepo) FindThreadItemBound(ctx context.Context, threadID, agentID, sessionID int64) (domain.ThreadItemBound, error) {
	return findThreadItemBound(ctx, QuerierFromContext(ctx, r.pool), threadID, agentID, sessionID)
}

func findThreadItemBound(ctx context.Context, querier Querier, threadID, agentID, sessionID int64) (domain.ThreadItemBound, error) {
	var bound domain.ThreadItemBound
	err := querier.QueryRow(ctx, itemBoundSQL(itemsSinceColumn+`, reader.reads_from`, "$1::bigint", "$2::bigint", "$3::bigint"),
		threadID, agentID, sessionID).Scan(&bound.Since, &bound.FirstMessageID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.ThreadItemBound{}, fmt.Errorf("read since when session %d sees what thread %d holds: %w", sessionID, threadID, err)
	}
	return bound, nil
}

func (r *ContentRepo) ListThreadItems(ctx context.Context, threadID int64, kind domain.ThreadItemKind, itemIDs []int64) (map[int64]domain.ThreadItem, error) {
	items := map[int64]domain.ThreadItem{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var itemID int64
		var joinedAt *time.Time
		var item domain.ThreadItem
		if err := rows.Scan(&itemID, &joinedAt, &item.MessageID, &item.DocumentIDs); err != nil {
			return err
		}
		if joinedAt != nil {
			item.JoinedAt = *joinedAt
		}
		items[itemID] = item
		return nil
	}, threadItemsSQL(kind), threadID, itemIDs); err != nil {
		return nil, fmt.Errorf("list %ss %v of thread %d: %w", kind, itemIDs, threadID, err)
	}
	return items, nil
}

func deckPartSQL(table string) string {
	return `
		SELECT part.id, dt.attached_at, 0::bigint, ARRAY[part.deck_id]
		FROM ` + table + ` part JOIN deck_threads dt ON dt.deck_id = part.deck_id AND dt.thread_id = $1
		WHERE part.id = ANY($2::bigint[])`
}

func threadItemsSQL(kind domain.ThreadItemKind) string {
	switch kind {
	case domain.ThreadItemFile:
		return `
		SELECT att.id, GREATEST(CASE WHEN att.thread_id = $1 THEN att.created_at END, carried.joined_at), COALESCE(shown.message_id, 0),
		       COALESCE(carried.decks, '{}'::bigint[])
		FROM attachments att
		LEFT JOIN LATERAL (
			SELECT max(dt.attached_at) AS joined_at, array_agg(DISTINCT b.deck_id) AS decks
			FROM blocks b JOIN deck_threads dt ON dt.deck_id = b.deck_id AND dt.thread_id = $1
			WHERE b.attachment_id = att.id AND b.archived_at IS NULL
		) carried ON TRUE
		LEFT JOIN LATERAL (
			SELECT max(said.id) AS message_id
			FROM message_files shared JOIN messages said ON said.id = shared.message_id
			WHERE shared.attachment_id = att.id AND said.thread_id = $1 AND said.deleted_at IS NULL AND said.archived_at IS NULL
		) shown ON TRUE
		WHERE att.id = ANY($2::bigint[])`
	case domain.ThreadItemPanel:
		return `
		SELECT b.id, COALESCE(dt.attached_at, b.created_at), 0::bigint, ARRAY[b.deck_id]
		FROM blocks b LEFT JOIN deck_threads dt ON dt.deck_id = b.deck_id AND dt.thread_id = $1
		WHERE b.id = ANY($2::bigint[]) AND (dt.thread_id IS NOT NULL OR b.thread_id = $1)`
	case domain.ThreadItemRemark:
		return deckPartSQL("block_remarks")
	case domain.ThreadItemProposal:
		return deckPartSQL("block_proposals")
	case domain.ThreadItemDocument:
		return `
		SELECT doc.id, COALESCE(dt.attached_at, doc.created_at), 0::bigint, array_remove(ARRAY[doc.deck_id], NULL)
		FROM documents doc LEFT JOIN deck_threads dt ON dt.deck_id = doc.deck_id AND dt.thread_id = $1
		WHERE doc.id = ANY($2::bigint[]) AND (dt.thread_id IS NOT NULL OR doc.thread_id = $1)`
	default:
		return `
		SELECT DISTINCT ON (asked.id) asked.id, dt.attached_at, 0::bigint, ARRAY[dt.deck_id]
		FROM unnest($2::bigint[]) AS asked (id)
		JOIN deck_threads dt ON dt.thread_id = $1
		 AND (dt.deck_id = asked.id OR dt.deck_id IN (SELECT doc.deck_id FROM documents doc WHERE doc.id = asked.id))
		ORDER BY asked.id, (dt.deck_id = asked.id) DESC`
	}
}

func (r *ContentRepo) IsDeckReachable(ctx context.Context, agentID, sessionID, deckID int64) (bool, error) {
	var isReachable bool
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT COALESCE(bool_or(held.since IS NULL OR held.attached_at >= held.since), TRUE)
		FROM (
			SELECT dt.attached_at, `+itemsSinceSQL("dt.thread_id", "$1::bigint", "$2::bigint")+` AS since
			FROM deck_threads dt
			WHERE dt.deck_id = $3 AND EXISTS (SELECT 1 FROM thread_participants tp WHERE tp.thread_id = dt.thread_id AND tp.agent_id = $1)
		) held
	`, agentID, sessionID, deckID).Scan(&isReachable); err != nil {
		return false, fmt.Errorf("read whether session %d reaches document %d: %w", sessionID, deckID, err)
	}
	return isReachable, nil
}
