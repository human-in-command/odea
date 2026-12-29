// Package connector is the machine's service (formerly `odea-connector`,
// ported as is, function by function). One connector per machine; it carries
// the adapters (machine, tools, providers) and declares on its own the
// machine's capabilities, computed by introspection.
//
// Its loops, each in its goroutine (a slow read blocks none of the others):
//  1. detection and declaration (`PUT /api/v3/connector/installations`);
//  2. choices of the owner (`GET /api/v3/connector/config`);
//  3. actions (long poll `GET /api/v3/connector/actions`): spawn, terminate, browse;
//  4. sessions (`PUT /api/v3/connector/sessions/metrics`);
//  5. accounts (`PUT /api/v3/connector/tool-accounts`);
//  6. restart if the binary changes on disk;
//  7. the local socket of the `odea` command, the hook shims and the watch;
//  8. the delivery of messages and the welcome of the hook shims (package livraison).
//
// Split by responsibility: this file only carries the Connector type, its
// construction and the HTTP calls. See config.go (configuration and choices
// of the owner), metrics.go (sobriety of the session sends), detection.go
// (installed tools and repositories), declaration.go (PUT
// /api/v3/connector/installations), sessions.go (PUT /api/v3/connector/sessions/metrics) and
// accounts.go (PUT /api/v3/connector/tool-accounts).
package connector

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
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

