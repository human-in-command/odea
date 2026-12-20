package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *ContentRepo) GetDeckContextThreadSummary(ctx context.Context, threadID int64) (domain.ThreadSummary, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ts domain.ThreadSummary
	err := q.QueryRow(ctx, `
		SELECT id, scope, owner_user_id, team_id, subject, state
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&ts.ID, &ts.Scope, &ts.OwnerUserID, &ts.TeamID, &ts.Subject, &ts.State)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ThreadSummary{}, domain.ErrNotFound
		}
		return domain.ThreadSummary{}, fmt.Errorf("load thread %d: %w", threadID, err)
	}
	return ts, nil
}

func (r *ContentRepo) HasDeckContextThreadParticipant(ctx context.Context, threadID, agentID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var participant bool
	_ = q.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM thread_participants WHERE thread_id = $1 AND agent_id = $2)
	`, threadID, agentID).Scan(&participant)
	return participant, nil
}

func (r *ContentRepo) InsertDeckSystemMessage(ctx context.Context, th domain.ThreadSummary, causedByAgent int64, content, event string, rawEventData []byte, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var msgID int64
	err := q.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, caused_by_agent, content, event, event_data, created_at)
		VALUES ($1, $2, $3, 'system', NULL, $4, $5, $6, $7::jsonb, $8)
		RETURNING id
	`, th.ID, th.OwnerUserID, th.TeamID, causedByAgent, content, event, rawEventData, now).Scan(&msgID)
	if err != nil {
		return 0, fmt.Errorf("insert deck system message: %w", err)
	}
	if _, err := q.Exec(ctx, `UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3`, msgID, now, th.ID); err != nil {
		return 0, fmt.Errorf("update thread last_message_id: %w", err)
	}
	return msgID, nil
}

func (r *ContentRepo) UpsertDeckReadFiled(ctx context.Context, userID, deckID int64, comment string, signalled bool, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	var maxBlk, maxRem, maxVer int64
	_ = q.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM blocks WHERE deck_id = $1`, deckID).Scan(&maxBlk)
	_ = q.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM block_remarks WHERE deck_id = $1`, deckID).Scan(&maxRem)
	_ = q.QueryRow(ctx, `
		SELECT COALESCE(MAX(v.id), 0)
		FROM block_versions v
		JOIN blocks b ON b.id = v.block_id
		WHERE b.deck_id = $1
	`, deckID).Scan(&maxVer)
	var sigAt *time.Time
	if signalled {
		sigAt = &now
	}
	_, err := q.Exec(ctx, `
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
	var maxBlk, maxRem, maxVer int64
	_ = q.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM blocks WHERE deck_id = $1`, deckID).Scan(&maxBlk)
	_ = q.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM block_remarks WHERE deck_id = $1`, deckID).Scan(&maxRem)
	_ = q.QueryRow(ctx, `
		SELECT COALESCE(MAX(v.id), 0)
		FROM block_versions v
		JOIN blocks b ON b.id = v.block_id
		WHERE b.deck_id = $1
	`, deckID).Scan(&maxVer)
	_, err := q.Exec(ctx, `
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
		WHERE m.owner_user_id = $1 AND a.agent_type IN ('human', 'humain')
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

func (r *ContentRepo) MarkDeckReviewedOnFeedbackSend(ctx context.Context, deckID, threadID int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE decks SET state = 'reviewed', reviewed_at = $1 WHERE id = $2 AND thread_id = $3
	`, now, deckID, threadID)
	return err
}

func (r *ContentRepo) MarkDeckReviewedOnReviewExit(ctx context.Context, deckID, threadID int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE decks SET state = 'reviewed', reviewed_at = $1 WHERE id = $2 AND thread_id = $3
	`, now, deckID, threadID)
	return err
}
