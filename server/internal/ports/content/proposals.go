package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ProposalDetailRecord struct {
	Proposal     domain.BlockProposal
	DeciderName  *string
	BlockVersion int
	BlockType    string
	BaseContent  *string
	BaseCaption  *string
}

type ProposalDecisionTarget struct {
	State      domain.ProposalState
	OwnerAgent int64
	ByAgent    int64
	ThreadID   int64
	Deck       LockedBlockDeck
}

type ProposalRepository interface {
	GetProposalDetail(ctx context.Context, threadID, proposalID int64) (ProposalDetailRecord, error)
	GetProposalForReject(ctx context.Context, threadID, proposalID int64) (ProposalDecisionTarget, error)
	RejectBlockProposal(ctx context.Context, proposalID, agentID int64, sessionID *int64, now time.Time, reason *string) error
	GetProposalForWithdraw(ctx context.Context, threadID, proposalID int64) (ProposalDecisionTarget, error)
	WithdrawBlockProposal(ctx context.Context, proposalID, agentID int64, sessionID *int64, now time.Time) error
}
