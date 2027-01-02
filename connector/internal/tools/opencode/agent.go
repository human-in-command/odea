// Each turn starts with the session's Odea identity (ODEA_SESSION_ID,
// ODEA_SESSION_CODE): `odea` works from the first turn.
package opencode

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/opencode/driver"
	"odea/connector/internal/tools/toolupdate"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
	"odea/shared/toolcompat"
)

// Conversation is read from a turn's output, not the key. Same JSON tags as the
// shared Record: a state file of an older connector is read and continued.
type conversation struct {
	turnspine.Record
	Conversation string   `json:"conversation,omitempty"`
	Major        string   `json:"major,omitempty"`
	Variant      string   `json:"variant,omitempty"`
	IsolatedDB   bool     `json:"isolated_db,omitempty"`
	Tokens       *tokens  `json:"tokens,omitempty"`
	Counted      *counted `json:"counted,omitempty"`
	// Extra startup grace when the endpoint is cold (not warm).
	coldStartMargin time.Duration
	settling        string
	settlingSteered turnspine.Hands
	settlingErrs    string
}

type Agent struct {
	turnspine.Core[*conversation]

	sheet func(sid int64, short bool) (string, error)

	updates updater

	vmu             sync.Mutex
	version         machine.VersionCache
	readVersion     func(binary string) string
	majorVersions   map[string]*machine.VersionCache
	majorCandidates func() []string
	probeVersion    func(bin string) string

	readModels           func(bin, provider string) (string, error)
	readModelsWithEnv    func(bin, provider string, env []string) (string, error)
	readModelsWithDriver func(bin, provider string, env []string, drv driver.Driver) (string, error)
	resolveSecret        func(provider, accountKey string) (contract.AccountSecret, error)
	hasAPIAccounts       func(provider string) bool
	mmu                  sync.Mutex
	modelsRead           []contract.CatalogModel
	modelsByProvider     map[string]*providerCatalogCache
	apiModelsByProvider  map[string]*providerCatalogCache
	binaryModels         string
	modelsModTime        time.Time
	modelsTriedAt        time.Time
	modelsProvider       string

	mcpconf.GlobalAllowlist

	sleep func(time.Duration)
	now   func() time.Time

	// Turns behind a server (serverturn.go, steering.go).
	serve     bool // wrap the turns in the helper (set by New; tests build bare agents)
	smu       sync.Mutex
	books     map[string]*turnspine.HandBook
	polling   map[string]bool
	attaching map[string]bool
	ended     map[string]bool
	reads     map[string]*stepRead
}

func New(m contract.Machine, conf *config.ToolConfig, journal func(string)) *Agent {
	a := &Agent{
		Core:                 turnspine.NewCore[*conversation](Tool, m, conf, journal),
		readModelsWithDriver: readCLIModelsForDriver,
	}
	st := state.StateDir()
	a.Home = machine.PersonalFolder()
	a.updates = updater{host: toolupdate.RealHost(a.Goos), home: a.Home, fetch: toolupdate.Get, run: toolupdate.Execute}
	a.TurnsFolder = filepath.Join(machine.Expand(st), "opencode-tours")
	a.FileState = filepath.Join(machine.Expand(st), "opencode.json")
	a.KeyRe = KeyRe
	a.Discarded = discardedEnv
	a.Wrap = func(argv []string, _ *[]string) []string { return argv } // native binary, no shell
	a.Candidates = func() []string {
		c := agentCandidates(a.Goos, a.Home)
		if p := machine.FindExecutable("opencode"); p != "" {
			c = append(c, p)
		}
		if p := machine.FindExecutable("opencode2"); p != "" {
			c = append(c, p)
		}
		return c
	}
	a.Sleep = a.wait
	a.serve = true
	a.LaunchFile = a.launchTurnFile
	a.wire()
	a.Load()
	return a
}

func (a *Agent) wire() {
	a.NewConv = a.newConv
	a.CollectFacts = a.collectFacts
	a.Resumable = a.resumable
	a.PrepareTurn = a.prepareTurn
	a.Watch = a.watchTurnHook
	a.Settling = a.noteSettling
	a.FirstRetry = a.firstRetry
	a.QuotaReport = a.quotaReportHook
	a.ResolveMajorBinary = a.resolveMajorBinary
}

func (*Agent) Name() string      { return Tool }
func (*Agent) ShortName() string { return Tool }
func (*Agent) Label() string     { return "OpenCode" }

