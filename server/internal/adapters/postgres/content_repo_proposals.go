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

func (r *ContentRepo) GetProposalDetail(ctx context.Context, threadID, proposalID int64) (contentports.ProposalDetailRecord, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		rec           contentports.ProposalDetailRecord
		propKeyID     *string
		blockThreadID int64
		bvKeyID       *string
		authorName    string
		authorType    string
	)
	err := q.QueryRow(ctx, `
		SELECT p.id, p.block_id, p.deck_id, p.thread_id, p.operation, p.content, p.caption, p.reason,
		       p.version_base, p.state, p.by_agent, p.by_session, p.at,
		       p.decided_by, p.decided_at, p.decision_reason, p.result_version, p.content_key_id,
		       COALESCE(a.name, ''), COALESCE(a.agent_type, ''), ad.name,
		       b.version, b.type, b.thread_id, bv.content, bv.caption, bv.content_key_id
		FROM block_proposals p
		JOIN blocks b ON b.id = p.block_id
		JOIN deck_threads dt ON dt.deck_id = p.deck_id AND dt.thread_id = $2
		LEFT JOIN agents a ON a.id = p.by_agent
		LEFT JOIN agents ad ON ad.id = p.decided_by
		LEFT JOIN block_versions bv ON bv.block_id = p.block_id AND bv.version = p.version_base
		WHERE p.id = $1
	`, proposalID, threadID).Scan(
		&rec.Proposal.ID, &rec.Proposal.BlockID, &rec.Proposal.DeckID, &rec.Proposal.ThreadID,
		&rec.Proposal.Operation, &rec.Proposal.Content, &rec.Proposal.Caption, &rec.Proposal.Reason,
		&rec.Proposal.VersionBase, &rec.Proposal.State, &rec.Proposal.ByAgent, &rec.Proposal.BySession, &rec.Proposal.At,
		&rec.Proposal.DecidedBy, &rec.Proposal.DecidedAt, &rec.Proposal.DecisionReason, &rec.Proposal.ResultVersion, &propKeyID,
		&authorName, &authorType, &rec.DeciderName,
		&rec.BlockVersion, &rec.BlockType, &blockThreadID, &rec.BaseContent, &rec.BaseCaption, &bvKeyID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return rec, domain.ErrNotFound
		}
		return rec, fmt.Errorf("load proposal %d: %w", proposalID, err)
	}
	if err := r.decryptProposal(&rec.Proposal, propKeyID); err != nil {
		return rec, fmt.Errorf("decrypt proposal %d: %w", proposalID, err)
	}
	if rec.BaseContent, err = r.crypto.openOptText("block_versions", "content", blockThreadID, bvKeyID, rec.BaseContent); err != nil {
		return rec, fmt.Errorf("decrypt proposal %d base content: %w", proposalID, err)
	}
	if rec.BaseCaption, err = r.crypto.openOptText("block_versions", "caption", blockThreadID, bvKeyID, rec.BaseCaption); err != nil {
		return rec, fmt.Errorf("decrypt proposal %d base caption: %w", proposalID, err)
	}
	rec.Proposal.Author = domain.ActorIdentity{AgentID: rec.Proposal.ByAgent, Name: authorName, AgentType: authorType}
	return rec, nil
}

