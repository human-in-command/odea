package opencode

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/providers"
	"odea/shared/apiv3"
)

func TestAnthropicAPIKeySessionEnvInjectionScrubbingAndMasking(t *testing.T) {
	rawKey := "sk-" + "ant-opencode-unit-key-00000000001"
	ambient := "sk-" + "ant-ambient-never-inherited-00001"
	t.Setenv("ANTHROPIC_API_KEY", ambient)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", ambient)
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "anthropic.key")
	if err := os.WriteFile(keyPath, []byte(rawKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var provider *providers.Anthropic
	for _, item := range providers.All(&config.MachineConfig{
		Accounts: map[string]*config.AccountConfig{"anthropic": {KeyFile: keyPath}},
	}, "") {
		if found, ok := item.(*providers.Anthropic); ok {
			provider = found
		}
	}
	if provider == nil || !provider.HasAPIAccounts() {
		t.Fatal("anthropic API key not discovered")
	}
	accountKey := providers.AnthropicAPIKeyFingerprint(rawKey)

	agent := newTestAgent()
	agent.Home = dir
	agent.Discarded = discardedEnv
	agent.WireAccountSecrets(
		func(_, key string) (contract.AccountSecret, error) { return provider.ResolveAccountSecret(key) },
		func(name string) bool { return name == "anthropic" },
	)

	apiEnv, err := agent.turnSessionEnv(nil, "worker", "anthropic", accountKey, string(apiv3.ToolAccountTypeAPI))
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := envLookup(apiEnv, "ANTHROPIC_API_KEY"); !ok || value != rawKey {
		t.Fatalf("API session did not receive its key (present=%v)", ok)
	}
	if _, ok := envLookup(apiEnv, "ANTHROPIC_AUTH_TOKEN"); ok {
		t.Fatal("API session inherited an ambient Anthropic auth token")
	}
	plainEnv, err := agent.turnSessionEnv(map[string]string{"ANTHROPIC_API_KEY": ambient}, "worker", "openrouter", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := envLookup(plainEnv, "ANTHROPIC_API_KEY"); ok {
		t.Fatal("non-API session inherited an Anthropic API key")
	}
	if _, ok := envLookup(plainEnv, "ANTHROPIC_AUTH_TOKEN"); ok {
		t.Fatal("non-API session inherited an Anthropic auth token")
	}
	if got := maskSecret("leak "+rawKey, rawKey); got == "leak "+rawKey {
		t.Fatal("secret not masked")
	}
}
