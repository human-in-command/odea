package content

import (
	"context"

	"odea/server/internal/domain"
)

type SubmitBlockProposalInput struct {
	ThreadID         int64
	BlockID          int64
	Operation        string
	Content          *string
	Caption          *string
	Reason           *string
	VersionBase      int
	ApplyImmediately bool
	LoadThread       func(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error)
	LookupActor      func(ctx context.Context, actor domain.Actor) (agentID int64, sessionID *int64, name string, err error)
}

func (s *Service) SubmitBlockProposal(ctx context.Context, actor domain.Actor, input SubmitBlockProposalInput) (domain.BlockProposal, int64, []string, error) {
	if input.ApplyImmediately {
		if input.LoadThread != nil {
			if _, err := input.LoadThread(ctx, actor, input.ThreadID, true); err != nil {
				return domain.BlockProposal{}, 0, nil, err
			}
		}
		var humanAgentID int64
		if input.LookupActor != nil {
			agentID, _, _, err := input.LookupActor(ctx, actor)
			if err != nil {
				return domain.BlockProposal{}, 0, nil, err
			}
			humanAgentID = agentID
		}
		propID, woken, err := s.CorrectBlock(ctx, actor, CorrectBlockInput{
			ThreadID:     input.ThreadID,
			BlockID:      input.BlockID,
			HumanAgentID: humanAgentID,
			Operation:    input.Operation,
			Version:      input.VersionBase,
			Content:      input.Content,
			Caption:      input.Caption,
			Reason:       input.Reason,
		})
		return domain.BlockProposal{}, propID, woken, err
	}
	prop, woken, err := s.CreateBlockProposal(ctx, actor, input.ThreadID, input.BlockID, CreateBlockProposalInput{
		Operation:   input.Operation,
		Content:     input.Content,
		Caption:     input.Caption,
		Reason:      input.Reason,
		VersionBase: input.VersionBase,
	})
	return prop, prop.ID, woken, err
}
