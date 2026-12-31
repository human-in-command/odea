package content

import "context"

type ProposalProposer struct {
	ByAgent   int64
	BySession *int64
	BlockID   int64
}

type WarningRepository interface {
	GetBlockDeckAudience(ctx context.Context, threadID, blockID int64) (string, error)
	GetProposalProposer(ctx context.Context, threadID, proposalID int64) (ProposalProposer, error)
}
