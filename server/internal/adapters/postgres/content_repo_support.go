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

func (r *ContentRepo) GetThreadOwnerUserID(ctx context.Context, threadID int64) (*int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ownerUserID *int64
	if err := q.QueryRow(ctx, `SELECT owner_user_id FROM threads WHERE id = $1`, threadID).Scan(&ownerUserID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return ownerUserID, nil
}

func (r *ContentRepo) GetThreadWakeupOwnerAndTeam(ctx context.Context, threadID int64) (*int64, *int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ownerUserID, teamID *int64
	if err := q.QueryRow(ctx, `
		SELECT owner_user_id,
		       CASE WHEN COALESCE(team_visibility, 'team') = 'team' THEN team_id ELSE NULL END
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&ownerUserID, &teamID); err != nil {
		return nil, nil, err
	}
	return ownerUserID, teamID, nil
}

func (r *ContentRepo) ListThreadParticipantEndpoints(ctx context.Context, threadID int64) ([]contentports.ThreadParticipantEndpoint, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT COALESCE(a.machine_id, 0), COALESCE(a.user_id, 0)
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		WHERE tp.thread_id = $1
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list thread participant endpoints %d: %w", threadID, err)
	}
	defer rows.Close()

	var out []contentports.ThreadParticipantEndpoint
	for rows.Next() {
		var ep contentports.ThreadParticipantEndpoint
		if rows.Scan(&ep.MachineID, &ep.UserID) == nil {
			out = append(out, ep)
		}
	}
	return out, nil
}

// ListDeckFeedbackSends returns the feedback gestures posted on a deck in these
// threads, each with the version it names.
func (r *ContentRepo) ListDeckFeedbackSends(ctx context.Context, deckID int64, threadIDs []int64) ([]domain.DeckSend, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT COALESCE((event_data->>'round')::int, 0), created_at
		FROM messages
		WHERE thread_id = ANY($2::bigint[])
		  AND event = 'document'
		  AND COALESCE(event_data->>'document_id', event_data->>'document') ~ '^[0-9]+$'
		  AND COALESCE(event_data->>'document_id', event_data->>'document')::bigint = $1
		  AND (COALESCE((event_data->>'travail')::boolean, false) OR COALESCE((event_data->>'deck')::boolean, false))
		  AND (
		        COALESCE((event_data->>'retours')::boolean, false)
		     OR COALESCE((event_data->>'feedback')::boolean, false)
		     OR COALESCE((event_data->>'fini')::boolean, false)
		     OR COALESCE((event_data->>'done')::boolean, false)
		  )
		ORDER BY id
	`, deckID, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list the feedback of deck %d: %w", deckID, err)
	}
	sends, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.DeckSend])
	if err != nil {
		return nil, fmt.Errorf("scan the feedback of deck %d: %w", deckID, err)
	}
	return sends, nil
}

func (r *ContentRepo) ListDeckBlocksModifiedAfter(ctx context.Context, deckID int64, after time.Time) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT DISTINCT b.id
		FROM blocks b
		JOIN block_versions v ON v.block_id = b.id
		JOIN agents a ON a.id = v.by_agent
		WHERE b.deck_id = $1
		  AND b.archived_at IS NULL
		  AND v.at > $2
		  AND v.operation IN ('add', 'edit', 'restore')
		  AND a.agent_type <> 'human'
		ORDER BY b.id
	`, deckID, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	newIDs := make([]int64, 0)
	for rows.Next() {
		var bid int64
		if rows.Scan(&bid) == nil {
			newIDs = append(newIDs, bid)
		}
	}
	return newIDs, nil
}
