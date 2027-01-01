// An account is identified by the provider's stable identifier, never by a token or a fingerprint of one.
// Login credentials are read at each quota reading, in memory, and never logged, returned or sent to Odea.
// Errors are said in few words, never with the body of a response.
package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	HTTPTimeout    = 15 * time.Second
	Agent          = "odea-connector/1"
	AnthropicUsage = "https://api.anthropic.com/api/oauth/usage"
	// Z.ai's quota endpoint for the GLM Coding Plan. The glm-agents CLI is retired, so the key is read here.
	ZaiQuota = "https://api.z.ai/api/monitor/usage/quota/limit"
)

var (
	reUUID    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	reZaiKey  = regexp.MustCompile(`^account-provider:coding-plan:account:zai-individual-coding-plan:account:([^:]+):api-key$`)
	reIDCompt = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
)

// All lists the registered providers. zcodeCredentials comes from the caller: importing the ZCode adapter would pull in its SQLite dependency for one constant; empty if the tool is not registered.
func All(conf *config.MachineConfig, zcodeCredentials string) []contract.Provider {
	return []contract.Provider{
		newAnthropic(conf.AccountSection("anthropic")),
		&Zai{conf: conf.AccountSection("zai"), zcodeCredentials: zcodeCredentials},
		newCursor(conf.AccountSection("cursor")),
		newGoogle(conf.AccountSection("google")),
		newOpenCodeZen(conf.AccountSection("opencode")),
		newOpenRouter(conf.AccountSection("openrouter")),
		newKilo(conf.AccountSection("kilo")),
		newRequesty(conf.AccountSection("requesty")),
		newLocalOpenAI(conf.AccountSection("local")),
		newMistral(conf.AccountSection("mistral")),
		newXAI(conf.AccountSection("xai")),
		newOpenAI(conf.AccountSection("openai")),
	}
}

func ZaiAccountID(names []string) string {
	ids := map[string]bool{}
	for _, k := range names {
		m := reZaiKey.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		i, err := url.PathUnescape(m[1])
		if err != nil {
			i = m[1]
		}
		if reIDCompt.MatchString(i) {
			ids[strings.ToLower(i)] = true
		}
	}
	if len(ids) != 1 {
		return ""
	}
	for i := range ids {
		return i
	}
	return ""
}

// The providerId comes from the `account-provider:<pid>:identity` entry that ZCode 0.17.0 writes at sign-in.
// The `account:` prefix of the pid is dropped, since the identifier carries no `:`.
func ZaiOAuthAccountID(names []string) string {
	const prefix, suffix = "account-provider:", ":identity"
	ids := map[string]bool{}
	for _, k := range names {
		if !strings.HasPrefix(k, prefix) || !strings.HasSuffix(k, suffix) {
			continue
		}
		pid := k[len(prefix) : len(k)-len(suffix)]
		if i := strings.IndexByte(pid, ':'); i >= 0 {
			pid = pid[i+1:]
		}
		if reIDCompt.MatchString(pid) {
			ids[pid] = true
		}
	}
	if len(ids) != 1 {
		return ""
	}
	for i := range ids {
		return i
	}
	return ""
}

// Measured deviation from the Python: an OSError while reading a 200 body (never seen) is classified like a network failure by api.Request.
// The reason stays free of secrets.
func getJSON(address string, headers map[string]string) ([]byte, error) {
	status, raw, respHeaders, err := api.RequestHeaders("GET", address, nil, headers, HTTPTimeout, nil)
	if err != nil {
		if errors.Is(err, api.ErrUnreadableAddress) {
			return nil, &contract.Failure{Reason: "provider unreachable (ValueError)", Code: apiv3.QuotaReadReadFailed}
		}
		name := "URLError"
		if errors.Is(err, api.ErrTimeout) {
			name = "TimeoutError"
		}
		return nil, &contract.Failure{Reason: "provider unreachable (" + name + ")", Code: apiv3.QuotaReadReadFailed}
	}
	switch {
	case status == 401:
		return nil, &contract.Failure{Reason: "credentials refused (401): token expired or revoked", Code: apiv3.QuotaReadAuthFailed, Unauthorized: true}
	case status == 403:
		return nil, &contract.Failure{Reason: fmt.Sprintf("provider: HTTP %d", status), Code: apiv3.QuotaReadAuthFailed}
	case status == 402:
		return nil, &contract.Failure{Reason: "provider: balance exhausted (402)", Code: apiv3.QuotaReadReadFailed}
	case status == 429:
		return nil, &contract.Failure{Reason: Reason429, RetryAfter: ReadRetryAfter(respHeaders.Get("Retry-After"), time.Now()), Code: apiv3.QuotaReadRateLimited}
	case status == 502:
		return nil, &contract.Failure{Reason: Reason502, RetryAfter: ReadRetryAfter(respHeaders.Get("Retry-After"), time.Now()), Code: apiv3.QuotaReadReadFailed}
	case status == 503:
		return nil, &contract.Failure{Reason: Reason503, RetryAfter: ReadRetryAfter(respHeaders.Get("Retry-After"), time.Now()), Code: apiv3.QuotaReadReadFailed}
	case status >= 400:
		return nil, &contract.Failure{Reason: fmt.Sprintf("provider: HTTP %d", status), Code: apiv3.QuotaReadReadFailed}
	}
	clean := []byte(strings.ToValidUTF8(string(raw), "\ufffd"))
	if !json.Valid(clean) {
		return nil, &contract.Failure{Reason: "unreadable response from provider", Code: apiv3.QuotaReadReadFailed}
	}
	return clean, nil
}

