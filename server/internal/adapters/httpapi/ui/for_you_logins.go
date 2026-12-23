package ui

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// forYouLoginJSON is an unseen sign-in from a new address. Fields follow the
// sorted JSON names, the order the former map encoder used.
type forYouLoginJSON struct {
	At      string  `json:"at"`
	Browser *string `json:"browser"`
	ID      int64   `json:"id"`
	IP      *string `json:"ip"`
	Method  *string `json:"method"`
	NewIP   bool    `json:"new_ip"`
	OK      bool    `json:"ok"`
	Origin  *string `json:"origin"`
}

// ForYouFactorChangeJSON is an unseen change of sign-in method: a passkey added
// or removed, or the personal code changed. The screen writes the sentence.
type ForYouFactorChangeJSON struct {
	Action  domain.AuthFactorAction `json:"action"`
	At      string                  `json:"at"`
	Browser *string                 `json:"browser"`
	ID      int64                   `json:"id"`
	IP      *string                 `json:"ip"`
	Kind    domain.AuthFactorKind   `json:"kind"`
	Label   *string                 `json:"label"`
	Origin  *string                 `json:"origin"`
}

// mapForYouNewLogins maps unseen sign-ins from a new address.
func mapForYouNewLogins(rows []uiports.UIForYouLoginRow) []forYouLoginJSON {
	out := make([]forYouLoginJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, forYouLoginJSON{
			At:      row.At.UTC().Format(time.RFC3339Nano),
			Browser: httpx.OptionalString(row.Browser),
			ID:      row.ID,
			IP:      httpx.OptionalString(row.IP),
			Method:  httpx.OptionalString(row.Method),
			NewIP:   row.NewIP,
			OK:      row.OK,
			Origin:  httpx.OptionalString(row.Origin),
		})
	}
	return out
}

// mapForYouFactorChanges maps unseen changes of sign-in method.
func mapForYouFactorChanges(rows []uiports.UIForYouFactorChangeRow) []ForYouFactorChangeJSON {
	out := make([]ForYouFactorChangeJSON, 0, len(rows))
	for _, row := range rows {
		out = append(out, ForYouFactorChangeJSON{
			Action:  row.Action,
			At:      row.At.UTC().Format(time.RFC3339Nano),
			Browser: httpx.OptionalString(row.Browser),
			ID:      row.ID,
			IP:      httpx.OptionalString(row.IP),
			Kind:    row.Kind,
			Label:   httpx.OptionalString(row.Label),
			Origin:  httpx.OptionalString(row.Origin),
		})
	}
	return out
}
