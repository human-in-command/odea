package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (r *ContentRepo) InsertDeckSystemMessage(ctx context.Context, th domain.ThreadSummary, causedByAgent int64, content, event string, rawEventData []byte, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, event, rawEventData)
	sealedContent, sealedEventData, contentKeyID, err := r.crypto.sealSystemMessage(th.ID, content, rawEventData, false)
	if err != nil {
		return 0, err
	}
	var msgID int64
	err = q.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, caused_by_agent, content, event, event_data, created_at, silent, content_key_id)
		VALUES ($1, $2, $3, 'system', NULL, $4, $5, $6, $7::jsonb, $8, $9, $10)
		RETURNING id
	`, th.ID, th.OwnerUserID, th.TeamID, causedByAgent, sealedContent, event, sealedEventData, now, silent, contentKeyID).Scan(&msgID)
	if err != nil {
		return 0, fmt.Errorf("insert deck system message: %w", err)
	}
	if _, err := q.Exec(ctx, `UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3`, msgID, now, th.ID); err != nil {
		return 0, fmt.Errorf("update thread last_message_id: %w", err)
	}
	return msgID, nil
}

func loadDeckMaxIDs(ctx context.Context, q Querier, deckID int64) (maxBlk, maxRem, maxVer int64, err error) {
	if err := q.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM blocks WHERE deck_id = $1`, deckID).Scan(&maxBlk); err != nil {
		return 0, 0, 0, fmt.Errorf("load max block id for deck %d: %w", deckID, err)
	}
	if err := q.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM block_remarks WHERE deck_id = $1`, deckID).Scan(&maxRem); err != nil {
		return 0, 0, 0, fmt.Errorf("load max remark id for deck %d: %w", deckID, err)
	}
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(MAX(v.id), 0)
		FROM block_versions v
		JOIN blocks b ON b.id = v.block_id
		WHERE b.deck_id = $1
	`, deckID).Scan(&maxVer); err != nil {
		return 0, 0, 0, fmt.Errorf("load max version id for deck %d: %w", deckID, err)
	}
	return maxBlk, maxRem, maxVer, nil
}

func (r *ContentRepo) UpsertDeckReadFiled(ctx context.Context, userID, deckID int64, comment string, signalled bool, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	maxBlk, maxRem, maxVer, err := loadDeckMaxIDs(ctx, q, deckID)
	if err != nil {
		return err
	}
	var sigAt *time.Time
	if signalled {
		sigAt = &now
	}
	_, err = q.Exec(ctx, `
		INSERT INTO deck_reads (user_id, deck_id, seen_at, max_block_id, max_remark_id, max_version_id, opened_at, filed_at, filed_comment, signalled_at)
		VALUES ($1, $2, $3, $4, $5, $6, $3, $3, $7, $8)
		ON CONFLICT (user_id, deck_id) DO UPDATE
		SET seen_at        = EXCLUDED.seen_at,
		    max_block_id   = GREATEST(deck_reads.max_block_id, EXCLUDED.max_block_id),
		    max_remark_id  = GREATEST(deck_reads.max_remark_id, EXCLUDED.max_remark_id),
		    max_version_id = GREATEST(deck_reads.max_version_id, EXCLUDED.max_version_id),
		    opened_at      = COALESCE(deck_reads.opened_at, EXCLUDED.opened_at),
		    filed_at       = EXCLUDED.filed_at,
		    filed_comment  = EXCLUDED.filed_comment,
		    signalled_at   = EXCLUDED.signalled_at
	`, userID, deckID, now, maxBlk, maxRem, maxVer, comment, sigAt)
	return err
}

func (r *ContentRepo) UpsertDeckReadSeen(ctx context.Context, userID, deckID int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	maxBlk, maxRem, maxVer, err := loadDeckMaxIDs(ctx, q, deckID)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO deck_reads (user_id, deck_id, seen_at, max_block_id, max_remark_id, max_version_id, opened_at)
		VALUES ($1, $2, $3, $4, $5, $6, $3)
		ON CONFLICT (user_id, deck_id) DO UPDATE
		SET seen_at        = EXCLUDED.seen_at,
		    max_block_id   = GREATEST(deck_reads.max_block_id, EXCLUDED.max_block_id),
		    max_remark_id  = GREATEST(deck_reads.max_remark_id, EXCLUDED.max_remark_id),
		    max_version_id = GREATEST(deck_reads.max_version_id, EXCLUDED.max_version_id),
		    opened_at      = COALESCE(deck_reads.opened_at, EXCLUDED.opened_at),
		    filed_at       = NULL,
		    filed_comment  = NULL,
		    signalled_at   = NULL,
		    dismissed_at   = NULL
	`, userID, deckID, now, maxBlk, maxRem, maxVer)
	return err
}

func (r *ContentRepo) ListOperatorHumanAgentIDs(ctx context.Context, userID int64) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	hRows, hErr := q.Query(ctx, `
		SELECT a.id
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1 AND a.agent_type = 'human'
	`, userID)
	if hErr != nil {
		return nil, hErr
	}
	defer hRows.Close()
	var ids []int64
	for hRows.Next() {
		var id int64
		if hRows.Scan(&id) == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (r *ContentRepo) AnsweredDecks(ctx context.Context, deckIDs []int64) (map[int64]bool, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, state, round, answered_round FROM decks WHERE id = ANY($1)
	`, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("read the answered decks: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]bool, len(deckIDs))
	for rows.Next() {
		var (
			id    int64
			state string
			round int
			at    *int
		)
		if err := rows.Scan(&id, &state, &round, &at); err != nil {
			return nil, fmt.Errorf("scan the answered decks: %w", err)
		}
		out[id] = domain.DeckAnswered(state, round, at)
	}
	return out, rows.Err()
}

func (r *ContentRepo) SetDeckStateOnFeedbackSend(ctx context.Context, userID, deckID int64, state string, now time.Time) error {
	return r.closeDeckRound(ctx, userID, deckID, state, true, now)
}

func (r *ContentRepo) SetDeckStateOnReviewExit(ctx context.Context, userID, deckID int64, state string, answered bool, now time.Time) error {
	return r.closeDeckRound(ctx, userID, deckID, state, answered, now)
}

func (r *ContentRepo) closeDeckRound(ctx context.Context, userID, deckID int64, state string, answered bool, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		WITH closed AS (
			UPDATE decks SET state = $1, reviewed_at = $2,
				answered_round = CASE WHEN NOT $3 THEN answered_round WHEN $1 = 'draft' THEN round - 1 ELSE round END
			WHERE id = $4
			RETURNING id, answered_round
		)
		UPDATE deck_reads dr SET answered_round = closed.answered_round, answered_at = $2
		FROM closed
		WHERE dr.deck_id = closed.id AND dr.user_id = $5 AND $3
	`, state, now, answered, deckID, userID)
	return err
}
