package providers

// The free gateway accounts served through OpenCode (OpenCode Zen, Kilo
// Gateway, Requesty). Detection checks, in order: the connector's own section
// for the provider; a readable key (env var, key file, the `{file:…}` of
// OpenCode's configuration, or its auth.json); OpenCode's configuration naming
// the provider; `opencode models <provider>` listing a zero-cost model. The raw
// key never leaves the machine: the account identifier is its digest, or the
// stable free one. Without a `quota_url` the account is declared unmeasured.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	gatewayCacheTTL   = 5 * time.Minute
	gatewayCLITimeout = 15 * time.Second
	gatewayMaxKeyLen  = 512
)

// gatewaySpec: what differs from one gateway to the other.
type gatewaySpec struct {
	provider     string
	label        string
	planName     string
	keyPrefix    string
	freeKey      string
	keyFile      func(config string) string
	configNames  func(config string) bool
	authNames    func(raw []byte) bool
	parseAuth    func(raw []byte) string
	cliListsFree func(output, home string, conf *config.AccountConfig) bool
}

type gatewayKind interface{ spec() gatewaySpec }

type openCodeGateway[K gatewayKind] struct {
	conf          *config.AccountConfig
	home          string
	dataHome      string
	now           func() time.Time
	fetch         func(endpoint, token string) (int, []byte, http.Header, error)
	findBin       func(name string) string
	listCLIModels func(bin string) (string, error)
	cliCacheTTL   time.Duration

	backoff   Backoff
	transient TransientBackoff

	cliMu      sync.Mutex
	cliCached  time.Time
	cliHasFree bool

	mu     sync.Mutex
	cached time.Time
	quota  *contract.Quotas
}

func newOpenCodeGateway[K gatewayKind](conf *config.AccountConfig) *openCodeGateway[K] {
	var kind K
	provider := kind.spec().provider
	return &openCodeGateway[K]{
		conf:     conf,
		home:     machine.PersonalFolder(),
		dataHome: os.Getenv("XDG_DATA_HOME"),
		now:      time.Now,
		fetch:    fetchOpenCodeZenQuota,
		findBin:  machine.FindExecutable,
		listCLIModels: func(bin string) (string, error) {
			return listGatewayModels(bin, provider)
		},
		cliCacheTTL: gatewayCacheTTL,
	}
}

func (g *openCodeGateway[K]) spec() gatewaySpec {
	var kind K
	return kind.spec()
}

func (g *openCodeGateway[K]) Name() string            { return g.spec().provider }
func (g *openCodeGateway[K]) Label() string           { return g.spec().label }
func (*openCodeGateway[K]) WhyNot() map[string]string { return nil }

func (g *openCodeGateway[K]) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/account.quota.read": {
			Via:         "optional GET quota_url when configured for " + g.spec().label,
			Reliability: contract.Observed,
		},
	}
}

func (g *openCodeGateway[K]) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

func (g *openCodeGateway[K]) section() *config.AccountConfig {
	if g.conf == nil || g.conf.Disabled {
		return &config.AccountConfig{}
	}
	return g.conf
}

func (g *openCodeGateway[K]) disabled() bool {
	return g.conf != nil && (g.conf.Disabled || g.conf.Enabled != nil && !*g.conf.Enabled)
}

func (g *openCodeGateway[K]) quotaURL() string {
	return strings.TrimSpace(g.section().QuotaURL)
}

func (g *openCodeGateway[K]) label() string {
	if s := strings.TrimSpace(g.section().Label); s != "" {
		return contract.Truncate(s, 100)
	}
	return g.spec().label
}

// authPaths returns candidate locations of OpenCode's auth.json.
func (g *openCodeGateway[K]) authPaths() []string {
	var paths []string
	for _, s := range []string{g.section().AuthFile, g.section().Credentials} {
		if s != "" {
			paths = append(paths, machine.Expand(s))
		}
	}
	if g.dataHome != "" {
		paths = append(paths, filepath.Join(g.dataHome, "opencode", "auth.json"))
	}
	if g.home != "" {
		paths = append(paths,
			filepath.Join(g.home, ".local", "share", "opencode", "auth.json"),
			filepath.Join(g.home, ".opencode", "auth.json"),
		)
	}
	return paths
}

