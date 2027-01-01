package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func quietFeedbackForOthers(ctx context.Context, querier Querier, state domain.DeliverySessionState, items []domain.DeliveryItem, sysMeta map[int64]deliverySystemMeta) error {
	var (
		line       []int64
		lineageID  int64
		loadedLine bool
	)
	for i := range items {
		meta, ok := sysMeta[items[i].MessageID]
		if !ok {
			continue
		}
		if meta.event == string(domain.EventKindWake) {
			if !loadedLine {
				err := querier.QueryRow(ctx, `SELECT COALESCE(lineage_id, 0) FROM sessions WHERE id = $1`, state.SessionID).Scan(&lineageID)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("read lineage of session %d: %w", state.SessionID, err)
				}
				loadedLine = true
			}
			if !domain.WakeReaches(meta.event, meta.eventData, lineageID) {
				items[i].Quiet = true
			}
			continue
		}
		recipients := domain.FeedbackRecipientsOf(meta.event, meta.eventData)
		if len(recipients) == 0 {
			continue
		}
		if line == nil {
			var err error
			if line, err = replacedSessionLine(ctx, querier, state.SessionID); err != nil {
				return err
			}
		}
		if !domain.FeedbackReaches(recipients, state.AgentID, line) {
			items[i].Quiet, items[i].CarriesAnswer = true, false
		}
	}
	return nil
}

func replacedSessionLine(ctx context.Context, querier Querier, sessionID int64) ([]int64, error) {
	rows, err := querier.Query(ctx, `
		WITH RECURSIVE line(id, depth) AS (
			SELECT $1::bigint, 0
			UNION ALL
			SELECT h.session_id, line.depth + 1 FROM handoffs h
			JOIN line ON h.successor_session_id = line.id
			WHERE line.depth < $2
		)
		SELECT DISTINCT id FROM line
	`, sessionID, domain.RelayLineageMaxDepth)
	if err != nil {
		return nil, fmt.Errorf("list the sessions %d replaced: %w", sessionID, err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan replaced session: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *SessionRepo) countFeedbackForOthers(ctx context.Context, querier Querier, agentID, sessionID, msgCursor int64, startedAt time.Time) (int, error) {
	rows, err := querier.Query(ctx, `SELECT m.id, m.thread_id, m.event, m.event_data, m.content_key_id`+inboxPendingMessagesSQL+`
		  AND m.event IN ('document', 'question_expired', 'invited', 'wake')`, agentID, sessionID, msgCursor, startedAt)
	if err != nil {
		return 0, fmt.Errorf("list pending document lines of session %d: %w", sessionID, err)
	}
	var items []domain.DeliveryItem
	meta := map[int64]deliverySystemMeta{}
	for rows.Next() {
		var (
			id, threadID int64
			lineMeta     deliverySystemMeta
			keyID        *string
		)
		if err := rows.Scan(&id, &threadID, &lineMeta.event, &lineMeta.eventData, &keyID); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan pending document line: %w", err)
		}
		if lineMeta.eventData, err = r.crypto.openMessageEventData(threadID, keyID, lineMeta.eventData); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, domain.DeliveryItem{MessageID: id, Quiet: domain.IsReplacedLine(lineMeta.eventData)})
		meta[id] = lineMeta
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate pending document lines: %w", err)
	}
	if err := quietFeedbackForOthers(ctx, querier, domain.DeliverySessionState{SessionID: sessionID, AgentID: agentID}, items, meta); err != nil {
		return 0, err
	}
	quiet := 0
	for _, item := range items {
		if item.Quiet {
			quiet++
		}
	}
	return quiet, nil
}
