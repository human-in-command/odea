package cursor

// The session is declared before its first turn, and resumed on each message batch (`--resume`).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/loginpilot"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
	"odea/shared/toolcompat"
)

// discardedEnv: what must not leak from the connector into a turn (another Odea
// session's identity, another tool's variables).
var discardedEnv = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_CURSOR_TURN", "ODEA_CURSOR_JOB"}

// The embedded turnspine.Record keeps the same JSON tags as every tool, so a state file written
// by an older connector is read and continued.
type conversation struct {
	turnspine.Record
	Conversation string        `json:"conversation,omitempty"`
	Tokens       *cursorTokens `json:"tokens,omitempty"`
}

type Agent struct {
	turnspine.Core[*conversation]

	cxmu   sync.Mutex
	cx     cxState
	status func() ([]byte, error)
	proof  func() ([]byte, error)
	guard  loginpilot.Guard
	sheet  func(sid int64, short bool) (string, error)

	cursorFolder string
	attachments  string

	vmu     sync.Mutex
	version machine.VersionCache

	readModels    func(bin string) (string, error)
	mmu           sync.Mutex
	modelsRead    []contract.CatalogModel
	binaryModels  string
	modelsModTime time.Time
	modelsTriedAt time.Time

	allowedGlobals []string
	// Its output must never be logged.
	mcpHelper mcpconf.HelperFunc
	gate      mcpconf.CommandGate
}

func NewAgent(m contract.Machine, conf *config.ToolConfig, journal func(string)) *Agent {
	a := &Agent{
		Core:         turnspine.NewCore[*conversation](AgentTool, m, conf, journal),
		readModels:   readCLIModels,
		cursorFolder: cursorFolder(),
		attachments:  CursorAttachments(),
	}
	st := state.StateDir()
	a.Home = machine.PersonalFolder()
	a.TurnsFolder = filepath.Join(machine.Expand(st), "cursor-tours")
	a.FileState = filepath.Join(machine.Expand(st), "cursor_agent.json")
	a.KeyRe = ConversationRe
	a.Discarded = discardedEnv
	// Already builds the fixed powershell call on Windows: no further wrapping.
	a.Wrap = func(argv []string, _ *[]string) []string { return argv }
	a.Candidates = func() []string {
		c := agentCandidates(a.Goos, os.Getenv("LOCALAPPDATA"), a.Home)
		if p := machine.FindExecutable("cursor-agent"); p != "" {
			c = append(c, p)
		}
		return c
	}
	a.wire()
	a.Load()
	return a
}

func (a *Agent) wire() {
	a.NewConv = a.newConv
	a.CollectFacts = a.collectFacts
	a.Resumable = a.resumable
	a.PrepareTurn = a.prepareTurn
	a.QuotaReport = a.quotaReportHook
	a.AfterTurn = func(c *conversation) { a.tightenCursor() }
	a.AfterFirst = func(c *conversation) {
		forgetAttachment(a.attachments, c.SpineJob())
	}
}

func (*Agent) Name() string      { return AgentTool }
func (*Agent) ShortName() string { return AgentTool }
func (*Agent) Label() string     { return "Cursor (cursor-agent)" }

func (*Agent) TestedRange() toolcompat.VersionRange {
	return toolcompat.Tested(AgentTool)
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

// Without a judge, no repository is considered approved.
func (a *Agent) ApprovalJudge() func(string) bool {
	return func(path string) bool { return a.approved(path) == nil }
}

// The refusal comes before any spawn or resume.
func (a *Agent) approved(repo string) error {
	return turnspine.Approved(&a.Core, repo)
}

// The shell where the CLI runs its commands: PowerShell on Windows (measured), where the welcome
// sheet only gives the `--fichier` form. No pid: the turn has not started when the session declares itself.
func (a *Agent) AddFields(contract.Signal) contract.ToolFields {
	if a.Goos == "windows" {
		return contract.ToolFields{Shell: "powershell"}
	}
	return contract.ToolFields{}
}

func (a *Agent) WireDeclaration(f func(sig contract.Signal) (contract.Declared, error)) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Declare = f
}

