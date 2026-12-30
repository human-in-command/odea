package providers

// The OpenRouter account of OpenCode, and its quota, read from OpenRouter's
// `GET /api/v1/key` with the key itself (measured): its spending limit in dollars
// (`limit`, `limit_remaining`, `limit_reset`) and the daily allowance of free
// requests (`free_model_daily_requests`), which OpenRouter resets at midnight UTC.
//
// The key is read from a file, never from the configuration: the section's
// `cle_fichier`, otherwise the `{file:…}` that OpenCode's own configuration
// gives for `provider.openrouter.options.apiKey`. It is sent to OpenRouter only,
// and its identifier in Odea is a digest of it (neither the key nor its start).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	// OpenRouterKeyInfo: the key's own state (limit, usage, free allowance).
	OpenRouterKeyInfo   = "https://openrouter.ai/api/v1/key"
	openRouterCacheTTL  = 5 * time.Minute
	openRouterMaxKeyLen = 200
)

// ErrNoOpenRouter: no readable key.
var ErrNoOpenRouter = errors.New("OpenRouter key missing or unreadable")

// reFileRef: `{file:<path>}` in OpenCode's configuration.
var reFileRef = regexp.MustCompile(`^\{file:([^}]+)\}$`)

// OpenRouter: the machine's OpenRouter account (OpenCode).
type OpenRouter struct {
	conf *config.AccountConfig
	home string
	// fetch: the body of GET /api/v1/key (replaceable by tests).
	fetch func(key string) ([]byte, error)

	mu     sync.Mutex
	cached time.Time
	quota  *contract.Quotas
	err    error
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

// keyFile: where the key lives ("": nowhere known).
func (o *OpenRouter) keyFile() string {
	if o.conf != nil && !o.conf.Disabled && o.conf.KeyFile != "" {
		return machine.Expand(o.conf.KeyFile)
	}
	return openCodeKeyFile(o.home, OpenCodeKeyFile)
}

// OpenCodeKeyFile (pure): the file OpenCode's configuration names for the
// OpenRouter key (`"apiKey": "{file:<path>}"`), "" if it names none. Comments
// (`//` lines of the JSONC form) are ignored.
func OpenCodeKeyFile(config string) string {
	var lines []string
	for _, l := range strings.Split(config, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "//") {
			lines = append(lines, l)
		}
	}
	var doc struct {
		Provider map[string]struct {
			Options struct {
				APIKey string `json:"apiKey"`
			} `json:"options"`
		} `json:"provider"`
	}
	if json.Unmarshal([]byte(strings.Join(lines, "\n")), &doc) != nil {
		return ""
	}
	m := reFileRef.FindStringSubmatch(strings.TrimSpace(doc.Provider["openrouter"].Options.APIKey))
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// credential: the key read from its file.
func (o *OpenRouter) credential() CredentialResult {
	return FindCredential(keyFormat(openRouterMaxKeyLen), fileSource("key_file", o.keyFile()))
}

// MachineAccounts: one account when OpenCode can read a key.
func (o *OpenRouter) MachineAccounts() ([]contract.LocalAccount, error) {
	k := o.credential().Value.Reveal()
	if k == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(k))
	return []contract.LocalAccount{{
		Provider: "openrouter", Label: "OpenRouter (OpenCode)", Type: "subscription", BillingTier: "free",
		Tools: []string{"opencode", "pi", "dsh"},
		Conf:  contract.AccountConf{IdentityKey: "openrouter:key:" + hex.EncodeToString(sum[:8])},
	}}, nil
}

// Identifier: `openrouter:key:<digest>` — neither the key nor its start.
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

// ReadQuotas: the last reading, run again after five minutes.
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
	body, err := o.fetch(k)
	if err != nil {
		o.quota, o.err = nil, err
		return o.quota, o.err
	}
	o.quota, o.err = OpenRouterQuotas(body, time.Now())
	return o.quota, o.err
}

// fetchOpenRouterKey: GET /api/v1/key. The error never carries the key.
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
		return nil, &contract.Failure{Reason: fmt.Sprintf("OpenRouter /api/v1/key : HTTP %d", resp.StatusCode), Code: apiv3.QuotaReadAuthFailed}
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

// OpenRouterQuotas (pure): the `day` window of the free allowance and the credit
// window of the key's spending limit, each when the answer carries it.
func OpenRouterQuotas(body []byte, now time.Time) (*contract.Quotas, error) {
	var r struct {
		Data openRouterKeyState `json:"data"`
	}
	unreadable := errors.New("OpenRouter /api/v1/key: unreadable free tier allowance or spending limit")
	if json.Unmarshal(body, &r) != nil {
		return nil, unreadable
	}
	var windows []contract.Window
	if free := r.Data.Free; free != nil && free.Limit > 0 {
		windows = append(windows, contract.Window{Window: "day", Utilization: usedPercent(free.Used, free.Limit),
			ResetAt: openRouterReset("daily", now), Used: &free.Used, Limit: &free.Limit})
	}
	if credit, ok := openRouterCredit(r.Data, now); ok {
		windows = append(windows, credit)
	}
	if len(windows) == 0 {
		return nil, unreadable
	}
	return &contract.Quotas{Reliability: contract.Observed, Windows: windows}, nil
}

// openRouterCredit (pure): a limit that renews is `credit_day`, `credit_week` or
// `credit_month`; one that does not is `credit`, ending when the key expires.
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
