package httpx

import (
	"time"

	"odea/server/internal/domain"
)

// EnrollmentJSON is the wire representation of a device-flow enrollment request.
type EnrollmentJSON struct {
	UserCode     string                 `json:"user_code"`
	Machine      string                 `json:"machine"`
	Account      string                 `json:"account"`
	Kind         domain.EnrollmentKind  `json:"kind"`
	State        domain.EnrollmentState `json:"state"`
	RequestedIP  *string                `json:"requested_ip"`
	RequestedAt  string                 `json:"requested_at"`
	ExpiresAt    string                 `json:"expires_at"`
	ExpiresInS   int                    `json:"expires_in_s"`
	PollsCount   int                    `json:"polls_count"`
	DecidedAt    *string                `json:"decided_at"`
	DecidedBy    string                 `json:"decided_by"`
	DecisionNote string                 `json:"decision_note"`
}

// EnrollmentToJSON converts a domain.Enrollment to its wire DTO.
func EnrollmentToJSON(e domain.Enrollment, now time.Time) EnrollmentJSON {
	expiresIn := int(e.ExpiresAt.Sub(now).Seconds())
	if expiresIn < 0 {
		expiresIn = 0
	}
	return EnrollmentJSON{
		UserCode:     e.UserCode,
		Machine:      e.MachineName,
		Account:      e.Account,
		Kind:         domain.EnrollmentKind(e.Kind),
		State:        domain.EnrollmentState(e.State),
		RequestedIP:  NullableStrPtr(e.RequestedIP),
		RequestedAt:  e.RequestedAt.UTC().Format(time.RFC3339Nano),
		ExpiresAt:    e.ExpiresAt.UTC().Format(time.RFC3339Nano),
		ExpiresInS:   expiresIn,
		PollsCount:   e.PollsCount,
		DecidedAt:    NullableTimeStr(e.DecidedAt),
		DecidedBy:    e.DecidedBy,
		DecisionNote: e.DecisionNote,
	}
}

// ForYouUnapprovedRepoJSON is one unapproved repository card in For You.
// requested_at is null when no spawn refusal has been recorded; tools and
// spaces are always [], never null.
type ForYouUnapprovedRepoJSON struct {
	ForYouItemContext
	AllSpaces   bool     `json:"all_spaces"`
	Key         string   `json:"key"`
	Machine     string   `json:"machine"`
	MachineID   int64    `json:"machine_id"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	RequestedAt *string  `json:"requested_at"`
	Spaces      []string `json:"spaces"`
	Tools       []string `json:"tools"`
}

// SpaceSet returns the project space membership of this unapproved repository card.
func (r ForYouUnapprovedRepoJSON) SpaceSet() domain.SpaceSet {
	return domain.SpaceSet{Keys: r.Spaces, AllSpaces: r.AllSpaces}
}
