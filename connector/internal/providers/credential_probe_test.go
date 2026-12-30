package providers

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestJudgeKeyAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		err    error
		want   apiv3.CredentialProbeStatus
	}{
		"accepted":           {200, `{}`, nil, apiv3.CredentialProbeValid},
		"refused":            {401, `{}`, nil, apiv3.CredentialProbeRefused},
		"forbidden":          {403, `{}`, nil, apiv3.CredentialProbeRefused},
		"refused by a code":  {400, `{"error":{"details":[{"reason":"API_KEY_INVALID"}]}}`, nil, apiv3.CredentialProbeRefused},
		"another bad call":   {400, `{"error":{"message":"API key"}}`, nil, apiv3.CredentialProbeTransientError},
		"no credit":          {402, `{}`, nil, apiv3.CredentialProbeExhausted},
		"rate limit":         {429, `{}`, nil, apiv3.CredentialProbeTransientError},
		"provider down":      {503, ``, nil, apiv3.CredentialProbeTransientError},
		"provider not found": {0, ``, errors.New("no route"), apiv3.CredentialProbeTransientError},
	} {
		if got := judgeKeyAnswer(tc.status, []byte(tc.body), tc.err); got.Status != tc.want || got.Detail == "" {
			t.Errorf("%s = %+v, want %s", name, got, tc.want)
		}
	}
}

func TestOpenRouterProbeReadsTheBalance(t *testing.T) {
	probe := func(body string) contract.CredentialProbe {
		return probeOpenRouterKey(func(_ string, headers map[string]string) (int, []byte, error) {
			if headers["Authorization"] != "Bearer test-value" {
				t.Error("the key is not in its header")
			}
			return 200, []byte(body), nil
		}, contract.NewAccountSecret("test-value"))
	}
	if got := probe(`{"data":{"limit":10,"limit_remaining":4}}`); got.Status != apiv3.CredentialProbeValid || got.Balance == nil || got.Balance.Amount != 4 {
		t.Errorf("credit left = %+v", got)
	}
	if got := probe(`{"data":{"limit":10,"limit_remaining":0}}`); got.Status != apiv3.CredentialProbeExhausted {
		t.Errorf("no credit = %+v", got)
	}
	if got := probe(`{"data":{"limit":0,"limit_remaining":0}}`); got.Status != apiv3.CredentialProbeValid {
		t.Errorf("a key kept to the free models = %+v", got)
	}
	if got := probe(`{"data":{"limit":null}}`); got.Status != apiv3.CredentialProbeValid || got.Balance != nil {
		t.Errorf("no limit = %+v", got)
	}
}

func TestOpenRouterKeyQuotas(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	for reset, window := range map[string]string{`"daily"`: "credit_day", `"weekly"`: "credit_week", `"monthly"`: "credit_month", `null`: "credit"} {
		body := []byte(`{"data":{"limit":10,"limit_remaining":4,"limit_reset":` + reset + `,"free_model_daily_requests":{"used":5,"limit":50}}}`)
		managed, err := openRouterKeyQuotas(body, now)
		if err != nil || len(managed.Windows) != 2 || managed.Windows[1].Window != window {
			t.Fatalf("%s: managed key = %+v, %v", reset, managed, err)
		}
		onMachine, err := OpenRouterQuotas(body, now)
		if err != nil || !reflect.DeepEqual(managed, onMachine) {
			t.Errorf("%s: machine key = %+v, %v, managed key = %+v", reset, onMachine, err, managed)
		}
	}
	var failure *contract.Failure
	if _, err := openRouterKeyQuotas([]byte(`{"data":{"limit":null}}`), now); !errors.As(err, &failure) || failure.Code != apiv3.QuotaReadNoEndpoint {
		t.Errorf("no limit = %v", err)
	}
}
