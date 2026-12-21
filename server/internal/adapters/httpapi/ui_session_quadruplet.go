package httpapi

import "odea/server/internal/domain"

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
