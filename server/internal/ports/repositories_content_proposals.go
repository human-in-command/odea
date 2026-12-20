package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ProposalDetailRecord holds a block proposal along with its decider name and
// base block version snapshot needed for diff rendering.
type ProposalDetailRecord struct {
	Proposal     domain.BlockProposal
	DeciderName  *string
	BlockVersion int
	BlockType    string
	BaseContent  *string
	BaseCaption  *string
}

// ProposalDecisionTarget holds the current lifecycle state and ownership of a
// proposal targeted by a reject or withdraw action.
type ProposalDecisionTarget struct {
	State      domain.ProposalState
	OwnerAgent int64
	ByAgent    int64
	ThreadID   int64
	Deck       LockedBlockDeck
}

// ContentProposalRepository reads proposal details and persists reject and
// withdraw decisions.
type ContentProposalRepository interface {
	GetProposalDetail(ctx context.Context, threadID, proposalID int64) (ProposalDetailRecord, error)
	GetProposalForReject(ctx context.Context, threadID, proposalID int64) (ProposalDecisionTarget, error)
	RejectBlockProposal(ctx context.Context, proposalID, agentID int64, sessionID *int64, now time.Time, reason *string) error
	GetProposalForWithdraw(ctx context.Context, threadID, proposalID int64) (ProposalDecisionTarget, error)
	WithdrawBlockProposal(ctx context.Context, proposalID, agentID int64, sessionID *int64, now time.Time) error
}
