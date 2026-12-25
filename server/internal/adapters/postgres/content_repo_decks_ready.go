package postgres

// ContentRepo decks: marking a round ready and withdrawing it.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (r *ContentRepo) MarkDeckReady(ctx context.Context, threadID, deckID int64, byAgent int64, bySession *int64, now time.Time) (domain.Deck, int, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	readyAt, err := lockDeckForReady(ctx, q, threadID, deckID)
	if err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if _, err := r.OpenNextRoundIfReviewed(ctx, deckID); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if err := requireLiveBlocks(ctx, q, deckID); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	v, err := r.LockDeckVersion(ctx, deckID)
	if err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if v.State == domain.DeckStateReady && v.Seen.Opened() && readyAt != nil {
		now = *readyAt
	}
	if err := r.RedeliverDeck(ctx, deckID, byAgent, bySession, now); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if err := clearDeckFiling(ctx, q, deckID); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	return r.deckWithCounts(ctx, q, threadID, deckID)
}

// lockDeckForReady locks the deck and refuses an archived one.
func lockDeckForReady(ctx context.Context, q Querier, threadID, deckID int64) (*time.Time, error) {
	var readyAt, archivedAt *time.Time
	err := q.QueryRow(ctx, `
		SELECT d.ready_at, d.archived_at
		FROM decks d
		JOIN deck_threads dt ON dt.deck_id = d.id AND dt.thread_id = $2
		WHERE d.id = $1
		FOR UPDATE OF d
	`, deckID, threadID).Scan(&readyAt, &archivedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock deck %d for ready: %w", deckID, err)
	}
	if archivedAt != nil {
		return nil, domain.Conflict(
			apiv3.CodeDocumentArchived,
			"Cannot mark an archived document ready.",
			"Restore the document first.",
		)
	}
	return readyAt, nil
}

func requireLiveBlocks(ctx context.Context, q Querier, deckID int64) error {
	var liveCount int
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*) FROM blocks WHERE deck_id = $1 AND archived_at IS NULL
	`, deckID).Scan(&liveCount); err != nil {
		return fmt.Errorf("count live blocks of deck %d: %w", deckID, err)
	}
	if liveCount == 0 {
		return domain.InvalidInput(
			apiv3.CodeEmptyRound,
			"This round has no active blocks to submit for review.",
			"Add or edit at least one block before marking the document ready.",
		)
	}
	return nil
}

func (r *ContentRepo) RedeliverDeck(ctx context.Context, deckID, byAgent int64, bySession *int64, now time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE decks
		SET state = 'ready', ready_at = $1, ready_by = $2, ready_session = $3
		WHERE id = $4
	`, now, byAgent, bySession, deckID); err != nil {
		return fmt.Errorf("mark deck %d ready: %w", deckID, err)
	}
	return nil
}

// Clear any prior filed or dismissed read state so every human reader sees
// the newly delivered round back in their inbox.
func clearDeckFiling(ctx context.Context, q Querier, deckID int64) error {
	if _, err := q.Exec(ctx, `
		UPDATE deck_reads
		SET filed_at = NULL, filed_comment = NULL, dismissed_at = NULL
		WHERE deck_id = $1
	`, deckID); err != nil {
		return fmt.Errorf("clear deck_reads filed state for deck %d: %w", deckID, err)
	}
	return nil
}

