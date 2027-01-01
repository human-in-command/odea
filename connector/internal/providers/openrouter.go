package providers

// The key is read from a file, never from the configuration, and sent to OpenRouter only.
// OpenRouter resets the free daily allowance of requests at midnight UTC.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
	"odea/shared/keyfingerprint"
)

const (
	OpenRouterKeyInfo   = "https://openrouter.ai/api/v1/key"
	openRouterCacheTTL  = 5 * time.Minute
	openRouterMaxKeyLen = 200
)

var ErrNoOpenRouter = errors.New("OpenRouter key missing or unreadable")

var reFileRef = regexp.MustCompile(`^\{file:([^}]+)\}$`)

type OpenRouter struct {
	conf  *config.AccountConfig
	home  string
	fetch func(key string) ([]byte, error)

	mu     sync.Mutex
	cached time.Time
	quota  *contract.Quotas
	err    error

	refused refusedCredentials
}

func newOpenRouter(conf *config.AccountConfig) *OpenRouter {
	return &OpenRouter{conf: conf, home: machine.PersonalFolder(), fetch: fetchOpenRouterKey}
}

func (*OpenRouter) Name() string              { return "openrouter" }
func (*OpenRouter) Label() string             { return "OpenRouter" }
func (*OpenRouter) WhyNot() map[string]string { return nil }

func (*OpenRouter) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{"odea/account.quota.read": {
		Via: "GET openrouter.ai/api/v1/key with the key: daily free-request allowance and spending limit", Reliability: contract.Observed,
	}}
}

func (o *OpenRouter) keyFile() string {
	if o.conf != nil && !o.conf.Disabled && o.conf.KeyFile != "" {
		return machine.Expand(o.conf.KeyFile)
	}
	return openCodeKeyFile(o.home, OpenCodeKeyFile)
}

func OpenCodeKeyFile(config string) string { return openCodeConfigKeyFile(config, "openrouter") }

func (o *OpenRouter) credential() CredentialResult {
	return FindCredential(keyFormat(openRouterMaxKeyLen), fileSource("key_file", o.keyFile()))
}

func (o *OpenRouter) MachineAccounts() ([]contract.LocalAccount, error) {
	k := o.credential().Value.Reveal()
	if k == "" {
		return nil, nil
	}
	identity, _ := keyfingerprint.Identity("openrouter", k)
	return []contract.LocalAccount{{
		Provider: "openrouter", Label: "OpenRouter (OpenCode)", Type: "subscription", BillingTier: "free",
		AccessMode: apiv3.AccessModeAPIKey,
		Conf:       contract.AccountConf{IdentityKey: identity},
	}}, nil
}

// The identifier carries a digest of the key: neither the key nor its start may appear in it.
func (*OpenRouter) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

func (o *OpenRouter) ReadQuotasCondition(contract.LocalAccount) string {
	if o.credential().Value.Reveal() == "" {
		return "OpenRouter key not found (key_file, or {file:…} in OpenCode config)"
	}
	return ""
}

func (o *OpenRouter) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if o.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadAuthFailed
	}
	return ""
}

func (o *OpenRouter) ReadQuotas(contract.LocalAccount) (*contract.Quotas, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.cached.IsZero() && time.Since(o.cached) < openRouterCacheTTL {
		return o.quota, o.err
	}
	o.cached = time.Now()
	k := o.credential().Value.Reveal()
	if k == "" {
		o.quota, o.err = nil, ErrNoOpenRouter
		return o.quota, o.err
	}
	o.quota, o.err = o.refused.read(k, func() (*contract.Quotas, error) {
		body, err := o.fetch(k)
		if err != nil {
			return nil, err
		}
		return OpenRouterQuotas(body, time.Now())
	})
	if unauthorized(o.err) != nil {
		o.cached = time.Time{}
	}
	return o.quota, o.err
}

