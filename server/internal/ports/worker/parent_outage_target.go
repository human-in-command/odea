package worker

type ParentOutageTarget struct {
	SessionID   int64
	AgentID     int64
	MachineID   int64
	OwnerUserID int64
}