// deckWithCounts returns the deck with its block and file counts.
func (r *ContentRepo) deckWithCounts(ctx context.Context, q Querier, threadID, deckID int64) (domain.Deck, int, int, error) {
	var totalBlocks, totalFiles int
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE type = 'attachment')
		FROM blocks
		WHERE deck_id = $1 AND archived_at IS NULL
	`, deckID).Scan(&totalBlocks, &totalFiles); err != nil {
		return domain.Deck{}, 0, 0, fmt.Errorf("count deck %d blocks/files: %w", deckID, err)
	}

	updated, err := r.GetDeck(ctx, threadID, deckID, false)
	if err != nil {
		return domain.Deck{}, 0, 0, err
	}
	return updated, totalBlocks, totalFiles, nil
}

func (r *ContentRepo) WithdrawDeckReady(ctx context.Context, threadID, deckID int64) (domain.Deck, int, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	round, readyAt, err := lockDeckForWithdraw(ctx, q, threadID, deckID)
	if err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if err := refuseWithdrawOfOpenedDeck(ctx, q, deckID, readyAt); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if err := refuseWithdrawAfterVerdict(ctx, q, deckID, round); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if err := refuseWithdrawAfterHumanRemark(ctx, q, deckID, round); err != nil {
		return domain.Deck{}, 0, 0, err
	}
	if _, err := q.Exec(ctx, `
		UPDATE decks SET state = 'draft' WHERE id = $1
	`, deckID); err != nil {
		return domain.Deck{}, 0, 0, fmt.Errorf("withdraw deck %d ready state: %w", deckID, err)
	}
	return r.deckWithCounts(ctx, q, threadID, deckID)
}

// lockDeckForWithdraw locks the deck and returns its round and ready date.
func lockDeckForWithdraw(ctx context.Context, q Querier, threadID, deckID int64) (int, *time.Time, error) {
	var (
		state      string
		round      int
		readyAt    *time.Time
		archivedAt *time.Time
	)
	err := q.QueryRow(ctx, `
		SELECT d.state, d.round, d.ready_at, d.archived_at
		FROM decks d
		JOIN deck_threads dt ON dt.deck_id = d.id AND dt.thread_id = $2
		WHERE d.id = $1
		FOR UPDATE OF d
	`, deckID, threadID).Scan(&state, &round, &readyAt, &archivedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, domain.ErrNotFound
		}
		return 0, nil, fmt.Errorf("lock deck %d for withdraw: %w", deckID, err)
	}
	if archivedAt != nil {
		return 0, nil, domain.Conflict(
			apiv3.CodeDocumentArchived,
			"Cannot withdraw an archived document.",
			"Restore the document first.",
		)
	}
	if round <= 0 {
		round = 1
	}
	return round, readyAt, nil
}

func refuseWithdrawOfOpenedDeck(ctx context.Context, q Querier, deckID int64, readyAt *time.Time) error {
	if readyAt == nil {
		return nil
	}
	var opened bool
	if err := q.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM deck_reads
				WHERE deck_id = $1 AND opened_at IS NOT NULL AND opened_at > $2
			)
		`, deckID, *readyAt).Scan(&opened); err != nil {
		return fmt.Errorf("check deck_reads for withdraw: %w", err)
	}
	if opened {
		return domain.Conflict(
			apiv3.CodeReviewStarted,
			"Review has already started: a human has opened this document.",
			"Wait for the review to complete, then open the next round with your updates.",
		)
	}
	return nil
}

func refuseWithdrawAfterVerdict(ctx context.Context, q Querier, deckID int64, round int) error {
	var hasVerdict bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM block_versions bv
			JOIN blocks b ON b.id = bv.block_id
			WHERE b.deck_id = $1
			  AND bv.round = $2
			  AND bv.operation = 'status'
			  AND COALESCE(bv.status, '') NOT IN ('', 'to_review', 'a_voir')
		) OR EXISTS (
			SELECT 1
			FROM blocks b
			WHERE b.deck_id = $1
			  AND b.round = $2
			  AND b.archived_at IS NULL
			  AND COALESCE(b.status, '') NOT IN ('', 'to_review', 'a_voir')
		)
	`, deckID, round).Scan(&hasVerdict); err != nil {
		return fmt.Errorf("check verdicts for withdraw: %w", err)
	}
	if hasVerdict {
		return domain.Conflict(
			apiv3.CodeReviewStarted,
			"Review has already started: at least one block has a verdict in this round.",
			"Wait for the review to complete, then open the next round with your updates.",
		)
	}
	return nil
}

func refuseWithdrawAfterHumanRemark(ctx context.Context, q Querier, deckID int64, round int) error {
	var hasHumanRemark bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM block_remarks br
			JOIN agents a ON a.id = br.by_agent
			WHERE br.deck_id = $1
			  AND br.round = $2
			  AND a.agent_type = 'human'
		)
	`, deckID, round).Scan(&hasHumanRemark); err != nil {
		return fmt.Errorf("check human remarks for withdraw: %w", err)
	}
	if hasHumanRemark {
		return domain.Conflict(
			apiv3.CodeReviewStarted,
			"Review has already started: a human has commented on this round.",
			"Wait for the review to complete, then open the next round with your updates.",
		)
	}
	return nil
}
