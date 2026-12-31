package domain

type AccountStanding struct {
	UserID          int64
	Login           string
	PlatformAdmin   bool
	State           OrgAccountState
	AwaitsFirstCode bool
	Kind            AccountKind
}
