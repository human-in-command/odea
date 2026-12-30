package session

import "context"

type AgentNewsRepository interface {
	// ClaimAgentNews moves the session's news_through up to latest. claimed is
	// true for the single caller that moved it; through is the value before.
	ClaimAgentNews(ctx context.Context, sessionID int64, latest int) (through int, claimed bool, err error)
}
