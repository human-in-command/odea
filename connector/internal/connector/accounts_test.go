package connector

import (
	"errors"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// fakeReader: a provider that counts its quota readings.
type fakeReader struct{ readings int }

func (*fakeReader) Name() string  { return "anthropic" }
func (*fakeReader) Label() string { return "Anthropic" }
func (*fakeReader) MachineAccounts() ([]contract.LocalAccount, error) {
	return []contract.LocalAccount{{Provider: "anthropic", Label: "Claude", Type: "subscription"}}, nil
}
func (*fakeReader) Identifier(contract.LocalAccount) string { return "anthropic:o:a" }
func (f *fakeReader) ReadQuotas(contract.LocalAccount) (*contract.Quotas, error) {
	f.readings++
	return &contract.Quotas{Windows: []contract.Window{{Window: "week", Utilization: 70}}}, nil
}
func (*fakeReader) ReadQuotasCondition(contract.LocalAccount) string { return "" }
func (*fakeReader) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{CapQuota: {Via: "faux", Reliability: contract.Observed}}
}

// At startup, the machine does not yet know when Odea allows it to read
// again (shared back-off after a 429): the probe reads nothing and pushes
// `differe`; the reading only comes after Odea's response.
func TestProbeDoesNotRead(t *testing.T) {
	f := &fakeReader{}
	c := &Connector{QuotasS: 600, Providers: []contract.Provider{f}}
	items, _, n := c.itemsAndKeys(true, true)
	if f.readings != 0 || len(items) != 1 || !items[0].Deferred {
		t.Fatalf("sonde : %d lecture(s), %d item(s)", f.readings, len(items))
	}
	if n != 1 || !items[0].Request {
		t.Fatalf("heure passée, la sonde demande le créneau (%d)", n)
	}
	next := time.Now().Add(20 * time.Minute).UTC().Format(time.RFC3339Nano)
	c.noteNext("anthropic:o:a", &next)
	if _, _, n = c.itemsAndKeys(true, true); n != 0 {
		t.Fatal("heure à venir : rien à demander")
	}
	items, _, _ = c.itemsAndKeys(true, false)
	if f.readings != 0 || !items[0].Deferred {
		t.Fatalf("recul rendu par Odea : pas de lecture (%d)", f.readings)
	}
	c.noteNext("anthropic:o:a", nil)
	items, _, _ = c.itemsAndKeys(true, false)
	if f.readings != 1 || len(items[0].Quotas) != 1 {
		t.Fatalf("permis : une lecture (%d)", f.readings)
	}
}

// At the first probe of a provider, a 401 is said "première sonde refusée,
// nouvel essai…" (the tool's token often renews on its own); from the second
// on, a lasting failure keeps the full message.
func TestAccountErrorText(t *testing.T) {
	const e401 = "credentials refused (401): token expired or revoked"
	for _, c := range []struct {
		errorValue string
		already    bool
		expected   string
	}{
		{e401, false, "anthropic: first probe refused (401), retrying…"},
		{e401, true, "anthropic unavailable (" + e401 + ")"},
		{"timeout", false, "anthropic unavailable (timeout)"},
		{"timeout", true, "anthropic unavailable (timeout)"},
	} {
		if got := accountErrorText("anthropic", c.errorValue, c.already); got != c.expected {
			t.Errorf("%q deja=%v : %q, attendu %q", c.errorValue, c.already, got, c.expected)
		}
	}
}

func TestProbeDoneOnce(t *testing.T) {
	c := &Connector{}
	if c.alreadyProbed("anthropic") {
		t.Error("première sonde déjà faite")
	}
	if !c.alreadyProbed("anthropic") || c.alreadyProbed("openai") {
		t.Error("la mémoire est par fournisseur, et se pose à la première sonde")
	}
}

// Odea returns the time from which an account can be read again; before it,
// the machine does not read (it pushes `differe`), and its loop wakes at
// that time if it falls before the normal pace.
func TestSharedReading(t *testing.T) {
	c := &Connector{QuotasS: 600}
	now := time.Date(2026, 10, 23, 14, 0, 0, 0, time.UTC)
	if c.postpone("anthropic:o:a", now) {
		t.Fatal("sans réponse d'Odea : on lit")
	}
	c.noteNext("anthropic:o:a", s("2026-10-23T14:05:00.000000Z"))
	if !c.postpone("anthropic:o:a", now) || c.postpone("anthropic:o:a", now.Add(6*time.Minute)) {
		t.Error("différé jusqu'à 14:05, pas après")
	}
	if c.postpone("zai:x", now) {
		t.Error("par compte")
	}
	if d := c.accountsWait(now); d != 5*time.Minute {
		t.Errorf("réveil à 14:05 : %v", d)
	}
	if d := c.accountsWait(now.Add(10 * time.Minute)); d != 10*time.Minute {
		t.Errorf("heure passée : rythme normal, %v", d)
	}
	c.noteNext("anthropic:o:a", nil)
	if c.postpone("anthropic:o:a", now) {
		t.Error("null d'Odea : plus rien ne retient")
	}
}

