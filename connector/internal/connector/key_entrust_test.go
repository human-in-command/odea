package connector

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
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

func TestKeyTravelsOverPlainHTTPOnlyToThisMachine(t *testing.T) {
	var dialed []string
	beforeLookup, beforeDial := lookupDialedHost, dialResolved
	defer func() { lookupDialedHost, dialResolved = beforeLookup, beforeDial }()
	dialResolved = func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		near, far := net.Pipe()
		go answerKeyDone(far)
		return near, nil
	}
	t.Setenv("HTTP_PROXY", "http://192.0.2.9:3128")

	insecure := string(apiv3.CredentialEntrustmentInsecureAddress)
	for name, run := range map[string]struct {
		addresses []string
		reason    string
	}{
		"own name":       {[]string{"127.0.0.1"}, ""},
		"another":        {[]string{"192.0.2.4"}, insecure},
		"mixed":          {[]string{"127.0.0.1", "192.0.2.4"}, insecure},
		"nothing at all": {nil, insecure},
	} {
		lookupDialedHost = func(context.Context, string) ([]net.IPAddr, error) {
			var found []net.IPAddr
			for _, address := range run.addresses {
				found = append(found, net.IPAddr{IP: net.ParseIP(address)})
			}
			return found, nil
		}
		dialed = nil
		c := &Connector{
			Journal: func(string) {}, token: "tok", URL: "http://this-host.invalid:7820",
			Providers: []contract.Provider{&fakeKeyHolder{key: plantedEntrustSample}}, rules: &contract.Rules{},
		}
		outcome := c.runKeyEntrust(41, []byte(`{"provider":"anthropic","account_key":"anthropic:api:0"}`))
		var expected []string
		if run.reason == "" {
			expected = []string{"127.0.0.1:7820"}
		}
		if outcome.ReasonCode != run.reason || !slices.Equal(dialed, expected) {
			t.Errorf("%s: %+v after dialing %v", name, outcome, dialed)
		}
	}
}

func answerKeyDone(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, req.Body)
	body := `{"state":"done"}`
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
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
