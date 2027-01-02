// Package zcode is the ZCode (GLM) adapter.
// ZCode cannot announce a compaction, compact, or list its live sessions.
package zcode

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/deliveries"
	"odea/connector/internal/loginpilot"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/shared/toolcompat"
)

const (
	Tool      = "zcode"
	Base      = "~/.zcode/cli/db/db.sqlite"
	Mailboxes = "~/.zcode/mailbox"
	DeadS     = 3600.0
	metricS   = 2 * time.Second

	Credentials = "~/.zcode/v2/credentials.json"
)

var (
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	ReSession = regexp.MustCompile(`^sess_[A-Za-z0-9._-]+$`)
)

type Metric struct {
	Model          string
	Context        int64
	WithContext    bool
	InTurn, WithTr bool
	At             string
	Reasoning      string
	Activity       contract.Activity
	WithActivity   bool
	Tokens         *contract.Tokens
}

type datedMetric struct {
	when    time.Time
	m       *Metric
	failure string
}

type ZCode struct {
	contract.TurnReporter

	// Their monitors write state until their last line; tests wait for them.
	followedSet sync.WaitGroup

	machine   contract.Machine
	conf      *config.ToolConfig
	base      string
	mailboxes string
	stateDir  string
	home      string

	mu             sync.Mutex
	metrics        map[string]datedMetric
	allowedGlobals []string
	checked        func(repo string) bool
	deliveries     deliveries.Deliveries

	lmu          sync.Mutex
	launchedList map[string]*launchedConversation

	Journal func(string)

	gitRoot func(string) string

	holding holding

	// Exhausted GLM plan: wake-ups are suspended until then, for the whole account.
	planUntil time.Time
	onPlan    func(provider, window string, resumed time.Time, detail string)

	location func() *time.Location

	// One login at a time.
	vault string
	guard loginpilot.Guard

	vmu            sync.Mutex
	version        machine.VersionCache
	readVersionCLI func(binary string) string
}

func (z *ZCode) WireTimeZone(loc func() *time.Location) {
	z.lmu.Lock()
	z.location = loc
	z.lmu.Unlock()
}

func (z *ZCode) tzLocation() *time.Location {
	z.lmu.Lock()
	fn := z.location
	z.lmu.Unlock()
	if fn != nil {
		if loc := fn(); loc != nil {
			return loc
		}
	}
	return parisZone
}

func New(m contract.Machine, conf *config.ToolConfig, journal func(string)) *ZCode {
	if conf == nil {
		conf = &config.ToolConfig{}
	}
	base := Base
	if conf.Base != "" {
		base = conf.Base
	} else if v := os.Getenv("ODEA_ZCODE_DB"); v != "" {
		base = v
	}
	stateDir := state.StateDir()
	z := &ZCode{machine: m, conf: conf, base: machine.Expand(base), mailboxes: ZCodeMailboxes(),
		stateDir: stateDir, home: machine.PersonalFolder(), metrics: map[string]datedMetric{},
		Journal: journal, holding: holding{byFolder: map[string]*heldEngine{},
			offService: machine.OutsideService,
			scopes:     machine.SystemScopes()}}
	z.loadLaunched()
	z.loadPlan()
	return z
}

func (*ZCode) Name() string        { return Tool }
func (*ZCode) ShortName() string   { return "zcode" }
func (*ZCode) Label() string       { return "ZCode" }
func (*ZCode) Providers() []string { return []string{"zai"} }

func (*ZCode) TestedRange() toolcompat.VersionRange {
	return toolcompat.Tested(Tool)
}

// Default user roots of ZCode ("user" scope); project-level skill dirs are not searched.
func (*ZCode) SkillDirs() []string {
	h := machine.PersonalFolder()
	return []string{filepath.Join(h, ".zcode", "skills"), filepath.Join(h, ".agents", "skills")}
}

// ZCode cuts a hook output beyond this and its JSON.parse fails silently, so this value
// must hold the whole output.
const MaxHookOutput = 32768

// ZCode cuts an additionalContext beyond 24,000 characters, followed by "...".
func (*ZCode) WelcomeCap() (int, int) { return 24000, MaxHookOutput }

// Read by the Z.ai provider without importing this adapter.
func (*ZCode) CredentialsPath() string { return Credentials }

const (
	Listening   = false
	AckOnInput  = true
	ReplyFooter = true
)

func (*ZCode) WhyNot() map[string]string {
	return map[string]string{
		"odea/session.compact.trigger": "session/compact only exists in app-server, for sessions of its " +
			"own process",
		"odea/host.sessions.list": "ZCode has no registry of live sessions",
	}
}

