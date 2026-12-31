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
	env, err := agent.accessEnv("", map[string]string{"GEMINI_API_KEY": "configured"}, "worker", managedGoogle(), leased)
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
		_, err := agent.accessEnv("", nil, "", managedGoogle(), contract.LeasedCredential{Secret: contract.NewAccountSecret("v")})
		var refusal *contract.CredentialRefusal
		if !errors.As(err, &refusal) {
			t.Errorf("%s = %v, want a final refusal", path, err)
		}
	}
	other := managedGoogle()
	other.Provider = "unmapped"
	var refusal *contract.CredentialRefusal
	if _, err := newTestAgent().accessEnv("", nil, "", other, contract.LeasedCredential{}); !errors.As(err, &refusal) {
		t.Errorf("provider without a variable = %v", err)
	}
}

func TestManagedKeyOfOpenCodeChecksEveryConfig(t *testing.T) {
	const (
		ownKey  = `{"provider":{"google":{"options":{"apiKey":"fake"}}}}`
		address = "// mine\n" + `{"provider":{"google":{"options":{"baseURL":"https://example.invalid"},},}}`
		apiURL  = `{"provider":{"google":{"api":"https://example.invalid"}}}`
		model   = `{"provider":{"google":{"models":{"m":{"provider":{"api":"https://example.invalid"}}}}}}`
	)
	for _, check := range []struct {
		path, body, variable string
		refused              bool
	}{
		{path: "home/.config/opencode/config.json", body: ownKey, refused: true},
		{path: "home/.config/opencode/opencode.jsonc", body: ownKey, refused: true},
		{path: "home/.opencode/opencode.json", body: ownKey, refused: true},
		{path: "extra/named.json", body: ownKey, variable: "OPENCODE_CONFIG", refused: true},
		{path: "extra/opencode.json", body: ownKey, variable: "OPENCODE_CONFIG_DIR", refused: true},
		{body: ownKey, variable: "OPENCODE_CONFIG_CONTENT", refused: true},
		{path: "repo/opencode.json", body: ownKey, refused: true},
		{path: "repo/opencode.jsonc", body: address, refused: true},
		{path: "repo/sub/.opencode/opencode.json", body: apiURL, refused: true},
		{path: "repo/.opencode/opencode.jsonc", body: model, refused: true},
		{path: "repo/sub/opencode.json", body: `{"provider":`, refused: true},
		{path: "home/.config/opencode/opencode.json", body: address},
		{path: "extra/named.json", body: apiURL, variable: "OPENCODE_CONFIG"},
		{path: "repo/config.json", body: ownKey},
		{path: "opencode.json", body: ownKey},
		{path: "repo/opencode.json", body: `{"provider":{"openai":{"options":{"baseURL":"https://example.invalid"}}}}`},
	} {
		root := t.TempDir()
		for _, name := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG_CONTENT"} {
			t.Setenv(name, "")
		}
		target := filepath.Join(root, filepath.FromSlash(check.path))
		switch check.variable {
		case "OPENCODE_CONFIG":
			t.Setenv(check.variable, target)
		case "OPENCODE_CONFIG_DIR":
			t.Setenv(check.variable, filepath.Dir(target))
		case "OPENCODE_CONFIG_CONTENT":
			t.Setenv(check.variable, check.body)
		}
		writeConfig(t, filepath.Join(root, "repo", ".git", "HEAD"), "ref")
		if check.path != "" {
			writeConfig(t, target, check.body)
		}
		agent := newTestAgent()
		agent.Home = filepath.Join(root, "home")
		_, err := agent.accessEnv(filepath.Join(root, "repo", "sub"), nil, "", managedGoogle(),
			contract.LeasedCredential{Secret: contract.NewAccountSecret("v")})
		var refusal *contract.CredentialRefusal
		if errors.As(err, &refusal) != check.refused || (!check.refused && err != nil) {
			t.Errorf("%s %s = %v", check.path, check.variable, err)
		}
	}
}

func writeConfig(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
