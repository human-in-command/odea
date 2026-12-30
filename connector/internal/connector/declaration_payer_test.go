package connector

import (
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type payerCatalog struct{ contract.Tool }

func (payerCatalog) CatalogModelsForAccount(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	if spec.FreeOnly() {
		return []contract.CatalogModel{{ID: "google/free"}}
	}
	return []contract.CatalogModel{{ID: "google/paid"}}
}

func TestFreeAccountAndPaidKeyDeclareTheirOwnModels(t *testing.T) {
	provider := stubAnthropicProvider{}
	accounts, _ := buildInstallationAccounts(payerCatalog{}, []resolvedToolAccount{
		{provider: provider, key: "free", account: contract.LocalAccount{
			Provider: "google", Type: "subscription", BillingTier: string(apiv3.BillingTierFree),
		}},
		{provider: provider, key: "paid", account: contract.LocalAccount{
			Provider: "google", Type: string(apiv3.ToolAccountTypeAPI), BillingTier: string(apiv3.BillingTierPaid),
		}},
	}, nil)
	want := map[string]string{"free": "google/free", "paid": "google/paid"}
	for _, account := range accounts {
		if len(account.Models) != 1 {
			t.Fatalf("%s: %+v", account.AccountKey, account.Models)
		}
		id, ok := account.Models[0].(string)
		if entry, described := account.Models[0].(CatalogModelEntry); described {
			id, ok = entry.ID, true
		}
		if !ok || id != want[account.AccountKey] {
			t.Errorf("%s: %+v", account.AccountKey, account.Models)
		}
	}
}
