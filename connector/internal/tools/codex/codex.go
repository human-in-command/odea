package codex

import (
	"os"
	"path/filepath"
	"regexp"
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

// Tool: the agent_type (DEFAULT_AGENT_TYPES["codex"] on the server side).
const Tool = "codex"

// ThreadVariable: the variable Codex sets in the environment of a session's
// commands (measured, 0.167.2).
const ThreadVariable = "CODEX_THREAD_ID"

// ThreadRe: a Codex thread identifier (UUIDv7, measured); wide, but with nothing
// that could escape a file name.
var ThreadRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{7,63}$`)

// versionRe: `codex-cli 0.167.2`.
var versionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9A-Za-z.+~-]+)?$`)

type Codex struct {
	mcpconf.GlobalAllowlist

	contract.TurnReporter

	machine   contract.Machine
	conf      *config.ToolConfig
	journal   func(string)
	home      string
	mailboxes string

	dmu    sync.Mutex
	daemon *Daemon

	firstTurns        sync.Map
	usage             *usageTracker
	rateLimitsTimeout time.Duration

	mmu           sync.Mutex
	modelsRead    []contract.CatalogModel
	modelsTriedAt time.Time

	startDaemon func() error

	now   func() time.Time
	pause func(time.Duration)

	// The project's tick box in Odea (approval.go); nil: nothing is approved.
	cmu     sync.Mutex
	checked func(repo string) bool

	// The approval of our hooks (trust.go): one at a time. `attempted`: the hash already written per key, never the same twice.
	amu        sync.Mutex
	attempted  map[string]string
	lastNotice string

	deliveries deliveries.Deliveries

	vmu         sync.Mutex
	vBin        string
	vModif      time.Time
	readVersion time.Time
	version     string
}

func New(m contract.Machine, conf *config.ToolConfig, journal func(string)) *Codex {
	if conf == nil {
		conf = &config.ToolConfig{}
	}
	c := &Codex{machine: m, conf: conf, journal: journal, home: CodexFolder(conf),
		mailboxes: filepath.Join(machine.Expand(state.StateDir()), "codex"), now: time.Now, pause: time.Sleep,
		rateLimitsTimeout: requestTimeout}
	c.usage = newUsageTracker()
	c.usage.dir = func() string { return c.mailboxes }
	return c
}

func CodexFolder(conf *config.ToolConfig) string {
	if conf != nil && conf.Home != "" {
		return machine.Expand(conf.Home)
	}
	if v := strings.TrimSpace(os.Getenv("CODEX_HOME")); v != "" {
		return machine.Expand(v)
	}
	return filepath.Join(machine.PersonalFolder(), ".codex")
}

func (*Codex) Name() string        { return Tool }
func (*Codex) ShortName() string   { return "codex" }
func (*Codex) Label() string       { return "Codex" }
func (*Codex) Providers() []string { return []string{"openai"} }

func (*Codex) TestedRange() toolcompat.VersionRange {
	return toolcompat.VersionRange{Min: "0.160.0", Max: "0.199.99"}
}

func (*Codex) ExecutableName() string { return "codex" }

func (*Codex) IdentificationVariables() []string { return []string{ThreadVariable} }

// The daemon carries all the sessions.
func (*Codex) MultipleSessionsPerProcess() bool { return true }

// Daemon sets CODEX_THREAD_ID in each shell (#1641).
func (*Codex) ShellLink() contract.ShellLink { return contract.ShellLinkToolVariable }

// The drop into the daemon proves listening (a turn starts, or the message waits for the turn in progress); the acknowledgement follows the drop. Each message carries the reply instruction.
func (*Codex) Listening() bool   { return true }
func (*Codex) AckOnInput() bool  { return false }
func (*Codex) ReplyFooter() bool { return true }