// Its launcher, never `versions\\<v>\\…` (the automatic update changes it).
func agentCandidates(goos, localAppData, home string) []string {
	if goos == "windows" {
		if localAppData == "" {
			return nil
		}
		return []string{joinPath(goos, localAppData, "cursor-agent", "cursor-agent.cmd")}
	}
	if home == "" {
		return nil
	}
	return []string{filepath.Join(home, ".local", "bin", "cursor-agent")}
}

func (a *Agent) binary(conf string) string {
	return turnspine.Binary(&a.Core, conf)
}

func (a *Agent) DetectInstallation() (*contract.Installation, error) {
	b := a.binary("")
	if b == "" {
		return nil, nil
	}
	inst := &contract.Installation{Tool: AgentTool, Binary: b}
	a.vmu.Lock()
	v := a.version.Read(b, func() string { return versionOf(b) })
	a.vmu.Unlock()
	if v != "" {
		inst.Version, inst.SourceVersion = v, "cursor-agent --version"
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

// A message has only entered once the turn that carries it succeeds.
func (*Agent) Listening() bool   { return true }
func (*Agent) AckOnInput() bool  { return true }
func (*Agent) ReplyFooter() bool { return true }

func (*Agent) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/host.session.spawn": {Via: "cursor-agent -p --output-format json --workspace <repo>, declared by the " +
			"connector before its first turn (key: the spawn job)", Reliability: contract.Observed},
		"odea/session.wake.push": {Via: "one cursor-agent -p --resume <session_id> turn per batch of messages; during a " +
			"turn, between two tools (postToolUse hook → additional_context)",
			Reliability: contract.Assumed},
		"odea/session.terminate": {Via: "current turn process tree killed, no more resumes", Reliability: contract.Assumed},
		"odea/session.model.read": {Via: "\"Auto routed to …\" from a turn result, otherwise the spawn model",
			Reliability: contract.Observed},
		"odea/session.busy.read": {Via: "the cursor-agent turn started by the connector is still running (tracked process)",
			Reliability: contract.Observed},
		"odea/session.activity.read": {Via: "working during a turn started by the connector, idle between turns; " +
			"no permission wait in -p mode", Reliability: contract.Observed},
		"odea/session.tokens.read": {Via: "usage from each turn result, summed over the conversation; model requests " +
			"not counted", Reliability: contract.Observed},
		"odea/session.context.read": {Via: "cumulative usage from turn results", Reliability: contract.Observed},
	}
}

func (*Agent) WhyNot() map[string]string {
	return map[string]string{
		"odea/session.compact.trigger": "no on-demand compaction known",
		"odea/host.sessions.list":      "only conversations spawned by the connector are tracked",
	}
}

