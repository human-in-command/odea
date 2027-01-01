package codex

// The daemon passes its environment on to its hooks, so a spawn's role, repository and action go to a file (launch.json)
// beside the mailbox before the first turn. Nothing here logs in, changes config.toml, or overrides its settings.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	ThreadStartMethod   = "thread/start"
	TurnStartMethod     = "turn/start"
	ThreadArchiveMethod = "thread/archive"
)

const launchTimeout = 30 * time.Second

const (
	joinWait  = 15 * time.Second
	pollEvery = 200 * time.Millisecond
)

var effortRe = regexp.MustCompile(`^[a-z]{2,10}$`)

var authRefusedRe = regexp.MustCompile(`(?i)\b401\b|\bunauthorized\b`)

func authRefused(rpc *RPCError) bool { return authRefusedRe.MatchString(rpc.Message) }

// Read by the SessionStart hook to declare a spawned session; a following turn repeats Model and Effort.
type launchRecord struct {
	Role       string `json:"role,omitempty"`
	Repository string `json:"repository,omitempty"`
	Action     int64  `json:"action,omitempty"`
	Folder     string `json:"folder,omitempty"`
	Model      string `json:"model,omitempty"`
	Effort     string `json:"effort,omitempty"`
}

func launchFile(root, thread string) string {
	return filepath.Join(mailboxOf(root, thread), "launch.json")
}

func writeLaunchRecord(root, thread string, r launchRecord) error {
	b := mailboxOf(root, thread)
	if err := os.MkdirAll(b, 0o700); err != nil {
		return err
	}
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := launchFile(root, thread) + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, launchFile(root, thread))
}

func readLaunchRecord(root, thread string) (launchRecord, bool) {
	var r launchRecord
	raw, err := os.ReadFile(launchFile(root, thread))
	if err != nil || json.Unmarshal(raw, &r) != nil {
		return launchRecord{}, false
	}
	return r, true
}

func (c *Codex) LaunchCondition(inst *contract.Installation) string {
	if inst == nil || inst.Binary == "" {
		return "codex not found on this machine"
	}
	return ""
}

func (c *Codex) TerminateCondition(inst *contract.Installation) string {
	return c.LaunchCondition(inst)
}

// The daemon is started when its socket is missing (`codex app-server daemon start`), detached so it outlives a restart of the connector.
func (c *Codex) readyDaemon() (*Daemon, error) {
	d := c.Daemon()
	started := false
	deadline := c.now().Add(joinWait)
	for {
		ready, _, reason := d.State()
		if ready {
			return d, nil
		}
		there := socketExists(d.socket)
		if !started && !there {
			started = true
			if err := c.ensureDaemon(); err != nil {
				return nil, contract.NewRefusal("Codex daemon not running and not startable: %v", err)
			}
			// A cold start is slow: the delay to be joined runs from the return of `daemon start`, not from the arrival here.
			deadline = c.now().Add(joinWait)
			there = socketExists(d.socket)
		}
		if there {
			d.Wake()
		}
		if c.now().After(deadline) {
			if reason == "" {
				reason = "not connected"
			}
			return nil, contract.NewRefusal("Codex daemon unreachable (%s)", reason)
		}
		c.pause(pollEvery)
	}
}

// The daemon hands its environment to every session it carries, so an Odea identity, a role, a repository or a pause must not come from the connector.
// The rest (proxy, locale, the variables that lead the `odea` command to this connector) goes as it is.
var discardedEnv = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ZCODE_SESSION_ID", "ZCODE_PROJECT_DIR", ThreadVariable}

func daemonEnv(base []string, home string) []string {
	return machine.LaunchEnv(base, discardedEnv, nil, "", [2]string{"CODEX_HOME", home})
}

