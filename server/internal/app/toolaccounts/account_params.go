package toolaccounts

import (
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"strings"
)

// actionAccount is the account metadata of a spawn action; an empty field is
// left out of its parameters.
type actionAccount struct {
	provider    string
	id          int64
	label       string
	key         string
	accountType string
	accessMode  domain.AccessMode
	custody     domain.CredentialCustody
	payer       domain.AllowancePayer
}

func actionAccountOf(targetAccountID *int64, chosenProvider string, accounts []domain.ToolAccount) actionAccount {
	var out actionAccount
	var resolved *domain.ToolAccount
	if targetAccountID != nil && *targetAccountID > 0 {
		out.id = *targetAccountID
		for i := range accounts {
			if accounts[i].ID == *targetAccountID {
				resolved = &accounts[i]
				break
			}
		}
	}
	out.provider = strings.ToLower(strings.TrimSpace(chosenProvider))
	if resolved == nil {
		return out
	}
	if out.provider == "" {
		out.provider = strings.ToLower(strings.TrimSpace(resolved.Provider))
	}
	out.label = strings.TrimSpace(resolved.Label)
	out.key = strings.TrimSpace(resolved.Key)
	out.accountType = strings.TrimSpace(resolved.Type)
	if resolved.CredentialCustody == domain.CredentialCustodyOdeaManaged {
		out.accessMode, out.custody = resolved.AccessMode, resolved.CredentialCustody
		out.payer = domain.AccountPayer(*resolved)
	}
	return out
}

func PopulateActionAccountParams(
	params *apiv3.SpawnParameters,
	targetAccountID *int64,
	chosenProvider string,
	accounts []domain.ToolAccount,
) {
	setSpawnAccount(params, actionAccountOf(targetAccountID, chosenProvider, accounts))
}

func setSpawnAccount(p *apiv3.SpawnParameters, a actionAccount) {
	p.Provider = a.provider
	p.ToolAccountID = a.id
	p.AccountLabel, p.AccountKey, p.AccountType = a.label, a.key, a.accountType
	p.AccessMode, p.CredentialCustody, p.Payer = a.accessMode, a.custody, a.payer
}
