package apiv3

// EnrollmentKind is the kind of an enrollment request (machine/application).
type EnrollmentKind string

// Enrollment kinds.
const (
	EnrollmentKindMachine     EnrollmentKind = "machine"
	EnrollmentKindApplication EnrollmentKind = "application"
)

// AllEnrollmentKinds returns every enrollment kind.
func AllEnrollmentKinds() []EnrollmentKind {
	return []EnrollmentKind{EnrollmentKindMachine, EnrollmentKindApplication}
}

// Valid reports whether k is one of the closed list.
func (k EnrollmentKind) Valid() bool {
	switch k {
	case EnrollmentKindMachine, EnrollmentKindApplication:
		return true
	default:
		return false
	}
}

// EnrollRepoState is the verification state of a machine name or linked
// installation code on POST /api/v3/enroll/installation/verify.
type EnrollRepoState string

// Installation verification states.
const (
	EnrollRepoStateExists  EnrollRepoState = "exists"
	EnrollRepoStateFree    EnrollRepoState = "free"
	EnrollRepoStateLinked  EnrollRepoState = "linked"
	EnrollRepoStateRetired EnrollRepoState = "retired"
)

// AllEnrollRepoStates returns every installation verification state.
func AllEnrollRepoStates() []EnrollRepoState {
	return []EnrollRepoState{
		EnrollRepoStateExists,
		EnrollRepoStateFree,
		EnrollRepoStateLinked,
		EnrollRepoStateRetired,
	}
}

// Valid reports whether s is one of the closed list.
func (s EnrollRepoState) Valid() bool {
	switch s {
	case EnrollRepoStateExists, EnrollRepoStateFree, EnrollRepoStateLinked, EnrollRepoStateRetired:
		return true
	default:
		return false
	}
}

// EnrollResponse is returned by POST /api/v3/enroll when starting a short-code
// enrollment.
type EnrollResponse struct {
	UserCode     string         `json:"user_code"`
	DeviceCode   string         `json:"device_code"`
	Machine      string         `json:"machine"`
	Account      string         `json:"account"`
	Kind         EnrollmentKind `json:"kind"`
	Interval     int            `json:"interval"`
	ExpiresIn    int            `json:"expires_in"`
	Verification string         `json:"verification"`
}

// EnrollTokenResponse is returned by POST /api/v3/enroll/token once the short
// code has been approved.
type EnrollTokenResponse struct {
	Token    string         `json:"token"`
	Machine  string         `json:"machine"`
	Kind     EnrollmentKind `json:"kind"`
	Replaced bool           `json:"replaced"`
}

// InstallationEnrollResponse is returned by POST /api/v3/enroll/installation
// when exchanging a one-time installation code for a machine token.
type InstallationEnrollResponse struct {
	Token          string         `json:"token"`
	Machine        string         `json:"machine"`
	Kind           EnrollmentKind `json:"kind"`
	Replaced       bool           `json:"replaced"`
	PublicationKey string         `json:"publication_key"`
}

// InstallationVerifyResponse is returned by
// POST /api/v3/enroll/installation/verify.
type InstallationVerifyResponse struct {
	State      EnrollRepoState `json:"state"`
	Linked     *string         `json:"linked,omitempty"`
	MergedInto *string         `json:"merged_into,omitempty"`
}
