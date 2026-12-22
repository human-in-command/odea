package domain

import "strings"

// ResolveSessionAccountAtCreation returns the installation ID and unambiguous
// tool_account_id to bind when a session is declared. Multi-account
// installations leave the account nil until a concrete model is reported.
func ResolveSessionAccountAtCreation(inst Installation) (instID *int64, accountID *int64) {
	if inst.ID <= 0 {
		return nil, nil
	}
	id := inst.ID
	instID = &id
	accounts := distinctInstallationAccountIDs(inst.Accounts, inst.ToolAccountID)
	if len(accounts) == 1 {
		acc := accounts[0]
		return instID, &acc
	}
	return instID, nil
}

// ResolveSessionAccountFromInstallation resolves an unambiguous tool_account_id
// for model against an installation's bound accounts. It returns nil when model
// is empty or tool-chosen ("auto"/"default"), when multiple accounts declare the
// model, or when an unlisted model runs on a multi-account installation.
func ResolveSessionAccountFromInstallation(model string, accounts []InstallationAccount, legacyAccountID *int64) *int64 {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" || IsToolOwnPick(trimmed) {
		return nil
	}
	var matchedID int64
	matchCount := 0
	seenMatch := make(map[int64]bool, len(accounts))
	for _, ia := range accounts {
		if ia.ToolAccountID <= 0 || seenMatch[ia.ToolAccountID] {
			continue
		}
		for _, decl := range ExtractDeclaredModelIDsFromArray(ia.Models) {
			if strings.EqualFold(strings.TrimSpace(decl), trimmed) {
				seenMatch[ia.ToolAccountID] = true
				matchedID = ia.ToolAccountID
				matchCount++
				break
			}
		}
	}
	if matchCount > 1 {
		return nil
	}
	if matchCount == 1 {
		return &matchedID
	}
	distinct := distinctInstallationAccountIDs(accounts, legacyAccountID)
	if len(distinct) == 1 {
		return &distinct[0]
	}
	return nil
}

func distinctInstallationAccountIDs(accounts []InstallationAccount, legacyAccountID *int64) []int64 {
	seen := make(map[int64]bool, len(accounts)+1)
	out := make([]int64, 0, len(accounts)+1)
	for _, ia := range accounts {
		if ia.ToolAccountID > 0 && !seen[ia.ToolAccountID] {
			seen[ia.ToolAccountID] = true
			out = append(out, ia.ToolAccountID)
		}
	}
	if len(out) == 0 && legacyAccountID != nil && *legacyAccountID > 0 {
		out = append(out, *legacyAccountID)
	}
	return out
}