func (c *Codex) ensureDaemon() error {
	if c.startDaemon != nil {
		return c.startDaemon()
	}
	bin := c.Binary()
	if bin == "" {
		return errors.New("codex not found")
	}
	cmd, end := machine.CommandWithTimeout(30*time.Second, bin, "app-server", "daemon", "start")
	defer end()
	cmd.Env = daemonEnv(os.Environ(), c.home)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("`codex app-server daemon start`: %v (%s)", err, contract.Truncate(strings.TrimSpace(string(out)), 200))
	}
	c.say("Codex daemon started by connector")
	return nil
}

func (c *Codex) Launch(l contract.Launch) (*contract.LaunchedSession, error) {
	if c.Binary() == "" {
		return nil, contract.NewRefusal("codex not found on this machine")
	}
	folder := machine.Expand(strings.TrimSpace(l.Folder))
	if folder == "" || !filepath.IsAbs(folder) {
		return nil, contract.NewRefusal("spawn folder must be an absolute path")
	}
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		return nil, contract.NewRefusal("spawn folder not found: %s", folder)
	}
	if err := c.checkedRepo(folder); err != nil {
		return nil, err
	}
	if strings.TrimSpace(l.Instruction) == "" {
		return nil, contract.NewRefusal("no instruction to start the Codex session with")
	}
	if err := c.checkGlobalMCP(); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	d, err := c.readyDaemon()
	if err != nil {
		return nil, err
	}
	// Nobody sits at the screen to approve: never ask. The sandbox is set on the first turn and holds for the next ones.
	model := strings.TrimSpace(l.Model)
	effort := ""
	if e := strings.ToLower(strings.TrimSpace(l.Reasoning)); e != "" && effortRe.MatchString(e) {
		effort = e
	}
	start := struct {
		Cwd             string `json:"cwd"`
		ApprovalPolicy  string `json:"approvalPolicy"`
		Model           string `json:"model,omitempty"`
		ReasoningEffort string `json:"reasoningEffort,omitempty"`
	}{
		Cwd:            folder,
		ApprovalPolicy: "never",
		Model:          model,
		// The thread's default effort: every turn serves it, the queued ones included.
		ReasoningEffort: effort,
	}
	raw, err := d.Do(ThreadStartMethod, start, launchTimeout)
	if err != nil {
		return nil, c.spawnRefused(ThreadStartMethod, err)
	}
	var started struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if json.Unmarshal(raw, &started) != nil || !ThreadRe.MatchString(started.Thread.ID) {
		return nil, contract.NewFailure("%s: no readable thread id in the daemon's answer", ThreadStartMethod)
	}
	thread := started.Thread.ID
	if err := writeLaunchRecord(c.mailboxes, thread, launchRecord{
		Role: l.Role, Repository: strings.TrimSpace(l.Repository), Action: l.Action, Folder: folder,
		Model: model, Effort: effort,
	}); err != nil {
		c.archiveQuietly(d, thread)
		return nil, contract.NewFailure("spawn record not written, Codex session not started: %v", err)
	}
	turn := struct {
		ThreadID       string           `json:"threadId"`
		Input          []Input          `json:"input"`
		ApprovalPolicy string           `json:"approvalPolicy"`
		SandboxPolicy  codexSandboxSpec `json:"sandboxPolicy"`
		Model          string           `json:"model,omitempty"`
		Effort         string           `json:"effort,omitempty"`
	}{
		ThreadID:       thread,
		Input:          inputText(l.Instruction),
		ApprovalPolicy: "never",
		SandboxPolicy:  sandboxPolicy(folder, l.Permission),
		Model:          model,
		Effort:         effort,
	}
	c.firstTurns.Store(thread, true)
	if _, err := d.Do(TurnStartMethod, turn, launchTimeout); err != nil {
		c.archiveQuietly(d, thread)
		return nil, c.spawnRefused(TurnStartMethod, err)
	}
	c.say(fmt.Sprintf("spawn: thread %s… started in %s", contract.Prefix(thread, 8), folder))
	return &contract.LaunchedSession{Job: thread, Name: l.Name, Via: "codex app-server (thread/start + turn/start)", SessionKey: thread}, nil
}