// Settings taken from the Python.
const (
	RedeclareS = 3600 * time.Second
	WaitS      = 25
	// The accounts loop probes every 5 min (it had gone to 10 min after
	// Anthropic's usage API answered 429 at a 5-minute pace). Lowering the
	// loop is safe now that the server grants the reading slots — Anthropic
	// stays at 30 min there — and OpenRouter's day counter, which an agent
	// session moves by dozens between readings, needs the 5-minute cadence.
	// Adjustable by `quotas_toutes_les_s`, 120 s at least.
	QuotasS         = 300.0
	MinQuotasS      = 120.0
	MetricsTickS    = 3.0
	MinMetricsTickS = 3.0
	SessionsS       = 15 * time.Second
	RepeatS         = 120.0
	RestartS        = 60 * time.Second
	MetricReminderS = 60.0
	// changing tokens are sent again at most every 15 seconds (the
	// cadence goal: the tokens reach the activity report at least every
	// 15 s during long turns and background tasks). Immediate send on a
	// change of state (idle <-> working) is kept; only the periodic
	// report is 15 s instead of 60 s.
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

	// GitRepositoryS: the timeout of each git call of RepositoryAllowed — three at
	// worst; the ZCode hook shim waits for its answer (depositTimeout, 3 s on
	// the hook shim side) before declaring the session.
	GitRepositoryS = time.Second

	// Tool decision codes, shared with Odea (apiv3): the reason a capability
	// or a spawn is refused because the owner has not accepted the tool yet
	// (ToConfirm) or has excluded it (IsExcluded). The interface writes the
	// sentence from the code; the tool and the machine travel as data.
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

// Connector: the state of the service.
type Connector struct {
	Conf    *config.MachineConfig
	URL     string
	token   string
	tokenMu sync.RWMutex
	// TokenPath: where the token lives on disk (rotation rewrites it);
	// set by cmd/odea (tokenPath).
	TokenPath string
	// ConfigFile: path of `~/.odea/config.json` (TOFU pinning of the
	// Ed25519 public key when reading `/api/v3/connector/config`).
	ConfigFile string
	// StarterState: the file recording the starter folder (cmd/odea: state/starter.json);
	// empty: no starter folder on this connector.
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

	// a reconnectable tool says it is disconnected (last heartbeat of the
	// connections): ReconnectionLoop queries Odea.
	reconnectableOutage atomic.Bool

	// disabled account, the calls return the remembered refusal
	// (account_disabled.go).
	account accountOutage

	// ScopeList: the running scopes of the machine; set by cmd/odea (nil: the
	// declaration says nothing about scopes). reportedScopes: the leftovers
	// already in the journal (mu).
	ScopeList      func() ([]machine.ScopeFacts, apiv3.ScopesState)
	reportedScopes map[string]bool

	// Stop: the clean stop of the service (restart after an update).
	Stop func()
	// AfterTerminate: injected by cmd/odea (delivery.Deliverer.DropByKey),
	// optional (nil: no delivery in this service). Called right after a tool
	// has returned `odea/session.terminate`: releases the locally served
	// session, without detaching it — reporting the action (POST
	// /api/v3/connector/actions/{id}/result) already does it on the server side
	// (lancement.rendre), and a separate detachment here races that report
	// ("a quitté le fil" before "terminée" in the thread).
	AfterTerminate func(tool, key, why string)
	// Journal: the service log, injected (New; stderr by default).
	Journal func(string)

	Notify           func(string) error
	WatchdogInterval time.Duration

	// activityMu serializes PUT /api/v3/connector/activity sends (periodic
	// sessions loop vs end-of-session FlushSessionUsage) and guards activities,
	// activitySeq, and silentActivity.
	activityMu     sync.Mutex
	activities     map[string]activitySend
	activitySeq    uint64
	silentActivity time.Time

	// HooksOnConfirm: whether Loop sets the hooks of a tool as soon as the owner
	// confirms it; set by cmd/odea for the installed binary only (a trial binary
	// does not write in the settings of the tools).
	HooksOnConfirm bool
	// hookedTools: the confirmed tools whose hooks were looked at. hooksMu also
	// keeps two repairs from writing the same settings file at once.
	hooksMu     sync.Mutex
	hookedTools map[string]bool

	mu             sync.Mutex
	choices        Choices
	machineName    string
	timezone       string
	location       *time.Location
	configVersion  configVersion
	configToReread bool
	rawRules       *contract.Rules
	rules          *contract.Rules
	states         map[string]string
	installations  map[string]*contract.Installation
	repos          map[string]repos
	// perimes: the files of the old Odea, per tool.
	perimes      map[string][]stale.Finding
	discoveredAt time.Time
	// The launch consent states of the last declaration Odea received, by tool.
	declaredConsents map[string]apiv3.LaunchConsentState
	probes           map[string]bool // providers already probed (accounts.go)
	// missingIdentities: the providers of which an account is not declared
	// for lack of identity, so as to log it only once.
	missingIdentities map[string]bool
	// prochaines: by account key, the time from which Odea allows reading
	// its quotas again (accounts.go). reportedPlans: by provider, the time
	// of the last direct 429 report (2 min anti-burst).
	reportedPlans map[string]time.Time
	nextOnes      map[string]time.Time
	// turns: see turn_failures.go.
	turns turnTroubles
	// saidUpdate / updateWake: see said_update.go.
	saidUpdate string
	updateWake chan struct{}
	// refused: the 401 series that wakes the update loop (auth_refused.go).
	refused authRefusals
	// immediate wake of SessionsLoop at declaration, delivery or action.
	wakeSessionsCh    chan struct{}
	rereadSessions    atomic.Bool
	catalogLegacyOnce atomic.Bool
}

// WakeSessions: wakes SessionsLoop without waiting for the next
// periodic step; `rereadList` forces an immediate rereading of Odea's list
// of open sessions (newly declared/spawned session).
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

// TakeRereadSessions: true if an immediate rereading of the session
// list has been requested since the last pass.
func (c *Connector) TakeRereadSessions() bool {
	return c.rereadSessions.Swap(false)
}

// New follows `Connecteur.__init__`. `m`: the machine, injected by the
// caller — never `nil`: the assembly point (cmd/odea) creates it only once
// (`machine.LocalePath()`).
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
		choices: ReadChoices(nil), configToReread: true, wakeup: make(chan struct{}, 1),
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
		if p, ok := o.(contract.StoredLoginQuotaPolicy); ok {
			p.SetStoredLoginQuota(useClaudeStoredLogin)
		}
	}
	c.Providers = providers.All(conf, zcodeCredentials(c.Tools))
	wireAccountSecrets(c.Tools, c.Providers)
	for _, f := range c.Providers {
		if cu, ok := f.(*providers.Cursor); ok {
			cu.Journal = c.Journal
		}
		if oa, ok := f.(*providers.OpenAI); ok {
			oa.SessionQuotas = sessionQuotasFor(c.Tools, oa.Name())
		}
		if an, ok := f.(*providers.Anthropic); ok {
			an.SessionQuotas = sessionQuotasFor(c.Tools, an.Name())
			an.DisableStoredLoginQuota = !useClaudeStoredLogin
		}
		if x, ok := f.(*providers.XAI); ok {
			x.Plan = planQuotasFor(c.Tools, x.Name())
		}
	}
	c.QuotasS = QuotasS
	if v := conf.QuotasEveryS; v != nil && *v != 0 {
		c.QuotasS = math.Max(MinQuotasS, *v)
	}
	c.Metrics = MetricsConf(conf)
	c.Fingerprint = Fingerprint()
	return c
}

