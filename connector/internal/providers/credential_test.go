package providers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/config"
)

// testSource plants a raw value in one source of a provider; path is set for a
// file source.
type testSource struct {
	name  string
	path  string
	plant func(t *testing.T, raw string)
}

func fileTestSource(name, path string, encode func(string) string) testSource {
	return testSource{name: name, path: path, plant: func(t *testing.T, raw string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(encode(raw)), 0o600); err != nil {
			t.Fatal(err)
		}
	}}
}

func plain(raw string) string { return raw }

// openCodeCase lays out the sources shared by the OpenCode providers.
func openCodeCase(t *testing.T, entry string) (*config.AccountConfig, string, string, []testSource) {
	dir := t.TempDir()
	home, data := filepath.Join(dir, "home"), filepath.Join(dir, "data")
	keyFile := filepath.Join(dir, "key")
	const variable = "ODEA_TEST_CREDENTIAL"
	t.Setenv(variable, "")
	conf := &config.AccountConfig{EnvVar: variable, KeyFile: keyFile}
	return conf, home, data, []testSource{
		{name: "env_var", plant: func(t *testing.T, raw string) { t.Setenv(variable, raw) }},
		fileTestSource("key_file", keyFile, plain),
		fileTestSource("auth.json", filepath.Join(data, "opencode", "auth.json"), func(raw string) string {
			b, _ := json.Marshal(map[string]map[string]string{entry: {"key": raw}})
			return string(b)
		}),
	}
}

func envTestSource(env map[string]string, label, variable string) testSource {
	return testSource{name: label, plant: func(_ *testing.T, raw string) { env[variable] = raw }}
}