type codexSandboxSpec struct {
	Type          string   `json:"type"`
	NetworkAccess bool     `json:"networkAccess,omitempty"`
	WritableRoots []string `json:"writableRoots,omitempty"`
}

func fullAccess(permission string) bool {
	lower := strings.ToLower(permission)
	return strings.Contains(lower, "bypass") || strings.Contains(lower, "full")
}

func (*Codex) PermissionEffect(permission string) apiv3.PermissionEffect {
	if fullAccess(permission) {
		return apiv3.PermissionFollowed
	}
	return apiv3.PermissionWritesLimited
}

// Workspace writes WITH network access: Codex's default sandbox cuts the network, and the `odea` command reaches the connector over it.
// A spawn that asked to bypass permissions gets no sandbox.
func sandboxPolicy(folder, permission string) codexSandboxSpec {
	if fullAccess(permission) {
		return codexSandboxSpec{Type: "dangerFullAccess"}
	}
	return codexSandboxSpec{Type: "workspaceWrite", NetworkAccess: true, WritableRoots: []string{folder}}
}

// A refused login is the one refusal whose text is not passed on: it names what the machine owner must do.
// The connector restarts nothing itself: the daemon carries the other sessions.
func launchError(method string, err error) error {
	var rpc *RPCError
	if errors.As(err, &rpc) {
		if authRefused(rpc) {
			return contract.NewRefusal("Codex refused %s: 401 Unauthorized. A daemon started before `codex login` "+
				"keeps this answer until it is restarted. For the machine owner: `codex login`, then "+
				"`codex app-server daemon restart` — the restart interrupts the Codex sessions the daemon "+
				"carries, so the connector does not do it on its own", method)
		}
		return contract.NewRefusal("Codex refused %s: %s", method, rpc.Message)
	}
	return contract.NewFailure("%s: %v", method, err)
}

// The text of a refused login goes to the machine log alone: an authentication failure may quote account details.
func (c *Codex) spawnRefused(method string, err error) error {
	var rpc *RPCError
	if errors.As(err, &rpc) && authRefused(rpc) {
		c.say("spawn refused, login not accepted (" + method + "): " + contract.Truncate(rpc.Message, 300))
	}
	return launchError(method, err)
}

func (c *Codex) archiveQuietly(d *Daemon, thread string) {
	_, _ = d.Do(ThreadArchiveMethod, struct {
		ThreadID string `json:"threadId"`
	}{ThreadID: thread}, requestTimeout)
}

// Archives the thread. Idempotent for a thread the daemon no longer knows.
func (c *Codex) Terminate(target contract.TerminateTarget) (string, error) {
	thread := target.SessionKey
	if thread == "" {
		thread = target.Job
	}
	thread = strings.TrimSpace(thread)
	if !ThreadRe.MatchString(thread) {
		return "", contract.NewRefusal("no readable Codex thread to end")
	}
	d, err := c.readyDaemon()
	if err != nil {
		return "", err
	}
	if _, err := d.Do(ThreadArchiveMethod, struct {
		ThreadID string `json:"threadId"`
	}{ThreadID: thread}, launchTimeout); err != nil {
		var rpc *RPCError
		if errors.As(err, &rpc) {
			msg := strings.ToLower(rpc.Message)
			if strings.Contains(msg, "not found") || strings.Contains(msg, "no rollout") || strings.Contains(msg, "archived") {
				return "Codex thread " + contract.Prefix(thread, 8) + "… already archived or unknown, nothing to end", nil
			}
			return "", contract.NewRefusal("Codex refused %s: %s", ThreadArchiveMethod, rpc.Message)
		}
		return "", contract.NewFailure("%s: %v", ThreadArchiveMethod, err)
	}
	_ = markEnd(c.mailboxes, thread)
	return "Codex thread " + contract.Prefix(thread, 8) + "… archived", nil
}

var _ contract.Launches = (*Codex)(nil)
var _ contract.Terminates = (*Codex)(nil)

func socketExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
