package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

func (*Claude) LaunchModeFor(permission string) string {
	for _, p := range Permissions {
		if p == permission {
			return p
		}
	}
	return ""
}

func (*Claude) PermissionEffect(permission string) apiv3.PermissionEffect {
	if slices.Contains(Permissions, permission) {
		return apiv3.PermissionFollowed
	}
	return apiv3.PermissionRefused
}

func LaunchCommand(binary string, d contract.Launch) ([]string, error) {
	known := false
	for _, p := range Permissions {
		if p == d.Permission {
			known = true
		}
	}
	if !known {
		return nil, contract.NewRefusal("unknown permission mode: %s", d.Permission)
	}
	if d.Name == "" {
		return nil, contract.NewRefusal("empty session name")
	}
	cmd := []string{binary, "--bg", "--permission-mode", d.Permission, "-n", d.Name}
	if d.RemoteControl {
		cmd = append(cmd, "--remote-control", d.Name)
	}
	// Alias or full identifier, both accepted by `claude --model`; the catalog only returns full identifiers.
	if d.Model != "" {
		cmd = append(cmd, "--model", d.Model)
	}
	if d.Reasoning != "" {
		cmd = append(cmd, "--effort", d.Reasoning)
	}
	iso := d.Isolation
	if iso != "worktree" {
		iso = "aucune"
	}
	cmd = append(cmd, LaunchSettings(iso, d.PromptCacheTTL)...)
	cmd = append(cmd, d.Args...)
	if d.Instruction == "" || strings.HasPrefix(d.Instruction, "-") {
		return nil, contract.NewRefusal("instruction empty or starts with a hyphen")
	}
	return cmd, nil
}

// Without `worktree.bgIsolation: none` a background session cannot write into the main tree
// ("Error writing file"). Measured on CLI 2.1.319: as `--settings` of `claude --bg`, it applies to the served session.
const settingsWithoutIsolation = `{"worktree":{"bgIsolation":"none"}}`

func normalizePromptCacheTTL(ttl string) string {
	switch strings.ToLower(strings.TrimSpace(ttl)) {
	case "5m":
		return "5m"
	case "1h":
		return "1h"
	default:
		return ""
	}
}

// Empty promptCacheTTL keeps the exact former isolation output.
func LaunchSettings(isolation, promptCacheTTL string) []string {
	noIso := isolation == "aucune"
	ttl := normalizePromptCacheTTL(promptCacheTTL)
	if !noIso && ttl == "" {
		return nil
	}
	if noIso && ttl == "" {
		return []string{"--settings", settingsWithoutIsolation}
	}
	var buf strings.Builder
	buf.WriteByte('{')
	buf.WriteString(`"promptCacheTtl":"`)
	buf.WriteString(ttl)
	buf.WriteByte('"')
	if noIso {
		buf.WriteString(`,"worktree":{"bgIsolation":"none"}`)
	}
	buf.WriteByte('}')
	return []string{"--settings", buf.String()}
}

func LaunchEnv(base []string, extra map[string]string, role string) []string {
	return machine.LaunchEnv(base, discardedEnv, extra, role)
}

func ReadBgJob(output string) string {
	if m := bgJobRe.FindStringSubmatch(output); m != nil {
		return m[1]
	}
	return ""
}

func binaryCondition(i *contract.Installation) string {
	if i == nil || i.Binary == "" {
		return "claude binary not found (connector PATH, or \"binary\" in its configuration)"
	}
	return ""
}

func ErrorName(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "TimeoutExpired"
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return "FileNotFoundError"
	case errors.Is(err, fs.ErrPermission):
		return "PermissionError"
	case isArgListTooLong(err):
		return "ArgumentListTooLong"
	}
	return "OSError"
}

func execute(cmd []string, folder string, env []string, input string, timeout time.Duration) (int, string, string, error) {
	ctx, end := context.WithTimeout(context.Background(), timeout)
	defer end()
	var out, errb bytes.Buffer
	prepare := func(outsideJob bool) *exec.Cmd {
		c := exec.CommandContext(ctx, cmd[0], cmd[1:]...)
		c.Dir = folder
		c.Env = env
		out.Reset()
		errb.Reset()
		c.Stdout, c.Stderr = &out, &errb
		exitJob(c, outsideJob)
		return c
	}
	// On Windows, outside the scheduled task's job when it allows it
	// (process_windows.go); elsewhere, no effect.
	c := prepare(true)
	err := startOn(c, input)
	if err != nil && jobExitRefused(err) {
		c = prepare(false)
		err = startOn(c, input)
	}
	if err == nil {
		err = c.Wait()
	}
	if ctx.Err() != nil {
		return 0, "", "", context.DeadlineExceeded
	}
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return 0, "", "", err
		}
		code = ee.ExitCode()
	}
	return code, out.String(), errb.String(), nil
}

