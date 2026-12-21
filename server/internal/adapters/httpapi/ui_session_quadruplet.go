package httpapi

import (
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// launchOfferAccountJSON is one linked tool account on a launch offer.
// models is always [] (never null).
type launchOfferAccountJSON struct {
	IsDefault     bool     `json:"is_default"`
	Label         string   `json:"label"`
	Models        []string `json:"models"`
	Provider      string   `json:"provider"`
	ToolAccountID int64    `json:"tool_account_id"`
}

// buildLaunchOfferAccounts projects an installation's linked accounts (with
// their per-account model lists) for the UI launch and handoff pickers.
func buildLaunchOfferAccounts(inst domain.Installation) []launchOfferAccountJSON {
	if len(inst.Accounts) == 0 {
		return nil
	}
	out := make([]launchOfferAccountJSON, 0, len(inst.Accounts))
	for _, ia := range inst.Accounts {
		models := domain.ExtractDeclaredModelIDsFromArray(ia.Models)
		if models == nil {
			models = []string{}
		}
		out = append(out, launchOfferAccountJSON{
			IsDefault:     ia.IsDefault,
			Label:         ia.Label,
			Models:        models,
			Provider:      ia.Provider,
			ToolAccountID: ia.ToolAccountID,
		})
	}
	return out
}

// applySessionRuntimeToIdent copies session code, role, model, and subscription
// fields from a sessionRuntimeRow onto an agentIdentityRow when sid is present.
func applySessionRuntimeToIdent(ident *httpx.AgentIdentityRow, sid *int64, sessMap map[int64]httpx.SessionRuntimeRow) {
	if ident == nil || sid == nil {
		return
	}
	ident.SessionID = sid
	si, ok := sessMap[*sid]
	if !ok {
		return
	}
	if si.Code != "" {
		c := si.Code
		ident.SessionCode = &c
	}
	if si.Role != "" {
		r := si.Role
		ident.SessionRole = &r
	}
	ident.Model = si.Model
	ident.ToolAccountID = si.ToolAccountID
	ident.AccountProvider = si.Provider
	ident.AccountLabel = si.AccountLabel
}

// copyLaunchAccountMeta copies provider and account_label from an action's
// parameters to the top-level launch response when present.
func copyLaunchAccountMeta(out *launchResultJSON, actObj *apiv3.Action) {
	if out == nil || actObj == nil {
		return
	}
	params, ok := decodeJSONObjectMap(actObj.Parameters)
	if !ok {
		return
	}
	if p := rawMapString(params, "provider"); strings.TrimSpace(p) != "" {
		provider := strings.TrimSpace(p)
		out.Provider = &provider
	}
	if l := rawMapString(params, "account_label"); strings.TrimSpace(l) != "" {
		label := strings.TrimSpace(l)
		out.AccountLabel = &label
	}
}
