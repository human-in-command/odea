package connector

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// toolSubscriptions: tool -> a fingerprint of the account it runs on, for the tools whose
// account is known for sure (one account, not excluded). Odea shares the models of a tool
// between the machines of one subscription; the account's identifier itself stays here. A
// tool whose models the user set in this machine's configuration is left out by the caller:
// that list is a choice.
func (c *Connector) toolSubscriptions() map[string]string {
	subs, _ := c.toolSubscriptionData()
	return subs
}

type resolvedToolAccount struct {
	provider contract.Provider
	account  contract.LocalAccount
	key      string
}

// toolSubscriptionData: the fingerprints above, and tool -> the provider of
// the account it runs on when every account serving it agrees on the provider
// (several accounts of one provider still name it). The provider is declared
// with the installation so Odea binds it to that provider's account, even
// when it is not the tool's native provider.
func (c *Connector) toolSubscriptionData() (map[string]string, map[string]string) {
	return c.toolSubscriptionDataFrom(c.accounts())
}

func (c *Connector) toolSubscriptionDataFrom(accounts []machineAccount) (map[string]string, map[string]string) {
	keys := map[string]string{}
	several := map[string]bool{}
	providers := map[string]string{}
	severalProviders := map[string]bool{}
	for _, x := range accounts {
		key := c.AccountKey(x.f, x.c)
		if key == "" || c.accountState(x.f, x.c) == "excluded" {
			continue
		}
		for _, tool := range x.c.ServingTools(c.Tools) {
			if k, ok := keys[tool]; ok && k != key {
				several[tool] = true
			}
			keys[tool] = key
			if x.c.Provider != "" {
				if p, ok := providers[tool]; ok && p != x.c.Provider {
					severalProviders[tool] = true
				}
				providers[tool] = x.c.Provider
			}
		}
	}
	out := map[string]string{}
	for tool, key := range keys {
		if !several[tool] {
			sum := sha256.Sum256([]byte(key))
			out[tool] = hex.EncodeToString(sum[:8])
		}
	}
	for tool := range severalProviders {
		delete(providers, tool)
	}
	return out, providers
}

// toolAccountsMap groups non-excluded machine accounts with stable identifiers
// by the tool names they serve.
func (c *Connector) toolAccountsMap(accounts []machineAccount) map[string][]resolvedToolAccount {
	out := map[string][]resolvedToolAccount{}
	for _, x := range accounts {
		key := c.AccountKey(x.f, x.c)
		if key == "" || c.accountState(x.f, x.c) == "excluded" {
			continue
		}
		for _, tool := range x.c.ServingTools(c.Tools) {
			out[tool] = append(out[tool], resolvedToolAccount{
				provider: x.f,
				account:  x.c,
				key:      key,
			})
		}
	}
	return out
}

// mergeCatalogModels merges per-account model lists into a single deduplicated
// installation catalog capped at contract.MaxModels.
func mergeCatalogModels(lists [][]contract.CatalogModel) []contract.CatalogModel {
	var out []contract.CatalogModel
	seen := map[string]bool{}
	for _, l := range lists {
		for _, m := range l {
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			out = append(out, m)
			if len(out) >= contract.MaxModels {
				return out
			}
		}
	}
	return out
}

func applyLocalAccountStatus(entry *InstallationAccountPayload, st *contract.LocalAccountStatus) {
	if st == nil {
		return
	}
	entry.Available = ptrBool(st.Available)
	if st.Status != "" {
		entry.Status = st.Status
	}
	if st.Warm != nil {
		w := *st.Warm
		entry.Warm = &w
	}
	if st.MaxSlots != nil && *st.MaxSlots > 0 {
		mx := *st.MaxSlots
		entry.MaxSlots = &mx
	}
	if st.AvailableSlots != nil && *st.AvailableSlots >= 0 {
		av := *st.AvailableSlots
		entry.AvailableSlots = &av
	}
}

func buildInstallationAccountEntry(
	ra resolvedToolAccount,
	accountCat contract.AccountModelCatalog,
	hasAccountCat bool,
	multiCat contract.MultiAccountCatalog,
	hasMultiCat, singleAccount bool,
	fallbackModels []contract.CatalogModel,
) (InstallationAccountPayload, []contract.CatalogModel) {
	prov := cmp.Or(strings.TrimSpace(ra.account.Provider), strings.TrimSpace(ra.provider.Name()))
	accType := cmp.Or(strings.TrimSpace(ra.account.Type), "subscription")
	entry := InstallationAccountPayload{
		Provider:     prov,
		AccountKey:   ra.key,
		AccountLabel: ra.account.Label,
		AccountType:  accType,
		BillingTier:  strings.TrimSpace(ra.account.BillingTier),
	}
	var accModels []contract.CatalogModel
	switch {
	case len(ra.account.Models) > 0:
		accModels = ra.account.Models
	case hasAccountCat:
		accModels = accountCat.CatalogModelsForAccount(prov, ra.key, accType)
	case hasMultiCat:
		accModels = multiCat.CatalogModelsFor(prov)
	case singleAccount && len(fallbackModels) > 0:
		accModels = fallbackModels
	}
	if isAPIAccountType(accType) {
		accModels = withoutDefaultModel(accModels)
	}
	if len(accModels) > 0 {
		entry.Models = modelsView(accModels)
	}
	applyLocalAccountStatus(&entry, ra.account.LocalStatus)
	return entry, accModels
}

func isAPIAccountType(accountType string) bool {
	return strings.EqualFold(strings.TrimSpace(accountType), string(apiv3.ToolAccountTypeAPI))
}

// withoutDefaultModel copies an API account's models with none marked as the
// default: an API key is only used when explicitly asked for.
func withoutDefaultModel(models []contract.CatalogModel) []contract.CatalogModel {
	out := slices.Clone(models)
	for index := range out {
		out[index].Default = false
	}
	return out
}

// buildInstallationAccounts builds the `accounts[]` payload expected by
// PUT /api/v3/connector/installations (#462), including per-account model
// catalogs and local capacity/readiness metadata. The catalogs of API accounts
// come last, so that they never precede the others once merged.
func buildInstallationAccounts(tool contract.Tool, toolAccounts []resolvedToolAccount, fallbackModels []contract.CatalogModel) ([]InstallationAccountPayload, [][]contract.CatalogModel) {
	if len(toolAccounts) == 0 {
		return nil, nil
	}
	accountCat, hasAccountCat := tool.(contract.AccountModelCatalog)
	multiCat, hasMultiCat := tool.(contract.MultiAccountCatalog)
	out := make([]InstallationAccountPayload, 0, len(toolAccounts))
	perAccountModels := make([][]contract.CatalogModel, 0, len(toolAccounts))
	var apiAccountModels [][]contract.CatalogModel
	single := len(toolAccounts) == 1
	for _, ra := range toolAccounts {
		entry, accModels := buildInstallationAccountEntry(ra, accountCat, hasAccountCat, multiCat, hasMultiCat, single, fallbackModels)
		switch {
		case len(accModels) == 0:
		case isAPIAccountType(entry.AccountType):
			apiAccountModels = append(apiAccountModels, accModels)
		default:
			perAccountModels = append(perAccountModels, accModels)
		}
		out = append(out, entry)
	}
	return out, append(perAccountModels, apiAccountModels...)
}
