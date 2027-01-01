package providers

// Quotas come from the billing API with the same key: /v1/billing/budget and /v1/billing/subscription.
// The key is read in memory only, to check presence and derive a digest: never kept, logged, returned or sent to Odea.
// Lookup order matches Vibe's own resolution, minus the OS keyring: configured file, then env file, then environment variable.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	mistralDefaultEnvVar   = "MISTRAL_API_KEY"
	mistralMaxKeyLen       = 200
	mistralBudgetURL       = "https://api.mistral.ai/v1/billing/budget"
	mistralSubscriptionURL = "https://api.mistral.ai/v1/billing/subscription"
	mistralCacheTTL        = 5 * time.Minute
	mistralHTTPTimeout     = 20 * time.Second
	mistralMaxBody         = 256 << 10
)

type Mistral struct {
	conf   *config.AccountConfig
	home   string
	getenv func(string) string
	fetch  func(url, what, key string) ([]byte, error)

	mu     sync.Mutex
	cached time.Time
	quota  *contract.Quotas
	err    error

	refused refusedCredentials
}

func newMistral(conf *config.AccountConfig) *Mistral {
	return &Mistral{
		conf:   conf,
		home:   machine.PersonalFolder(),
		getenv: os.Getenv,
		fetch:  fetchMistral,
	}
}

func (*Mistral) Name() string  { return "mistral" }
func (*Mistral) Label() string { return "Mistral" }

func (*Mistral) WhyNot() map[string]string { return nil }

func (*Mistral) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{"odea/account.quota.read": {
		Via: "GET api.mistral.ai/v1/billing/budget and /subscription with the key", Reliability: contract.Observed,
	}}
}

func (m *Mistral) vibeHome() string {
	if m.getenv != nil {
		if vh := strings.TrimSpace(m.getenv("VIBE_HOME")); vh != "" {
			return machine.Expand(vh)
		}
	}
	if m.home == "" {
		return ""
	}
	return filepath.Join(m.home, ".vibe")
}

func (m *Mistral) envVarName() string {
	if m.conf != nil && !m.conf.Disabled {
		if s := strings.TrimSpace(m.conf.EnvVar); s != "" {
			return s
		}
	}
	if vh := m.vibeHome(); vh != "" {
		if b, err := os.ReadFile(filepath.Join(vh, "config.toml")); err == nil {
			if name := VibeConfigAPIKeyEnvVar(string(b)); name != "" {
				return name
			}
		}
	}
	return mistralDefaultEnvVar
}

// The key is read from the configured file, Vibe's .env or the environment, and never stored on the struct.
func (m *Mistral) credential() CredentialResult {
	var sources []CredentialSource
	enabled := m.conf != nil && !m.conf.Disabled
	if enabled && m.conf.KeyFile != "" {
		sources = append(sources, fileSource("key_file", machine.Expand(m.conf.KeyFile)))
	}
	envVar := m.envVarName()
	envPath := ""
	if enabled && m.conf.EnvFile != "" {
		envPath = machine.Expand(m.conf.EnvFile)
	} else if vh := m.vibeHome(); vh != "" {
		envPath = filepath.Join(vh, ".env")
	}
	sources = append(sources,
		parsedFileSource("env_file", envPath, func(b []byte) string { return DotEnvValue(string(b), envVar) }),
		envSource("env_var", envVar, m.getenv))
	return FindCredential(keyFormat(mistralMaxKeyLen), sources...)
}

// The key itself never leaves this method: only the account is declared.
func (m *Mistral) MachineAccounts() ([]contract.LocalAccount, error) {
	k := m.credential().Value.Reveal()
	if k == "" {
		return m.unreadableKeyAccount(), nil
	}
	identity, _ := keyfingerprint.Identity("mistral", k)
	label := "Mistral (Vibe)"
	if m.conf != nil && !m.conf.Disabled && m.conf.Label != "" {
		label = contract.Truncate(m.conf.Label, 100)
	}
	return []contract.LocalAccount{{
		Provider:   "mistral",
		Label:      label,
		Type:       "subscription",
		AccessMode: apiv3.AccessModeAPIKey,
		Conf:       contract.AccountConf{IdentityKey: identity},
	}}, nil
}