type fakeTierProvider struct {
	name     string
	account  contract.LocalAccount
	plan     string
	freeTier bool
	quotaErr error
}

func (f *fakeTierProvider) Name() string  { return f.name }
func (f *fakeTierProvider) Label() string { return f.name }
func (f *fakeTierProvider) MachineAccounts() ([]contract.LocalAccount, error) {
	return []contract.LocalAccount{f.account}, nil
}
func (f *fakeTierProvider) Identifier(contract.LocalAccount) string { return f.name + ":acct:1" }
func (f *fakeTierProvider) ReadQuotas(contract.LocalAccount) (*contract.Quotas, error) {
	if f.quotaErr != nil {
		return nil, f.quotaErr
	}
	return &contract.Quotas{
		Windows:  []contract.Window{{Window: "5h", Utilization: 10}},
		Plan:     f.plan,
		FreeTier: f.freeTier,
	}, nil
}
func (f *fakeTierProvider) ReadQuotasCondition(contract.LocalAccount) string { return "" }
func (f *fakeTierProvider) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{CapQuota: {Via: "fake", Reliability: contract.Observed}}
}

func TestAccountsBillingTier(t *testing.T) {
	cases := []struct {
		name     string
		acc      contract.LocalAccount
		plan     string
		freeTier bool
		quotaErr error
		probe    bool
		wantTier string
	}{
		{
			name:     "explicit free tier sent even on probe",
			acc:      contract.LocalAccount{Provider: "opencode", Label: "OpenCode Zen", Type: "subscription", BillingTier: "free"},
			probe:    true,
			wantTier: "free",
		},
		{
			name:     "local account type resolves to local",
			acc:      contract.LocalAccount{Provider: "local-llm", Label: "Local GPU", Type: "local"},
			probe:    true,
			wantTier: "local",
		},
		{
			name:     "plan named free in account conf says nothing of the tier",
			acc:      contract.LocalAccount{Provider: "openai", Label: "OpenAI (ChatGPT Free)", Type: "subscription", Conf: contract.AccountConf{Plan: "free"}},
			quotaErr: &contract.Failure{Reason: "no recent Codex session rate limit reported"},
			wantTier: "",
		},
		{
			name:     "plan named trial from ReadQuotas says nothing of the tier",
			acc:      contract.LocalAccount{Provider: "mistral", Label: "Mistral", Type: "subscription"},
			plan:     "trial",
			wantTier: "",
		},
		{
			name:     "plan named Free from ReadQuotas says nothing of the tier",
			acc:      contract.LocalAccount{Provider: "xai", Label: "xAI", Type: "subscription"},
			plan:     "Free",
			wantTier: "",
		},
		{
			name:     "free tier reported by the provider classes the account free",
			acc:      contract.LocalAccount{Provider: "mistral", Label: "Mistral", Type: "subscription"},
			freeTier: true,
			wantTier: "free",
		},
		{
			name:     "explicit paid tier takes precedence over a reported free tier",
			acc:      contract.LocalAccount{Provider: "anthropic", Label: "Claude", Type: "subscription", BillingTier: "paid"},
			freeTier: true,
			wantTier: "paid",
		},
		{
			name:     "paid plan without explicit tier omits billing_tier",
			acc:      contract.LocalAccount{Provider: "openai", Label: "OpenAI (ChatGPT Plus)", Type: "subscription", Conf: contract.AccountConf{Plan: "plus"}},
			plan:     "plus",
			wantTier: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &fakeTierProvider{name: tc.acc.Provider, account: tc.acc, plan: tc.plan, freeTier: tc.freeTier, quotaErr: tc.quotaErr}
			c := &Connector{QuotasS: 600, Providers: []contract.Provider{p}}
			items, _, _ := c.itemsAndKeys(true, tc.probe)
			if len(items) != 1 {
				t.Fatalf("got %d items, want 1", len(items))
			}
			if tc.wantTier == "" {
				if items[0].BillingTier != "" {
					t.Fatalf("billing_tier should be omitted when unclassified, got %v", items[0].BillingTier)
				}
				return
			}
			got := items[0].BillingTier
			if got != tc.wantTier {
				t.Fatalf("billing_tier = %q, want %q (item=%+v)", got, tc.wantTier, items[0])
			}
		})
	}
}

type unmeasuredProvider struct{ name string }

func (u *unmeasuredProvider) Name() string  { return u.name }
func (u *unmeasuredProvider) Label() string { return u.name }
func (u *unmeasuredProvider) MachineAccounts() ([]contract.LocalAccount, error) {
	return []contract.LocalAccount{{Provider: u.name, Label: u.name, Type: "subscription"}}, nil
}
func (u *unmeasuredProvider) Identifier(contract.LocalAccount) string { return u.name + ":acct:1" }

