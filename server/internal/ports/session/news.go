package session

import "context"

type AgentNewsRepository interface {
	// Only the single caller that moves news_through gets claimed=true.
	ClaimAgentNews(ctx context.Context, sessionID int64, latest int) (through int, claimed bool, err error)
}
