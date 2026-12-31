package gemini

// Gemini runs through Antigravity CLI (`agy`) with the owner's OAuth login, never an API key: this package never reads
// `~/.gemini/antigravity-cli/antigravity-oauth-token`. Guard rails: approved repo only, `--dangerously-skip-permissions`, Linux and macOS only.

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/deliveries"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/state"
	"odea/shared/toolcompat"
)

var discardedEnv = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ODEA_GEMINI_"}

type conversation struct {
	Key          string `json:"key"`
	Job          string `json:"job"`
	Conversation string `json:"conversation,omitempty"`
	Folder       string `json:"folder"`
	Repository   string `json:"repository,omitempty"`
	Role         string `json:"role,omitempty"`
	SID          int64  `json:"session_id,omitempty"`
	Code         string `json:"code,omitempty"`
	Terminated   bool   `json:"terminated,omitempty"`
	TerminatedAt string `json:"terminated_at,omitempty"`
	// The `mode` field of an old state (`ask`, `plan`) is ignored: the conversation resumes as a full agent.
	Model             string        `json:"model,omitempty"`
	TurnModel         string        `json:"turn_model,omitempty"`
	TurnSince         string        `json:"turn_since,omitempty"`
	TurnEnd           string        `json:"turn_end,omitempty"`
	TurnEndStep       *int          `json:"turn_end_step,omitempty"`
	Tokens            *geminiTokens `json:"tokens,omitempty"`
	LastConfirmedStep *int          `json:"last_confirmed_step,omitempty"`
	// Accumulated across reads, so a turn longer than the 128 KiB transcript tail never loses its early steps.
	// In memory only, guarded by Agent.mu.
	inFlightSteps map[int]geminiStepTokens
	// Keeps ReadTokens monotone per counter when the transcript is truncated. In memory only; guarded by Agent.mu.
	reportedFloor   contract.Tokens
	tokensCache     tokensReadCache
	acp             acpEngine
	evictedACP      acpEngine
	inACPTurn       bool
	promptIDACP     int64
	lastACPPromptID int64
	acpStepBefore   int
	turnStepBefore  int
	postInvocation  int
	acpMessages     []string
	ACPRelay        *persistedACPRelay `json:"acp_relay,omitempty"`
	// Scopes: the systemd scopes of the relays this conversation had. A relay gone,
	// its scope still holds what the turns left running.
	Scopes []string `json:"scopes,omitempty"`
	// Refusal of the guard rail that blocks delivery (the reason and since when): said once, not replayed at each attempt.
	BlockedBy    string `json:"blocked_by,omitempty"`
	BlockedSince string `json:"blocked_since,omitempty"`
	// Declared, first turn not finished. Not persisted: a restarted connector sets it again while ACPRelay says a first turn is alive.
	awaitsFirst bool
	// Its incident is reported at most once (in memory only).
	stalledPromptID int64
	ToAcknowledge   []string `json:"to_acknowledge,omitempty"`
}

type Agent struct {
	contract.TurnReporter

	acpTurnIdleTimeout time.Duration

	machine            contract.Machine
	conf               *config.ToolConfig
	goos               string
	candidates         func() []string
	gitRoot            func(string) string
	workRoot           func(string) string
	buildACP           func(cfg acpConfig) (acpEngine, error)
	offService         func(cmd []string, unit string) []string
	scopes             machine.Scopes
	enginesFolder      string
	fileState          string
	convsFolder        string
	configFolder       string
	home               string
	declare            func(sig contract.Signal) (contract.Declared, error)
	sessionProof       func(tool, key string, sid int64) string
	sheet              func(sid int64, short bool) (string, error)
	trust              func(folder string) bool
	checked            func(repo string) bool
	clock              func() time.Time
	hasBackgroundChild func(enginePID int, convID string, allowPTYFallback bool) bool

	// The turns and delivery attempts in progress (`inBackground`) write the state at the end of a turn; tests must wait for them before removing their directory.
	jobs sync.WaitGroup

	mu                sync.Mutex
	convs             map[string]*conversation
	byJob             map[string]*conversation
	acpLocks          map[string]*sync.Mutex
	pendingRelayFiles map[string]int
	tmu               sync.Mutex
	transcripts       map[string]*transcriptCursor
	number            int
	vmu               sync.Mutex
	version           versionCache
	hmu               sync.Mutex
	hooksCheck        hooksCheckCache
	cxmu              sync.Mutex
	cx                connectionCache
	loginStatus       func(bin string) (int, error)
	loginRunner       func(bin string) (loginProcess, error)
	deliveries        deliveries.Deliveries

	readModels    func(bin string) (string, error)
	mmu           sync.Mutex
	modelsRead    []contract.CatalogModel
	binaryModels  string
	modelsModTime time.Time
	modelsTriedAt time.Time
	catalog       contract.CatalogReader

	Journal        func(string)
	onPlan         func(provider, window string, resumed time.Time, detail string)
	onScopedPlan   func(contract.OutOfCreditEvent)
	allowedGlobals []string
	// Its output must never be logged.
	mcpHelper mcpconf.HelperFunc
	gate      mcpconf.CommandGate
}