func (*ZCode) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/session.wake.push":    {Via: "ZCode mailbox (~/.zcode/mailbox/<session>/unread)", Reliability: contract.Observed},
		"odea/session.context.read": {Via: "local ZCode database: input_tokens of the last main_turn request", Reliability: contract.Observed},
		"odea/session.model.read":   {Via: "local ZCode database: model_id of the last main_turn request", Reliability: contract.Observed},
		"odea/session.busy.read": {Via: "local ZCode database: last message of the session (user, or unfinished " +
			"assistant or tool call), closed by turn_usage", Reliability: contract.Observed},
		"odea/session.activity.read": {Via: "local ZCode database: same as turn state (working or idle); permission " +
			"waits are not visible there", Reliability: contract.Observed},
		"odea/session.tokens.read": {Via: "local ZCode database: sum of session model_usage (uncached input), " +
			"excluding subagents", Reliability: contract.Observed},
		"odea/host.session.spawn": {Via: "held zcode app-server engine session, wake-up via session/send",
			Reliability: contract.Observed},
		"odea/session.terminate": {Via: "session closed in the engine, conversation removed from restarts",
			Reliability: contract.Observed},
		"odea/session.effort.set": {Via: "session/setThoughtLevel on the held zcode app-server engine", Reliability: contract.Observed},
	}
}

func (z *ZCode) Detail(id string, ctx any) string {
	s, _ := ctx.(*contract.LocalSession)
	if id != "odea/session.wake.push" || s == nil {
		return ""
	}
	if liv := z.deliveries.De(s); liv != nil {
		return liv.Detail()
	}
	return ""
}

// Order: the configuration, then zcode in the PATH, then known locations. On Windows the
// desktop app puts no CLI on the PATH: the CLI lives in the app, started directly.
func (z *ZCode) Binary() string {
	if z.conf.OrEmpty().Binary != "" {
		p := machine.Expand(z.conf.OrEmpty().Binary)
		if executable(p, z.machine.Name()) {
			return p
		}
		return ""
	}
	if p := machine.FindExecutable("zcode"); p != "" {
		return p
	}
	return firstPresent(appCandidates(z.machine.Name(), os.Getenv("LOCALAPPDATA")))
}

// On Windows os.Stat never sets the x bit: the extension decides.
func executable(p, goos string) bool {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	if goos == "windows" {
		return windowsExecutable(p)
	}
	return st.Mode()&0o111 != 0
}

func windowsExecutable(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".exe", ".cmd", ".bat", ".com":
		return true
	}
	return false
}

func appCandidates(goos, localAppData string) []string {
	switch goos {
	case "windows":
		if localAppData == "" {
			return nil
		}
		return []string{filepath.Join(localAppData, "Programs", "ZCode", "ZCode.exe")}
	case "linux":
		return []string{"/opt/ZCode/zcode"}
	}
	return nil
}

func firstPresent(paths []string) string {
	for _, p := range paths {
		if machine.IsRegularFile(p) {
			return p
		}
	}
	return ""
}

func (z *ZCode) read(query string, args ...any) []any {
	if !machine.IsRegularFile(z.base) {
		return nil
	}
	return line(z.base, 3, 200*time.Millisecond, time.Second, query, args...)
}

// The version is that of the CLI that wrote the last session: the database is empty before
// the first session, and the embedded app takes seconds to answer --version.
func (z *ZCode) DetectInstallation() (*contract.Installation, error) {
	b := z.Binary()
	if b == "" {
		z.vmu.Lock()
		z.version.Reset()
		z.vmu.Unlock()
		return nil, nil
	}
	r := z.read("SELECT version FROM session WHERE version IS NOT NULL ORDER BY time_updated DESC LIMIT 1")
	if r != nil {
		if v, ok := text(r[0]); ok && VersionRe.MatchString(v) {
			return &contract.Installation{Tool: Tool, Binary: b, Version: v,
				SourceVersion: "local ZCode database (last session)"}, nil
		}
	}
	read := z.readVersionCLI
	if read == nil {
		read = z.versionCLI
	}
	z.vmu.Lock()
	v := z.version.Read(b, func() string { return read(b) })
	z.vmu.Unlock()
	if v != "" {
		return &contract.Installation{Tool: Tool, Binary: b, Version: v, SourceVersion: "zcode --version"}, nil
	}
	return &contract.Installation{Tool: Tool, Binary: b}, nil
}

// At least one dot is required: the embedded app's output mixes start-up timings (46ms)
// that a bare numeric field would catch.
var ReVersionCLI = regexp.MustCompile(`^[0-9]+(\.[0-9A-Za-z+~-]+)+$`)

// Bounded to 20 s: the Electron app in Node mode takes seconds to start.
func (z *ZCode) versionCLI(b string) string {
	argv := append(cliLine(b, scriptCLI(b), z.machine.Name()), "--version")
	cmd, end := machine.CommandWithTimeout(20*time.Second, argv[0], argv[1:]...)
	defer end()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, f := range strings.Fields(string(out)) {
		if ReVersionCLI.MatchString(f) {
			return f
		}
	}
	return ""
}

