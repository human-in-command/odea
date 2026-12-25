package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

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

func applyRoundAnswers(ctx context.Context, q Querier, deckID int64, round int, blocks []domain.Block) error {
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (block_id) block_id, status, by_agent, at FROM deck_round_answers
		WHERE deck_id = $1 AND round = $2 ORDER BY block_id, at DESC
	`, deckID, round)
	if err != nil {
		return fmt.Errorf("load the choices on version %d of deck %d: %w", round, deckID, err)
	}
	type answer struct {
		BlockID int64
		Status  *string
		ByAgent int64
		At      time.Time
	}
	answers, err := pgx.CollectRows(rows, pgx.RowToStructByPos[answer])
	if err != nil {
		return fmt.Errorf("scan the choices on version %d of deck %d: %w", round, deckID, err)
	}
	for _, a := range answers {
		if i := slices.IndexFunc(blocks, func(b domain.Block) bool { return b.ID == a.BlockID }); i >= 0 {
			blocks[i].Status, blocks[i].UpdatedBy, blocks[i].UpdatedAt = a.Status, a.ByAgent, a.At
		}
	}
	return nil
}

func (r *ContentRepo) KeepStatusOnRound(ctx context.Context, blockID int64, version, round int) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE block_versions SET round = $3 WHERE block_id = $1 AND version = $2 AND operation = 'status'
	`, blockID, version, round); err != nil {
		return fmt.Errorf("keep the status of block %d on version %d: %w", blockID, round, err)
	}
	return nil
}

func (r *ContentRepo) HasLaterHumanChoice(ctx context.Context, blockID int64, round int) (bool, error) {
	var later bool
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM block_versions v JOIN agents a ON a.id = v.by_agent
			WHERE v.block_id = $1 AND v.round > $2 AND v.operation = 'status' AND a.agent_type = 'human'
		)
	`, blockID, round).Scan(&later); err != nil {
		return false, fmt.Errorf("look for a choice on block %d after version %d: %w", blockID, round, err)
	}
	return later, nil
}