type codedConditionProvider struct {
	name     string
	cond     string
	condCode apiv3.QuotaReadCode
	quotaErr error
}

func (p *codedConditionProvider) Name() string  { return p.name }
func (p *codedConditionProvider) Label() string { return p.name }
func (p *codedConditionProvider) MachineAccounts() ([]contract.LocalAccount, error) {
	return []contract.LocalAccount{{Provider: p.name, Label: p.name, Type: "subscription"}}, nil
}
func (p *codedConditionProvider) Identifier(contract.LocalAccount) string { return p.name + ":acct:1" }
func (p *codedConditionProvider) ReadQuotas(contract.LocalAccount) (*contract.Quotas, error) {
	if p.quotaErr != nil {
		return nil, p.quotaErr
	}
	return &contract.Quotas{Windows: []contract.Window{{Window: "5h", Utilization: 10}}}, nil
}
func (p *codedConditionProvider) ReadQuotasCondition(contract.LocalAccount) string { return p.cond }
func (p *codedConditionProvider) ReadQuotasConditionCode(contract.LocalAccount) apiv3.QuotaReadCode {
	return p.condCode
}

func TestAccountsQuotaReadCodes(t *testing.T) {
	cases := []struct {
		name            string
		provider        contract.Provider
		wantErrCode     any
		wantMissingCode string
	}{
		{
			name:            "xai unmeasured",
			provider:        &unmeasuredProvider{name: "xai"},
			wantErrCode:     string(apiv3.QuotaReadUnmeasured),
			wantMissingCode: string(apiv3.QuotaReadUnmeasured),
		},
		{
			name: "opencode zen no_endpoint",
			provider: &codedConditionProvider{
				name:     "opencode",
				cond:     "OpenCode Zen Free does not expose a quota endpoint (optional quota_url not configured)",
				condCode: apiv3.QuotaReadNoEndpoint,
			},
			wantErrCode:     string(apiv3.QuotaReadNoEndpoint),
			wantMissingCode: string(apiv3.QuotaReadNoEndpoint),
		},
		{
			name: "codex no_recent_rate_limit",
			provider: &codedConditionProvider{
				name:     "openai",
				cond:     "no recent Codex session rate limit reported",
				condCode: apiv3.QuotaReadNoRecentRateLimit,
			},
			wantErrCode:     string(apiv3.QuotaReadNoRecentRateLimit),
			wantMissingCode: string(apiv3.QuotaReadNoRecentRateLimit),
		},
		{
			name: "429 rate_limited",
			provider: &codedConditionProvider{
				name:     "anthropic",
				quotaErr: &contract.Failure{Reason: "rate limit (429)", Code: apiv3.QuotaReadRateLimited},
			},
			wantErrCode: string(apiv3.QuotaReadRateLimited),
		},
		{
			name: "401 auth_failed",
			provider: &codedConditionProvider{
				name:     "anthropic",
				quotaErr: &contract.Failure{Reason: "credentials refused (401)", Code: apiv3.QuotaReadAuthFailed},
			},
			wantErrCode: string(apiv3.QuotaReadAuthFailed),
		},
		{
			name: "503 read_failed",
			provider: &codedConditionProvider{
				name:     "anthropic",
				quotaErr: &contract.Failure{Reason: "unavailable (503)", Code: apiv3.QuotaReadReadFailed},
			},
			wantErrCode: string(apiv3.QuotaReadReadFailed),
		},
		{
			name: "plain error defaults to read_failed",
			provider: &codedConditionProvider{
				name:     "google",
				quotaErr: errors.New("network timeout"),
			},
			wantErrCode: string(apiv3.QuotaReadReadFailed),
		},
		{
			name:        "clean read emits nil error_code",
			provider:    &codedConditionProvider{name: "anthropic"},
			wantErrCode: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Connector{QuotasS: 600, Providers: []contract.Provider{tc.provider}}
			items, _, _ := c.itemsAndKeys(true, false)
			if len(items) != 1 {
				t.Fatalf("got %d items, want 1", len(items))
			}
			var gotErrCode any
			if items[0].ErrorCode != nil {
				gotErrCode = *items[0].ErrorCode
			}
			if gotErrCode != tc.wantErrCode {
				t.Fatalf("error_code = %#v, want %#v", gotErrCode, tc.wantErrCode)
			}
			if tc.wantMissingCode != "" {
				mc := items[0].MissingCodes
				if mc == nil || mc.Quota != tc.wantMissingCode {
					t.Fatalf("missing_codes = %#v, want %s=%q", items[0].MissingCodes, CapQuota, tc.wantMissingCode)
				}
			} else if items[0].MissingCodes != nil {
				t.Fatalf("unexpected missing_codes: %#v", items[0].MissingCodes)
			}
		})
	}
}
