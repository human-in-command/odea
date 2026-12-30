package content

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) feedbackAudience(ctx context.Context, actor domain.Actor, threadID, humanAgentID int64, deck domain.Deck, remarks []domain.BlockRemark) (domain.FeedbackAudience, error) {
	if s.stores.Breadcrumbs == nil {
		return domain.FeedbackAudience{}, nil
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deck.ID)
	if err != nil {
		return domain.FeedbackAudience{}, err
	}
	humans := s.LoadOperatorHumanAgentIDs(ctx, actor.UserID, humanAgentID)
	touched := domain.FeedbackTouchedPanels(deck, remarks, sends, humans)

	blocks := slices.Clone(deck.Blocks)
	if deck.Earlier != nil {
		for _, choice := range deck.Earlier.Choices {
			blocks = append(blocks, choice.Panel)
		}
	}
	lines := map[int64][]*int64{}
	author := func(agentID int64, sessionID *int64) (domain.FeedbackAuthor, error) {
		if slices.Contains(humans, agentID) {
			return domain.FeedbackAuthor{}, nil
		}
		return s.feedbackAuthor(ctx, threadID, agentID, sessionID, lines)
	}
	owner, err := author(deck.OwnerAgent, deck.CreatedSession)
	if err != nil {
		return domain.FeedbackAudience{}, err
	}
	panels := map[int64]domain.FeedbackAuthor{}
	for _, block := range blocks {
		if _, done := panels[block.ID]; done || (block.ArchivedAt != nil && !slices.Contains(touched, block.ID)) {
			continue
		}
		if panels[block.ID], err = author(block.CreatedBy, block.CreatedSession); err != nil {
			return domain.FeedbackAudience{}, err
		}
	}
	return domain.FeedbackAudience{Recipients: domain.FeedbackRecipients(owner, panels, touched), Touched: touched}, nil
}

func (s *Service) feedbackAuthor(ctx context.Context, threadID, agentID int64, sessionID *int64, lines map[int64][]*int64) (domain.FeedbackAuthor, error) {
	out := domain.FeedbackAuthor{AgentID: agentID, SessionID: sessionID, Lines: lines}
	if agentID <= 0 {
		return out, nil
	}
	agents := []int64{agentID}
	if sessionID != nil {
		chain, err := s.stores.Breadcrumbs.DoneSessionChain(ctx, *sessionID)
		if err != nil {
			return out, err
		}
		out.Chain = chain
		for _, link := range chain {
			agents = append(agents, link.AgentID)
		}
	}
	for _, id := range agents {
		if _, done := lines[id]; done {
			continue
		}
		taken, err := s.stores.Breadcrumbs.ListAgentThreadSessions(ctx, threadID, id)
		if err != nil {
			return out, err
		}
		lines[id] = taken
	}
	return out, nil
}

func wakeFeedbackAudience(
	ctx context.Context,
	threadID int64,
	audience domain.FeedbackAudience,
	wakeThread func(ctx context.Context, threadID int64),
	wakeLine func(ctx context.Context, threadID, sessionID int64),
) {
	if sessions, targeted := audience.SleepingLines(); targeted && wakeLine != nil {
		for _, sessionID := range sessions {
			wakeLine(ctx, threadID, sessionID)
		}
		return
	}
	if wakeThread != nil {
		wakeThread(ctx, threadID)
	}
}
