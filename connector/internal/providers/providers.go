// Package providers carries the provider adapters (formerly
// `agora_fournisseurs.py`, ported as is): Anthropic, Z.ai.
//
// An account is GLOBAL: it is identified by a STABLE identifier of the
// provider (`Identifier`), never by a token or a fingerprint of a token.
// The login credentials are read at EACH quota reading, in memory, and do
// not leave the method that calls the provider: never logged, returned or
// sent to Odea. An error is said in few words (never the body of a
// response).
package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/claude"
	"odea/shared/apiv3"
)

// Constants taken from the Python. The ~/.claude path lives with its tool
// (claude.Credentials, claude.ConfigJSON); that of ZCode (~/.zcode)
// likewise, but resolved by the connector rather than imported here
// (contract.CredentialsPath — `Zai.zcodeCredentials`).
const (
	HTTPTimeout    = 15 * time.Second
	Agent          = "odea-connector/1"
	AnthropicUsage = "https://api.anthropic.com/api/oauth/usage"
	// ZaiQuota: the limits of the GLM Coding Plan (5 h window, week), GET
	// with the plan's API key (read here, glm-agents is retired).
	ZaiQuota = "https://api.z.ai/api/monitor/usage/quota/limit"
)

var (
	reUUID    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	reZaiKey  = regexp.MustCompile(`^account-provider:coding-plan:account:zai-individual-coding-plan:account:([^:]+):api-key$`)
	reIDCompt = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
)

// All: the registered providers, in the order of the Python; `conf`: the
// machine configuration (accounts / comptes section). `zcodeCredentials`:
// contract.CredentialsPath of the ZCode tool, resolved by the caller (this
// avoids importing the ZCode adapter, and its whole SQLite dependency, for
// this single constant); "" if the tool is not registered.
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

// ZaiAccountID follows `id_compte_zai`: the key NAMES of ZCode's credentials
// → the id of the Z.ai account, if there is exactly one.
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

// ZaiOAuthAccountID follows the OAuth complement: the entry names of an OAuth
// vault → the providerId carried by the account identity
// (`account-provider:<pid>:identity`, written at ZCode 0.17.0 sign-in) —
// "zai-individual-coding-plan" if there is exactly one. The `account:`
// prefix of the pid, if any, is dropped (the identifier carries no `:`).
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

// getJSON follows `_get_json`, through api.Request (a single point of HTTP
// execution for the machine). Measured deviation: the Python distinction
// ValueError / URLError / TimeoutError / OSError loses its last case
// (OSError, a body read that fails after a 200 response was received — never
// seen, not tested): api.Request classifies it like a network failure
// (URLError/TimeoutError), with a reason still free of secrets.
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
		return nil, &contract.Failure{Reason: "credentials refused (401): token expired or revoked", Code: apiv3.QuotaReadAuthFailed}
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

// AnthropicWindows parses account-wide and model-scoped limits from
// `/api/oauth/usage`. Prefers the structured `limits` array (which exposes
// model-scoped limits such as Fable) and falls back to the legacy top-level
// keys (`seven_day`, `seven_day_opus`, `seven_day_sonnet`) when `limits` is
// absent.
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

// ZaiWindows follows `fenetres_zai`: (windows, reliability lowered to
// "assumed" if the source is not the API). `glm-agents quota` no longer
// returns a local estimate: silent API, no window, and Odea keeps the last
// real measurement with its time.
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

// ZaiNoWindowReason: why `glm-agents quota` returned no window — its
// first error (already free of secrets), otherwise the generic reason.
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

// -- Anthropic ------------------------------------------------------------