// Vibe is set up but no key is readable: the account is journaled once instead of staying silent,
// and nothing is declared to Odea. The label names the places looked at, never a value.
func (m *Mistral) unreadableKeyAccount() []contract.LocalAccount {
	vh := m.vibeHome()
	if vh == "" {
		return nil
	}
	if st, err := os.Stat(vh); err != nil || !st.IsDir() {
		return nil
	}
	return []contract.LocalAccount{{
		Provider:   "mistral",
		Label:      "Mistral (Vibe): no key in cle_fichier, <VIBE_HOME>/.env or $" + m.envVarName(),
		Type:       "subscription",
		AccessMode: apiv3.AccessModeAPIKey,
		Conf:       contract.AccountConf{},
	}}
}

// Identifier: `mistral:key:<digest>` — never the key nor its prefix.
func (*Mistral) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

func (m *Mistral) ReadQuotasCondition(contract.LocalAccount) string {
	if m.credential().Value.Reveal() == "" {
		return "Mistral key not found (cle_fichier, env_file, VIBE_HOME/.env, or MISTRAL_API_KEY)"
	}
	return ""
}

func (m *Mistral) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if m.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadAuthFailed
	}
	return ""
}

func (m *Mistral) ReadQuotas(contract.LocalAccount) (*contract.Quotas, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cached.IsZero() && time.Since(m.cached) < mistralCacheTTL {
		return m.quota, m.err
	}
	m.cached = time.Now()
	k := m.credential().Value.Reveal()
	if k == "" {
		m.quota, m.err = nil, &contract.Failure{Reason: "Mistral key not found", Code: apiv3.QuotaReadAuthFailed}
		return m.quota, m.err
	}
	m.quota, m.err = m.readBilling(k)
	if unauthorized(m.err) != nil {
		m.cached = time.Time{}
	}
	return m.quota, m.err
}

func (m *Mistral) readBilling(key string) (*contract.Quotas, error) {
	return m.refused.read(key, func() (*contract.Quotas, error) {
		budgetBody, budgetErr := m.fetch(mistralBudgetURL, "budget", key)
		if unauthorized(budgetErr) != nil {
			return nil, budgetErr
		}
		subBody, subErr := m.fetch(mistralSubscriptionURL, "subscription", key)
		return MistralQuotas(budgetBody, budgetErr, subBody, subErr)
	})
}

// fetchMistral: GET /v1/billing/{budget,subscription}. The error never carries the key.
func fetchMistral(url, what, key string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, &contract.Failure{Reason: fmt.Sprintf("Mistral %s request failed", what), Code: apiv3.QuotaReadReadFailed}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	c := &http.Client{Timeout: mistralHTTPTimeout, CheckRedirect: api.CheckRedirect}
	resp, err := c.Do(req)
	if err != nil {
		return nil, &contract.Failure{Reason: fmt.Sprintf("Mistral %s unreachable", what), Code: apiv3.QuotaReadReadFailed}
	}
	defer func() { _ = resp.Body.Close() }()
	var b []byte
	buf := make([]byte, 32<<10)
	for len(b) < mistralMaxBody {
		n, e := resp.Body.Read(buf)
		b = append(b, buf[:n]...)
		if e != nil {
			break
		}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &contract.Failure{Reason: fmt.Sprintf("Mistral /v1/billing/%s: HTTP %d", what, resp.StatusCode), Code: apiv3.QuotaReadAuthFailed, Unauthorized: resp.StatusCode == http.StatusUnauthorized}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &contract.Failure{Reason: fmt.Sprintf("Mistral /v1/billing/%s: HTTP %d", what, resp.StatusCode), Code: apiv3.QuotaReadRateLimited}
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, &contract.Failure{Reason: fmt.Sprintf("Mistral /v1/billing/%s: HTTP %d", what, resp.StatusCode), Code: apiv3.QuotaReadNoEndpoint}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &contract.Failure{Reason: fmt.Sprintf("Mistral /v1/billing/%s: HTTP %d", what, resp.StatusCode), Code: apiv3.QuotaReadReadFailed}
	}
	return b, nil
}

