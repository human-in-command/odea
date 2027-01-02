package domain

type EndedSessionThreadContext struct {
	SessionID      int64
	AgentID        int64
	LineageID      int64
	HandedOver     bool
	CreatedBy      int64
	CreatedSession *int64
	MandateSession *int64
	Remaining      []SessionThreadPresence
}
