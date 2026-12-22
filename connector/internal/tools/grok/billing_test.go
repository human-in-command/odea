package grok

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// fakeAgent answers each request with the lines given for its method; a method
// it has no lines for closes the stream. stopped counts the calls of stop.
func fakeAgent(answers map[string][]string, stopped *int) agentProcess {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		defer func() { _ = outW.Close() }()
		s := bufio.NewScanner(inR)
		for s.Scan() {
			var req struct{ Method string }
			_ = json.Unmarshal(s.Bytes(), &req)
			lines, ok := answers[req.Method]
			if !ok {
				return
			}
			for _, l := range lines {
				if _, err := io.WriteString(outW, l+"\n"); err != nil {
					return
				}
			}
		}
	}()
	return agentProcess{in: inW, out: outR, stop: func() {
		*stopped++
		_ = inW.Close()
		_ = outR.Close()
	}}
}

func recordedAnswer(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/billing_answer.json")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func answersWith(billing ...string) map[string][]string {
	return map[string][]string{
		"initialize":    {`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`},
		"_x.ai/billing": billing,
	}
}

func TestAskBillingReadsTheRecordedPeriod(t *testing.T) {
	stopped := 0
	q, err := askBilling(fakeAgent(answersWith(
		`{"jsonrpc":"2.0","method":"_x.ai/models/update","params":{}}`,
		recordedAnswer(t),
	), &stopped), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	want := contract.Window{Window: "week", ShareUnknown: true,
		StartsAt: "2026-12-22T00:00:00Z", ResetAt: "2026-12-29T00:00:00Z"}
	if q.Plan != "Free" || !q.PlanNameOnly || len(q.Windows) != 1 || q.Windows[0] != want {
		t.Fatalf("quotas = %+v", q)
	}
	if stopped != 1 {
		t.Fatalf("agent stopped %d times", stopped)
	}
}

func TestAskBillingSaysWhyThePlanIsUnknown(t *testing.T) {
	cases := []struct {
		name    string
		answers map[string][]string
		code    apiv3.QuotaReadCode
		reason  string
	}{
		{"signed out", answersWith(`{"id":2,"error":{"code":-32000,"message":"Authentication required"}}`),
			apiv3.QuotaReadAuthFailed, "signed out"},
		{"too old", answersWith(`{"id":2,"error":{"code":-32601,"message":"Method not found"}}`),
			apiv3.QuotaReadReadFailed, "too old"},
		{"other refusal", answersWith(`{"id":2,"error":{"code":-32603,"message":"x"}}`),
			apiv3.QuotaReadReadFailed, "code -32603"},
		{"closed", map[string][]string{}, apiv3.QuotaReadReadFailed, "closed without answering"},
		{"no period", answersWith(`{"id":2,"result":{"config":{}}}`),
			apiv3.QuotaReadReadFailed, "no current plan period"},
	}
	for _, c := range cases {
		stopped := 0
		q, err := askBilling(fakeAgent(c.answers, &stopped), time.Minute)
		var f *contract.Failure
		ok := errors.As(err, &f)
		if q != nil || !ok || f.Code != c.code || !strings.Contains(f.Reason, c.reason) {
			t.Errorf("%s: quotas %+v, error %v", c.name, q, err)
		}
		if stopped != 1 {
			t.Errorf("%s: agent stopped %d times", c.name, stopped)
		}
	}
}

func TestAskBillingStopsASilentAgent(t *testing.T) {
	stopped := 0
	silent := map[string][]string{"initialize": {}}
	_, err := askBilling(fakeAgent(silent, &stopped), 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "in time") || stopped != 1 {
		t.Fatalf("err = %v, stopped %d", err, stopped)
	}
}
