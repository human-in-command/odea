package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (r *ContentRepo) GetBlockDeckAudience(ctx context.Context, threadID, blockID int64) (string, error) {
	q := QuerierFromContext(ctx, r.pool)
	var audience string
	err := q.QueryRow(ctx, `
		SELECT d.audience
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		JOIN deck_threads dt ON dt.deck_id = b.deck_id AND dt.thread_id = $2
		WHERE b.id = $1
	`, blockID, threadID).Scan(&audience)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load block %d deck audience: %w", blockID, err)
	}
	return audience, nil
}

func (r *ContentRepo) GetProposalProposer(ctx context.Context, threadID, proposalID int64) (ports.ProposalProposer, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out ports.ProposalProposer
	err := q.QueryRow(ctx, `
		SELECT p.by_agent, p.by_session, p.block_id
		FROM block_proposals p
		JOIN deck_threads dt ON dt.deck_id = p.deck_id AND dt.thread_id = $2
		WHERE p.id = $1
	`, proposalID, threadID).Scan(&out.ByAgent, &out.BySession, &out.BlockID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ProposalProposer{}, domain.ErrNotFound
	}
	if err != nil {
		return ports.ProposalProposer{}, fmt.Errorf("load proposal %d proposer: %w", proposalID, err)
	}
	return out, nil
}
