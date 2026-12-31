package providers

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/testhome"
	"odea/shared/apiv3"
)

const testAnthropicKey = "sk-" + "ant-unit-test-key-000000000000001"

func TestAnthropicAPIKeyDefaultFileWithoutOAuth(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writePrivateKeyFile(t, dir, ".odea/anthropic-api.key", testAnthropicKey+"\n", 0o600)
	provider := &Anthropic{
		home: dir,
		fetchJSON: func(string, map[string]string) ([]byte, error) {
			t.Fatal("the OAuth usage API must never be called for an API account")
			return nil, nil
		},
	}
	accounts := provider.apiMachineAccounts()
	if len(accounts) != 1 {
		t.Fatalf("accounts = %+v", accounts)
	}
	account := accounts[0]
	key := provider.Identifier(account)
	if !strings.HasPrefix(key, "anthropic:api:") || len(key) != len("anthropic:api:")+16 || key != AnthropicAPIKeyFingerprint(testAnthropicKey) {
		t.Fatalf("identifier = %q", key)
	}
	if account.Label != "Anthropic API" || account.Type != string(apiv3.ToolAccountTypeAPI) ||
		account.BillingTier != string(apiv3.BillingTierPaid) || servingTools(account) != "opencode,pi,dsh" {
		t.Fatalf("account = %+v", account)
	}
	_, err := provider.ReadQuotas(account)
	var failure *contract.Failure
	if !errors.As(err, &failure) || failure.Code != apiv3.QuotaReadNoEndpoint {
		t.Fatalf("ReadQuotas err = %v", err)
	}
	if code := provider.ReadQuotasConditionCode(account); code != apiv3.QuotaReadNoEndpoint {
		t.Fatalf("condition code = %q", code)
	}
	secret, err := provider.ResolveAccountSecret(key)
	if err != nil || secret.Reveal() != testAnthropicKey {
		t.Fatalf("ResolveAccountSecret err = %v", err)
	}
}

func TestAnthropicKeysOnlySectionDeclaresNoSubscription(t *testing.T) {
	dir := t.TempDir()
	testhome.Set(t, dir)
	path := writePrivateKeyFile(t, dir, "work.key", testAnthropicKey, 0o600)
	provider := &Anthropic{home: dir, conf: &config.AccountConfig{KeyFile: path, Label: testAnthropicKey}}
	accounts, err := provider.MachineAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Label != "Anthropic API" {
		t.Fatalf("a raw key used as label must be replaced: %+v", accounts)
	}
}

func TestAnthropicSubscriptionKeepsItsSectionLabel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	credentials := writePrivateKeyFile(t, dir, "credentials.json", "{}", 0o600)
	keyPath := writePrivateKeyFile(t, dir, "work.key", testAnthropicKey, 0o600)
	provider := &Anthropic{home: dir, login: fakeLoginReader{}, conf: &config.AccountConfig{
		Credentials: credentials, KeyFile: keyPath, Label: "Claude Max", Tools: []string{"claude-code"},
	}}
	accounts, err := provider.MachineAccounts()
	if err != nil || len(accounts) != 2 {
		t.Fatalf("accounts = %+v err=%v", accounts, err)
	}
	if accounts[0].Type != "subscription" || accounts[0].Label != "Claude Max" {
		t.Fatalf("subscription = %+v", accounts[0])
	}
	if accounts[1].Label != "Anthropic API" || servingTools(accounts[1]) != "opencode,pi,dsh" {
		t.Fatalf("api account = %+v", accounts[1])
	}
}

func TestAnthropicAPIKeyUnsafeFileIsAnAuthFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writePrivateKeyFile(t, dir, "work.key", testAnthropicKey, 0o600)
	provider := &Anthropic{home: dir, conf: &config.AccountConfig{KeyFiles: []*config.AccountConfig{{KeyFile: path}}}}
	account := provider.apiMachineAccounts()[0]
	var err error
	if runtime.GOOS == "windows" {
		err = os.Remove(path)
	} else {
		err = os.Chmod(path, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	if code := provider.ReadQuotasConditionCode(account); code != apiv3.QuotaReadAuthFailed {
		t.Fatalf("condition code = %q", code)
	}
	_, err = provider.ResolveAccountSecret(provider.Identifier(account))
	if err == nil || strings.Contains(err.Error(), testAnthropicKey) || !strings.Contains(err.Error(), "Anthropic API key") {
		t.Fatalf("ResolveAccountSecret err = %v", err)
	}
}

func TestAnthropicKeysOnlySectionLeavesTheOAuthSubscriptionAlone(t *testing.T) {
	dir := t.TempDir()
	testhome.Set(t, dir)
	writePrivateKeyFile(t, dir, ".claude/.credentials.json", "{}", 0o600)
	keyPath := writePrivateKeyFile(t, dir, "work.key", testAnthropicKey, 0o600)
	provider := &Anthropic{home: dir, login: fakeLoginReader{}, conf: &config.AccountConfig{
		KeyFile: keyPath, Label: "Work key", Tools: []string{"pi", "opencode"},
	}}
	accounts, err := provider.MachineAccounts()
	if err != nil || len(accounts) != 2 {
		t.Fatalf("accounts = %+v err=%v", accounts, err)
	}
	if accounts[0].Label != "Claude" || servingTools(accounts[0]) != "claude-code" {
		t.Fatalf("subscription = %+v", accounts[0])
	}
	if accounts[1].Label != "Work key" || servingTools(accounts[1]) != "pi,opencode" {
		t.Fatalf("api account = %+v", accounts[1])
	}
}
