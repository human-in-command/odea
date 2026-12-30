package worker

type RequestFollowupTarget struct {
	AgentID   int64
	SessionID int64
	MachineID int64
	Address   string
}