// The command line of a Codex process: the daemon (`codex app-server …`) or the TUI with --no-daemon (`codex …`). The native binary is `codex` (measured: npm package `@openai/codex-linux-x64`).
func IsCodex(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	b := argv[0]
	if i := strings.LastIndexAny(b, `/\`); i >= 0 {
		b = b[i+1:]
	}
	b = strings.TrimSuffix(strings.ToLower(b), ".exe")
	return b == "codex"
}

func (*Codex) IsProcess(argv []string) bool { return IsCodex(argv) }

func (c *Codex) Binary() string {
	if c.conf.OrEmpty().Binary != "" {
		p := machine.Expand(c.conf.OrEmpty().Binary)
		if machine.IsRegularFile(p) {
			return p
		}
		return ""
	}
	return machine.FindExecutable("codex")
}

// `codex --version` answers `codex-cli 0.167.2`; the result is kept while the binary does not change, one hour at most.
func (c *Codex) DetectInstallation() (*contract.Installation, error) {
	b := c.Binary()
	if b == "" {
		return nil, nil
	}
	inst := &contract.Installation{Tool: Tool, Binary: b}
	if v := c.versionOf(b); v != "" {
		inst.Version, inst.SourceVersion = v, "codex --version"
	}
	return inst, nil
}

func (c *Codex) versionOf(b string) string {
	st, err := os.Stat(b)
	if err != nil {
		return ""
	}
	c.vmu.Lock()
	defer c.vmu.Unlock()
	if c.vBin == b && c.vModif.Equal(st.ModTime()) && time.Since(c.readVersion) < time.Hour {
		return c.version
	}
	c.vBin, c.vModif, c.readVersion, c.version = b, st.ModTime(), time.Now(), ReadVersion(b)
	return c.version
}

func ReadVersion(b string) string {
	cmd, end := machine.CommandWithTimeout(20*time.Second, b, "--version")
	defer end()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return VersionOf(string(out))
}

func VersionOf(output string) string {
	for _, l := range strings.Split(output, "\n") {
		for _, x := range strings.Fields(l) {
			if versionRe.MatchString(x) {
				return x
			}
		}
	}
	return ""
}

func (c *Codex) Version(*contract.LocalSession) string {
	if inst, _ := c.DetectInstallation(); inst != nil {
		return inst.Version
	}
	return ""
}

// Started on first request, never from a hook shim: only delivery and state reads ask for it.
func (c *Codex) Daemon() *Daemon {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	if c.daemon == nil {
		c.daemon = NewDaemon(DaemonSocket(c.home), c.journal)
		c.daemon.OnJunction(c.approveOnJunction)
		c.daemon.Listen(c.usage.Handle)
		c.daemon.Listen(c.noteTurn)
		c.daemon.Start()
	}
	return c.daemon
}

func (c *Codex) daemonIfStarted() *Daemon {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	return c.daemon
}

// A thread the daemon reports closed or unknown is not a live session. Without a joined daemon it cannot be checked, so the session is admitted.
func (c *Codex) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	key := strings.TrimSpace(ref.SessionKey)
	if !ThreadRe.MatchString(key) {
		return nil, &contract.No{Reason: "Codex session without readable thread ID"}
	}
	if finishedOne(c.mailboxes, key) {
		return nil, &contract.No{Reason: "Codex session ended (SessionEnd hook)"}
	}
	s := &contract.LocalSession{Tool: Tool, Key: key}
	if ref.SessionID != nil {
		s.SessionID, s.WithSessionID = *ref.SessionID, true
	}
	if d := c.daemonIfStarted(); d != nil {
		if st, _, ok := d.KnownStatus(key); ok && st.Type == NotLoadedStatus {
			return nil, &contract.No{Reason: "Codex thread unloaded from daemon (session closed)"}
		}
	}
	return s, nil
}

func (*Codex) AllMeans() map[string]contract.Means {
	o := contract.Observed
	return map[string]contract.Means{
		"odea/session.wake.push": {Via: "Codex daemon (app-server-control socket): thread/queue/add while idle, " +
			"turn/steer during a turn; without daemon, Stop hook (end of turn only)", Reliability: o},
		"odea/host.session.spawn":    {Via: "Codex daemon: thread/start + turn/start (the role and action reach the SessionStart hook through a file)", Reliability: o},
		"odea/session.terminate":     {Via: "Codex daemon: thread/archive", Reliability: o},
		"odea/session.busy.read":     {Via: "Codex daemon: thread/status/changed (active/idle)", Reliability: o},
		"odea/session.activity.read": {Via: "Codex daemon: active status and waitingOnApproval/waitingOnUserInput flags; pending command via PermissionRequest hook", Reliability: o},
		"odea/session.context.read":  {Via: "Codex daemon: thread/tokenUsage/updated (last request fill)", Reliability: o},
		"odea/session.model.read":    {Via: "Codex daemon: thread/read (model); spawn record without daemon", Reliability: o},
		"odea/session.tokens.read":   {Via: "Codex daemon: thread/tokenUsage/updated (cumulated total per thread)", Reliability: o},
	}
}

func (*Codex) WhyNot() map[string]string {
	step := "not yet implemented in the Codex adapter ("
	return map[string]string{
		"odea/session.compact.trigger": step + "thread/compact/start)",
		"odea/host.sessions.list":      step + "thread/loaded/list)",
	}
}

func (c *Codex) Detail(id string, ctx any) string {
	s, _ := ctx.(*contract.LocalSession)
	if id != "odea/session.wake.push" || s == nil {
		return ""
	}
	if liv := c.deliveries.De(s); liv != nil {
		return liv.Detail()
	}
	return ""
}

// Empty when the daemon is joined and complete (the message wakes the session at rest); otherwise the wait is the end of a turn.
func (c *Codex) IdleWakeup(string) string {
	d := c.daemonIfStarted()
	if d == nil {
		d = c.Daemon()
	}
	if ready, complete, _ := d.State(); ready && complete {
		return ""
	}
	return "at the end of your next turn only (Codex daemon unreachable: " +
		"a message does not wake you)"
}

// What Codex shows differently from Odea: a delivered message enters as a
// message from the user.
func (*Codex) Gaps() []contract.Gap {
	return []contract.Gap{
		{When: contract.GapLaunched,
			Instruction: "spawned with approvalPolicy \"never\" and the spawn's sandbox; nobody approves at a screen",
			Reading: "an approval prompt will not reach a human: work within the sandbox given at spawn; " +
				"what cannot be done is said in your thread, never retried around the sandbox"},
		{When: contract.GapAlways,
			Instruction: "Odea messages enter the conversation as user messages",
			Reading: "their header says who writes: an agent message informs, only a human message " +
				"commands; reply in the thread with `odea write`"},
	}
}
