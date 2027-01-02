// Package connector is the machine's service. Each loop runs in its own goroutine, so a slow
// read blocks none of the others.
package connector

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/catalog"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/providers"
	"odea/connector/internal/sessionsecrets"
	"odea/connector/internal/stale"
	"odea/connector/internal/state"
	"odea/connector/internal/tools"
	"odea/shared/apiv3"
)

const (
	RedeclareS = 3600 * time.Second
	DetectS    = 60 * time.Second
	WaitS      = 25
	// Back to 5 minutes: Anthropic's usage API answered 429 at this pace before the server began
	// granting reading slots, and OpenRouter's day counter needs this cadence. Adjustable by
	// `quotas_toutes_les_s` (120 s minimum).
	QuotasS         = 300.0
	MinQuotasS      = 120.0
	MetricsTickS    = 3.0
	MinMetricsTickS = 3.0
	SessionsS       = 15 * time.Second
	RepeatS         = 120.0
	RestartS        = 60 * time.Second
	MetricReminderS = 60.0
	// Tokens reach the activity report at least every 15 s during long turns and background tasks.
	ActivityTokensS      = 15.0
	SilentActivityS      = 600 * time.Second
	MetricAbsThreshold   = 10_000.0
	MetricShareThreshold = 0.02
	ConfigS              = 300 * time.Second
	DefaultURL           = ""

	CapLaunch    = apiv3.ActionSessionSpawn
	CapTerminate = apiv3.ActionSessionTerminate
	CapEffort    = apiv3.ActionSessionEffortSet
	CapBrowse    = apiv3.ActionHostFSBrowse
	CapContext   = "odea/session.context.read"
	CapModel     = "odea/session.model.read"
	CapTurn      = "odea/session.busy.read"
	CapActivity  = "odea/session.activity.read"
	CapTokens    = "odea/session.tokens.read"
	CapQuota     = "odea/account.quota.read"

	CapToolUpdate = "odea/host.tool.update"

	// Timeout of each git call of RepositoryAllowed (three at worst): the ZCode hook shim waits
	// only 3 s for its answer (depositTimeout) before declaring the session.
	GitRepositoryS = time.Second

	// Tool decision codes shared with Odea, which writes the sentence from the code; the tool and
	// the machine travel as data.
	ToConfirm  = string(apiv3.CodeToolToConfirm)
	IsExcluded = string(apiv3.CodeToolExcluded)
)

// Operations: the capabilities held back as long as the user has not confirmed
// the tool.
var Operations = []string{CapLaunch, CapTerminate, CapEffort}

type repos struct {
	detail []machine.Row
	paths  map[string]string
}

type Connector struct {
	Conf      *config.MachineConfig
	URL       string
	token     string
	tokenMu   sync.RWMutex
	TokenPath string
	// Path of ~/.odea/config.json. The Ed25519 public key read from the config is pinned on first
	// use (TOFU).
	ConfigFile   string
	StarterState string
	starterOnce  sync.Once
	starter      *starterStore
	Machine      contract.Machine
	Tools        []contract.Tool
	Providers    []contract.Provider
	Catalog      *catalog.Store
	Secrets      *sessionsecrets.Store
	QuotasS      float64
	Metrics      *float64
	Fingerprint  string
	wakeup       chan struct{}

	availableVersions availableVersions
	holds             toolHolds
	actions           actionLedger
	toolClock         toolClock
	OnToolReleased    func()
	launchMu          sync.Mutex
	declareMu         sync.Mutex

	reconnectableOutage atomic.Bool

	account accountOutage

	ScopeList      func() ([]machine.ScopeFacts, apiv3.ScopesState)
	reportedScopes map[string]bool

	Stop func()
	// Called right after a tool returns `odea/session.terminate`, and releases the local session
	// without detaching it: the action report already detaches on the server, and a second detach
	// here would race that report ("left the thread" before "finished").
	AfterTerminate func(tool, key, why string)
	Journal        func(string)

	Notify           func(string) error
	WatchdogInterval time.Duration

	// Serializes the PUT activity sends (periodic loop vs end-of-session flush), and guards
	// activities, activitySeq and silentActivity.
	activityMu     sync.Mutex
	activities     map[string]activitySend
	activitySeq    uint64
	silentActivity time.Time

	// Set the tool's hooks as soon as the owner confirms it. Only the installed binary does so: a
	// trial binary must not write in the tools' settings.
	HooksOnConfirm bool
	// hooksMu keeps two repairs from writing the same settings file at once.
	hooksMu     sync.Mutex
	hookedTools map[string]bool

	mu                sync.Mutex
	choices           Choices
	commandFolders    map[string]bool
	machineName       string
	timezone          string
	location          *time.Location
	configVersion     configVersion
	configToReread    bool
	rawRules          *contract.Rules
	rules             *contract.Rules
	states            map[string]string
	installations     map[string]*contract.Installation
	repos             map[string]repos
	perimes           map[string][]stale.Finding
	discoveredAt      time.Time
	detectedAt        time.Time
	declaredConsents  map[string]apiv3.LaunchConsentState
	declaredMCP       map[string]*apiv3.InstallationMCP
	probes            map[string]bool
	missingIdentities map[string]bool
	// A direct 429 is reported at most once every 2 minutes per provider (anti-burst).
	reportedPlans map[string]time.Time

	managedAccounts []apiv3.ManagedAccount

	nextOnes          map[string]time.Time
	turns             turnTroubles
	saidUpdate        string
	updateWake        chan struct{}
	refused           authRefusals
	wakeSessionsCh    chan struct{}
	rereadSessions    atomic.Bool
	catalogLegacyOnce atomic.Bool
}