// The error never carries the key.
func fetchOpenRouterKey(key string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, OpenRouterKeyInfo, nil)
	if err != nil {
		return nil, &contract.Failure{Reason: "OpenRouter request failed", Code: apiv3.QuotaReadReadFailed}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	c := &http.Client{Timeout: 20 * time.Second, CheckRedirect: api.CheckRedirect}
	resp, err := c.Do(req)
	if err != nil {
		return nil, &contract.Failure{Reason: "OpenRouter unreachable", Code: apiv3.QuotaReadReadFailed}
	}
	defer resp.Body.Close()
	var b []byte
	buf := make([]byte, 32<<10)
	for len(b) < 256<<10 {
		n, e := resp.Body.Read(buf)
		b = append(b, buf[:n]...)
		if e != nil {
			break
		}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &contract.Failure{Reason: fmt.Sprintf("OpenRouter /api/v1/key : HTTP %d", resp.StatusCode), Code: apiv3.QuotaReadAuthFailed, Unauthorized: resp.StatusCode == http.StatusUnauthorized}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &contract.Failure{Reason: fmt.Sprintf("OpenRouter /api/v1/key : HTTP %d", resp.StatusCode), Code: apiv3.QuotaReadRateLimited}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &contract.Failure{Reason: fmt.Sprintf("OpenRouter /api/v1/key : HTTP %d", resp.StatusCode), Code: apiv3.QuotaReadReadFailed}
	}
	return b, nil
}

type openRouterKeyState struct {
	Limit          *float64 `json:"limit"`
	LimitRemaining *float64 `json:"limit_remaining"`
	LimitReset     *string  `json:"limit_reset"`
	ExpiresAt      *string  `json:"expires_at"`
	Free           *struct {
		Used  float64 `json:"used"`
		Limit float64 `json:"limit"`
	} `json:"free_model_daily_requests"`
}

func readOpenRouterKeyState(body []byte) (openRouterKeyState, bool) {
	var answer struct {
		Data openRouterKeyState `json:"data"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return openRouterKeyState{}, false
	}
	return answer.Data, true
}

func OpenRouterQuotas(body []byte, now time.Time) (*contract.Quotas, error) {
	unreadable := errors.New("OpenRouter /api/v1/key: unreadable free tier allowance or spending limit")
	state, ok := readOpenRouterKeyState(body)
	if !ok {
		return nil, unreadable
	}
	var windows []contract.Window
	if free := state.Free; free != nil && free.Limit > 0 {
		windows = append(windows, contract.Window{Window: "day", Utilization: usedPercent(free.Used, free.Limit),
			ResetAt: openRouterReset("daily", now), Used: &free.Used, Limit: &free.Limit})
	}
	if credit, ok := openRouterCredit(state, now); ok {
		windows = append(windows, credit)
	}
	if len(windows) == 0 {
		return nil, unreadable
	}
	return &contract.Quotas{Reliability: contract.Observed, Windows: windows}, nil
}

func openRouterCredit(state openRouterKeyState, now time.Time) (contract.Window, bool) {
	if state.Limit == nil || *state.Limit <= 0 || state.LimitRemaining == nil {
		return contract.Window{}, false
	}
	limit := *state.Limit
	used := min(max(limit-*state.LimitRemaining, 0), limit)
	out := contract.Window{Window: "credit", Utilization: usedPercent(used, limit), Used: &used, Limit: &limit}
	reset := ""
	if state.LimitReset != nil {
		reset = *state.LimitReset
	}
	switch reset {
	case "daily":
		out.Window = "credit_day"
	case "weekly":
		out.Window = "credit_week"
	case "monthly":
		out.Window = "credit_month"
	}
	out.ResetAt = openRouterReset(reset, now)
	if reset == "" && state.ExpiresAt != nil {
		if end, err := time.Parse(time.RFC3339, *state.ExpiresAt); err == nil {
			out.ResetAt = end.UTC().Format(time.RFC3339)
		}
	}
	return out, true
}

func openRouterReset(reset string, now time.Time) string {
	year, month, dayOfMonth := now.UTC().Date()
	day := time.Date(year, month, dayOfMonth, 0, 0, 0, 0, time.UTC)
	var end time.Time
	switch reset {
	case "daily":
		end = day.AddDate(0, 0, 1)
	case "weekly":
		end = day.AddDate(0, 0, 7-(int(day.Weekday())+6)%7)
	case "monthly":
		end = day.AddDate(0, 1, 1-dayOfMonth)
	default:
		return ""
	}
	return end.Format(time.RFC3339)
}

func usedPercent(used, limit float64) float64 {
	return min(max(used/limit*100, 0), 100)
}
