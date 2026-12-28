package domain

type ThreadRenameOutcome struct {
	Subject         string
	Goal            *string
	State           string
	Renamed         bool
	SystemMessageID int64
}
