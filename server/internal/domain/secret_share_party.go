package domain

type SecretShareParty struct {
	SessionID   int64
	OwnerUserID int64
	Open        bool
	InThread    bool
	ActsForTeam bool
}