var reQuotaScope = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)

func normalizeScope(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	if !reQuotaScope.MatchString(s) {
		return ""
	}
	return s
}

type anthropicWindowUsage struct {
	Utilization jsonFloat       `json:"utilization"`
	ResetsAt    json.RawMessage `json:"resets_at"`
}

type anthropicLimitScope struct {
	Model *struct {
		DisplayName jsonString `json:"display_name"`
		ID          jsonString `json:"id"`
	} `json:"model"`
}

type anthropicLimitEntry struct {
	Group    jsonString      `json:"group"`
	Kind     jsonString      `json:"kind"`
	Percent  jsonFloat       `json:"percent"`
	ResetsAt json.RawMessage `json:"resets_at"`
	Scope    json.RawMessage `json:"scope"`
}

type anthropicUsageResponse struct {
	FiveHour       json.RawMessage `json:"five_hour"`
	Limits         json.RawMessage `json:"limits"`
	SevenDay       json.RawMessage `json:"seven_day"`
	SevenDayOpus   json.RawMessage `json:"seven_day_opus"`
	SevenDaySonnet json.RawMessage `json:"seven_day_sonnet"`
}

func decodeAnthropicWindow(raw json.RawMessage) *anthropicWindowUsage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var w anthropicWindowUsage
	if json.Unmarshal(raw, &w) != nil {
		return nil
	}
	return &w
}

func anthropicLimitWindow(l *anthropicLimitEntry) (string, bool) {
	group := string(l.Group)
	kind := string(l.Kind)
	switch {
	case group == "weekly" || strings.HasPrefix(kind, "weekly"):
		return "week", true
	case group == "five_hour" || strings.HasPrefix(kind, "five_hour"):
		return "5h", true
	default:
		return "", false
	}
}

func parseAnthropicLimitScope(rawScope json.RawMessage) (string, bool) {
	b := bytes.TrimSpace(rawScope)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return "", true
	}
	var sc anthropicLimitScope
	if json.Unmarshal(b, &sc) != nil || sc.Model == nil {
		return "", false
	}
	for _, name := range []string{string(sc.Model.DisplayName), string(sc.Model.ID)} {
		if norm := normalizeScope(name); norm != "" {
			return norm, true
		}
	}
	return "", false
}

// The structured `limits` array comes first: it alone exposes model-scoped limits such as Fable.
// The legacy top-level keys (seven_day, seven_day_opus, seven_day_sonnet) are read only when `limits` is absent.
func AnthropicWindows(raw []byte) []contract.Window {
	var resp anthropicUsageResponse
	if len(raw) == 0 || json.Unmarshal(raw, &resp) != nil {
		return nil
	}
	var out []contract.Window
	seen := map[[2]string]bool{}
	add := func(scope, window string, util float64, resetAt string) {
		key := [2]string{scope, window}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, contract.Window{
			Scope: scope, Window: window, Utilization: util, ResetAt: resetAt,
		})
	}
	if f := decodeAnthropicWindow(resp.FiveHour); f != nil {
		if p, ok := f.Utilization.nonNeg(); ok {
			add("", "5h", p, resetFromRaw(f.ResetsAt))
		}
	}
	fromLimits := false
	var limits []json.RawMessage
	if len(bytes.TrimSpace(resp.Limits)) > 0 {
		_ = json.Unmarshal(resp.Limits, &limits)
	}
	for _, x := range limits {
		var l anthropicLimitEntry
		if json.Unmarshal(x, &l) != nil {
			continue
		}
		win, okWin := anthropicLimitWindow(&l)
		p, okPct := l.Percent.nonNeg()
		sc, okScope := parseAnthropicLimitScope(l.Scope)
		if !okWin || !okPct || !okScope {
			continue
		}
		add(sc, win, p, resetFromRaw(l.ResetsAt))
		fromLimits = true
	}
	if !fromLimits {
		for _, spec := range []struct {
			raw    json.RawMessage
			scope  string
			window string
		}{
			{resp.SevenDay, "", "week"},
			{resp.SevenDayOpus, "opus", "week"},
			{resp.SevenDaySonnet, "sonnet", "week"},
		} {
			if f := decodeAnthropicWindow(spec.raw); f != nil {
				if p, ok := f.Utilization.nonNeg(); ok {
					add(spec.scope, spec.window, p, resetFromRaw(f.ResetsAt))
				}
			}
		}
	}
	return out
}