// zcodeCredentials: ZCode's credentials file (contract.CredentialsPath),
// which the Z.ai provider reads — resolved here rather than imported by
// `internal/providers`: "" if no registered tool carries this capability.
func zcodeCredentials(all []contract.Tool) string {
	for _, o := range all {
		if c, ok := o.(contract.CredentialsPath); ok {
			return c.CredentialsPath()
		}
	}
	return ""
}

// sessionQuotasFor: session-reported plan quotas (contract.SessionQuotas) from
// a tool serving `provider`, resolved here so `internal/providers` does not
// import tool adapters directly.
func sessionQuotasFor(all []contract.Tool, provider string) func() *contract.Quotas {
	for _, o := range all {
		sq, ok := o.(contract.SessionQuotas)
		if !ok {
			continue
		}
		for _, p := range sq.Providers() {
			if p == provider {
				return sq.ReadSessionQuotas
			}
		}
	}
	return nil
}

// planQuotasFor: the on-demand plan reader (contract.PlanQuotas) of a tool
// serving `provider`, resolved here like sessionQuotasFor.
func planQuotasFor(all []contract.Tool, provider string) contract.PlanQuotas {
	for _, o := range all {
		if pq, ok := o.(contract.PlanQuotas); ok && slices.Contains(pq.Providers(), provider) {
			return pq
		}
	}
	return nil
}

// toolConf: the tool's section in the configuration (empty section
// otherwise).
func (c *Connector) toolConf(name string) *config.ToolConfig {
	if t := c.Conf.ToolSection(name); t != nil && !t.Disabled {
		return t
	}
	return &config.ToolConfig{}
}

// LaunchPermission: the permission mode with which the connector spawns
// the sessions of tool `nom` (`tools.<nom>.permission` of its
// configuration, `bypassPermissions` by default) — that of each spawn action
// (actions.go), of the machine's declaration, and of the "Permissions" line
// of the welcome of a session born from an action.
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

// RepositoryAllowed: is repository `depot`, where `cwd` runs, a repository of the
// tool on this machine (discovered under the roots confirmed by the user in
// the Machines view, or set in the configuration)? `connu` false: the
// connector has no list (yet) for this tool — the hook shim then falls back
// on its file. A tool excluded by the user: no. A worktree of the declared
// repository counts for it, under a confirmed root — discovery only records
// `.git` folders, a worktree (`.git` file) kept outside the repository
// (`../link-wt/<lot>`) stayed refused although the spawn accepted it
// (allowedWorktree). The lock only covers the map reads: the git calls of
// IsWorktreeOf (bounded, but slow) stay outside.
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
	// a worktree of the declared repository, under a confirmed root.
	return c.UnderConfirmedRoot(b) && machine.IsWorktreeOf(b, a, GitRepositoryS), true
}

// ToolState: the state of a tool according to the user (read at each
// command).
func (c *Connector) ToolState(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.states[name]
}

// Rules: the rules in use (snapshot).
func (c *Connector) Rules() *contract.Rules {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rules
}

