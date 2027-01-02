package opencode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestFreeAndPaidAccountsOfOneProviderKeepTheirOwnCatalog(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(bin, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	calls := 0
	agent := newTestAgent()
	agent.Conf = &config.ToolConfig{}
	agent.Candidates = func() []string { return []string{bin} }
	agent.readModels = func(string, string) (string, error) {
		calls++
		return "openrouter/vendor/paid\n{\n  \"cost\": {\"input\": 1, \"output\": 2},\n  \"limit\": {\"context\": 128000},\n  \"capabilities\": {\"toolcall\": true}\n}\n" +
			"openrouter/vendor/open:free\n{\n  \"cost\": {\"input\": 0, \"output\": 0},\n  \"limit\": {\"context\": 128000},\n  \"capabilities\": {\"toolcall\": true}\n}\n", nil
	}
	ids := func(payer apiv3.AllowancePayer) []string {
		var out []string
		for _, model := range agent.CatalogModelsForAccount(contract.AccountCatalogSpec{Provider: "openrouter", Payer: payer}) {
			out = append(out, model.ID)
		}
		return out
	}
	free := []string{"openrouter/vendor/open:free"}
	paid := []string{"openrouter/vendor/open:free", "openrouter/vendor/paid"}
	if got := ids(apiv3.AllowancePayerFree); !slices.Equal(got, free) {
		t.Fatalf("free account: %v", got)
	}
	if got := ids(apiv3.AllowancePayerPaid); !slices.Equal(got, paid) {
		t.Fatalf("paid account: %v", got)
	}
	if got := ids(""); !slices.Equal(got, free) {
		t.Fatalf("unknown payer: %v", got)
	}
	if calls != 1 {
		t.Fatalf("CLI read %d times", calls)
	}
}
