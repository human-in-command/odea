package contract

// HoldsScopes: optional, without capability — what the living sessions of the
// tool hold among the systemd scopes: the scope names they recorded, and the
// processes that are theirs.
type HoldsScopes interface {
	HeldScopes() (names []string, pids []int)
}

// RunsSharedService: optional, without capability — the tool has a service
// shared by its sessions; argv says whether a process is that service.
type RunsSharedService interface {
	IsSharedService(argv []string) bool
}