func (a *Agent) LaunchCondition(inst *contract.Installation) string {
	if inst == nil || inst.Binary == "" {
		return "cursor-agent not found on this machine"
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

func (a *Agent) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	a.Mu.Lock()
	a.OnPlan = fn
	a.Mu.Unlock()
}

func (a *Agent) persist() { a.Persist() }

func (a *Agent) confEnv() map[string]string { return turnspine.ConfEnv(&a.Core) }
func (a *Agent) confArgs() []string         { return turnspine.ConfArgs(&a.Core) }

func (*Agent) PermissionEffect(permission string) apiv3.PermissionEffect {
	return contract.UnpromptedOnly(permission)
}

func (a *Agent) Launch(l contract.Launch) (*contract.LaunchedSession, error) {
	bin := a.binary(l.Binary)
	if bin == "" {
		return nil, contract.NewRefusal("cursor-agent not found on this machine")
	}
	// `racine`, where the session runs, is the working root (a worktree stays a
	// worktree); `principal` is judged.
	mainTree, root, err := turnspine.ChosenRepo(&a.Core, l.Folder)
	if err != nil {
		return nil, err
	}
	if err := a.approved(mainTree); err != nil {
		return nil, err
	}
	a.Mu.Lock()
	declare := a.Declare
	a.Number++
	job := fmt.Sprintf("cursor-%d-%d", time.Now().Unix(), a.Number)
	a.Mu.Unlock()
	if declare == nil {
		return nil, contract.NewRefusal("connector cannot declare this session (no hook fires in -p mode)")
	}
	// The command is checked before anything is declared.
	resend := resendBrief(l.Thread, l.BriefMsg)
	instruction, _ := firstPrompt("", nil, l.Instruction, resend, a.Goos)
	turn := Turn{Invite: instruction, Folder: root, Args: l.Args, Trust: true, Model: strings.TrimSpace(l.Model)}
	if _, _, err := AgentCommand(a.Goos, bin, turn); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	if err := a.checkGlobalMCP(); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	mcpEnv, err := a.prepareMCP(root)
	if err != nil {
		return nil, contract.ProjectMCPFailure(root, err)
	}
	c, d, err := turnspine.DeclareLaunch(&a.Core, job, root, l, strings.TrimSpace(l.Model), "")
	if err != nil {
		return nil, contract.NewFailure("session not declared to Odea, cursor-agent not started: %v", err)
	}
	prompt, note := firstPrompt(d.Welcome, func() string { return a.shortSheet(c.SpineSID()) }, l.Instruction, resend, a.Goos)
	if note != "" {
		a.journal("launch %s: %s (session %d)", job, note, c.SpineSID())
	}
	turn.Invite = prompt
	argv, sup, _ := AgentCommand(a.Goos, bin, turn)
	sup = append(sup, turnspine.Identity(&a.Core, c)...)
	sup = append(sup, [2]string{"ODEA_CURSOR_JOB", job}, [2]string{turnKeyVar, job})
	sup = append(sup, mcpEnv...)
	a.tightenCursor()
	if _, err := turnspine.LaunchTextTurn(&a.Core, c, argv, root, a.turnEnv(l.Env, l.Role, sup), cleanPrompt(prompt)); err != nil {
		return nil, err
	}
	a.journal("launch %s: turn started in %s (session %d%s)", job, root, c.SpineSID(), launchChoice(turn))
	return &contract.LaunchedSession{Job: job, Name: l.Name, Via: "cursor-agent -p", SessionKey: job}, nil
}

func (a *Agent) turnEnv(extra map[string]string, role string, sup [][2]string) []string {
	if len(extra) == 0 {
		extra = a.confEnv()
	}
	return turnspine.TurnEnv(&a.Core, extra, role, sup...)
}

func launchChoice(t Turn) string {
	if t.Model != "" {
		return ", model " + t.Model
	}
	return ""
}

func (a *Agent) Terminate(target contract.TerminateTarget) (string, error) {
	return turnspine.Terminate(&a.Core, target)
}

func (a *Agent) attach(c *conversation, conv, source string) {
	a.Mu.Lock()
	already := c.Conversation == conv
	c.Conversation = conv
	a.Mu.Unlock()
	forgetAttachment(a.attachments, c.SpineJob())
	if already {
		return
	}
	a.persist()
	a.journal("spawn %s: Cursor conversation %s attached (%s)", c.SpineJob(), conv, source)
}

func (a *Agent) conversationOf(c *conversation) string {
	if c == nil {
		return ""
	}
	a.Mu.Lock()
	conv, key, job := c.Conversation, c.SpineKey(), c.SpineJob()
	a.Mu.Unlock()
	if conv != "" {
		return conv
	}
	if key != job {
		return key
	}
	if conv = readAttachment(a.attachments, job); conv != "" {
		a.attach(c, conv, "turn sessionStart")
	}
	return conv
}