func (a *Agent) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	a.mu.Lock()
	a.onPlan = fn
	a.mu.Unlock()
}

func (a *Agent) OnScopedPlanExhausted(fn func(contract.OutOfCreditEvent)) {
	a.mu.Lock()
	a.onScopedPlan = fn
	a.mu.Unlock()
}

func New(m contract.Machine, conf *config.ToolConfig, journal func(string)) *Agent {
	if conf == nil {
		conf = &config.ToolConfig{}
	}
	a := &Agent{machine: m, conf: conf, goos: m.Name(), gitRoot: machine.GitRoot,
		workRoot:      machine.WorkRoot,
		offService:    machine.OutsideService,
		scopes:        machine.SystemScopes(),
		enginesFolder: filepath.Join(machine.Expand(state.StateDir()), "gemini-moteurs"),
		fileState:     filepath.Join(machine.Expand(state.StateDir()), "gemini_agy.json"),
		convsFolder:   ConversationsFolder(machine.PersonalFolder()),
		configFolder:  filepath.Join(machine.PersonalFolder(), ".gemini", "config"),
		home:          machine.PersonalFolder(),
		convs:         map[string]*conversation{}, byJob: map[string]*conversation{}, Journal: journal,
		readModels: readCLIModels}
	a.candidates = func() []string {
		c := agentCandidates(a.goos, a.home)
		if p := machine.FindExecutable("agy"); p != "" && a.goos != "windows" {
			c = append(c, p)
		}
		return c
	}
	a.load()
	return a
}

func (*Agent) Name() string      { return Tool }
func (*Agent) ShortName() string { return Tool }
func (*Agent) Label() string     { return "Gemini (Antigravity CLI)" }

func (*Agent) TestedRange() toolcompat.VersionRange {
	return toolcompat.VersionRange{Min: "1.5.0", Max: "1.99.99"}
}

func (a *Agent) WireTrust(judge func(folder string) bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.trust = judge
}

func (a *Agent) WireApproval(checked func(repo string) bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checked = checked
}

// Without a judge, no repository is considered approved.
func (a *Agent) ApprovalJudge() func(string) bool {
	return func(path string) bool { return a.approved(path) == nil }
}

// approved: the repository has the human's trust (confirmed root, and box
// ticked in Odea), otherwise the refusal, before any spawn or resume.
func (a *Agent) approved(repo string) error {
	a.mu.Lock()
	judge, checked := a.trust, a.checked
	a.mu.Unlock()
	if judge == nil || !judge(repo) {
		return contract.NewRefusal("project not approved for gemini: %s is not under any confirmed root on this "+
			"machine; check its root (odea install --review, or the Machines view)", repo)
	}
	return machine.CheckProject(machine.Project{Root: repo}, checked)
}

// No pid: the turn has not started yet when the session declares itself.
func (a *Agent) AddFields(contract.Signal) contract.ToolFields { return contract.ToolFields{} }

func (a *Agent) WireDeclaration(f func(sig contract.Signal) (contract.Declared, error)) {
	a.mu.Lock()
	a.declare = f
	a.mu.Unlock()
}

func (a *Agent) WireSessionProof(read func(tool, key string, sid int64) string) {
	a.mu.Lock()
	a.sessionProof = read
	a.mu.Unlock()
}

