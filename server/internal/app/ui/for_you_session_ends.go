package ui

import (
	"context"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type ForYouSessionEnd struct {
	Row           uiports.UIForYouSessionEndRow
	State         domain.SessionEndCardState
	Step          domain.SessionEndStep
	Tool          string
	ThreadID      *int64
	ThreadSubject string
}

func (s *Service) ListForYouOwnerCards(ctx context.Context, userID int64) ([]ForYouSessionEnd, []ForYouSecretApproval, []uiports.UIForYouSubscriptionRequestRow, error) {
	if s.stores.ForYouOwnerCards == nil {
		return []ForYouSessionEnd{}, []ForYouSecretApproval{}, nil, nil
	}
	rows, approvalRows, entrustments, err := s.stores.ForYouOwnerCards.ListForYouOwnerCards(ctx, userID, s.clock.Now().UTC())
	if err != nil {
		return nil, nil, nil, err
	}
	sessionEnds, err := s.forYouSessionEndCards(ctx, userID, rows)
	return sessionEnds, forYouSecretApprovalCards(userID, approvalRows), entrustments, err
}

func (s *Service) forYouSessionEndCards(ctx context.Context, userID int64, rows []uiports.UIForYouSessionEndRow) ([]ForYouSessionEnd, error) {
	if len(rows) == 0 {
		return []ForYouSessionEnd{}, nil
	}
	sessionIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		sessionIDs = append(sessionIDs, row.SessionID)
	}
	_, sessionThreads, subjects, err := s.ListForYouItemThreads(ctx, userID, nil, sessionIDs)
	if err != nil {
		return nil, err
	}
	out := make([]ForYouSessionEnd, 0, len(rows))
	for _, row := range rows {
		step := domain.SessionEndStepOf(apiv3.ActionState(row.ConnectorStep))
		state, shown := domain.SessionEndCardOf(domain.SessionTerminationRequestState(row.RequestState), true, step)
		if !shown {
			continue
		}
		card := ForYouSessionEnd{
			Row:   row,
			State: state,
			Step:  step,
			Tool:  domain.InferSessionTool(row.Adapter, row.AgentType),
		}
		if threadID, ok := sessionThreads[row.SessionID]; ok {
			card.ThreadID = &threadID
			card.ThreadSubject = subjects[threadID]
		}
		out = append(out, card)
	}
	return out, nil
}