// OpenCode takes `--model <provider>/<model>` on each turn and runs sessions of
// several accounts in parallel without cross-account interference.
func (*Agent) SupportsParallelAccounts() bool { return true }

func (*Agent) TestedRange() toolcompat.VersionRange {
	return toolcompat.Tested(Tool)
}

func (a *Agent) WireTrust(judge func(folder string) bool) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Trust = judge
}

func (a *Agent) WireApproval(checked func(repo string) bool) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Checked = checked
}

func (a *Agent) ApprovalJudge() func(string) bool {
	return func(path string) bool { return a.approved(path) == nil }
}

func (a *Agent) approved(repo string) error {
	return turnspine.Approved(&a.Core, repo)
}

// No pid: the turn has not started when the session declares itself.
func (a *Agent) AddFields(contract.Signal) contract.ToolFields { return contract.ToolFields{} }

func (a *Agent) WireDeclaration(f func(sig contract.Signal) (contract.Declared, error)) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Declare = f
}

func (a *Agent) binary(conf string) string {
	return turnspine.Binary(&a.Core, conf)
}

func (a *Agent) binaryVersion(bin string) string {
	read := a.readVersion
	if read == nil {
		read = versionOf
	}
	a.vmu.Lock()
	defer a.vmu.Unlock()
	return a.version.Read(bin, func() string { return read(bin) })
}

func (a *Agent) driverForBinary(bin string) driver.Driver {
	return driverFor(a.binaryVersion(bin))
}

func (a *Agent) DetectInstallation() (*contract.Installation, error) {
	b := a.binary("")
	if b == "" {
		return nil, nil
	}
	inst := &contract.Installation{Tool: Tool, Binary: b}
	if v := a.binaryVersion(b); v != "" {
		inst.Version, inst.SourceVersion = v, "opencode --version"
	}
	return inst, nil
}

func (a *Agent) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return turnspine.LocalSession(&a.Core, ref)
}

func (a *Agent) Version(*contract.LocalSession) string {
	if i, _ := a.DetectInstallation(); i != nil {
		return i.Version
	}
	return ""
}

// A message is acknowledged only once the turn that carries it succeeds.
func (*Agent) Listening() bool   { return true }
func (*Agent) AckOnInput() bool  { return true }
func (*Agent) ReplyFooter() bool { return true }

func (*Agent) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/host.session.spawn": {Via: "opencode run --format json --dir <repo> --auto, declared by the connector " +
			"before its first turn (key: the spawn job)", Reliability: contract.Observed},
		"odea/session.wake.push": {Via: "one opencode run --session <ses_…> turn per batch of messages",
			Reliability: contract.Observed},
		"odea/session.terminate":  {Via: "current turn process tree killed, no more resumes", Reliability: contract.Assumed},
		"odea/session.model.read": {Via: "the spawn model, passed on each turn (--model)", Reliability: contract.Observed},
		"odea/session.busy.read": {Via: "the opencode turn started by the connector is still running (tracked process)",
			Reliability: contract.Observed},
		"odea/session.activity.read": {Via: "working during a turn started by the connector, idle between turns; " +
			"permissions approved by --auto", Reliability: contract.Observed},
		"odea/session.tokens.read": {Via: "step_finish tokens of each turn, summed over the conversation",
			Reliability: contract.Observed},
		"odea/session.context.read": {Via: "total tokens of the last step_finish: the fill level of the last model call",
			Reliability: contract.Observed},
	}
}

func (*Agent) WhyNot() map[string]string {
	return map[string]string{
		"odea/session.compact.trigger": "no on-demand compaction in opencode run",
		"odea/host.sessions.list":      "only conversations spawned by the connector are tracked",
	}
}

func (a *Agent) LaunchCondition(inst *contract.Installation) string {
	if inst == nil || inst.Binary == "" {
		return "opencode not found on this machine"
	}
	return ""
}

func (a *Agent) TerminateCondition(inst *contract.Installation) string {
	return a.LaunchCondition(inst)
}

func (a *Agent) DeliverCondition(s *contract.LocalSession) string {
	if a.Queues.De(s) != nil {
		return ""
	}
	return "no deliverer: conversation is handed over to the connector at spawn"
}

func (a *Agent) journal(format string, x ...any) { a.SpineJournal(format, x...) }

