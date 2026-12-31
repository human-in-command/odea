package connector

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const leasedSample = "test-value-0123456789"

func withLeaseServer(t *testing.T, status int, answer string, fn func(c *Connector, bodies *[]string, journal *[]string)) {
	t.Helper()
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	var bodies, journal []string
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		bodies = append(bodies, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(raw)))
		return &http.Response{
			StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(answer)),
		}, nil
	}))
	fn(&Connector{
		Journal: func(line string) { journal = append(journal, line) }, token: "tok", URL: "memory://odea.invalid",
		rules: &contract.Rules{},
	}, &bodies, &journal)
}

func TestLeaseTellsAFinalRefusalFromAFailure(t *testing.T) {
	request := contract.CredentialRequest{ToolAccountID: 30, Purpose: apiv3.CredentialLeaseWake, SessionID: 7, Tool: "toolx"}
	withLeaseServer(t, http.StatusOK, `{"credential":"`+leasedSample+`","fingerprint":"fp-1"}`, func(c *Connector, bodies, _ *[]string) {
		got, err := c.leaseCredential(request)
		if err != nil || got.Secret.Reveal() != leasedSample || got.Fingerprint != "fp-1" {
			t.Fatalf("lease = %v, %v", got, err)
		}
		want := `POST /api/v3/connector/tool-accounts/30/credential-lease {"purpose":"wake","session_id":7,"tool":"toolx"}`
		if len(*bodies) != 1 || (*bodies)[0] != want {
			t.Errorf("sent %v", *bodies)
		}
	})
	for status, final := range map[int]bool{404: true, 409: true, 403: true, 500: false, 503: false, 429: false} {
		withLeaseServer(t, status, `{"error":"x","why":"because","what_to_do":"do"}`, func(c *Connector, _, _ *[]string) {
			_, err := c.leaseCredential(request)
			var refusal *contract.CredentialRefusal
			if err == nil || errors.As(err, &refusal) != final {
				t.Errorf("HTTP %d = %v, final %v wanted", status, err, final)
			}
		})
	}
	withLeaseServer(t, http.StatusOK, `{}`, func(c *Connector, _, _ *[]string) {
		if _, err := c.leaseCredential(request); err == nil {
			t.Error("an answer without a key is accepted")
		}
	})
}

type fakeProber struct {
	fakeReader
	seen string
}

func (p *fakeProber) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	p.seen = secret.Reveal()
	return contract.CredentialProbe{Status: apiv3.CredentialProbeValid, Detail: "key accepted by the provider"}
}

func (p *fakeProber) ReadCredentialQuotas(secret contract.AccountSecret) (*contract.Quotas, error) {
	p.seen = secret.Reveal()
	return &contract.Quotas{Windows: []contract.Window{{Window: "day", Utilization: 12}}}, nil
}

func TestCredentialProbeReportsWithoutTheKey(t *testing.T) {
	withLeaseServer(t, http.StatusOK, `{"credential":"`+leasedSample+`","fingerprint":"fp-1"}`, func(c *Connector, bodies, journal *[]string) {
		prober := &fakeProber{}
		c.Providers = []contract.Provider{prober}
		probe := func(provider string) *ActionResult {
			raw, err := json.Marshal(apiv3.CredentialProbeParameters{MachineID: 1, Provider: provider, ToolAccountID: 30})
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.runDecodedAction(decodedAction{idStr: "5", idNum: 5, hasID: true, typ: apiv3.ActionAccountCredentialProbe, params: raw})
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		got := probe("anthropic")
		data, ok := got.Data.(apiv3.CredentialProbeResult)
		if got.Status != "done" || !ok || data.Status != apiv3.CredentialProbeValid || data.Fingerprint != "fp-1" || prober.seen != leasedSample {
			t.Fatalf("probe = %+v", got)
		}
		if !strings.Contains((*bodies)[0], `{"purpose":"probe","action_id":5}`) {
			t.Errorf("sent %v", *bodies)
		}
		report, err := json.Marshal(got)
		if err != nil || strings.Contains(string(report)+strings.Join(*journal, ""), leasedSample) {
			t.Errorf("the report or the journal holds the key: %v", err)
		}
		if other := probe("unknown"); other.Status != "rejected" || len(*bodies) != 1 {
			t.Errorf("provider without a probe = %+v", other)
		}
	})
}

func TestManagedQuotasWaitForTheirSlot(t *testing.T) {
	withLeaseServer(t, http.StatusOK, `{"credential":"`+leasedSample+`","fingerprint":"fp-1"}`, func(c *Connector, bodies, _ *[]string) {
		prober := &fakeProber{}
		c.Providers = []contract.Provider{prober}
		c.managedAccounts = []apiv3.ManagedAccount{{ToolAccountID: 30, Provider: "anthropic", Key: "anthropic:odea:1", Label: "Work", AccountType: "api"}}
		items, keys, requests := c.appendManagedItems(nil, nil, 0, true, true)
		if len(items) != 1 || keys[0] != "anthropic:odea:1" || requests != 1 || !items[0].Request || !items[0].Deferred || len(*bodies) != 0 {
			t.Fatalf("asking for the slot = %+v, %d, %v", items, requests, *bodies)
		}
		items, _, _ = c.appendManagedItems(nil, nil, 0, true, false)
		if len(items[0].Quotas) != 1 || items[0].Deferred || !strings.Contains((*bodies)[0], `{"purpose":"quota_read"}`) {
			t.Fatalf("reading = %+v, %v", items, *bodies)
		}
		later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
		c.noteNext("anthropic:odea:1", &later)
		if items, _, _ = c.appendManagedItems(nil, nil, 0, true, false); !items[0].Deferred || len(*bodies) != 1 {
			t.Errorf("read before its time: %+v", items)
		}
	})
}

func TestManagedAccountsOfTheConfiguration(t *testing.T) {
	c := &Connector{}
	raw := []byte(`{"machine":"m","managed_accounts":[{"tool_account_id":30,"provider":"google","key":"google:odea:1","label":"Work","account_type":"api","access_mode":"api_key","payer":"paid"}]}`)
	if !c.applyManagedAccounts(decodeManagedAccounts(raw)) || c.applyManagedAccounts(decodeManagedAccounts(raw)) {
		t.Error("only a change must be declared again")
	}
	if got := c.servedManagedAccounts(); len(got) != 1 || got[0].ToolAccountID != 30 || got[0].Payer != apiv3.AllowancePayerPaid {
		t.Errorf("accounts = %+v", got)
	}
	if !c.applyManagedAccounts(decodeManagedAccounts([]byte(`{}`))) || len(c.servedManagedAccounts()) != 0 {
		t.Error("a withdrawn account stays")
	}
}

func TestReplacedKeyIsConfirmedOnItsFirstSuccess(t *testing.T) {
	var troubles turnTroubles
	if !troubles.credentialConfirmed("k", "") || troubles.credentialConfirmed("k", "fp-1") {
		t.Fatal("before any turn")
	}
	troubles.beginSuccess("k")
	troubles.confirmCredential("k", "fp-1")
	if !troubles.credentialConfirmed("k", "fp-1") || troubles.credentialConfirmed("k", "fp-2") {
		t.Error("the replaced key is taken for the former one")
	}
	if got := failureKind(contract.TurnResult{Cause: "HTTP 401", CredentialRefused: true}); got != apiv3.TurnFailureCredential {
		t.Errorf("kind = %s", got)
	}
}
