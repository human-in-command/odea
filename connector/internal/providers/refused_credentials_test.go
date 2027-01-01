package providers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/zcodevault"
	"odea/shared/apiv3"
)

type fakeProvider struct {
	calls  atomic.Int32
	status atomic.Int32
}

func (f *fakeProvider) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return &http.Response{StatusCode: int(f.status.Load()), Header: http.Header{}, Body: http.NoBody, Request: req}, nil
}

func serveFakeProvider(t *testing.T) (*fakeProvider, string) {
	t.Helper()
	fake := &fakeProvider{}
	transport := &http.Transport{}
	transport.RegisterProtocol("https", fake)
	standard, machineWide := http.DefaultTransport, api.Transport
	http.DefaultTransport, api.Transport = transport, transport
	t.Cleanup(func() { http.DefaultTransport, api.Transport = standard, machineWide })
	return fake, "https://provider.invalid"
}

func writeFake(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

type fakeCLITokens struct {
	contract.CLIAccountReader
	path string
}

func (f fakeCLITokens) ReadCLIToken(string) (contract.AccountSecret, error) {
	raw, err := os.ReadFile(f.path)
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"fake-user"}`))
	return contract.NewAccountSecret("head." + claims + "." + string(raw)), err
}

type storedCase struct {
	reader  contract.ReadsQuotas
	account contract.LocalAccount
	store   func(secret string)
}

func storedCases(t *testing.T, address string) map[string]storedCase {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "fake-machine-secret")
	plain := func(name string) (string, func(string)) {
		path := filepath.Join(dir, name)
		return path, func(secret string) { writeFake(t, path, secret) }
	}

	login := filepath.Join(dir, "login.json")
	cursorPath, cursorStore := plain("cursor-token")
	routerPath, routerStore := plain("router.key")
	mistralPath, mistralStore := plain("mistral.key")
	zenPath, zenStore := plain("zen.key")
	vault := filepath.Join(dir, "vault.json")

	zen := newOpenCodeZen(&config.AccountConfig{KeyFile: zenPath, QuotaURL: address})
	zen.home, zen.dataHome = dir, ""

	return map[string]storedCase{
		"login file": {
			reader:  &Anthropic{login: fakeLoginReader{}},
			account: contract.LocalAccount{Conf: contract.AccountConf{CredentialsPath: login, UsageURL: address}},
			store: func(secret string) {
				writeFake(t, login, `{"claudeAiOauth":{"accessToken":"`+secret+`"}}`)
			},
		},
		"command token": {reader: &Cursor{reader: fakeCLITokens{path: cursorPath}}, store: cursorStore},
		"key file": {
			reader: &OpenRouter{conf: &config.AccountConfig{KeyFile: routerPath}, home: dir, fetch: fetchOpenRouterKey},
			store:  routerStore,
		},
		"two calls per reading": {
			reader: &Mistral{conf: &config.AccountConfig{KeyFile: mistralPath}, home: dir, fetch: fetchMistral,
				getenv: func(string) string { return "" }},
			store: mistralStore,
		},
		"gateway": {reader: zen, store: zenStore},
		"encrypted vault": {
			reader:  &Zai{zcodeCredentials: vault},
			account: contract.LocalAccount{Conf: contract.AccountConf{QuotaURL: address}},
			store: func(secret string) {
				raw, _ := json.Marshal(map[string]string{
					"account-provider:coding-plan:account:zai-individual-coding-plan:account:abc:api-key": zcodevault.EncryptVault(secret, "fake-machine-secret")})
				writeFake(t, vault, string(raw))
			},
		},
	}
}

func TestRefusedCredentialIsCalledOnce(t *testing.T) {
	fake, address := serveFakeProvider(t)
	for name, tried := range storedCases(t, address) {
		t.Run(name, func(t *testing.T) {
			fake.calls.Store(0)
			fake.status.Store(http.StatusUnauthorized)
			tried.store("fake-expired")
			for range 3 {
				_, err := tried.reader.ReadQuotas(tried.account)
				var failure *contract.Failure
				if !errors.As(err, &failure) || !failure.Unauthorized || strings.Contains(failure.Reason, "fake-expired") {
					t.Fatalf("refusal: %v", err)
				}
			}
			if got := fake.calls.Load(); got != 1 {
				t.Fatalf("calls with unchanged credentials: %d", got)
			}
			tried.store("fake-renewed")
			_, _ = tried.reader.ReadQuotas(tried.account)
			if got := fake.calls.Load(); got != 2 {
				t.Fatalf("calls after new credentials: %d", got)
			}
		})
	}
}

func TestOtherRefusalsKeepTheirRule(t *testing.T) {
	var guard refusedCredentials
	for _, code := range []apiv3.QuotaReadCode{apiv3.QuotaReadRateLimited, apiv3.QuotaReadAuthFailed} {
		calls := 0
		for range 2 {
			_, _ = guard.read("fake-token", func() (*contract.Quotas, error) {
				calls++
				return nil, &contract.Failure{Reason: "refused", Code: code}
			})
		}
		if calls != 2 {
			t.Fatalf("%s: %d calls", code, calls)
		}
	}
}

func TestRateLimitStillPausesLoginReading(t *testing.T) {
	fake, address := serveFakeProvider(t)
	fake.status.Store(http.StatusTooManyRequests)
	tried := storedCases(t, address)["login file"]
	for _, secret := range []string{"fake-first", "fake-second"} {
		tried.store(secret)
		_, err := tried.reader.ReadQuotas(tried.account)
		var failure *contract.Failure
		if !errors.As(err, &failure) || failure.Code != apiv3.QuotaReadRateLimited {
			t.Fatalf("429: %v", err)
		}
	}
	if got := fake.calls.Load(); got != 1 {
		t.Fatalf("calls during the pause: %d", got)
	}
}