func (a *Agent) persist() { a.Persist() }

func (a *Agent) confEnv() map[string]string { return turnspine.ConfEnv(&a.Core) }
func (a *Agent) confArgs() []string         { return turnspine.ConfArgs(&a.Core) }

func (a *Agent) turnEnv(extra map[string]string, role string, sup ...[2]string) []string {
	return turnspine.TurnEnv(&a.Core, extra, role, sup...)
}

func (a *Agent) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *Agent) wait(d time.Duration) {
	if d <= 0 {
		return
	}
	if a.sleep != nil {
		a.sleep(d)
		return
	}
	time.Sleep(d)
}

func (a *Agent) OnScopedPlanExhausted(fn func(contract.OutOfCreditEvent)) {
	a.Mu.Lock()
	a.OnScopedPlan = fn
	a.Mu.Unlock()
}

func (*Agent) PermissionEffect(permission string) apiv3.PermissionEffect {
	return contract.UnpromptedOnly(permission)
}

func (a *Agent) Launch(l contract.Launch) (*contract.LaunchedSession, error) {
	bin := a.binary(l.Binary)
	if bin == "" {
		return nil, contract.NewRefusal("opencode not found on this machine")
	}
	mainTree, root, err := turnspine.ChosenRepo(&a.Core, l.Folder)
	if err != nil {
		return nil, err
	}
	if err := a.approved(mainTree); err != nil {
		return nil, err
	}
	provider := strings.ToLower(strings.TrimSpace(l.Provider))
	model := strings.TrimSpace(l.Model)
	if model != "" && !strings.Contains(model, "/") && provider != "" {
		model = provider + "/" + model
	}
	lease, err := turnspine.LaunchCredential(&a.Core, l)
	if err != nil {
		return nil, turnspine.CredentialLaunchError(err)
	}
	if l.Access().OdeaManaged() {
		if _, err := a.leasedKeyVariable(l.Access(), root, a.turnEnv(a.confEnv(), l.Role)); err != nil {
			return nil, turnspine.CredentialLaunchError(err)
		}
	} else if isAPIAccountType(l.AccountType) {
		apiProvider := provider
		if apiProvider == "" {
			apiProvider = turnspine.ModelPrefix(model)
		}
		if _, _, err := a.resolveAPISecret(apiProvider, l.AccountKey); err != nil {
			return nil, contract.NewCodedRefusal(apiv3.CodeAccountCredentialUnavailable, "%v", err)
		}
	}
	model, err = a.resolveLaunchModel(l, provider, model)
	if err != nil {
		return nil, err
	}
	if provider == "" {
		if p, _, ok := strings.Cut(model, "/"); ok {
			provider = p
		}
	}
	// Before anything is declared: a global server outside the allowlist refuses.
	env := l.Env
	if len(env) == 0 {
		env = a.confEnv()
	}
	if err := a.checkGlobalMCP(a.turnEnv(env, l.Role)); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	a.Mu.Lock()
	declare := a.Declare
	a.Number++
	job := fmt.Sprintf("opencode-%d-%d", time.Now().Unix(), a.Number)
	a.Mu.Unlock()
	if declare == nil {
		return nil, contract.NewRefusal("connector cannot declare this session (no hook fires in opencode run)")
	}
	// The command is checked before declaring anything (the instruction already
	// within the limit).
	resend := resendBrief(l.Thread, l.BriefMsg)
	instruction, _ := firstPrompt("", nil, l.Instruction, resend, a.Goos)
	args := append(a.confArgs(), l.Args...)
	drv := a.driverForLaunch(bin, l.ToolVersionMajor)
	turn := Turn{Invite: instruction, Folder: root, Args: args, Model: model, Variant: strings.TrimSpace(l.Reasoning), Major: drv.Major(), PaidKey: !l.Access().FreeOnly()}
	if _, err := OpenCodeCommand(a.Goos, bin, turn); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	c, d, err := turnspine.DeclareLaunch(&a.Core, job, root, l, model, turn.Variant)
	if err != nil {
		return nil, contract.NewFailure("session not declared to Odea, opencode not started: %v", err)
	}
	a.Mu.Lock()
	c.Major = drv.Major()
	a.Mu.Unlock()
	a.persist()
	prompt, note := firstPrompt(d.Welcome, func() string { return a.shortSheet(c.SpineSID()) }, l.Instruction, resend, a.Goos)
	if note != "" {
		a.journal("launch %s: %s (session %d)", job, note, c.SpineSID())
	}
	turn.Invite = prompt
	argv, _ := OpenCodeCommand(a.Goos, bin, turn)
	argv = a.withServer(argv, drv)
	sup := append(turnspine.Identity(&a.Core, c), [2]string{"ODEA_OPENCODE_JOB", job})
	sup = append(sup, a.pinLaunchMajorAndDBSup(c, bin, l.ToolVersionMajor, env)...)
	turnspine.KeepCredential(&a.Core, c, lease)
	launchEnv, err := a.accessEnv(root, env, l.Role, c.SpineAccess(), lease, sup...)
	if err != nil {
		a.Mu.Lock()
		c.SetSpineTerminated(true)
		a.Mu.Unlock()
		a.persist()
		return nil, contract.NewCodedRefusal(apiv3.CodeAccountCredentialUnavailable, "%v", err)
	}
	if _, err := turnspine.LaunchTextTurn(&a.Core, c, argv, root, launchEnv, cleanPrompt(prompt)); err != nil {
		return nil, err
	}
	if c.coldStartMargin > 0 {
		a.journal("spawn %s: turn started in %s (session %d, model %s, cold-start margin %s)",
			job, root, c.SpineSID(), model, c.coldStartMargin)
	} else {
		a.journal("spawn %s: turn started in %s (session %d, model %s)", job, root, c.SpineSID(), model)
	}
	return &contract.LaunchedSession{Job: job, Name: l.Name, Via: "opencode run", SessionKey: job}, nil
}

