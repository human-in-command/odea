package messaging

type ClosedSessionRequest struct {
	MessageID       int64
	AuthorAgentID   int64
	AuthorSessionID *int64
	AuthorAgentType string
}
