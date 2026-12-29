package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

// loadThreadOpenHumanCards returns the open decision cards (ask requests)
// still awaiting a human answer on the thread, most recent first. It keeps
// RequestsForMe/RequestsFromMe untouched: cards are a human-side summary.
func loadThreadOpenHumanCards(ctx context.Context, q Querier, threadID, readsFrom int64, enc contentCrypto) ([]domain.HandoffCardSummary, error) {
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (m.id)
		       m.id, m.content, m.content_key_id, m.created_at,
		       ta.name, COALESCE(tm.name, '')
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents ta ON ta.id = rs.agent_id AND ta.agent_type = 'human'
		LEFT JOIN machines tm ON tm.id = ta.machine_id
		WHERE m.thread_id = $1
		  AND m.id >= $2
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id DESC
		LIMIT 10
	`, threadID, readsFrom)
	if err != nil {
		return nil, fmt.Errorf("read cards of thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var cards []domain.HandoffCardSummary
	seen := make(map[int64]bool, 10)
	for rows.Next() {
		var (
			msgID        int64
			content      string
			contentKeyID *string
			createdAt    time.Time
			toName       string
			machName     string
		)
		if err := rows.Scan(&msgID, &content, &contentKeyID, &createdAt, &toName, &machName); err != nil {
			return nil, fmt.Errorf("scan card of thread %d: %w", threadID, err)
		}
		if content, err = enc.openMessageText(threadID, "content", contentKeyID, content); err != nil {
			return nil, err
		}
		if seen[msgID] {
			continue
		}
		seen[msgID] = true
		to := toName
		if machName != "" {
			to = toName + "@" + machName
		}
		cards = append(cards, domain.HandoffCardSummary{
			MessageID:     msgID,
			To:            to,
			DateLabel:     createdAt.UTC().Format("02/01 15:04"),
			PromptExcerpt: content,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cards of thread %d: %w", threadID, err)
	}
	return cards, nil
}

// loadThreadCorrectedCards returns the cards of the thread whose answer the
// human corrected, most recent first.
func loadThreadCorrectedCards(ctx context.Context, q Querier, threadID, readsFrom int64, enc contentCrypto) ([]domain.HandoffCardSummary, error) {
	rows, err := q.Query(ctx, `
		SELECT m.id, m.content, m.content_key_id, aa.corrected_at
		FROM auto_answers aa
		JOIN messages m ON m.id = aa.message_id
		WHERE m.thread_id = $1
		  AND m.id >= $2
		  AND aa.status = 'corrected'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		ORDER BY m.id DESC
		LIMIT 10
	`, threadID, readsFrom)
	if err != nil {
		return nil, fmt.Errorf("read cards of thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var cards []domain.HandoffCardSummary
	for rows.Next() {
		var (
			card         domain.HandoffCardSummary
			contentKeyID *string
			correctedAt  *time.Time
		)
		if err := rows.Scan(&card.MessageID, &card.PromptExcerpt, &contentKeyID, &correctedAt); err != nil {
			return nil, fmt.Errorf("scan corrected card of thread %d: %w", threadID, err)
		}
		if card.PromptExcerpt, err = enc.openMessageText(threadID, "content", contentKeyID, card.PromptExcerpt); err != nil {
			return nil, err
		}
		if correctedAt != nil {
			card.DateLabel = correctedAt.UTC().Format("02/01 15:04")
		}
		cards = append(cards, card)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cards of thread %d: %w", threadID, err)
	}
	return cards, nil
}