func TestProviderCredentialSources(t *testing.T) {
	providers := map[string]struct {
		maxLen int
		setup  func(t *testing.T) (func() CredentialResult, []testSource)
	}{
		"kilo": {kiloMaxKeyLen, func(t *testing.T) (func() CredentialResult, []testSource) {
			conf, home, data, sources := openCodeCase(t, "kilo")
			return (&Kilo{conf: conf, home: home, dataHome: data}).credential, sources
		}},
		"requesty": {requestyMaxKeyLen, func(t *testing.T) (func() CredentialResult, []testSource) {
			conf, home, data, sources := openCodeCase(t, "requesty")
			return (&Requesty{conf: conf, home: home, dataHome: data}).credential, sources
		}},
		"opencode zen": {openCodeZenMaxKeyLen, func(t *testing.T) (func() CredentialResult, []testSource) {
			conf, home, data, sources := openCodeCase(t, "opencode")
			return (&OpenCodeZen{conf: conf, home: home, dataHome: data}).credential, sources
		}},
		"openrouter": {openRouterMaxKeyLen, func(t *testing.T) (func() CredentialResult, []testSource) {
			dir := t.TempDir()
			path := filepath.Join(dir, "key")
			p := &OpenRouter{conf: &config.AccountConfig{KeyFile: path}, home: dir}
			return p.credential, []testSource{fileTestSource("key_file", path, plain)}
		}},
		"mistral": {mistralMaxKeyLen, func(t *testing.T) (func() CredentialResult, []testSource) {
			dir := t.TempDir()
			keyFile, envFile := filepath.Join(dir, "key"), filepath.Join(dir, "env")
			env := map[string]string{}
			p := &Mistral{
				conf:   &config.AccountConfig{KeyFile: keyFile, EnvFile: envFile},
				home:   dir,
				getenv: func(name string) string { return env[name] },
			}
			return p.credential, []testSource{
				fileTestSource("key_file", keyFile, plain),
				fileTestSource("env_file", envFile, func(raw string) string { return mistralDefaultEnvVar + `="` + raw + `"` }),
				envTestSource(env, "env_var", mistralDefaultEnvVar),
			}
		}},
		"xai": {xaiMaxKeyLen, func(t *testing.T) (func() CredentialResult, []testSource) {
			dir := t.TempDir()
			keyFile := filepath.Join(dir, "key")
			env := map[string]string{}
			p := &XAI{
				conf:   &config.AccountConfig{KeyFile: keyFile},
				home:   dir,
				getenv: func(name string) string { return env[name] },
			}
			return p.credential, []testSource{
				fileTestSource("key_file", keyFile, plain),
				envTestSource(env, "GROK_CODE_XAI_API_KEY", "GROK_CODE_XAI_API_KEY"),
				envTestSource(env, "XAI_API_KEY", "XAI_API_KEY"),
			}
		}},
	}

	for name, provider := range providers {
		t.Run(name, func(t *testing.T) {
			check := func(t *testing.T, got CredentialResult, state CredentialState, source, value string) {
				t.Helper()
				if got.State != state || got.Source != source || got.Value.Reveal() != value {
					t.Fatalf("got (%s, %q, value as expected: %t), want (%s, %q)",
						got.State, got.Source, got.Value.Reveal() == value, state, source)
				}
			}
			_, sources := provider.setup(t)
			t.Run("nothing", func(t *testing.T) {
				find, _ := provider.setup(t)
				check(t, find(), CredentialAbsent, "", "")
			})
			for i, first := range sources {
				t.Run(first.name+" alone", func(t *testing.T) {
					find, s := provider.setup(t)
					s[i].plant(t, "  first-key  ")
					check(t, find(), CredentialFound, first.name, "first-key")
				})
				for wrong, raw := range map[string]string{
					"two words": "two words",
					"too long":  strings.Repeat("x", provider.maxLen+1),
				} {
					t.Run(first.name+" "+wrong, func(t *testing.T) {
						find, s := provider.setup(t)
						s[i].plant(t, raw)
						check(t, find(), CredentialAbsent, "", "")
						if i+1 < len(s) {
							s[i+1].plant(t, "next-key")
							check(t, find(), CredentialFound, s[i+1].name, "next-key")
						}
					})
				}
				if first.path != "" {
					// A directory in place of the file fails to read on every system.
					t.Run(first.name+" unreadable", func(t *testing.T) {
						find, s := provider.setup(t)
						if err := os.MkdirAll(s[i].path, 0o700); err != nil {
							t.Fatal(err)
						}
						check(t, find(), CredentialUnreadable, first.name, "")
						if i+1 < len(s) {
							s[i+1].plant(t, "next-key")
							check(t, find(), CredentialFound, s[i+1].name, "next-key")
						}
					})
				}
				for j := i + 1; j < len(sources); j++ {
					t.Run(first.name+" before "+sources[j].name, func(t *testing.T) {
						find, s := provider.setup(t)
						s[j].plant(t, "second-key")
						s[i].plant(t, "first-key")
						check(t, find(), CredentialFound, first.name, "first-key")
					})
				}
			}
		})
	}
}

func TestCredentialIsNeverPrinted(t *testing.T) {
	const secret = "sk-credential-value-123456"
	c := newCredential(secret)
	type holder struct {
		Public  Credential
		private Credential
	}
	h := holder{Public: c, private: c}
	var out bytes.Buffer
	for _, v := range []any{c, &c, h, &h, FindCredential(keyFormat(100), envSource("env_var", "X", func(string) string { return secret }))} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			fmt.Fprintf(&out, verb+"\n", v)
		}
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(b)
		slog.New(slog.NewJSONHandler(&out, nil)).Info("x", "value", v)
		slog.New(slog.NewTextHandler(&out, nil)).Info("x", "value", v)
	}
	for _, form := range []string{secret, fmt.Sprintf("%x", secret)} {
		if strings.Contains(out.String(), form) {
			t.Fatal("the value was printed")
		}
	}
	if c.Reveal() != secret || (Credential{}).Reveal() != "" {
		t.Fatal("Reveal does not give the value back")
	}
}

func TestOpenCodeKeyFileLookup(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	found := func(string) string { return "key" }
	t.Chdir(home)
	for folder, want := range map[string]string{home: "key", "": ""} {
		if got := openCodeKeyFile(folder, found); got != want {
			t.Errorf("openCodeKeyFile(%q) = %q, want %q", folder, got, want)
		}
	}
}
