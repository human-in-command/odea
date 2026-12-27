package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const versionsReadSQL = `
	WITH wanted AS (
	    SELECT d.id AS deck_id, q.round, d.choice, r.title, r.question,
	           COALESCE(r.nature, d.nature) AS nature,
	           d.state = 'draft' AND q.round = d.round - 1 AS under_draft, r.panels, d.title AS now_title, d.question AS now_question
	    FROM unnest($1::bigint[], $2::int[]) AS q(deck_id, round)
	    JOIN decks d ON d.id = q.deck_id
	    LEFT JOIN deck_rounds r ON r.deck_id = d.id AND r.round = q.round
	), placed AS (
	    SELECT w.deck_id, w.round, p.id, p.version, p.position, p.panel_id, p.choices
	    FROM wanted w, jsonb_to_recordset(w.panels) AS p(id BIGINT, version INT, position INT, panel_id BIGINT, choices JSONB)
	    WHERE NOT (w.under_draft AND EXISTS (
	        SELECT 1 FROM blocks x JOIN agents ha ON ha.id = x.archived_by
	        WHERE x.id = p.id AND x.archived_at IS NOT NULL AND ha.agent_type = 'human'))
	    UNION ALL
	    SELECT w.deck_id, w.round, b.id, b.version, b.position, b.panel_id, b.choices
	    FROM wanted w
	    JOIN blocks b ON b.deck_id = w.deck_id AND b.archived_at IS NULL
	    JOIN agents ha ON ha.id = b.created_by AND ha.agent_type = 'human'
	    WHERE w.under_draft AND w.panels IS NOT NULL
	      AND NOT EXISTS (SELECT 1 FROM jsonb_to_recordset(w.panels) AS k(id BIGINT) WHERE k.id = b.id)
	    UNION ALL
	    SELECT w.deck_id, w.round, b.id, v.version, v.position, b.panel_id, b.choices
	    FROM wanted w
	    JOIN blocks b ON b.deck_id = w.deck_id
	    JOIN LATERAL (
	        SELECT version, position, archived FROM block_versions
	        WHERE block_id = b.id AND round <= w.round ORDER BY version DESC LIMIT 1
	    ) v ON NOT v.archived
	    WHERE w.panels IS NULL
	)
	SELECT w.deck_id, COALESCE(w.title, w.now_title),
	       CASE WHEN w.panels IS NULL THEN w.now_question ELSE w.question END, w.nature, w.choice,
	       b.id, b.type, p.panel_id, p.choices, v.content, v.caption, v.attachment_id,
	       att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id, CASE WHEN a.block_id IS NOT NULL THEN a.status ELSE v.status END,
	       CASE WHEN w.panels IS NULL THEN 0 ELSE p.version END,
	       (SELECT MIN(e.version) FROM block_versions e
	        WHERE e.block_id = p.id AND e.version > p.version AND e.operation = 'edit'),
	       COALESCE(a.by_agent, c.by_agent), COALESCE(a.at, c.at, v.at), COALESCE(ag.agent_type, c.agent_type)
	FROM wanted w
	LEFT JOIN placed p ON p.deck_id = w.deck_id
	LEFT JOIN blocks b ON b.id = p.id
	LEFT JOIN block_versions v ON v.block_id = p.id AND v.version = p.version
	LEFT JOIN attachments att ON att.id = v.attachment_id
	LEFT JOIN LATERAL (
	    SELECT x.block_id, x.status, x.by_agent, x.at FROM deck_round_answers x
	    WHERE x.deck_id = w.deck_id AND x.round = w.round AND x.block_id = p.id
	    ORDER BY x.at DESC LIMIT 1
	) a ON TRUE
	LEFT JOIN agents ag ON ag.id = a.by_agent
	LEFT JOIN LATERAL (
	    SELECT s.by_agent, s.at, sa.agent_type FROM block_versions s JOIN agents sa ON sa.id = s.by_agent
	    WHERE s.block_id = p.id AND s.version <= p.version AND s.operation = 'status'
	      AND sa.agent_type = 'human' AND s.status = v.status
	    ORDER BY s.version DESC LIMIT 1
	) c ON TRUE
	ORDER BY w.deck_id, p.position, p.id`