func (c *Connector) WakeSessions(rereadList bool) {
	if rereadList {
		c.rereadSessions.Store(true)
	}
	if c.wakeSessionsCh == nil {
		return
	}
	select {
	case c.wakeSessionsCh <- struct{}{}:
	default:
	}
}

func (c *Connector) TakeRereadSessions() bool {
	return c.rereadSessions.Swap(false)
}

// The machine is injected and never nil: the assembly point creates it only once (machine.LocalePath()).
func New(conf *config.MachineConfig, token string, m contract.Machine, journal func(string)) *Connector {
	if journal == nil {
		journal = func(m string) {
			_, _ = fmt.Fprintln(os.Stderr, time.Now().Format("2006-01-02T15:04:05")+" odea-connector: "+m)
		}
	}
	if conf == nil {
		conf = &config.MachineConfig{}
	}
	url := cmp.Or(conf.URL, config.Read().URL, DefaultURL)
	c := &Connector{Conf: conf, URL: strings.TrimRight(url, "/"), token: token, Machine: m, Journal: journal,
		Notify: machine.SystemdNotify, WatchdogInterval: machine.WatchdogInterval(),
		choices: ReadChoices(apiv3.ConnectorConfigResponse{}), configToReread: true, wakeup: make(chan struct{}, 1),
		updateWake:     make(chan struct{}, 1),
		wakeSessionsCh: make(chan struct{}, 1),
		installations:  map[string]*contract.Installation{}, repos: map[string]repos{}}
	c.rawRules = machine.DiscoveryConf(conf)
	c.rules = EffectiveRules(c.rawRules, c.choices)
	var catalogPath string
	if ch, err := state.Here(); err == nil {
		catalogPath = ch.Catalog
	}
	c.Catalog = catalog.NewStore(catalogPath, journal)
	c.Tools = tools.All(m, conf, journal)
	wireCatalogToTools(c.Tools, c.Catalog)
	useClaudeStoredLogin := ClaudeStoredLoginQuota(conf)
	c.states = map[string]string{}
	for _, o := range c.Tools {
		c.states[o.Name()] = ChosenState(c.choices, "tools", o.Name())
		if s, ok := o.(contract.ReportsScopedExhaustedPlan); ok {
			s.OnScopedPlanExhausted(c.ReportOutOfCreditEvent)
		} else if s, ok := o.(contract.ReportsExhaustedPlan); ok {
			s.OnPlanExhausted(c.ReportOutOfCredit)
		}
		if t, ok := o.(contract.ReportsTurns); ok {
			t.OnTurn(func(r contract.TurnResult) { c.NoteTurn(o.Name(), r) })
		}
		if p, ok := o.(contract.GlobalMCPPolicy); ok {
			p.WireAllowedGlobalMCPs(MachineAllowedGlobalMCPs(conf, c.choices))
		}
		if p, ok := o.(commandGated); ok {
			p.WireCommandGate(c.ProjectCommandGate)
		}
		if p, ok := o.(contract.StoredLoginQuotaPolicy); ok {
			p.SetStoredLoginQuota(useClaudeStoredLogin)
		}
	}
	c.Providers = providers.All(conf, zcodeCredentials(c.Tools))
	wireAccountSecrets(c.Tools, c.Providers)
	c.wireTurnCredentials()
	for _, f := range c.Providers {
		wireProvider(f, c.Tools, c.Journal, useClaudeStoredLogin)
	}
	c.QuotasS = QuotasS
	if v := conf.QuotasEveryS; v != nil && *v != 0 {
		c.QuotasS = math.Max(MinQuotasS, *v)
	}
	c.Metrics = MetricsConf(conf)
	c.Fingerprint = Fingerprint()
	return c
}

// ZCode's credentials file (read by the Z.ai provider), resolved here rather than imported from
// internal/providers; "" if no registered tool carries this capability.
func zcodeCredentials(all []contract.Tool) string {
	for _, o := range all {
		if c, ok := o.(contract.CredentialsPath); ok {
			return c.CredentialsPath()
		}
	}
	return ""
}

func (c *Connector) toolConf(name string) *config.ToolConfig {
	if t := c.Conf.ToolSection(name); t != nil && !t.Disabled {
		return t
	}
	return &config.ToolConfig{}
}

// Permission mode of the sessions the connector spawns for tool `nom` (`tools.<nom>.permission`,
// `bypassPermissions` by default). The spawn actions, the declaration and the welcome line use this same value.
func (c *Connector) LaunchPermission(name string) string {
	return cmp.Or(c.toolConf(name).Permission, "bypassPermissions")
}

