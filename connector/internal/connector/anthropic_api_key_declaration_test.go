package connector

import (
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type declaredAccountCatalog struct {
	contract.Tool
	models map[string][]contract.CatalogModel
}

func (c declaredAccountCatalog) CatalogModelsForAccount(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	return c.models[spec.AccountKey]
}

func TestAnthropicAPIAccountNeverWinsDefaultNorPrecedes(t *testing.T) {
	t.Parallel()
	apiModels := []contract.CatalogModel{
		{ID: "anthropic/claude-paid", Default: true},
		{ID: "shared/model", Label: "from api", Default: true},
	}
	catalog := declaredAccountCatalog{models: map[string][]contract.CatalogModel{
		"api":  apiModels,
		"free": {{ID: "shared/model", Label: "from subscription"}, {ID: "free/model", Default: true}},
	}}
	provider := stubAnthropicProvider{}
	accounts, perAccount := buildInstallationAccounts(catalog, []resolvedToolAccount{
		{provider: provider, key: "api", account: contract.LocalAccount{Provider: "anthropic", Type: string(apiv3.ToolAccountTypeAPI)}},
		{provider: provider, key: "free", account: contract.LocalAccount{Provider: "opencode", Type: "subscription"}},
	}, nil)

	merged := mergeCatalogModels(perAccount)
	if len(merged) != 3 || merged[0].Label != "from subscription" || merged[2].ID != "anthropic/claude-paid" {
		t.Fatalf("merged = %+v", merged)
	}
	for _, model := range merged {
		if model.Default != (model.ID == "free/model") {
			t.Fatalf("unexpected default: %+v", model)
		}
	}
	for _, model := range accounts[0].Models {
		if entry, ok := model.(CatalogModelEntry); ok && entry.Default {
			t.Fatalf("API account payload keeps a default: %+v", entry)
		}
	}
	if !apiModels[0].Default {
		t.Fatal("the tool's cached catalog must not be mutated")
	}
}

type stubAnthropicProvider struct{ contract.Provider }

func (stubAnthropicProvider) Name() string { return "anthropic" }