func (a *Agent) resolveLaunchModel(launch contract.Launch, provider, model string) (string, error) {
	if model != "" {
		return model, nil
	}
	if launch.Access().OdeaManaged() {
		model = defaultModelFrom(a.CatalogModelsForAccount(contract.AccountCatalogSpec{
			ToolAccountID: launch.ToolAccountID, Provider: provider, AccountKey: launch.AccountKey, AccountType: launch.AccountType,
			AccessMode: launch.AccessMode, Payer: launch.Payer, CredentialCustody: launch.CredentialCustody,
		}))
	} else if isAPIAccountType(launch.AccountType) {
		model = defaultModelFrom(a.CatalogModelsForAccount(contract.AccountCatalogSpec{
			ToolAccountID: launch.ToolAccountID, Provider: provider, AccountKey: launch.AccountKey,
			AccountType: launch.AccountType, Payer: apiv3.AllowancePayerPaid,
		}))
	} else {
		model = a.defaultModelFor(provider)
	}
	if model == "" {
		provLabel := provider
		if provLabel == "" {
			provLabel = a.catalogProvider()
		}
		return "", contract.NewCodedRefusal(apiv3.CodeNoUsableModel, "no model known for opencode (opencode models %s --verbose "+
			"returned none): spawn refused rather than falling back to an unintended model", provLabel)
	}
	return model, nil
}

func (a *Agent) Terminate(target contract.TerminateTarget) (string, error) {
	return turnspine.Terminate(&a.Core, target)
}

func (a *Agent) attach(c *conversation, conv, source string) {
	a.Mu.Lock()
	already := c.Conversation == conv
	previous := c.Conversation
	c.Conversation = conv
	a.Mu.Unlock()
	if already {
		return
	}
	a.persist()
	if previous != "" {
		a.journal("conversation %s: opencode opened another session (%s, was %s), without prior context",
			c.SpineKey(), conv, previous)
		return
	}
	a.journal("spawn %s: OpenCode session %s attached (%s)", c.SpineJob(), conv, source)
}

// The session to resume ("": not known yet) is the attached one, else the one
// the running first turn wrote at the head of its output.
func (a *Agent) conversationOf(c *conversation) string {
	a.Mu.Lock()
	conv := c.Conversation
	major := c.Major
	var out string
	if c.SpinePersisted() != nil {
		out = c.SpinePersisted().Output
	}
	a.Mu.Unlock()
	if conv != "" {
		return conv
	}
	if out != "" {
		if r := ParseOutputWith(driverByMajor(major), readHead(out, 64<<10)); r.Session != "" {
			a.attach(c, r.Session, "first turn output header")
			return r.Session
		}
	}
	return ""
}

func readHead(path string, max int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, max)
	n, _ := f.Read(b)
	s := string(b[:n])
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return ""
}
