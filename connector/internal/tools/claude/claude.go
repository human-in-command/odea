package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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

const (
	Tool     = "claude-code"
	Envelope = "cross-session-message"

	Credentials = "~/.claude/.credentials.json"
	ConfigJSON  = "~/.claude.json"
)

var (
	MessagingVersion = toolcompat.Since(Tool, toolcompat.FeatureMessaging)

	VersionRe     = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	bgJobRe       = regexp.MustCompile(`backgrounded\s*·\s*([0-9a-f]{6,16})`)
	jobRe         = regexp.MustCompile(`^[0-9a-f]{6,16}$`)
	endTranscript = []int64{256 * 1024, 2 * 1024 * 1024}
	Permissions   = []string{"bypassPermissions", "acceptEdits", "default", "plan", "auto", "dontAsk"}
	discardedEnv  = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"}
)

type Claude struct {
	contract.TurnReporter
	mcpconf.GlobalAllowlist

	machine    contract.Machine
	updates    updater
	gitRoot    func(string) string
	cmu        sync.Mutex
	checked    func(repo string) bool
	conf       *config.ToolConfig
	managedDir string
	root       string
	stateDir   string

	mu         sync.Mutex
	readings   map[string]*reading
	deliveries deliveries.Deliveries

	lmu             sync.Mutex
	launchedList    map[string]*launchedConversation
	start           func(cmd []string, folder string, env []string, input, output, errs string) (int, error)
	emu             sync.Mutex
	entered         map[string][]string
	runCmd          func(cmd []string, folder string, env []string, input string, timeout time.Duration) (int, string, string, error)
	offService      func(cmd []string, unit string) []string
	decidedEnds     map[string]bool
	stopProc        func(pid int, start string) (machine.Shutdown, error)
	loginFailedAt   time.Time
	loggedOutSince  time.Time
	probedAt        time.Time
	authReadAt      time.Time
	authNotLoggedIn bool
	authExpiresAt   time.Time
	readAuth        func() (*authStatus, error)
	// immediately reports a 429 / exhausted plan to the server.
	onPlan func(provider, window string, resumed time.Time, detail string)

	mmu                     sync.Mutex
	modelsRead              []contract.CatalogModel
	modelsTriedAt           time.Time
	readAPIModels           func() ([]contract.CatalogModel, error)
	disableStoredLoginQuota bool
	catalog                 contract.CatalogReader

	rlmu         sync.Mutex
	rateLimits   []rateLimitSnapshot
	rateLimitsAt time.Time
	now          func() time.Time

	vmu     sync.Mutex
	version machine.VersionCache

	Journal func(string)

	watchMu   sync.Mutex
	watchStop chan struct{}
	watchWg   sync.WaitGroup
}

// The only resolution point of Claude Code's configuration directory.
func ConfigFolder(conf *config.ToolConfig) string {
	if conf != nil && conf.ClaudeDir != "" {
		return machine.Expand(conf.ClaudeDir)
	}
	if cd := os.Getenv("CLAUDE_CONFIG_DIR"); cd != "" {
		return machine.Expand(cd)
	}
	return machine.Expand("~/.claude")
}

func New(m contract.Machine, conf *config.ToolConfig, journal func(string)) *Claude {
	if conf == nil {
		conf = &config.ToolConfig{}
	}
	stateDir := state.StateDir()
	removeLaunchLeftovers(stateDir)
	c := &Claude{machine: m, conf: conf, root: ConfigFolder(conf),
		stateDir: stateDir, managedDir: managedSettingsDir(), updates: realUpdater(runtime.GOOS),
		readings: map[string]*reading{}, start: startDetached, offService: machine.OutsideService, Journal: journal}
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		return AnthropicModels(filepath.Join(c.root, ".credentials.json"))
	}
	c.loadLaunched()
	return c
}

func (c *Claude) journal(format string, a ...any) {
	if c.Journal != nil {
		c.Journal("claude : " + fmt.Sprintf(format, a...))
	}
}

func (c *Claude) SetStoredLoginQuota(enabled bool) {
	c.mmu.Lock()
	c.disableStoredLoginQuota = !enabled
	c.mmu.Unlock()
}

func (c *Claude) storedLoginQuotaDisabled() bool {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	return c.disableStoredLoginQuota
}

var _ contract.StoredLoginQuotaPolicy = (*Claude)(nil)