// Anthropic: the Claude subscription and the Anthropic API keys.
type Anthropic struct {
	conf     *config.AccountConfig
	home     string
	keyCache apiKeyCache
	// SessionQuotas: optional status-line rate_limits source from the Claude
	// adapter, used when DisableStoredLoginQuota is true.
	SessionQuotas func() *contract.Quotas
	// DisableStoredLoginQuota turns off reading ~/.claude/.credentials.json
	// and calling Anthropic's usage API; quotas come from SessionQuotas only.
	DisableStoredLoginQuota bool
	// fetchJSON: optional HTTP JSON fetcher (tests; nil defaults to getJSON).
	fetchJSON func(url string, headers map[string]string) ([]byte, error)
	// backoff: the wait after a 429 from the usage API; no call while it runs,
	// back to the normal pace at the first success.
	backoff Backoff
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

// subscriptionAccount: the subscription's account if Claude Code's credentials
// file exists (its presence only), or if the configuration names it. When
// DisableStoredLoginQuota is true, an identifiable ~/.claude.json account or a
// recent status-line snapshot also surfaces the account.
func (a *Anthropic) subscriptionAccount() (contract.LocalAccount, bool) {
	label, creds, cfg, usageURL := "Claude", claude.Credentials, claude.ConfigJSON, ""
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

type claudeConfigDoc struct {
	OAuthAccount *struct {
		OrganizationUUID jsonString `json:"organizationUuid"`
		AccountUUID      jsonString `json:"accountUuid"`
	} `json:"oauthAccount"`
}

// Identifier: `anthropic:<organizationUuid>:<accountUuid>`; "" if missing.
func (a *Anthropic) Identifier(c contract.LocalAccount) string {
	if isAPIAccount(c) {
		return c.Conf.IdentityKey
	}
	var doc claudeConfigDoc
	if !readJSONInto(valueOr(c.Conf.ConfigPath, claude.ConfigJSON), &doc) || doc.OAuthAccount == nil {
		return ""
	}
	org := string(doc.OAuthAccount.OrganizationUUID)
	acc := string(doc.OAuthAccount.AccountUUID)
	if reUUID.MatchString(org) && reUUID.MatchString(acc) {
		return "anthropic:" + strings.ToLower(org) + ":" + strings.ToLower(acc)
	}
	return ""
}

type claudeCredentialsDoc struct {
	ClaudeAIOAuth *struct {
		AccessToken      jsonString `json:"accessToken"`
		SubscriptionType jsonString `json:"subscriptionType"`
	} `json:"claudeAiOauth"`
}

// ReadQuotas: the 5-hour and 7-day windows; *contract.Failure otherwise.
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
	if r := claudeReconnection(c); r != "" {
		return nil, &contract.Failure{Reason: r, Code: apiv3.QuotaReadAuthFailed}
	}
	var credsDoc claudeCredentialsDoc
	if !readJSONInto(valueOr(c.Conf.CredentialsPath, claude.Credentials), &credsDoc) {
		return nil, &contract.Failure{Reason: "Claude credentials missing or unreadable", Code: apiv3.QuotaReadAuthFailed}
	}
	if credsDoc.ClaudeAIOAuth == nil || credsDoc.ClaudeAIOAuth.AccessToken == "" {
		return nil, &contract.Failure{Reason: "no Claude OAuth token on this machine", Code: apiv3.QuotaReadAuthFailed}
	}
	token := string(credsDoc.ClaudeAIOAuth.AccessToken)
	if rest := a.backoff.Waiting(time.Now()); rest > 0 {
		// One more call would keep the limit going: we do not make it, and
		// the cause stays said identically (the interface keeps the last
		// measurement with its age and "429").
		return nil, &contract.Failure{Reason: Reason429, Code: apiv3.QuotaReadRateLimited}
	}
	fetch := a.fetchJSON
	if fetch == nil {
		fetch = getJSON
	}
	body, err := fetch(valueOr(c.Conf.UsageURL, AnthropicUsage), map[string]string{
		"Authorization": "Bearer " + token, "anthropic-beta": "oauth-2025-04-20", "User-Agent": Agent})
	token = ""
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
	return &contract.Quotas{Windows: fen, Plan: string(credsDoc.ClaudeAIOAuth.SubscriptionType)}, nil
}

// claudeReconnection: must the CLI run `claude login` again? The daemon's
// state file is looked for next to the credentials (the same folder: a trial
// with dummy credentials does not read the machine's one).
func claudeReconnection(c contract.LocalAccount) string {
	ident := machine.Expand(valueOr(c.Conf.CredentialsPath, claude.Credentials))
	return claude.LoginToRedo(ident, filepath.Join(filepath.Dir(ident), "daemon-auth-status.json"))
}