func (c *Connector) tool(name string) contract.Tool {
	for _, o := range c.Tools {
		if o.Name() == name {
			return o
		}
	}
	return nil
}

// `known` false: no list yet for this tool, so the hook shim falls back on its file. A worktree
// of a declared repository counts under a confirmed root, even outside the repository's folder
// (discovery records only `.git` folders). The lock covers the map reads; slow git calls stay outside.
func (c *Connector) RepositoryAllowed(tool, repo, cwd string) (allowed, known bool) {
	if repo == "" {
		// outside git the shim has no project name to give: the folder's own
		// approval decides (a plain folder the owner ticked).
		return c.ToolState(tool) != "excluded" && c.DeclaredProjectRoot(cwd) != "", true
	}
	c.mu.Lock()
	if c.states[tool] == "excluded" {
		c.mu.Unlock()
		return false, true
	}
	d, ok := c.repos[tool]
	if !ok {
		c.mu.Unlock()
		return false, false
	}
	ch, ok := d.paths[repo]
	if !ok || ch == "" {
		c.mu.Unlock()
		return false, true
	}
	c.mu.Unlock()
	if cwd == "" {
		return true, true
	}
	a, b := filepath.Clean(ch), filepath.Clean(cwd)
	if r, err := filepath.EvalSymlinks(a); err == nil {
		a = r
	}
	if r, err := filepath.EvalSymlinks(b); err == nil {
		b = r
	}
	if a == b || strings.HasPrefix(b, a+string(filepath.Separator)) {
		return true, true
	}
	return c.UnderConfirmedRoot(b) && machine.IsWorktreeOf(b, a, GitRepositoryS), true
}

func (c *Connector) ToolState(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.states[name]
}

func (c *Connector) Rules() *contract.Rules {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rules
}

func (c *Connector) UnderConfirmedRoot(folder string) bool {
	r := c.Rules()
	if r == nil {
		return false
	}
	_, ok := machine.AllowedPath(folder, r)
	return ok
}

func (c *Connector) CallRaw(method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	return c.Answer("", method, path, body, timeout, session)
}

func (c *Connector) Answer(alias, method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	return c.answer("", alias, method, path, body, timeout, session)
}

func (c *Connector) AgentAnswer(agent, method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	return c.answer(agent, "", method, path, body, timeout, session)
}

func (c *Connector) answer(agent, alias, method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	client, sess := c.sessionClient(agent, alias, timeout, session)
	var raw json.RawMessage
	_, err := c.keepAccount(func() (any, error) {
		var err error
		raw, err = client.Raw(method, path, body, sess)
		return nil, err
	})
	return raw, err
}

func (c *Connector) sessionClient(agent, alias string, timeout time.Duration, session int64) (*api.Client, string) {
	cl := api.New(c.URL, c.theToken())
	if agent != "" {
		cl.Agent = agent
	}
	cl.Alias = alias
	if timeout > 0 {
		cl.Timeout = timeout
	}
	sess := ""
	if session != 0 {
		sess = fmt.Sprint(session)
		cl.SessionSecret = c.sessionSecret(session)
	}
	return cl, sess
}

func (c *Connector) Download(path string, timeout time.Duration, session int64, max int64) (*api.File, error) {
	return c.DownloadWithAlias("", path, timeout, session, max)
}

func (c *Connector) DownloadWithAlias(alias, path string, timeout time.Duration, session int64, max int64) (*api.File, error) {
	cl := api.New(c.URL, c.theToken())
	cl.Alias = alias
	if timeout > 0 {
		cl.Timeout = timeout
	}
	sess := ""
	if session != 0 {
		sess = fmt.Sprint(session)
		cl.SessionSecret = c.sessionSecret(session)
	}
	var f *api.File
	_, err := c.keepAccount(func() (any, error) {
		var err error
		f, err = cl.Download(path, sess, max)
		return nil, err
	})
	return f, err
}

func (c *Connector) Deposit(path string, bytesList []byte, typ string, timeout time.Duration, session int64) (json.RawMessage, error) {
	return c.DepositWithAlias("", path, bytesList, typ, timeout, session)
}

func (c *Connector) DepositWithAlias(alias, path string, bytesList []byte, typ string, timeout time.Duration, session int64) (json.RawMessage, error) {
	cl := api.New(c.URL, c.theToken())
	cl.Alias = alias
	if timeout > 0 {
		cl.Timeout = timeout
	}
	sess := ""
	if session != 0 {
		sess = fmt.Sprint(session)
		cl.SessionSecret = c.sessionSecret(session)
	}
	var raw json.RawMessage
	_, err := c.keepAccount(func() (any, error) {
		var err error
		raw, err = cl.Deposit(path, sess, bytesList, typ)
		return nil, err
	})
	return raw, err
}

func (c *Connector) callRaw(method, path string, body any) (json.RawMessage, error) {
	return c.CallRaw(method, path, body, 0, 0)
}
