package domain

type StoppingSession struct {
	SessionID   int64
	CrewID      int64
	OwnerUserID int64
	Reason      string
}
