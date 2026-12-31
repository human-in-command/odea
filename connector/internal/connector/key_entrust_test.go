package connector

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const plantedEntrustSample = "planted-test-key-0123456789abcdef"

type fakeKeyHolder struct {
	fakeReader
	key string
}

func (holder *fakeKeyHolder) EntrustableKey(string) (contract.AccountSecret, error) {
	return contract.NewAccountSecret(holder.key), nil
}

func TestKeyTravelsOnlyOverHTTPSOrToThisMachine(t *testing.T) {
	for address, allowed := range map[string]bool{
		"https://odea.example": true, "http://127.0.0.1:8080": true, "http://localhost:8080": true,
		"http://[::1]:8080": true, "http://odea.example": false, "http://192.0.2.4": false, "memory://odea": false,
	} {
		if keyMayTravelTo(address) != allowed {
			t.Errorf("%s: allowed = %v", address, !allowed)
		}
	}
}

func TestEntrustedKeyLeavesOnceAndAppearsNowhereElse(t *testing.T) {
	for status, wanted := range map[int]string{http.StatusOK: "done", http.StatusConflict: "failed", http.StatusFound: "failed"} {
		answer := `{"state":"done"}`
		if status != http.StatusOK {
			answer = `{"error":"x","why":"` + plantedEntrustSample + `","what_to_do":"do"}`
		}
		var received []string
		before := api.Transport
		api.Transport = &http.Transport{}
		api.Transport.RegisterProtocol("https", inMemory(func(req *http.Request) (*http.Response, error) {
			received = append(received, req.URL.Path)
			return &http.Response{
				StatusCode: status, Request: req,
				Header: http.Header{"Content-Type": []string{"application/json"}, "Location": []string{"/elsewhere"}},
				Body:   io.NopCloser(strings.NewReader(answer)),
			}, nil
		}))
		var journal []string
		c := &Connector{
			Journal: func(line string) { journal = append(journal, line) }, token: "tok", URL: "https://odea.invalid",
			Providers: []contract.Provider{&fakeKeyHolder{key: plantedEntrustSample}}, rules: &contract.Rules{},
		}
		outcome := c.runKeyEntrust(41, []byte(`{"provider":"anthropic","account_key":"anthropic:api:0"}`))
		api.Transport = before
		if outcome.Status != wanted || len(received) != 1 {
			t.Errorf("HTTP %d: %s after %d sends", status, outcome.Status, len(received))
		}
		if said := fmt.Sprint(outcome.Detail, outcome.ReasonCode, journal); strings.Contains(said, plantedEntrustSample) {
			t.Errorf("HTTP %d: the key is in %q", status, said)
		}
	}
}

func TestKeyStaysWhenTheAddressIsInsecure(t *testing.T) {
	withLeaseServer(t, http.StatusOK, `{}`, func(c *Connector, bodies, _ *[]string) {
		outcome := c.runKeyEntrust(41, []byte(`{"provider":"anthropic","account_key":"anthropic:api:0"}`))
		if outcome.ReasonCode != string(apiv3.CredentialEntrustmentInsecureAddress) || len(*bodies) != 0 {
			t.Errorf("%+v after %d sends", outcome, len(*bodies))
		}
	})
}
