package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *ContentRepo) SaveRoundAnswer(ctx context.Context, a domain.DeckRoundAnswer) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO deck_round_answers (deck_id, round, block_id, by_agent, status, at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (deck_id, round, block_id, by_agent) DO UPDATE
		SET status = EXCLUDED.status, at = EXCLUDED.at
	`, a.DeckID, a.Round, a.BlockID, a.ByAgent, a.Status, a.At); err != nil {
		return fmt.Errorf("save the choice on version %d of deck %d: %w", a.Round, a.DeckID, err)
	}
	return nil
}

// applyRoundAnswers puts on the blocks of a version the choices set on it since.
func applyRoundAnswers(ctx context.Context, q Querier, deckID int64, round int, blocks []domain.Block) error {
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (block_id) block_id, status FROM deck_round_answers
		WHERE deck_id = $1 AND round = $2 ORDER BY block_id, at DESC
	`, deckID, round)
	if err != nil {
		return fmt.Errorf("load the choices on version %d of deck %d: %w", round, deckID, err)
	}
	var (
		id     int64
		status *string
		set    = make(map[int64]*string, len(blocks))
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &status}, func() error { set[id] = status; return nil }); err != nil {
		return fmt.Errorf("scan the choices on version %d of deck %d: %w", round, deckID, err)
	}
	for i := range blocks {
		if s, ok := set[blocks[i].ID]; ok {
			blocks[i].Status = s
		}
	}
	return nil
}