func startOn(command *exec.Cmd, input string) error {
	if input != "" {
		file, err := os.Open(input)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		command.Stdin = file
	}
	return command.Start()
}

func (c *Claude) runCLI(cmd []string, folder string, env []string, timeout time.Duration) (int, string, string, error) {
	return c.runOn(cmd, folder, env, "", timeout)
}

func (c *Claude) runOn(cmd []string, folder string, env []string, input string, timeout time.Duration) (int, string, string, error) {
	if c.runCmd != nil {
		return c.runCmd(cmd, folder, env, input, timeout)
	}
	return execute(cmd, folder, env, input, timeout)
}

func (c *Claude) writeText(text string) (turnspine.PromptFile, error) {
	return turnspine.PipePrompt(filepath.Join(c.stateDir, outputsFolder), "text", text)
}

func (c *Claude) outsideService(cmd []string, unit string) []string {
	if c.offService == nil {
		return cmd
	}
	return c.offService(cmd, unit)
}

func (c *Claude) Launch(d contract.Launch) (*contract.LaunchedSession, error) {
	binary := d.Binary
	if binary == "" {
		binary = c.Binary()
	}
	if binary == "" {
		binary = "claude"
	}
	if !filepath.IsAbs(d.Folder) || !machine.IsDir(d.Folder) {
		return nil, contract.NewRefusal("folder not found on this machine: %s", d.Folder)
	}
	// Only in a repository ticked in Odea — before any command, and before writing
	// the trust into Claude Code's file.
	if err := c.checkedRepo(d.Folder); err != nil {
		return nil, err
	}
	cmd, err := LaunchCommand(binary, d)
	if err != nil {
		return nil, err
	}
	// No role in the environment — the session is born from the daemon, which does
	// not pass it on; it comes from the table (FixSignal).
	env := BgLaunchEnv(os.Environ(), d.Env)
	if err := c.checkGlobalMCP(env); err != nil {
		return nil, contract.NewRefusal("%v", err)
	}
	approval, err := c.approveForLaunch(d.Folder, env)
	if err != nil {
		return nil, err
	}
	// Outside the connector's group — the `claude daemon run` daemon that this first
	// `--bg` creates, and the sessions it hosts, then survive its restart.
	unit := fmt.Sprintf("odea-claude-lancement-%d-%d", time.Now().UnixMilli(), resumeNumber.Add(1))
	text, err := c.writeText(d.Instruction)
	if err != nil {
		return nil, contract.NewRefusal("claude not started: %v", err)
	}
	defer text.Remove()
	started := time.Now()
	code, out, errs, err := c.runOn(c.outsideService(cmd, unit), d.Folder, env, text.Path, 90*time.Second)
	if err != nil {
		if name := ErrorName(err); name != "OSError" {
			return nil, contract.NewFailure("launch: %s", name)
		}
		// A bare OSError says nothing: keep the cause.
		return nil, contract.NewFailure("launch: OSError (%s)", contract.Prefix(err.Error(), 200))
	}
	output := out + errs
	job := ReadBgJob(output)
	if code != 0 || job == "" {
		return nil, contract.NewFailure("claude --bg (code %d) : %s", code, contract.Prefix(strings.TrimSpace(output), 300))
	}
	var key, url string
	var pid int
	end := time.Now().Add(20 * time.Second)
	for time.Now().Before(end) && !(key != "" && pid != 0) {
		if rc, q, _, err := c.runCLI([]string{binary, "agents", "--json"}, "", nil, 15*time.Second); err == nil {
			_ = rc
			text := q
			if text == "" {
				text = "[]"
			}
			var entries []json.RawMessage
			if json.Unmarshal([]byte(text), &entries) == nil {
				for _, rawEntry := range entries {
					var o struct {
						ID        json.RawMessage `json:"id"`
						SessionID json.RawMessage `json:"sessionId"`
						PID       json.RawMessage `json:"pid"`
					}
					if !unmarshalObject(rawEntry, &o) {
						continue
					}
					if rawIsPresent(o.ID) && rawStr(o.ID) == job && rawTruthy(o.SessionID) {
						key = rawStr(o.SessionID)
						pid = 0
						if rawTruthy(o.PID) {
							pid, _ = rawInt(o.PID)
						}
					}
				}
			}
		}
		if !(key != "" && pid != 0) {
			time.Sleep(time.Second)
		}
	}
	if pid != 0 && d.RemoteControl {
		end = time.Now().Add(20 * time.Second)
		for time.Now().Before(end) {
			if b, err := os.ReadFile(filepath.Join(c.root, "sessions", strconv.Itoa(pid)+".json")); err == nil {
				var e RegistryEntry
				if unmarshalObject(b, &e) && rawTruthy(e.BridgeSessionID) {
					url = "https://claude.ai/code/" + rawStr(e.BridgeSessionID)
					break
				}
			}
			time.Sleep(time.Second)
		}
	}
	via := "claude --bg"
	if d.RemoteControl {
		via += " --remote-control"
	}
	c.recordLaunched(job, key, d, binary)
	if key != "" {
		c.startFirstLoginWatch(key, job, started)
	}
	return &contract.LaunchedSession{Job: job, Name: d.Name, Via: via, SessionKey: key, PID: pid, URL: url, Approval: approval}, nil
}

