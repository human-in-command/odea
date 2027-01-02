package pi

import (
	"net"
	"os"
	"path/filepath"
	"sync"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/toolcompat"
)

// The key is the spawn job and the Pi `--session-id`: a later turn, or a restarted connector, resumes the same session file.
type conversation struct {
	turnspine.Record
	Thinking string  `json:"thinking,omitempty"`
	Tokens   *tokens `json:"tokens,omitempty"`
}

type Agent struct {
	turnspine.Core[*conversation]

	sessionsDir    string
	sheet          func(sid int64, short bool) (string, error)
	queryModels    func(bin string, env []string) ([]verboseModel, error)
	readAuth       func() map[string]bool
	getenv         func(string) string
	resolveSecret  func(provider, accountKey string) (contract.AccountSecret, error)
	hasAPIAccounts func(provider string) bool

	mmu      sync.Mutex
	cache    modelsCache
	apiCache map[string]*modelsCache

	vmu     sync.Mutex
	version machine.VersionCache

	tmu   sync.Mutex
	turns map[string]*relayTurn

	mcpconf.GlobalAllowlist

	terminate func(pid int) error
	dial      func(socket string) (net.Conn, error)
}

func New(m contract.Machine, conf *config.ToolConfig, journal func(string)) *Agent {
	st := state.StateDir()
	a := &Agent{
		Core:        turnspine.NewCore[*conversation](Tool, m, conf, journal),
		sessionsDir: filepath.Join(machine.Expand(st), "pi-sessions"),
		queryModels: queryAvailableModels,
		getenv:      os.Getenv,
	}
	a.Home = machine.PersonalFolder()
	a.TurnsFolder = filepath.Join(machine.Expand(st), "pi-tours")
	a.FileState = filepath.Join(machine.Expand(st), "pi.json")
	a.KeyRe = KeyRe
	a.Discarded = discardedEnv
	a.Wrap = wrapCommand
	a.Candidates = func() []string {
		c := agentCandidates(a.Goos, a.Home)
		if p := machine.FindExecutable("pi"); p != "" {
			c = append(c, p)
		}
		return c
	}
	a.wire()
	a.readAuth = a.readAuthProviders
	a.Load()
	return a
}

func (a *Agent) wire() {
	a.NewConv = a.newConv
	a.CollectFacts = a.collectFacts
	a.Resumable = a.resumable
	a.PrepareTurn = a.prepareTurn
	a.LaunchFile = a.launchTurnFile
	a.Watch = a.SpineWatch
}

func (*Agent) Name() string      { return Tool }
func (*Agent) ShortName() string { return Tool }
func (*Agent) Label() string     { return Label }

func (*Agent) SupportsParallelAccounts() bool { return true }

// 1.10.0 was exercised live end to end.
func (*Agent) TestedRange() toolcompat.VersionRange {
	return toolcompat.Tested(Tool)
}

// Pi injects PI_SESSION_ID into the commands its bash/powershell tools run.
func (*Agent) IdentificationVariables() []string { return []string{"PI_SESSION_ID"} }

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

// A turn's process lives only for the turn: the pid does not designate the conversation.
func (a *Agent) AddFields(contract.Signal) contract.ToolFields { return contract.ToolFields{} }

func (a *Agent) WireDeclaration(f func(sig contract.Signal) (contract.Declared, error)) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Declare = f
}

func (a *Agent) WireWelcomeSheet(read func(sid int64, short bool) (string, error)) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.sheet = read
}

func (a *Agent) binary(conf string) string {
	return turnspine.Binary(&a.Core, conf)
}

func (a *Agent) DetectInstallation() (*contract.Installation, error) {
	b := a.binary("")
	if b == "" {
		return nil, nil
	}
	inst := &contract.Installation{Tool: Tool, Binary: b}
	a.vmu.Lock()
	v := a.version.Read(b, func() string { return versionOf(b) })
	a.vmu.Unlock()
	if v != "" {
		inst.Version, inst.SourceVersion = v, "pi --version"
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

func (*Agent) Listening() bool   { return true }
func (*Agent) AckOnInput() bool  { return true }
func (*Agent) ReplyFooter() bool { return true }

func (*Agent) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/host.session.spawn": {Via: "pi --mode json --no-approve --session-dir <state>/pi-sessions " +
			"--session-id <job> [--model <provider/id>] -- <prompt>, declared by the connector before its first turn", Reliability: contract.Observed},
		"odea/session.wake.push": {Via: "one pi --session-id <job> turn per batch of messages (--mode rpc behind a detached relay " +
			"outside Windows: a message arriving during a turn is steered into it and counts as received once the turn's events show it; " +
			"--mode json on Windows: it waits for the next turn)", Reliability: contract.Observed},
		"odea/session.terminate":  {Via: "current turn process tree killed, no more turns (the session file stays)", Reliability: contract.Assumed},
		"odea/session.model.read": {Via: "model_change entry / assistant message of the session file (provider/modelId)", Reliability: contract.Observed},
		"odea/session.busy.read":  {Via: "the pi turn started by the connector is still running (tracked process)", Reliability: contract.Observed},
		"odea/session.activity.read": {Via: "working during a turn (detail: last tool_execution_start toolName), idle between turns; " +
			"Pi asks no tool approval, --no-approve keeps project resources out", Reliability: contract.Observed},
		"odea/session.tokens.read":  {Via: "cumulative usage of the session file (assistant messages + usage entries)", Reliability: contract.Observed},
		"odea/session.context.read": {Via: "last valid assistant usage totalTokens of the session file (Pi's calculateContextTokens)", Reliability: contract.Observed},
	}
}

func (*Agent) WhyNot() map[string]string {
	return map[string]string{
		"odea/session.compact.trigger": "no compact trigger held by the connector; Pi compacts at its threshold, and a \"/compact\" message runs a manual compaction",
		"odea/host.sessions.list":      "only conversations spawned by the connector are tracked",
	}
}

func (a *Agent) LaunchCondition(inst *contract.Installation) string {
	if inst == nil || inst.Binary == "" {
		return "pi not found on this machine"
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

func (a *Agent) load()                  { a.Load() }
func (a *Agent) retain(c *conversation) { a.Retain(c) }

func (a *Agent) confEnv() map[string]string { return turnspine.ConfEnv(&a.Core) }

func (a *Agent) turnEnv(extra map[string]string, role string, sup ...[2]string) []string {
	return turnspine.TurnEnv(&a.Core, extra, role, sup...)
}

func (a *Agent) OnScopedPlanExhausted(fn func(contract.OutOfCreditEvent)) {
	a.Mu.Lock()
	a.OnScopedPlan = fn
	a.Mu.Unlock()
}