func (r *ContentRepo) GetProposalForReject(ctx context.Context, threadID, proposalID int64) (contentports.ProposalDecisionTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		state      string
		blkOwner   int64
		propThread int64
		deck       contentports.LockedBlockDeck
	)
	err := q.QueryRow(ctx, `
		SELECT p.state, b.owner_agent, p.thread_id,
		       dt.deck_id, d.thread_id, dt.is_origin, dt.access_mode, d.owner_agent
		FROM block_proposals p
		JOIN blocks b ON b.id = p.block_id
		JOIN decks d ON d.id = p.deck_id
		JOIN deck_threads dt ON dt.deck_id = p.deck_id AND dt.thread_id = $2
		WHERE p.id = $1
	`, proposalID, threadID).Scan(
		&state, &blkOwner, &propThread,
		&deck.DeckID, &deck.OriginID, &deck.IsOrigin, &deck.AccessMode, &deck.OwnerAgent,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contentports.ProposalDecisionTarget{}, domain.ErrNotFound
		}
		return contentports.ProposalDecisionTarget{}, fmt.Errorf("load proposal for reject: %w", err)
	}
	return contentports.ProposalDecisionTarget{
		State:      domain.ProposalState(state),
		OwnerAgent: blkOwner,
		ThreadID:   propThread,
		Deck:       deck,
	}, nil
}

func (r *ContentRepo) RejectBlockProposal(ctx context.Context, proposalID, agentID int64, sessionID *int64, now time.Time, reason *string) error {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		threadID int64
		content  *string
		caption  *string
		propRsn  *string
		oldKeyID *string
	)
	if err := querier.QueryRow(ctx, `
		SELECT thread_id, content, caption, reason, content_key_id
		FROM block_proposals
		WHERE id = $1
		FOR UPDATE
	`, proposalID).Scan(&threadID, &content, &caption, &propRsn, &oldKeyID); err != nil {
		return fmt.Errorf("load proposal %d for reject update: %w", proposalID, err)
	}
	var err error
	if content, err = r.crypto.openOptText("block_proposals", "content", threadID, oldKeyID, content); err != nil {
		return fmt.Errorf("decrypt proposal %d content: %w", proposalID, err)
	}
	if caption, err = r.crypto.openOptText("block_proposals", "caption", threadID, oldKeyID, caption); err != nil {
		return fmt.Errorf("decrypt proposal %d caption: %w", proposalID, err)
	}
	if propRsn, err = r.crypto.openOptText("block_proposals", "reason", threadID, oldKeyID, propRsn); err != nil {
		return fmt.Errorf("decrypt proposal %d reason: %w", proposalID, err)
	}
	sealedProp, err := r.crypto.sealProposal(threadID, content, caption, propRsn, reason)
	if err != nil {
		return fmt.Errorf("seal rejected proposal %d: %w", proposalID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE block_proposals
		SET state = 'rejected', decided_by = $1, decided_session = $2, decided_at = $3,
		    content = $4, caption = $5, reason = $6, decision_reason = $7, content_key_id = $8
		WHERE id = $9
	`, agentID, sessionID, now, sealedProp.content, sealedProp.caption, sealedProp.reason, sealedProp.decisionReason, sealedProp.keyID, proposalID); err != nil {
		return fmt.Errorf("reject proposal %d: %w", proposalID, err)
	}
	return nil
}

func (r *ContentRepo) GetProposalForWithdraw(ctx context.Context, threadID, proposalID int64) (contentports.ProposalDecisionTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		state   string
		byAgent int64
	)
	err := q.QueryRow(ctx, `
		SELECT p.state, p.by_agent
		FROM block_proposals p
		JOIN deck_threads dt ON dt.deck_id = p.deck_id AND dt.thread_id = $2
		WHERE p.id = $1
	`, proposalID, threadID).Scan(&state, &byAgent)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contentports.ProposalDecisionTarget{}, domain.ErrNotFound
		}
		return contentports.ProposalDecisionTarget{}, fmt.Errorf("load proposal for withdraw: %w", err)
	}
	return contentports.ProposalDecisionTarget{State: domain.ProposalState(state), ByAgent: byAgent}, nil
}

func (r *ContentRepo) WithdrawBlockProposal(ctx context.Context, proposalID, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE block_proposals
		SET state = 'withdrawn', decided_by = $1, decided_session = $2, decided_at = $3
		WHERE id = $4
	`, agentID, sessionID, now, proposalID); err != nil {
		return fmt.Errorf("withdraw proposal %d: %w", proposalID, err)
	}
	return nil
}
