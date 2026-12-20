package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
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

// forYouFactorChangeJSON is an unseen change of sign-in method: a passkey added
// or removed.
type forYouFactorChangeJSON struct {
	Action  string                `json:"action"`
	At      string                `json:"at"`
	Browser *string               `json:"browser"`
	ID      int64                 `json:"id"`
	IP      *string               `json:"ip"`
	Kind    domain.AuthFactorKind `json:"kind"`
	Label   *string               `json:"label"`
	Origin  *string               `json:"origin"`
	Text    string                `json:"text"`
}

// forYouNewLogins lists the viewer's unseen sign-ins from a new address.
func (rt *Router) forYouNewLogins(ctx context.Context, userID int64) []forYouLoginJSON {
	out := make([]forYouLoginJSON, 0)
	if rt.deps.UI == nil {
		return out
	}
	rows, err := rt.deps.UI.ListForYouNewLogins(ctx, userID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, forYouLoginJSON{
			At:      row.At.UTC().Format(time.RFC3339Nano),
			Browser: optionalString(row.Browser),
			ID:      row.ID,
			IP:      optionalString(row.IP),
			Method:  optionalString(row.Method),
			NewIP:   row.NewIP,
			OK:      row.OK,
			Origin:  optionalString(row.Origin),
		})
	}
	return out
}

// forYouFactorChanges lists the viewer's unseen passkey additions and removals.
func (rt *Router) forYouFactorChanges(ctx context.Context, userID int64) []forYouFactorChangeJSON {
	out := make([]forYouFactorChangeJSON, 0)
	if rt.deps.UI == nil {
		return out
	}
	rows, err := rt.deps.UI.ListForYouFactorChanges(ctx, userID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		out = append(out, forYouFactorChangeJSON{
			Action:  row.Action,
			At:      row.At.UTC().Format(time.RFC3339Nano),
			Browser: optionalString(row.Browser),
			ID:      row.ID,
			IP:      optionalString(row.IP),
			Kind:    row.Kind,
			Label:   optionalString(row.Label),
			Origin:  optionalString(row.Origin),
			Text:    factorChangeText(row.Action, row.Label),
		})
	}
	return out
}

// factorChangeText words a passkey change for the card.
func factorChangeText(action, label string) string {
	text := "Sign-in method changed"
	switch action {
	case "added", "ajout":
		text = "Passkey added"
	case "removed", "retrait":
		text = "Passkey removed"
	}
	if label != "" {
		text += " (" + label + ")"
	}
	return text
}
