package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func (r *ContentRepo) ListDeckRemarkThreadIDs(ctx context.Context, deckID int64) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	tidRows, err := q.Query(ctx, `
		SELECT DISTINCT thread_id FROM block_remarks WHERE deck_id = $1
	`, deckID)
	if err != nil {
		return nil, fmt.Errorf("list deck remark threads %d: %w", deckID, err)
	}
	defer tidRows.Close()
	var candidateTIDs []int64
	for tidRows.Next() {
		var tid int64
		if scanErr := tidRows.Scan(&tid); scanErr == nil {
			candidateTIDs = append(candidateTIDs, tid)
		}
	}
	return candidateTIDs, nil
}

func (r *ContentRepo) CountDeckRemarksByThreads(ctx context.Context, deckID int64, threadIDs []int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var total int
	err := q.QueryRow(ctx, `
		SELECT COUNT(*) FROM block_remarks WHERE deck_id = $1 AND thread_id = ANY($2::bigint[])
	`, deckID, threadIDs).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count deck remarks %d: %w", deckID, err)
	}
	return total, nil
}

func (r *ContentRepo) ListDeckRemarkItems(ctx context.Context, deckID int64, threadIDs []int64, afterID int64, limit int) ([]contentports.DeckRemarkRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT
			br.id, br.block_id, br.thread_id, br.body, br.at, br.anchor, br.anchor_version, br.content_key_id,
			br.resolved_at, br.resolved_by,
			a.id, a.name, m.name, a.agent_type, a.repo,
			br.by_session, s.code, s.role,
			b.version
		FROM block_remarks br
		JOIN agents a ON a.id = br.by_agent
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = br.by_session
		LEFT JOIN blocks b ON b.id = br.block_id
		WHERE br.deck_id = $1 AND br.thread_id = ANY($2::bigint[]) AND br.id > $3
		ORDER BY br.id ASC
		LIMIT $4
	`, deckID, threadIDs, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list deck remarks %d: %w", deckID, err)
	}
	defer rows.Close()

	items := make([]contentports.DeckRemarkRow, 0)
	for rows.Next() {
		var (
			row         contentports.DeckRemarkRow
			keyID       *string
			resolvedBy  *string
			sessionCode *string
			sessionRole *string
		)
		if err := rows.Scan(
			&row.Remark.ID, &row.Remark.BlockID, &row.Remark.ThreadID, &row.Remark.Body, &row.Remark.At, &row.Remark.Anchor, &row.Remark.AnchorVersion, &keyID,
			&row.Remark.ResolvedAt, &resolvedBy,
			&row.Remark.Author.AgentID, &row.Remark.Author.Name, &row.Remark.Author.Machine, &row.Remark.Author.AgentType, &row.Remark.Author.Repo,
			&row.Remark.Author.SessionID, &sessionCode, &sessionRole,
			&row.BlockVersion,
		); err != nil {
			return nil, fmt.Errorf("scan deck remark: %w", err)
		}
		if row.Remark.Body, err = r.crypto.openText("block_remarks", "body", row.Remark.ThreadID, keyID, row.Remark.Body); err != nil {
			return nil, fmt.Errorf("decrypt deck remark %d body: %w", row.Remark.ID, err)
		}
		if row.Remark.Anchor, err = r.crypto.openOptJSON("block_remarks", "anchor", row.Remark.ThreadID, keyID, row.Remark.Anchor); err != nil {
			return nil, fmt.Errorf("decrypt deck remark %d anchor: %w", row.Remark.ID, err)
		}
		if resolvedBy != nil {
			row.Remark.ResolvedBy = *resolvedBy
		}
		if sessionCode != nil {
			row.Remark.Author.SessionCode = *sessionCode
		}
		if sessionRole != nil {
			row.Remark.Author.SessionRole = *sessionRole
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deck remarks: %w", err)
	}
	return items, nil
}

func (r *ContentRepo) InsertDeckGlobalRemark(ctx context.Context, deckID, threadID int64, round int, body string, byAgent int64, bySession *int64, at time.Time) (int64, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	sealedBody, keyID, err := r.crypto.sealText("block_remarks", "body", threadID, body)
	if err != nil {
		return 0, 0, fmt.Errorf("seal deck global remark body: %w", err)
	}
	var (
		remarkID    int64
		remarkRound int
	)
	err = q.QueryRow(ctx, `
		INSERT INTO block_remarks (block_id, deck_id, thread_id, round, body, by_agent, by_session, at, content_key_id)
		VALUES (NULL, $1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, round
	`, deckID, threadID, round, sealedBody, byAgent, bySession, at, keyID).Scan(&remarkID, &remarkRound)
	if err != nil {
		return 0, 0, fmt.Errorf("insert deck global remark: %w", err)
	}
	return remarkID, remarkRound, nil
}

func (r *ContentRepo) GetAgentIdentity(ctx context.Context, agentID int64) (domain.ActorIdentity, error) {
	q := QuerierFromContext(ctx, r.pool)
	var author domain.ActorIdentity
	err := q.QueryRow(ctx, `
		SELECT a.id, a.name, m.name, a.agent_type, a.repo
		FROM agents a JOIN machines m ON m.id = a.machine_id
		WHERE a.id = $1
	`, agentID).Scan(&author.AgentID, &author.Name, &author.Machine, &author.AgentType, &author.Repo)
	if err != nil {
		return domain.ActorIdentity{}, err
	}
	return author, nil
}

func (r *ContentRepo) GetParentBlockRemarkAnchor(ctx context.Context, remarkID, blockID int64) (int64, []byte, *int, bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		parentThreadID      int64
		parentAnchor        []byte
		parentAnchorVersion *int
		keyID               *string
	)
	err := q.QueryRow(ctx, `
		SELECT thread_id, anchor, anchor_version, content_key_id
		FROM block_remarks
		WHERE id = $1 AND block_id = $2
	`, remarkID, blockID).Scan(&parentThreadID, &parentAnchor, &parentAnchorVersion, &keyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, nil, false, nil
		}
		return 0, nil, nil, false, err
	}
	if parentAnchor, err = r.crypto.openOptJSON("block_remarks", "anchor", parentThreadID, keyID, parentAnchor); err != nil {
		return 0, nil, nil, false, fmt.Errorf("decrypt parent remark %d anchor: %w", remarkID, err)
	}
	trimmed := bytes.TrimSpace(parentAnchor)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0, nil, nil, false, nil
	}
	return parentThreadID, trimmed, parentAnchorVersion, true, nil
}

func (r *ContentRepo) ListOpenHumanDeckRemarks(ctx context.Context, deckID, threadID int64, humanAgentIDs []int64) ([]domain.BlockRemark, error) {
	if len(humanAgentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	allMyRemarks := make([]domain.BlockRemark, 0)
	rRows, rErr := q.Query(ctx, `
		SELECT id, block_id, deck_id, thread_id, round, body, by_agent, at, anchor, anchor_version, content_key_id
		FROM block_remarks
		WHERE deck_id = $1 AND thread_id = $2 AND resolved_at IS NULL AND by_agent = ANY($3)
		ORDER BY id ASC
	`, deckID, threadID, humanAgentIDs)
	if rErr != nil {
		return nil, fmt.Errorf("load human remarks: %w", rErr)
	}
	defer rRows.Close()
	for rRows.Next() {
		var (
			rm    domain.BlockRemark
			keyID *string
		)
		if scanErr := rRows.Scan(&rm.ID, &rm.BlockID, &rm.DeckID, &rm.ThreadID, &rm.Round, &rm.Body, &rm.ByAgent, &rm.At, &rm.Anchor, &rm.AnchorVersion, &keyID); scanErr != nil {
			return nil, fmt.Errorf("scan human remark: %w", scanErr)
		}
		var err error
		if rm.Body, err = r.crypto.openText("block_remarks", "body", rm.ThreadID, keyID, rm.Body); err != nil {
			return nil, fmt.Errorf("decrypt human remark %d body: %w", rm.ID, err)
		}
		if rm.Anchor, err = r.crypto.openOptJSON("block_remarks", "anchor", rm.ThreadID, keyID, rm.Anchor); err != nil {
			return nil, fmt.Errorf("decrypt human remark %d anchor: %w", rm.ID, err)
		}
		allMyRemarks = append(allMyRemarks, rm)
	}
	return allMyRemarks, rRows.Err()
}