// keyFile: the key file of the connector's section, else of OpenCode's config.
func (g *openCodeGateway[K]) keyFile() string {
	for _, s := range []string{g.section().KeyFile, g.section().TokenFile} {
		if s != "" {
			return machine.Expand(s)
		}
	}
	return openCodeKeyFile(g.home, g.spec().keyFile)
}

// credential reads the optional API/OAuth token in memory, without ever
// logging or storing it in Conf.
func (g *openCodeGateway[K]) credential() CredentialResult {
	return FindCredential(keyFormat(gatewayMaxKeyLen),
		openCodeSources(g.conf, g.keyFile(), g.authPaths(), g.spec().parseAuth)...)
}

func (g *openCodeGateway[K]) configMentions() bool {
	if g.home == "" {
		return false
	}
	for _, name := range []string{"opencode.json", "opencode.jsonc"} {
		b, err := os.ReadFile(filepath.Join(g.home, ".config", "opencode", name))
		if err == nil && g.spec().configNames(string(b)) {
			return true
		}
	}
	return false
}

func (g *openCodeGateway[K]) authMentions() bool {
	for _, p := range g.authPaths() {
		b, err := os.ReadFile(p)
		if err == nil && g.spec().authNames(b) {
			return true
		}
	}
	return false
}

// cliHasFreeModels probes `opencode models <provider>`, cached so that
// inventory refreshes do not spawn a subprocess on every tick.
func (g *openCodeGateway[K]) cliHasFreeModels() bool {
	if g.findBin == nil || g.listCLIModels == nil {
		return false
	}
	ttl := g.cliCacheTTL
	if ttl <= 0 {
		ttl = gatewayCacheTTL
	}
	now := g.clock()
	g.cliMu.Lock()
	if !g.cliCached.IsZero() && now.Sub(g.cliCached) < ttl {
		hasFree := g.cliHasFree
		g.cliMu.Unlock()
		return hasFree
	}
	g.cliMu.Unlock()

	hasFree := false
	if bin := g.findBin("opencode"); bin != "" {
		if out, err := g.listCLIModels(bin); err == nil {
			hasFree = g.spec().cliListsFree(out, g.home, g.conf)
		}
	}

	g.cliMu.Lock()
	g.cliCached = now
	g.cliHasFree = hasFree
	g.cliMu.Unlock()
	return hasFree
}

func listGatewayModels(bin, provider string) (string, error) {
	cmd, end := machine.CommandWithTimeout(gatewayCLITimeout, bin, "models", provider)
	defer end()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// MachineAccounts: the free account of the gateway, when one is detected.
func (g *openCodeGateway[K]) MachineAccounts() ([]contract.LocalAccount, error) {
	if g.disabled() {
		return nil, nil
	}
	token := g.credential().Value.Reveal()
	configured := g.conf != nil && !g.conf.Disabled
	if !configured && token == "" && !g.authMentions() && !g.configMentions() && !g.cliHasFreeModels() {
		return nil, nil
	}
	accConf := contract.AccountConf{IdentityKey: g.accountKey(token), QuotaURL: g.quotaURL()}
	var tools []string
	if configured := g.section().Tools; len(configured) > 0 {
		tools = append([]string(nil), configured...)
	}
	return []contract.LocalAccount{{
		Provider:        g.spec().provider,
		Label:           g.label(),
		Type:            "subscription",
		BillingTier:     "free",
		AccessMode:      gatewayAccessMode(token),
		ConfiguredTools: tools,
		Conf:            accConf,
	}}, nil
}

func (g *openCodeGateway[K]) accountKey(token string) string {
	if s := strings.TrimSpace(g.section().AccountKey); s != "" {
		if !strings.Contains(s, ":") {
			return g.spec().provider + ":" + s
		}
		return s
	}
	if token != "" {
		sum := sha256.Sum256([]byte(token))
		return g.spec().keyPrefix + hex.EncodeToString(sum[:8])
	}
	return g.spec().freeKey
}

// Identifier returns the stable account key, never a raw token.
func (*openCodeGateway[K]) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

// ReadQuotasCondition reports why quota reading is skipped when no optional
// quota_url is configured.
func (g *openCodeGateway[K]) ReadQuotasCondition(c contract.LocalAccount) string {
	if valueOr(c.Conf.QuotaURL, g.quotaURL()) == "" {
		return g.spec().planName + " does not expose a quota endpoint (optional quota_url not configured)"
	}
	return ""
}

// ReadQuotasConditionCode returns the structured code when
// ReadQuotasCondition refuses.
func (g *openCodeGateway[K]) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if g.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadNoEndpoint
	}
	return ""
}

