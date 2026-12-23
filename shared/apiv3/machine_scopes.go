package apiv3

// ScopesState says whether a machine could list its systemd scopes.
type ScopesState string

// The closed list of scope listing states.
const (
	ScopesStateOK            ScopesState = "ok"
	ScopesStateNotApplicable ScopesState = "not_applicable" // no user systemd
	ScopesStateUnreadable    ScopesState = "unreadable"
)

// AllScopesStates returns the closed list of scope listing states.
func AllScopesStates() []ScopesState {
	return []ScopesState{ScopesStateOK, ScopesStateNotApplicable, ScopesStateUnreadable}
}

// ScopeKind says why a scope without a session of its own is there.
type ScopeKind string

// The closed list of ownerless scope kinds.
const (
	ScopeKindLeftover ScopeKind = "leftover"
	ScopeKindShared   ScopeKind = "shared" // holds the shared service of a tool
)

// AllScopeKinds returns the closed list of ownerless scope kinds.
func AllScopeKinds() []ScopeKind {
	return []ScopeKind{ScopeKindLeftover, ScopeKindShared}
}

// OwnerlessScope is a scope no living session owns. It carries no command line
// and no environment: only the name of its main process.
type OwnerlessScope struct {
	Name        string    `json:"name"`
	Kind        ScopeKind `json:"kind"`
	StartedAt   *string   `json:"started_at,omitempty"`
	MemoryBytes *int64    `json:"memory_bytes,omitempty"`
	Processes   int       `json:"processes"`
	MainProcess string    `json:"main_process"`
}

// MachineScopes is the ownerless scopes of a machine, as its connector last
// declared them.
type MachineScopes struct {
	State ScopesState      `json:"state"`
	Items []OwnerlessScope `json:"items"`
}