// agentCandidates: where agy's installer puts it (`~/.local/bin/agy`). Never on
// Windows (not ported).
func agentCandidates(goos, home string) []string {
	if goos == "windows" || home == "" {
		return nil
	}
	return []string{filepath.Join(home, ".local", "bin", "agy")}
}

func (a *Agent) binary(conf string) string {
	if conf == "" {
		conf = a.conf.OrEmpty().Binary
	}
	if conf != "" {
		return firstFile([]string{machine.Expand(conf)})
	}
	return firstFile(a.candidates())
}

func (a *Agent) DetectInstallation() (*contract.Installation, error) {
	b := a.binary("")
	if b == "" {
		return nil, nil
	}
	inst := &contract.Installation{Tool: Tool, Binary: b}
	a.vmu.Lock()
	v := a.version.read(b, func() string { return versionOf(b) })
	a.vmu.Unlock()
	if v != "" {
		inst.Version, inst.SourceVersion = v, "agy --version"
	}
	return inst, nil
}

func (a *Agent) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	key := strings.TrimSpace(ref.SessionKey)
	if !ConversationRe.MatchString(key) {
		return nil, &contract.No{Reason: "gemini session without readable key"}
	}
	a.mu.Lock()
	c := a.convs[key]
	a.mu.Unlock()
	if c == nil {
		return nil, &contract.No{Reason: "gemini conversation unknown to this connector (only spawned ones are tracked)"}
	}
	if c.Terminated {
		return nil, &contract.No{Reason: "gemini conversation ended by Odea"}
	}
	s := &contract.LocalSession{Tool: Tool, Key: key, Folder: c.Folder}
	if ref.SessionID != nil {
		s.SessionID, s.WithSessionID = *ref.SessionID, true
	}
	return s, nil
}

func (a *Agent) Version(*contract.LocalSession) string {
	if i, _ := a.DetectInstallation(); i != nil {
		return i.Version
	}
	return ""
}

// Listening, AckOnInput, ReplyFooter: the connector resumes it itself (it is
// listening); a message has only entered on the success of the turn that carries
// it; each message carries the reply instruction.
func (*Agent) Listening() bool   { return true }
func (*Agent) AckOnInput() bool  { return true }
func (*Agent) ReplyFooter() bool { return true }

func (*Agent) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/host.session.spawn": {Via: "agy acp in the repository (held via relay outside the service on Linux), declared by the connector " +
			"before its first turn (key: the spawn job)", Reliability: contract.Observed},
		"odea/session.wake.push": {Via: "during a turn via agy's PostInvocation hook (injectSteps), while idle or during a background task " +
			"via session/prompt on the held agy acp server (session/resume if restarted)", Reliability: contract.Observed},
		"odea/session.terminate": {Via: "the agy acp server (and its tasks/subagents tree) stopped, no more resumes", Reliability: contract.Observed},
		"odea/session.context.read": {Via: "live usage_update from agy acp (actual context usage)",
			Reliability: contract.Observed},
		"odea/session.model.read": {Via: "the spawn model set via session/set_model on agy acp",
			Reliability: contract.Observed},
		"odea/session.busy.read": {Via: "a session/prompt turn is running on agy acp (non-blocking background tasks)",
			Reliability: contract.Observed},
		"odea/session.activity.read": {Via: "working during a session/prompt, idle between turns; " +
			"no permission wait (bypass)", Reliability: contract.Observed},
		"odea/session.tokens.read": {Via: "usage returned at each agy acp session/prompt, summed over the conversation",
			Reliability: contract.Observed},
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
		return "agy (Antigravity CLI) not found on this machine"
	}
	return ""
}

func (a *Agent) TerminateCondition(inst *contract.Installation) string {
	return a.LaunchCondition(inst)
}

func (a *Agent) DeliverCondition(s *contract.LocalSession) string {
	if a.deliveries.De(s) != nil {
		return ""
	}
	return "no deliverer: conversation is handed over to the connector at spawn"
}

func (a *Agent) journal(format string, x ...any) {
	if a.Journal != nil {
		a.Journal("gemini : " + fmt.Sprintf(format, x...))
	}
}
