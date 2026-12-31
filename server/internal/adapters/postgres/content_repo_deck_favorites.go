package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *ContentRepo) ReplaceDeckFavorites(ctx context.Context, deckID int64, marks []domain.FavoriteMark) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `DELETE FROM deck_favorites WHERE deck_id = $1`, deckID); err != nil {
		return fmt.Errorf("clear the favorites of deck %d: %w", deckID, err)
	}
	for _, m := range marks {
		if _, err := querier.Exec(ctx, `
			INSERT INTO deck_favorites (deck_id, section_id, block_id, by_agent, marked_at)
			VALUES ($1, $2, $3, $4, $5)
		`, deckID, m.SectionID, m.BlockID, m.ByAgent, m.At); err != nil {
			return fmt.Errorf("save the favorite of section %d in deck %d: %w", m.SectionID, deckID, err)
		}
	}
	return nil
}

func listDeckFavorites(ctx context.Context, querier Querier, deckID int64) ([]domain.FavoriteMark, error) {
	rows, err := querier.Query(ctx, `
		SELECT section_id, block_id, by_agent, marked_at FROM deck_favorites
		WHERE deck_id = $1 ORDER BY section_id
	`, deckID)
	if err != nil {
		return nil, fmt.Errorf("load the favorites of deck %d: %w", deckID, err)
	}
	marks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.FavoriteMark])
	if err != nil {
		return nil, fmt.Errorf("scan the favorites of deck %d: %w", deckID, err)
	}
	return marks, nil
}
