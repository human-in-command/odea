package opencode

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var keyedProviders = map[string]string{
	"openrouter": "OPENROUTER_API_KEY",
	"kilo":       "KILO_API_KEY",
	"requesty":   "REQUESTY_API_KEY",
}

func managedAPIAccount(provider string) contract.AccountAccess {
	return contract.AccountAccess{
		ToolAccountID: 31, Provider: provider, AccountKey: provider + ":odea:1", AccountType: "api",
		AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	}
}

func TestLentKeyOfKeyedProviderReachesTheTurnAlone(t *testing.T) {
	const sample = "test-value-0123456789"
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	for _, variable := range keyedProviders {
		t.Setenv(variable, "inherited")
	}
	t.Setenv("ANTHROPIC_API_KEY", "inherited")
	t.Setenv("OPENAI_API_KEY", "inherited")
	for provider, variable := range keyedProviders {
		agent := newTestAgent()
		agent.Home, agent.Discarded = t.TempDir(), discardedEnv
		leased := contract.LeasedCredential{Secret: contract.NewAccountSecret(sample), Fingerprint: "fp-1"}
		env, err := agent.accessEnv("", nil, "worker", managedAPIAccount(provider), leased)
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if value, _ := envLookup(env, variable); value != sample {
			t.Errorf("%s: the turn has no lent key in %s", provider, variable)
		}
		for other := range keyedProviders {
			if other == provider {
				continue
			}
			if _, found := envLookup(env, keyedProviders[other]); found {
				t.Errorf("%s: %s reached the turn of %s", provider, keyedProviders[other], provider)
			}
		}
		if _, found := envLookup(env, "ANTHROPIC_API_KEY"); found {
			t.Errorf("%s: ANTHROPIC_API_KEY reached the turn", provider)
		}
		if _, found := envLookup(env, "OPENAI_API_KEY"); found {
			t.Errorf("%s: OPENAI_API_KEY reached the turn", provider)
		}
	}
}

func TestLentKeyOfKeyedProviderRefusedOverOpenCodesOwn(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	for provider := range keyedProviders {
		for path, body := range map[string]string{
			".local/share/opencode/auth.json": `{"` + provider + `":{"type":"api","key":"local"}}`,
			".config/opencode/opencode.json":  `{"provider":{"` + provider + `":{"options":{"apiKey":"{file:/k}"}}}}`,
		} {
			agent := newTestAgent()
			agent.Home = t.TempDir()
			target := filepath.Join(agent.Home, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := agent.accessEnv("", nil, "", managedAPIAccount(provider), contract.LeasedCredential{Secret: contract.NewAccountSecret("v")})
			var refusal *contract.CredentialRefusal
			if !errors.As(err, &refusal) {
				t.Errorf("%s with %s = %v, want a final refusal", provider, path, err)
			}
		}
	}
}

func TestKeyedProvidersAreDeclaredPerProcessAndKeptByTheTool(t *testing.T) {
	declared := (&Agent{}).AcceptedAccess()
	for provider := range keyedProviders {
		for _, want := range []apiv3.AcceptedAccess{
			{Provider: provider, AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryPerProcessEnv},
			{Provider: provider, AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryToolManaged},
		} {
			if !slices.Contains(declared, want) {
				t.Errorf("OpenCode does not declare %+v", want)
			}
		}
	}
}