func (c *Claude) LaunchCondition(i *contract.Installation) string { return binaryCondition(i) }

// `WithoutSession` (a spawn that never declared itself, found by its action) trusts only the connector's spawn
// table: refused before any command unless the job is known and not already stopped.
func (c *Claude) Terminate(target contract.TerminateTarget) (string, error) {
	job := target.Job
	if !jobRe.MatchString(job) {
		return "", contract.NewRefusal("missing job ID: session not spawned via --bg?")
	}
	if target.WithoutSession {
		if err := c.stoppableLaunched(job); err != nil {
			return "", err
		}
	}
	binary := target.Binary
	if binary == "" {
		binary = c.Binary()
	}
	if binary == "" {
		binary = "claude"
	}
	sessionKey := target.SessionKey
	// The end is decided BEFORE `claude stop`: a wake-up that arrives during the stop must see it (observed: the
	// wake-up went on to `--bg --resume` 2 s after `claude rm`). A failed stop gives the conversation back to the wake-ups.
	cancel, fresh := c.markJobEnd(job)
	code, out, errs, err := c.runCLI([]string{binary, "stop", job}, "", nil, 60*time.Second)
	if err != nil {
		cancel()
		return "", contract.NewFailure("claude stop : %s", ErrorName(err))
	}
	if code != 0 {
		m := errs
		if m == "" {
			m = out
		}
		// The `--bg` job may no longer exist (daemon restarted): `claude stop` then fails, and the end succeeds if no live
		// process carries the conversation in the registry. A live process carrying it is a real failure: the end is requested again.
		if key := c.keyOf(sessionKey, job); key != "" && c.hasPrimitive() && !c.aliveInRegistry(key) {
			if fresh {
				c.terminateConversation(job)
			}
			return fmt.Sprintf("claude stop %s failed (%s): no live process holds "+
				"conversation %s…, removed from connector wake-ups",
				job, contract.Prefix(strings.TrimSpace(m), 200), contract.Prefix(key, 8)), nil
		}
		cancel()
		return "", contract.NewFailure("claude stop %s : %s", job, contract.Prefix(strings.TrimSpace(m), 300))
	}
	if fresh {
		c.terminateConversation(job)
	}
	return "claude stop " + job, nil
}

func (c *Claude) TerminateCondition(i *contract.Installation) string { return binaryCondition(i) }

func (c *Claude) keyOf(sessionKey, job string) string {
	if sessionKey != "" {
		return sessionKey
	}
	c.lmu.Lock()
	defer c.lmu.Unlock()
	if r := c.launchedList[job]; r != nil {
		return r.Key
	}
	return ""
}

func (c *Claude) ListSessions() ([]contract.LocalSession, error) {
	var out []contract.LocalSession
	for _, e := range c.Registry() {
		out = append(out, *c.session(e, contract.SessionRef{}))
	}
	return out, nil
}

func (c *Claude) ListSessionsCondition(*contract.Installation) string {
	if !c.hasPrimitive() {
		return "machine adapter " + c.machine.Name() + " cannot tell whether a process is alive"
	}
	if !machine.IsDir(filepath.Join(c.root, "sessions")) {
		return "sessions registry missing (~/.claude/sessions)"
	}
	return ""
}

func (c *Claude) WireApproval(checked func(repo string) bool) {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	c.checked = checked
}

// Refused unless the folder's project is ticked in Odea: the one rule of every tool.
func (c *Claude) checkedRepo(folder string) error {
	judge := c.ApprovalJudge()
	_, err := machine.CheckedProject(folder, machine.HostProjectRules(c.gitRoot, judge), judge)
	return err
}

// Discovery counts "to approve" from the tick box, not from Claude Code's trust file.
func (c *Claude) ApprovalJudge() func(string) bool {
	c.cmu.Lock()
	checked := c.checked
	c.cmu.Unlock()
	return func(repo string) bool { return checked != nil && checked(repo) }
}

// Only read for the initial state of the tick boxes at installation.
func (c *Claude) ClaudeTrust() func(string) bool {
	p := Projects(ConfigFile(os.Environ()))
	return func(path string) bool { return IsApproved(path, p) }
}
