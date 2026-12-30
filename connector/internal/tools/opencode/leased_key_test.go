package opencode

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func managedGoogle() contract.AccountAccess {
	return contract.AccountAccess{
		ToolAccountID: 30, Provider: "google", AccountKey: "google:odea:1", AccountType: "api",
		AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	}
}

func TestManagedKeyReachesTheTurnAlone(t *testing.T) {
	const sample = "test-value-0123456789"
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENAI_API_KEY", "inherited")
	agent := newTestAgent()
	agent.Home, agent.Discarded = t.TempDir(), discardedEnv
	leased := contract.LeasedCredential{Secret: contract.NewAccountSecret(sample), Fingerprint: "fp-1"}
	env, err := agent.accessEnv(map[string]string{"GEMINI_API_KEY": "configured"}, "worker", managedGoogle(), leased)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := envLookup(env, "GOOGLE_GENERATIVE_AI_API_KEY"); value != sample {
		t.Error("the turn has no key")
	}
	for _, name := range []string{"OPENAI_API_KEY", "GEMINI_API_KEY"} {
		if _, found := envLookup(env, name); found {
			t.Errorf("%s reached the turn", name)
		}
	}
}

func TestManagedKeyRefusedOverOpenCodesOwn(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	for path, body := range map[string]string{
		".local/share/opencode/auth.json": `{"google":{"type":"api","key":"local"}}`,
		".config/opencode/opencode.json":  `{"provider":{"google":{"options":{"apiKey":"{file:/k}"}}}}`,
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
		_, err := agent.accessEnv(nil, "", managedGoogle(), contract.LeasedCredential{Secret: contract.NewAccountSecret("v")})
		var refusal *contract.CredentialRefusal
		if !errors.As(err, &refusal) {
			t.Errorf("%s = %v, want a final refusal", path, err)
		}
	}
	other := managedGoogle()
	other.Provider = "unmapped"
	var refusal *contract.CredentialRefusal
	if _, err := newTestAgent().accessEnv(nil, "", other, contract.LeasedCredential{}); !errors.As(err, &refusal) {
		t.Errorf("provider without a variable = %v", err)
	}
}