// ReadQuotas reads the optional quota endpoint, keeping the 502/503 short
// backoff separate from the 429 quota pauses.
func (g *openCodeGateway[K]) ReadQuotas(c contract.LocalAccount) (*contract.Quotas, error) {
	label := g.spec().label
	endpoint := valueOr(c.Conf.QuotaURL, g.quotaURL())
	if endpoint == "" {
		return nil, &contract.Failure{Reason: label + " quota_url not configured", Code: apiv3.QuotaReadNoEndpoint}
	}
	now := g.clock()
	if g.backoff.Waiting(now) > 0 {
		return nil, &contract.Failure{Reason: Reason429, Code: apiv3.QuotaReadRateLimited}
	}
	if g.transient.Waiting(now) > 0 {
		return nil, &contract.Failure{Reason: Reason503, Code: apiv3.QuotaReadReadFailed}
	}

	g.mu.Lock()
	if !g.cached.IsZero() && now.Sub(g.cached) < gatewayCacheTTL && g.quota != nil {
		q := g.quota
		g.mu.Unlock()
		return q, nil
	}
	g.mu.Unlock()

	token := g.credential().Value
	status, body, headers, err := g.fetch(endpoint, token.Reveal())
	if err != nil {
		return nil, &contract.Failure{Reason: label + " quota unreachable", Code: apiv3.QuotaReadReadFailed}
	}
	retryAfter := ReadRetryAfter(headers.Get("Retry-After"), now)
	switch {
	case status == http.StatusTooManyRequests:
		g.backoff.Failure429(now, retryAfter)
		return nil, &contract.Failure{Reason: Reason429, RetryAfter: retryAfter, Code: apiv3.QuotaReadRateLimited}
	case IsTransientHTTPStatus(status):
		g.transient.FailureTransient(now, status, retryAfter)
		reason := Reason503
		if status == http.StatusBadGateway {
			reason = Reason502
		}
		return nil, &contract.Failure{Reason: reason, RetryAfter: retryAfter, Code: apiv3.QuotaReadReadFailed}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return nil, &contract.Failure{Reason: fmt.Sprintf("credentials refused (%d): token expired or revoked", status), Code: apiv3.QuotaReadAuthFailed}
	case status >= 400:
		return nil, &contract.Failure{Reason: fmt.Sprintf("%s quota: HTTP %d", label, status), Code: apiv3.QuotaReadReadFailed}
	}

	g.backoff.Success()
	g.transient.Success()

	q, err := OpenCodeZenQuotas(body, now)
	if err != nil {
		reason := strings.Replace(err.Error(), "OpenCode Zen quota", label+" quota", 1)
		return nil, &contract.Failure{Reason: reason, Code: apiv3.QuotaReadReadFailed}
	}
	g.mu.Lock()
	g.cached = now
	g.quota = q
	g.mu.Unlock()
	return q, nil
}
