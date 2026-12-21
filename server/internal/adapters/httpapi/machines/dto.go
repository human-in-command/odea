package machines

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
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
		RequestedIP:  httpx.NullableStrPtr(e.RequestedIP),
		RequestedAt:  e.RequestedAt.UTC().Format(time.RFC3339Nano),
		ExpiresAt:    e.ExpiresAt.UTC().Format(time.RFC3339Nano),
		ExpiresInS:   expiresIn,
		PollsCount:   e.PollsCount,
		DecidedAt:    httpx.NullableTimeStr(e.DecidedAt),
		DecidedBy:    e.DecidedBy,
		DecisionNote: e.DecisionNote,
	}
}

// MachineRecordJSON is the wire representation of a machine entry in list views.
type MachineRecordJSON struct {
	ID             int64                      `json:"id"`
	Machine        string                     `json:"machine"`
	Name           string                     `json:"name"`
	Kind           domain.MachineKind         `json:"kind"`
	IsOperator     bool                       `json:"is_operator"`
	IsInterface    bool                       `json:"is_interface"`
	ActiveSessions int                        `json:"active_sessions"`
	CreatedAt      string                     `json:"created_at"`
	Retired        bool                       `json:"retired"`
	RetiredAt      *string                    `json:"retired_at"`
	ActiveToken    *AdminMachineTokenJSON     `json:"active_token"`
	Identities     []AdminMachineIdentityJSON `json:"identities"`
	MergedInto     *string                    `json:"merged_into"`
	Mine           *bool                      `json:"mine,omitempty"`
}

// MachineToJSON converts a domain.Machine to its wire DTO.
func MachineToJSON(m domain.Machine) MachineRecordJSON {
	return MachineRecordJSON{
		ID:             m.ID,
		Machine:        m.Name,
		Name:           m.Name,
		Kind:           domain.MachineKind(m.Kind),
		IsOperator:     m.IsOperator,
		IsInterface:    m.IsInterface,
		ActiveSessions: m.ActiveSession,
		CreatedAt:      m.CreatedAt.UTC().Format(time.RFC3339Nano),
		Retired:        m.RetiredAt != nil,
		RetiredAt:      httpx.NullableTimeStr(m.RetiredAt),
		ActiveToken:    nil,
		Identities:     []AdminMachineIdentityJSON{},
		MergedInto:     nil,
	}
}