// UnderConfirmedRoot: is `dossier` under a root confirmed by the human (and
// outside exclusions)? The judge of contract.TrustByConnector.
func (c *Connector) UnderConfirmedRoot(folder string) bool {
	r := c.Rules()
	if r == nil {
		return false
	}
	_, ok := machine.AllowedPath(folder, r)
	return ok
}

// Call: a call to Odea with the machine's token.
func (c *Connector) Call(method, path string, body any, timeout time.Duration, session int64) (any, error) {
	return c.CallWithAlias("", method, path, body, timeout, session)
}

// CallWithAlias: like Call, setting X-Odea-Alias when alias is non-empty.
func (c *Connector) CallWithAlias(alias, method, path string, body any, timeout time.Duration, session int64) (any, error) {
	return c.agentCallWithAlias("", alias, method, path, body, timeout, session)
}

// AgentCall: like Call, with a given User-Agent ("": the default).
func (c *Connector) AgentCall(agent, method, path string, body any, timeout time.Duration, session int64) (any, error) {
	return c.agentCallWithAlias(agent, "", method, path, body, timeout, session)
}

// AgentCallRaw: like AgentCall, also returning the raw HTTP response bytes.
func (c *Connector) AgentCallRaw(agent, method, path string, body any, timeout time.Duration, session int64) ([]byte, any, error) {
	return c.agentCallRaw(agent, "", method, path, body, timeout, session)
}

// CallRaw: like Call, also returning the raw HTTP response bytes.
func (c *Connector) CallRaw(method, path string, body any, timeout time.Duration, session int64) ([]byte, any, error) {
	return c.agentCallRaw("", "", method, path, body, timeout, session)
}

func (c *Connector) agentCallWithAlias(agent, alias, method, path string, body any, timeout time.Duration, session int64) (any, error) {
	_, v, err := c.agentCallRaw(agent, alias, method, path, body, timeout, session)
	return v, err
}

func (c *Connector) agentCallRaw(agent, alias, method, path string, body any, timeout time.Duration, session int64) ([]byte, any, error) {
	cl, sess := c.sessionClient(agent, alias, timeout, session)
	var raw []byte
	v, err := c.keepAccount(func() (any, error) {
		var err error
		var val any
		raw, val, err = cl.DoRaw(method, path, body, sess)
		return val, err
	})
	return raw, v, err
}

func (c *Connector) Answer(alias, method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	client, sess := c.sessionClient("", alias, timeout, session)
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
	cl.Ordered = true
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

// Download: a binary GET on behalf of the session (an attachment, `agora
// file`), `max` bytes at most.
func (c *Connector) Download(path string, timeout time.Duration, session int64, max int64) (*api.File, error) {
	return c.DownloadWithAlias("", path, timeout, session, max)
}

// DownloadWithAlias: like Download, setting X-Odea-Alias when alias is non-empty.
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

// Deposit: a binary POST on behalf of the session; the JSON response, ordered like Call.
func (c *Connector) Deposit(path string, bytesList []byte, typ string, timeout time.Duration, session int64) (any, error) {
	return c.DepositWithAlias("", path, bytesList, typ, timeout, session)
}

// DepositWithAlias: like Deposit, setting X-Odea-Alias when alias is non-empty.
func (c *Connector) DepositWithAlias(alias, path string, bytesList []byte, typ string, timeout time.Duration, session int64) (any, error) {
	cl := api.New(c.URL, c.theToken())
	cl.Alias = alias
	cl.Ordered = true
	if timeout > 0 {
		cl.Timeout = timeout
	}
	sess := ""
	if session != 0 {
		sess = fmt.Sprint(session)
		cl.SessionSecret = c.sessionSecret(session)
	}
	return c.keepAccount(func() (any, error) { return cl.Deposit(path, sess, bytesList, typ) })
}

func (c *Connector) call(method, path string, body any) (any, error) {
	return c.Call(method, path, body, 0, 0)
}

func (c *Connector) callRaw(method, path string, body any) ([]byte, any, error) {
	return c.CallRaw(method, path, body, 0, 0)
}