// The glm-agents CLI no longer returns a local estimate: when its API is silent there is no window, and Odea keeps the last real measurement with its time.
// Reliability drops to assumed when the source is not the API.
func ZaiWindows(snap *ZaiQuotaSnapshot) ([]contract.Window, string) {
	if snap == nil {
		return nil, ""
	}
	var out []contract.Window
	for _, kv := range [][2]string{{"five_hour", "5h"}, {"week", "week"}} {
		l := snap.Limits[kv[0]]
		if l != nil && l.Percent >= 0 {
			out = append(out, contract.Window{Window: kv[1], Utilization: l.Percent, ResetAt: l.ResetAt})
		}
	}
	reliability := contract.Assumed
	if snap.Source == "api" {
		reliability = ""
	}
	return out, reliability
}

func ZaiNoWindowReason(snap *ZaiQuotaSnapshot) string {
	if snap != nil {
		for _, t := range snap.Errors {
			if strings.TrimSpace(t) != "" {
				return "Z.ai: no measurement (" + t + ")"
			}
		}
	}
	return "Z.ai: no readable window"
}

type Anthropic struct {
	conf                    *config.AccountConfig
	home                    string
	keyCache                apiKeyCache
	SessionQuotas           func() *contract.Quotas
	DisableStoredLoginQuota bool
	login                   contract.LoginReader
	fetchJSON               func(url string, headers map[string]string) ([]byte, error)
	// The usage API answers 429: no call is made while the backoff runs; the normal pace returns at the first success.
	backoff Backoff
	refused refusedCredentials
}

func (a *Anthropic) WireLoginReader(reader contract.LoginReader) { a.login = reader }

func (a *Anthropic) WireSessionQuotas(read func() *contract.Quotas) { a.SessionQuotas = read }

func (a *Anthropic) SetStoredLoginQuota(enabled bool) { a.DisableStoredLoginQuota = !enabled }

func (a *Anthropic) loginPaths() (string, string) {
	if a.login == nil {
		return "", ""
	}
	return a.login.LoginPaths()
}

func (a *Anthropic) credentialsPath() string {
	credentials, _ := a.loginPaths()
	return credentials
}

func (*Anthropic) Name() string  { return "anthropic" }
func (*Anthropic) Label() string { return "Anthropic" }

func (*Anthropic) WhyNot() map[string]string { return nil }

func (a *Anthropic) AllMeans() map[string]contract.Means {
	if a.DisableStoredLoginQuota {
		return map[string]contract.Means{"odea/account.quota.read": {
			Via: "Claude Code status line (rate_limits)", Reliability: contract.Observed}}
	}
	return map[string]contract.Means{"odea/account.quota.read": {
		Via: "GET api.anthropic.com/api/oauth/usage (internal endpoint, 5h and 7d windows)", Reliability: contract.Observed}}
}

func (a *Anthropic) MachineAccounts() ([]contract.LocalAccount, error) {
	var out []contract.LocalAccount
	subscription, ok := a.subscriptionAccount()
	if ok {
		out = append(out, subscription)
	}
	return append(out, a.apiMachineAccounts()...), nil
}