func (r *ContentRepo) ListVersionsRead(ctx context.Context, rounds map[int64]int) (map[int64]domain.Deck, error) {
	deckIDs := slices.Sorted(maps.Keys(rounds))
	asked := make([]int, len(deckIDs))
	for i, id := range deckIDs {
		asked[i] = rounds[id]
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, versionsReadSQL, deckIDs, asked)
	if err != nil {
		return nil, fmt.Errorf("list versions read: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]domain.Deck, len(deckIDs))
	for rows.Next() {
		if err := scanVersionRead(rows, out); err != nil {
			return nil, fmt.Errorf("scan version read: %w", err)
		}
	}
	return out, rows.Err()
}

func scanVersionRead(rows pgx.Rows, out map[int64]domain.Deck) error {
	var (
		deck                                 domain.Deck
		deckChoices, stored                  []byte
		blockID, attID, attThreadID, attSize *int64
		kind                                 *string
		b                                    domain.Block
		attName, attType, attKeyID           *string
		recorded, firstEdit                  *int
		chosenBy                             *int64
		chosenAt                             *time.Time
		chooser                              *string
	)
	if err := rows.Scan(&deck.ID, &deck.Title, &deck.Question, &deck.Nature, &deckChoices,
		&blockID, &kind, &b.PanelID, &stored, &b.Content, &b.Caption, &attID,
		&attThreadID, &attName, &attType, &attSize, &attKeyID, &b.Status, &recorded, &firstEdit, &chosenBy, &chosenAt, &chooser); err != nil {
		return err
	}
	if read, ok := out[deck.ID]; ok {
		deck = read
	} else if len(deckChoices) > 0 {
		if err := json.Unmarshal(deckChoices, &deck.Choices); err != nil {
			return err
		}
	}
	if deck.Nature == "decide" && len(deck.Choices) == 0 {
		deck.Choices = domain.DefaultDeckChoices()
	}
	if blockID != nil && kind != nil {
		b.ID, b.DeckID, b.Type, b.AttachmentID = *blockID, deck.ID, *kind, attID
		b.Choices = domain.BlockChoices(b.Type, b.Content, stored, deck.Nature, deck.Choices)
		if recorded != nil {
			b.RecordedAt = *recorded
		}
		if firstEdit != nil {
			b.FirstEdit = *firstEdit
		}
		if chosenBy != nil {
			b.UpdatedBy = *chosenBy
		}
		if chosenAt != nil {
			b.UpdatedAt = *chosenAt
		}
		if chooser != nil {
			b.UpdatedByActor.AgentType = *chooser
		}
		columns := blockNullableColumns{attThreadID: attThreadID, attName: attName, attCT: attType, attSize: attSize, attKeyID: attKeyID}
		if attName != nil {
			columns.attID = attID
		}
		hydrateBlockAttachment(&b, columns)
		deck.Blocks = append(deck.Blocks, b)
	}
	out[deck.ID] = deck
	return nil
}

func (r *ContentRepo) ListDeckSends(ctx context.Context, deckIDs []int64) (map[int64][]domain.DeckSend, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		WITH attached AS MATERIALIZED (
		  SELECT deck_id, thread_id FROM deck_threads WHERE deck_id = ANY($1::bigint[])
		), sent AS MATERIALIZED (
		  SELECT m.id, m.thread_id, COALESCE(m.event_data->>'document_id', m.event_data->>'document') AS document,
		         COALESCE((m.event_data->>'round')::int, 0) AS round, m.created_at
		  FROM messages m
		  WHERE m.thread_id IN (SELECT thread_id FROM attached) AND m.event = 'document'
		    AND (COALESCE((m.event_data->>'travail')::boolean, false) OR COALESCE((m.event_data->>'deck')::boolean, false))
		    AND (COALESCE((m.event_data->>'retours')::boolean, false) OR COALESCE((m.event_data->>'feedback')::boolean, false)
		      OR COALESCE((m.event_data->>'fini')::boolean, false) OR COALESCE((m.event_data->>'done')::boolean, false))
		)
		SELECT a.deck_id, s.round, s.created_at
		FROM sent s JOIN attached a ON a.thread_id = s.thread_id AND a.deck_id::text = s.document
		ORDER BY s.id
	`, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck sends: %w", err)
	}
	defer rows.Close()
	out := make(map[int64][]domain.DeckSend, len(deckIDs))
	for rows.Next() {
		var id int64
		var sent domain.DeckSend
		if err := rows.Scan(&id, &sent.Round, &sent.At); err != nil {
			return nil, fmt.Errorf("scan deck send: %w", err)
		}
		out[id] = append(out[id], sent)
	}
	return out, rows.Err()
}
