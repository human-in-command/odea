package providers

import (
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools"
	"odea/shared/apiv3"
)

func servingTools(account contract.LocalAccount) string {
	return strings.Join(account.ServingTools(tools.All(machine.LocalePath(), nil, nil)), ",")
}

func TestServingToolsFollowTheCredential(t *testing.T) {
	api, plan := string(apiv3.ToolAccountTypeAPI), string(apiv3.ToolAccountTypeSubscription)
	for _, tc := range []struct {
		name    string
		account contract.LocalAccount
		want    string
	}{
		{"login", contract.LocalAccount{Provider: "anthropic", Type: plan, AccessMode: apiv3.AccessModeLogin}, "claude-code"},
		{"key held by the connector", contract.LocalAccount{Provider: "anthropic", Type: api, AccessMode: apiv3.AccessModeAPIKey}, "opencode,pi,dsh"},
		{"key held by its tool", contract.LocalAccount{Provider: "mistral", Type: plan, AccessMode: apiv3.AccessModeAPIKey}, "vibe"},
		{"key found by several tools", contract.LocalAccount{Provider: "openrouter", Type: plan, AccessMode: apiv3.AccessModeAPIKey}, "opencode,pi,dsh"},
		{"keyless", contract.LocalAccount{Provider: "opencode", Type: plan, AccessMode: apiv3.AccessModeKeyless}, "opencode"},
		{"cursor", contract.LocalAccount{Provider: "cursor", Type: plan, AccessMode: apiv3.AccessModeLogin}, "cursor-agent"},
		{"local server", contract.LocalAccount{Provider: "local", Type: "local", AccessMode: apiv3.AccessModeLocal}, "opencode,pi,dsh"},
		{"configuration wins", contract.LocalAccount{Provider: "xai", Type: plan, AccessMode: apiv3.AccessModeLogin, ConfiguredTools: []string{"pi"}}, "pi"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := servingTools(tc.account); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEveryToolDeclaresItsAccess(t *testing.T) {
	for _, tool := range tools.All(machine.LocalePath(), nil, nil) {
		declared, ok := tool.(contract.AccessCapabilities)
		if !ok {
			t.Errorf("%s declares no accepted access", tool.Name())
			continue
		}
		rules := declared.AcceptedAccess()
		if rules == nil || len(apiv3.NormalizeAcceptedAccess(rules)) != len(rules) {
			t.Errorf("%s: %v is nil or outside the closed lists", tool.Name(), rules)
		}
		injects := contract.CapabilitiesOf(tool, contract.LevelTool, contract.ScopeInstallation, nil)["odea/host.credential.inject"]
		_, yes := injects.(contract.Yes)
		handed := false
		for _, rule := range rules {
			handed = handed || rule.Delivery == apiv3.KeyDeliveryPerProcessEnv
		}
		if yes != handed {
			t.Errorf("%s: injects = %v, but its rules say %v", tool.Name(), yes, handed)
		}
	}
}

func TestOnlyALocalServerReadsSlots(t *testing.T) {
	slots := 2
	account := contract.LocalAccount{LocalStatus: &contract.LocalAccountStatus{MaxSlots: &slots}}
	for _, provider := range All(nil, "") {
		states := contract.CapabilitiesOf(provider, contract.LevelProvider, contract.ScopeAccount, account)
		if _, yes := states["odea/account.slots.read"].(contract.Yes); yes != (provider.Name() == DefaultLocalProviderID) {
			t.Errorf("%s: slots = %#v", provider.Name(), states["odea/account.slots.read"])
		}
		if _, yes := states["odea/account.balance.read"].(contract.Yes); yes {
			t.Errorf("%s declares a balance nothing reads", provider.Name())
		}
	}
}
