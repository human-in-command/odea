package ports

import "context"

// ProposalProposer identifies the author and target block of a block proposal.
type ProposalProposer struct {
	ByAgent   int64
	BySession *int64
	BlockID   int64
}

// ContentWarningRepository reads deck audience and proposal authorship for
// targeted notification decisions.
type ContentWarningRepository interface {
	GetBlockDeckAudience(ctx context.Context, threadID, blockID int64) (string, error)
	GetProposalProposer(ctx context.Context, threadID, proposalID int64) (ProposalProposer, error)
}
