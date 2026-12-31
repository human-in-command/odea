package providers

import (
	"errors"
	"odea/connector/internal/testhome"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestAnthropicStoredLoginModes(t *testing.T) {
	dir := t.TempDir()
	ident := filepath.Join(dir, ".credentials.json")
	if err := os.WriteFile(ident, []byte(`{"claudeAiOauth":{"accessToken":"secret-token","subscriptionType":"max"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, ".claude.json")
	if err := os.WriteFile(cfg, []byte(`{"oauthAccount":{"organizationUuid":"11111111-1111-1111-1111-111111111111","accountUuid":"22222222-2222-2222-2222-222222222222"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var apiCalls atomic.Int32
	fakeFetch := func(string, map[string]string) ([]byte, error) {
		apiCalls.Add(1)
		return []byte(`{"five_hour":{"utilization":15,"resets_at":"2026-12-20T18:00:00Z"}}`), nil
	}

	acc := contract.LocalAccount{
		Provider: "anthropic",
		Label:    "Claude",
		Type:     "subscription",
		Conf:     contract.AccountConf{CredentialsPath: ident, ConfigPath: cfg},
	}

	// Mode ON (default): calls usage endpoint with stored login.
	on := &Anthropic{fetchJSON: fakeFetch, login: fakeLoginReader{}}
	qOn, err := on.ReadQuotas(acc)
	if err != nil {
		t.Fatalf("mode ON ReadQuotas error: %v", err)
	}
	if apiCalls.Load() != 1 || len(qOn.Windows) != 1 || qOn.Windows[0].Utilization != 15 {
		t.Fatalf("mode ON mismatch: calls=%d quotas=%+v", apiCalls.Load(), qOn)
	}

	// Mode OFF: zero calls with stored login; uses SessionQuotas only.
	var current *contract.Quotas
	off := &Anthropic{
		DisableStoredLoginQuota: true,
		login:                   fakeLoginReader{},
		fetchJSON:               fakeFetch,
		SessionQuotas:           func() *contract.Quotas { return current },
	}
	if cond := off.ReadQuotasCondition(acc); cond == "" {
		t.Fatal("expected condition refusal without recent status line report")
	}
	if code := off.ReadQuotasConditionCode(acc); code != apiv3.QuotaReadNoRecentRateLimit {
		t.Fatalf("condition code = %q, want %q", code, apiv3.QuotaReadNoRecentRateLimit)
	}
	_, err = off.ReadQuotas(acc)
	var cf *contract.Failure
	if !errors.As(err, &cf) || cf.Code != apiv3.QuotaReadNoRecentRateLimit {
		t.Fatalf("expected QuotaReadNoRecentRateLimit, got %v", err)
	}
	if apiCalls.Load() != 1 {
		t.Fatalf("mode OFF must make zero stored-login API calls, got %d", apiCalls.Load())
	}

	// With recent status line rate_limits: returns status-line windows.
	current = &contract.Quotas{
		Windows: []contract.Window{{Window: "5h", Utilization: 42.5}},
	}
	if cond := off.ReadQuotasCondition(acc); cond != "" {
		t.Fatalf("expected empty condition with status line report, got %q", cond)
	}
	qOff, err := off.ReadQuotas(acc)
	if err != nil {
		t.Fatalf("mode OFF ReadQuotas error: %v", err)
	}
	if qOff.Reliability != contract.Observed || len(qOff.Windows) != 1 || qOff.Windows[0].Utilization != 42.5 {
		t.Fatalf("mode OFF quotas mismatch: %+v", qOff)
	}
	if apiCalls.Load() != 1 {
		t.Fatalf("mode OFF must still have 0 new API calls, got %d", apiCalls.Load())
	}

	// MachineAccounts still surfaces the account when .credentials.json is absent if status line has quotas.
	noCreds := &Anthropic{
		conf:                    nil,
		login:                   fakeLoginReader{},
		DisableStoredLoginQuota: true,
		SessionQuotas:           func() *contract.Quotas { return current },
	}
	// Point HOME to empty dir so default ~/.claude/.credentials.json and ~/.claude.json are absent.
	testhome.Set(t, t.TempDir())
	accs, err := noCreds.MachineAccounts()
	if err != nil || len(accs) != 1 || accs[0].Provider != "anthropic" {
		t.Fatalf("expected anthropic account from status line, got %+v (err=%v)", accs, err)
	}
}
