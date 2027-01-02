package domain

type CrewRemovalSession struct {
	SessionID      int64
	ActionID       int64
	Seat           SeatKey
	SeatName       string
	CountsFor      SeatKey
	CountsForName  string
	Handle         string
	Role           string
	MachineName    string
	State          CrewRemovalSessionState
	MachineOffline bool
	OpenRequests   int
}
