package machines

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// EnrollmentJSON is the wire representation of a device-flow enrollment request.
type EnrollmentJSON = httpx.EnrollmentJSON

// EnrollmentToJSON converts a domain.Enrollment to its wire DTO.
var EnrollmentToJSON = httpx.EnrollmentToJSON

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
