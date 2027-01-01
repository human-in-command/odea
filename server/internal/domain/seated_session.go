package domain

type SeatedSession struct {
	SessionID    int64
	AgentID      int64
	Address      string
	OpenRequests int
}