func (z *ZCode) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	key := ""
	if v := ref.SessionKey; v != "" {
		key = v
	}
	if !ReSession.MatchString(key) {
		return nil, &contract.No{Reason: "ZCode session without sess_… ID"}
	}
	if !machine.IsRegularFile(z.base) {
		return nil, &contract.No{Reason: "local ZCode database not found on this machine"}
	}
	r := z.read("SELECT directory, time_archived, version FROM session WHERE id = ?", key)
	if r == nil {
		// A held conversation declares itself at its first send, before ZCode writes its row.
		if d := z.nascentHold(key); d != "" {
			s := &contract.LocalSession{Tool: Tool, Key: key, Folder: d}
			if ref.SessionID != nil {
				s.SessionID, s.WithSessionID = *ref.SessionID, true
			}
			return s, nil
		}
		return nil, &contract.No{Reason: "session not found in local ZCode database (or database unreadable)"}
	}
	if r[1] != nil {
		return nil, &contract.No{Reason: "session archived in ZCode"}
	}
	s := &contract.LocalSession{Tool: Tool, Key: key}
	s.Folder, _ = text(r[0])
	if v, ok := text(r[2]); ok && VersionRe.MatchString(v) {
		s.Version = v
	}
	if ref.SessionID != nil {
		s.SessionID, s.WithSessionID = *ref.SessionID, true
	}
	return s, nil
}

func (z *ZCode) Version(s *contract.LocalSession) string {
	if s != nil && s.Version != "" {
		return s.Version
	}
	i, _ := z.DetectInstallation()
	if i == nil {
		return ""
	}
	return i.Version
}

func (z *ZCode) DeadAfterS() float64 {
	raw := ""
	if v := z.conf.OrEmpty().DeadAfterMin; v != nil && *v != 0 {
		raw = strconv.FormatFloat(*v, 'g', -1, 64)
	} else {
		raw = os.Getenv("ODEA_ZCODE_DEAD_AFTER_MIN")
	}
	if raw == "" {
		return DeadS
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return DeadS
	}
	return f * 60
}

func (z *ZCode) DeliverCondition(s *contract.LocalSession) string {
	if liv, ok := z.deliveries.De(s).(*zcodeDelivery); ok && liv != nil {
		if b := liv.activeMailbox(); b != nil && !*b {
			return "ZCODE_MESSAGE_ENABLED missing: ZCode mailbox is disabled"
		}
		return ""
	}
	return "no deliverer: the machine connector does not deliver to this session (it " +
		"will be handed over on its next prompt)"
}

func (z *ZCode) metric(s *contract.LocalSession) (*Metric, string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	md, ok := z.metrics[s.Key]
	if !ok || md.m == nil || time.Since(md.when) > metricS {
		m, failure := ReadMetric(z.base, s.Key)
		if m == nil {
			m = &Metric{}
		}
		md = datedMetric{time.Now(), m, failure}
		z.metrics[s.Key] = md
	}
	return md.m, md.failure
}

func (z *ZCode) Forget(keptList map[string]bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	for k := range z.metrics {
		if !keptList[k] {
			delete(z.metrics, k)
		}
	}
}

func (z *ZCode) baseCondition() string {
	if !machine.IsRegularFile(z.base) {
		return "local ZCode database not found on this machine"
	}
	return ""
}

func (z *ZCode) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	m, failure := z.metric(s)
	if m.WithContext {
		return &contract.Context{Used: m.Context, At: m.At,
			Nature: contract.NatureFill}, nil
	}
	// A database that cannot be read is said: the reason goes up to Odea, not a silent absence.
	if failure != "" {
		return &contract.Context{Nature: contract.NatureFill,
			State: contract.FailureState, Reason: failure}, nil
	}
	return nil, nil
}
func (z *ZCode) ReadContextCondition(*contract.LocalSession) string { return z.baseCondition() }

func (z *ZCode) ReadModel(s *contract.LocalSession) (string, error) {
	m, _ := z.metric(s)
	return m.Model, nil
}
func (z *ZCode) ReadModelCondition(*contract.LocalSession) string { return z.baseCondition() }

func (z *ZCode) ReadReasoning(s *contract.LocalSession) string {
	m, _ := z.metric(s)
	return m.Reasoning
}

func (z *ZCode) ReadTurnState(s *contract.LocalSession) (bool, bool, error) {
	m, _ := z.metric(s)
	return m.InTurn, m.WithTr, nil
}
func (z *ZCode) ReadTurnStateCondition(*contract.LocalSession) string { return z.baseCondition() }

func (z *ZCode) ExecutableName() string { return "zcode" }
