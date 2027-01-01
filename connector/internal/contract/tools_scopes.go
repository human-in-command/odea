package contract

type HoldsScopes interface {
	HeldScopes() (names []string, pids []int)
}

type RunsSharedService interface {
	IsSharedService(argv []string) bool
}