// Zero initial_budget or no vibe_budget means unmeasured.
// A failed subscription still sends the budget windows, with no plan.
func MistralQuotas(budgetBody []byte, budgetErr error, subBody []byte, subErr error) (*contract.Quotas, error) {
	// Budget error takes precedence — propagate it directly.
	if budgetErr != nil {
		return nil, budgetErr
	}

	windows, parseErr := parseMistralBudget(budgetBody)
	if parseErr != nil {
		return nil, parseErr
	}
	plan, freeTier := parseMistralSubscription(subBody, subErr)

	if len(windows) == 0 {
		return nil, &contract.Failure{Reason: "Mistral: no measurable budget windows", Code: apiv3.QuotaReadUnmeasured}
	}

	return &contract.Quotas{
		Windows:     windows,
		Plan:        plan,
		FreeTier:    freeTier,
		Reliability: contract.Observed,
	}, nil
}

func parseMistralBudget(budgetBody []byte) ([]contract.Window, error) {
	if len(budgetBody) == 0 {
		return nil, nil
	}
	var budgetResp struct {
		VibeBudget *struct {
			InitialBudget   float64 `json:"initial_budget"`
			UsagePercentage float64 `json:"usage_percentage"`
			Windows         []struct {
				Name            string  `json:"name"`
				UsagePercentage float64 `json:"usage_percentage"`
				ResetsAt        string  `json:"resets_at"`
			} `json:"windows"`
		} `json:"vibe_budget"`
	}
	if json.Unmarshal(budgetBody, &budgetResp) != nil {
		return nil, &contract.Failure{Reason: "Mistral budget: invalid JSON", Code: apiv3.QuotaReadReadFailed}
	}
	if budgetResp.VibeBudget == nil {
		return nil, nil
	}
	vb := budgetResp.VibeBudget
	if vb.InitialBudget <= 0 || len(vb.Windows) == 0 {
		return nil, nil
	}
	var windows []contract.Window
	for _, w := range vb.Windows {
		name := strings.ToLower(strings.TrimSpace(w.Name))
		if name == "" {
			continue
		}
		// Keep known window names; skip unknown ones to avoid collisions.
		switch name {
		case "month", "day", "week", "5h":
		default:
			continue
		}
		u := w.UsagePercentage
		u = min(max(u, 0), 100)
		resetAt := strings.TrimSpace(w.ResetsAt)
		if resetAt == "" {
			continue
		}
		windows = append(windows, contract.Window{
			Window:      name,
			Utilization: u,
			ResetAt:     resetAt,
		})
	}
	return windows, nil
}

func parseMistralSubscription(subBody []byte, subErr error) (plan string, freeTier bool) {
	if subErr != nil || len(subBody) == 0 {
		return "", false
	}
	var subResp struct {
		PlanName        string `json:"plan_name"`
		PaygEnabled     bool   `json:"payg_enabled"`
		VibePaygEnabled bool   `json:"vibe_payg_enabled"`
	}
	if json.Unmarshal(subBody, &subResp) != nil {
		return "", false
	}
	pn := strings.ToUpper(strings.TrimSpace(subResp.PlanName))
	if pn == "FREE" && !subResp.PaygEnabled && !subResp.VibePaygEnabled {
		return "free", true
	}
	return "", false
}

func DotEnvValue(content, name string) string {
	if name == "" {
		return ""
	}
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") || strings.HasPrefix(line, "export\t") {
			line = strings.TrimSpace(line[len("export"):])
		}
		k, val, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != name {
			continue
		}
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') ||
			(val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if i := strings.Index(val, " #"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}
		return strings.TrimSpace(val)
	}
	return ""
}

func VibeConfigAPIKeyEnvVar(config string) string {
	inProviders := false
	curName := ""
	curEnvVar := ""
	flush := func() string {
		if inProviders && curName == "mistral" && curEnvVar != "" {
			return curEnvVar
		}
		return ""
	}
	for _, raw := range strings.Split(config, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if found := flush(); found != "" {
				return found
			}
			inProviders = line == "[[providers]]"
			curName, curEnvVar = "", ""
			continue
		}
		if !inProviders {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := unquoteTOMLString(v)
		switch key {
		case "name":
			curName = val
		case "api_key_env_var":
			curEnvVar = val
		}
	}
	return flush()
}

func unquoteTOMLString(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		q := s[0]
		if end := strings.IndexByte(s[1:], q); end >= 0 {
			return s[1 : 1+end]
		}
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

var _ contract.Provider = (*Mistral)(nil)
var _ contract.ReadsQuotas = (*Mistral)(nil)
var _ contract.ReadsQuotasWithCode = (*Mistral)(nil)
