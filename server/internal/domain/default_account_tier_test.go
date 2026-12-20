package domain

import "testing"

func TestDefaultOpenCodeAccountIsAutoPickable(t *testing.T) {
	prov := ProviderOfTool("opencode")
	acc := ToolAccount{Provider: prov, Type: AccountTypeSubscription, BillingTier: DefaultAccountBillingTier(prov)}
	if !EffectiveAutoPick("", EffectiveAccountBillingTier(acc)) {
		t.Fatalf("default %q account is not eligible for automatic choice", prov)
	}
	if got := DefaultAccountBillingTier(ProviderOfTool("claude-code")); got != "" {
		t.Fatalf("a provider that needs an account got tier %q", got)
	}
}

func TestMissingCredentialAndHiddenDefaultAccount(t *testing.T) {
	if !IsKeylessProvider("opencode") || !IsKeylessProvider("local") {
		t.Fatal("opencode and local must be keyless providers")
	}
	if IsKeylessProvider("anthropic") {
		t.Fatal("anthropic must require a credential")
	}

	if !InstallationMissingCredential(Installation{Tool: "claude-code", Capabilities: []byte(`{"credential_missing":true}`)}) {
		t.Fatal("claude-code with credential_missing and no account must report missing credential")
	}
	if InstallationMissingCredential(Installation{Tool: "claude-code"}) {
		t.Fatal("claude-code without credential_missing flag must not report missing credential")
	}
	if InstallationMissingCredential(Installation{Tool: "opencode", Capabilities: []byte(`{"credential_missing":true}`)}) {
		t.Fatal("opencode without account must not report missing credential")
	}
	accID := int64(42)
	if InstallationMissingCredential(Installation{Tool: "claude-code", ToolAccountID: &accID, Capabilities: []byte(`{"credential_missing":true}`)}) {
		t.Fatal("claude-code with ToolAccountID must not report missing credential")
	}

	if !IsHiddenDefaultAccount("anthropic", "anthropic:default", AccountTypeSubscription) {
		t.Fatal("anthropic:default subscription must be hidden")
	}
	if IsHiddenDefaultAccount("opencode", "opencode:default", AccountTypeSubscription) {
		t.Fatal("opencode:default must remain visible")
	}
	if IsHiddenDefaultAccount("local", "local:default", AccountTypeLocal) {
		t.Fatal("local account must remain visible")
	}
	if IsHiddenDefaultAccount("anthropic", "anthropic:org:user", AccountTypeSubscription) {
		t.Fatal("identified anthropic account must remain visible")
	}
}