// Claude Code's credentials file is checked for presence only: its content is never read here.
func (a *Anthropic) subscriptionAccount() (contract.LocalAccount, bool) {
	label, usageURL := "Claude", ""
	creds, cfg := a.loginPaths()
	var tools []string
	configured := a.conf != nil && !a.conf.Disabled && !keysOnlySection(a.conf)
	if configured {
		if a.conf.Label != "" {
			label = a.conf.Label
		}
		if len(a.conf.Tools) > 0 {
			tools = append([]string(nil), a.conf.Tools...)
		}
		if a.conf.Credentials != "" {
			creds = a.conf.Credentials
		}
		if a.conf.Config != "" {
			cfg = a.conf.Config
		}
		if a.conf.URL != "" {
			usageURL = a.conf.URL
		}
	}
	accConf := contract.AccountConf{CredentialsPath: creds, ConfigPath: cfg}
	if usageURL != "" {
		accConf.UsageURL = usageURL
	}
	acc := contract.LocalAccount{
		Provider: "anthropic", Label: contract.Truncate(label, 100), Type: "subscription",
		AccessMode: apiv3.AccessModeLogin, ConfiguredTools: tools,
		Conf: accConf,
	}
	if !configured && !machine.IsRegularFile(machine.Expand(creds)) {
		if !a.DisableStoredLoginQuota || (a.Identifier(acc) == "" && (a.SessionQuotas == nil || a.SessionQuotas() == nil)) {
			return contract.LocalAccount{}, false
		}
	}
	return acc, true
}

func (a *Anthropic) Identifier(c contract.LocalAccount) string {
	if isAPIAccount(c) {
		return c.Conf.IdentityKey
	}
	if a.login == nil {
		return ""
	}
	identity, ok := a.login.ReadLoginIdentity(c.Conf.ConfigPath)
	if !ok {
		return ""
	}
	org, acc := identity.Organization, identity.Account
	if reUUID.MatchString(org) && reUUID.MatchString(acc) {
		return "anthropic:" + strings.ToLower(org) + ":" + strings.ToLower(acc)
	}
	return ""
}

func (a *Anthropic) ReadQuotas(c contract.LocalAccount) (*contract.Quotas, error) {
	if isAPIAccount(c) {
		reason, code := a.apiAccounts().quotaCondition(c)
		return nil, &contract.Failure{Reason: reason, Code: code}
	}
	if a.DisableStoredLoginQuota {
		if a.SessionQuotas == nil {
			return nil, &contract.Failure{Reason: "no Claude Code status line quota source", Code: apiv3.QuotaReadNoRecentRateLimit}
		}
		q := a.SessionQuotas()
		if q == nil || len(q.Windows) == 0 {
			return nil, &contract.Failure{Reason: "no recent Claude Code status line rate limit reported", Code: apiv3.QuotaReadNoRecentRateLimit}
		}
		out := *q
		if out.Reliability == "" {
			out.Reliability = contract.Observed
		}
		return &out, nil
	}
	if r := a.reconnection(c); r != "" {
		return nil, &contract.Failure{Reason: r, Code: apiv3.QuotaReadAuthFailed}
	}
	var stored contract.StoredLogin
	var readable bool
	if a.login != nil {
		stored, readable = a.login.ReadStoredLogin(c.Conf.CredentialsPath)
	}
	if !readable {
		return nil, &contract.Failure{Reason: "Claude credentials missing or unreadable", Code: apiv3.QuotaReadAuthFailed}
	}
	if stored.Token.Empty() {
		return nil, &contract.Failure{Reason: "no Claude OAuth token on this machine", Code: apiv3.QuotaReadAuthFailed}
	}
	if rest := a.backoff.Waiting(time.Now()); rest > 0 {
		// One more call would keep the rate limit going, so none is made.
		// The reason stays the same (429) and the last measurement is kept with its age.
		return nil, &contract.Failure{Reason: Reason429, Code: apiv3.QuotaReadRateLimited}
	}
	return a.refused.read(stored.Token.Reveal(), func() (*contract.Quotas, error) { return a.readUsage(c, stored) })
}

func (a *Anthropic) readUsage(c contract.LocalAccount, stored contract.StoredLogin) (*contract.Quotas, error) {
	fetch := a.fetchJSON
	if fetch == nil {
		fetch = getJSON
	}
	body, err := fetch(valueOr(c.Conf.UsageURL, AnthropicUsage), map[string]string{
		"Authorization": "Bearer " + stored.Token.Reveal(), "anthropic-beta": "oauth-2025-04-20", "User-Agent": Agent})
	if err != nil {
		var e *contract.Failure
		if errors.As(err, &e) && e.Reason == Reason429 {
			a.backoff.Failure429(time.Now(), e.RetryAfter)
		}
		return nil, err
	}
	a.backoff.Success()
	fen := AnthropicWindows(body)
	if len(fen) == 0 {
		return nil, &contract.Failure{Reason: "unexpected response from Claude usage API", Code: apiv3.QuotaReadReadFailed}
	}
	return &contract.Quotas{Windows: fen, Plan: stored.Plan}, nil
}

func (a *Anthropic) reconnection(c contract.LocalAccount) string {
	if a.login == nil {
		return ""
	}
	return a.login.LoginToRedoReason(c.Conf.CredentialsPath)
}
