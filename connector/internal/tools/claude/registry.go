// Detection of the installation and matching with a session of the registry
// `~/.claude/sessions/<pid>.json`.
package claude

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// RegistryEntry represents a session file in ~/.claude/sessions/<pid>.json.
type RegistryEntry struct {
	PID                 json.RawMessage `json:"pid"`
	SessionID           json.RawMessage `json:"sessionId"`
	ProcStart           json.RawMessage `json:"procStart"`
	ProcStartFt         flexString      `json:"procStartFt"`
	Cwd                 flexString      `json:"cwd"`
	Version             flexString      `json:"version"`
	MessagingSocketPath json.RawMessage `json:"messagingSocketPath"`
	Status              flexString      `json:"status"`
	WaitingFor          flexString      `json:"waitingFor"`
	StatusUpdatedAt     json.RawMessage `json:"statusUpdatedAt"`
	Entrypoint          flexString      `json:"entrypoint"`
	BridgeSessionID     json.RawMessage `json:"bridgeSessionId"`
}

// Binary: the configuration (`binaire`, executable), otherwise `claude` in the
// PATH or at the known locations.
func (c *Claude) Binary() string {
	if c.conf.OrEmpty().Binary != "" {
		p := machine.Expand(c.conf.OrEmpty().Binary)
		if executable(p, c.machine.Name()) {
			return p
		}
		return ""
	}
	return machine.FindExecutable("claude")
}

func executable(p, goos string) bool {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	if goos == "windows" { // no x bit: the extension decides
		return ExecutableWindows(p)
	}
	return st.Mode()&0o111 != 0
}

// ExecutableWindows: a name Windows executes (.exe, .cmd, .bat, .com).
func ExecutableWindows(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".exe", ".cmd", ".bat", ".com":
		return true
	}
	return false
}

// DetectInstallation: the binary, and its version (name of the link target,
// otherwise `claude --version`).
func (c *Claude) DetectInstallation() (*contract.Installation, error) {
	b := c.Binary()
	if b == "" {
		return nil, nil
	}
	name := machine.Base(machine.RealPath(b))
	if VersionRe.MatchString(name) {
		return &contract.Installation{Tool: Tool, Binary: b, Version: name, SourceVersion: "binary name"}, nil
	}
	cmd, end := machine.CommandWithTimeout(20*time.Second, b, "--version")
	defer end()
	out, err := cmd.Output()
	if err == nil {
		if v := strings.Fields(string(out)); len(v) > 0 && VersionRe.MatchString(v[0]) {
			return &contract.Installation{Tool: Tool, Binary: b, Version: v[0], SourceVersion: "claude --version"}, nil
		}
	}
	return &contract.Installation{Tool: Tool, Binary: b}, nil
}

// Registry: the registry entries whose process is alive (and is the same one:
// `procStart`). An unreadable entry is ignored.
func (c *Claude) Registry() []*RegistryEntry {
	files, _ := filepath.Glob(filepath.Join(escapedGlob(c.root, c.machine.Name()), "sessions", "*.json"))
	sort.Strings(files)
	var out []*RegistryEntry
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var e RegistryEntry
		if !unmarshalObject(b, &e) {
			continue
		}
		pid, ok := pidOf(e.PID)
		if !ok {
			continue
		}
		alive, err := c.machine.ProcessAlive(pid, RegistryStart(&e))
		if err == nil && alive {
			out = append(out, &e)
		}
	}
	return out
}

// RegistryStart: the process start time as Claude Code writes it in its
// registry: `procStart` (Linux: /proc/<pid>/stat, field 22), otherwise
// `procStartFt` (Windows: FILETIME of GetProcessTimes, in decimal; read in the
// 2.1.286 binary), the form of machine.ProcessStart on each system. "" if none.
func RegistryStart(e *RegistryEntry) string {
	if e == nil {
		return ""
	}
	if rawIsPresent(e.ProcStart) {
		return rawStr(e.ProcStart)
	}
	return string(e.ProcStartFt)
}

// pidOf: `int(pid)` as MachineLinux.processus_vivant accepts it.
func pidOf(raw json.RawMessage) (int, bool) {
	if !rawIsPresent(raw) {
		return 0, false
	}
	return rawInt(raw)
}

func escapedGlob(p, goos string) string {
	if goos == "windows" {
		return WindowsEscapedGlob(p)
	}
	r := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)
	return r.Replace(p)
}

// WindowsEscapedGlob: on Windows, `\` is the separator and escapes nothing in
// filepath.Match: special characters become classes.
func WindowsEscapedGlob(p string) string {
	return strings.NewReplacer(`*`, `[*]`, `?`, `[?]`, `[`, `[[]`).Replace(p)
}

func (c *Claude) session(e *RegistryEntry, ref contract.SessionRef) *contract.LocalSession {
	s := &contract.LocalSession{Tool: Tool, Key: ""}
	if rawTruthy(e.SessionID) {
		s.Key = rawStr(e.SessionID)
	}
	s.PID, _ = pidOf(e.PID)
	s.Start = RegistryStart(e)
	s.Folder = string(e.Cwd)
	if v := string(e.Version); VersionRe.MatchString(v) {
		s.Version = v
	}
	if rawTruthy(e.MessagingSocketPath) {
		s.Socket = rawStr(e.MessagingSocketPath)
	}
	s.Status = string(e.Status)
	if ref.SessionID != nil {
		s.SessionID, s.WithSessionID = *ref.SessionID, true
	}
	return s
}

func (c *Claude) hasPrimitive() bool {
	_, err := c.machine.ProcessAlive(0, "")
	return !contract.IsNotSupported(err)
}

// LocalSession: by the declared pid, otherwise by `sessionId` = `session_key`.
func (c *Claude) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return c.LocalSessionIn(ref, nil)
}

// OpenRegistry: contract.OpenableRegistry — the registry read once for a whole
// round of sessions.
func (c *Claude) OpenRegistry() contract.Registry { return c.Registry() }

// LocalSessionWithRegistry: contract.OpenableRegistry — same as LocalSession,
// in the registry already opened by OpenRegistry (nil or of another type:
// re-read).
func (c *Claude) LocalSessionWithRegistry(ref contract.SessionRef, registry contract.Registry) (*contract.LocalSession, *contract.No) {
	r, _ := registry.([]*RegistryEntry)
	return c.LocalSessionIn(ref, r)
}

// KeyWithPID: contract.CompositeKey — a Claude Code process carries a single
// session: the pid designates it.
func (c *Claude) KeyWithPID() bool { return true }

func findRegistryEntry(registry []*RegistryEntry, pid *int, key string) *RegistryEntry {
	if pid != nil {
		for _, x := range registry {
			if rawEqualInt(x.PID, *pid) {
				return x
			}
		}
	}
	if key != "" {
		for _, x := range registry {
			if rawEqualString(x.SessionID, key) {
				return x
			}
		}
	}
	return nil
}

// LocalSessionIn: same, in an already read registry (nil: re-read).
func (c *Claude) LocalSessionIn(ref contract.SessionRef, registry []*RegistryEntry) (*contract.LocalSession, *contract.No) {
	if !c.hasPrimitive() {
		return nil, &contract.No{Reason: "machine adapter " + c.machine.Name() + " cannot tell whether a " +
			"process is alive: sessions registry unreadable"}
	}
	if registry == nil {
		registry = c.Registry()
	}
	if e := findRegistryEntry(registry, ref.PID, ref.SessionKey); e != nil {
		return c.session(e, ref), nil
	}
	// A conversation the connector knows through its own table (spawned by it, or
	// linked by a hook shim) stays resolvable without a live process: dead, the
	// connector wakes it (claude --resume). The "process not found" refusal stays for
	// the others (desktop, remote driving from another machine) — distinct from this
	// case.
	if ref.SessionKey != "" {
		if s := c.launchedSessionFallback(ref); s != nil {
			return s, nil
		}
	}
	return nil, &contract.No{Reason: "session not found in local registry ~/.claude/sessions " +
		"(process not found)"}
}

func (c *Claude) launchedSessionFallback(ref contract.SessionRef) *contract.LocalSession {
	r := c.launchedByKey(ref.SessionKey)
	if r == nil {
		return nil
	}
	c.lmu.Lock()
	folder, finished := r.Folder, r.Terminated
	c.lmu.Unlock()
	if finished {
		return nil
	}
	s := &contract.LocalSession{Tool: Tool, Key: ref.SessionKey, Folder: folder}
	if ref.SessionID != nil {
		s.SessionID, s.WithSessionID = *ref.SessionID, true
	}
	return s
}

// Version: that of the session, otherwise that of the installation.
func (c *Claude) Version(s *contract.LocalSession) string {
	if s != nil && s.Version != "" {
		return s.Version
	}
	i, _ := c.DetectInstallation()
	if i == nil {
		return ""
	}
	return i.Version
}

// ProcessSessions: pid → session key, from the registry.
func (c *Claude) ProcessSessions() map[int]string {
	out := map[int]string{}
	for _, e := range c.Registry() {
		n, ok := rawStrictInt(e.PID)
		if ok && rawTruthy(e.SessionID) {
			out[n] = rawStr(e.SessionID)
		}
	}
	return out
}

func isSocket(p string) (bool, error) {
	st, err := os.Stat(p)
	if err != nil {
		return false, err
	}
	return st.Mode()&fs.ModeSocket != 0, nil
}

// DeliverCondition follows `condition_livrer`.
func (c *Claude) DeliverCondition(s *contract.LocalSession) string {
	if s == nil {
		return "unreadable session"
	}
	if s.Version != "" && VersionBelow(s.Version, MessagingVersion) {
		return "version " + s.Version + " sous " + MessagingVersion + " (no messaging)"
	}
	if c.deliveries.De(s) != nil {
		return ""
	}
	if c.WokenByConnector(s.Key) {
		// Dead, it is woken by claude --resume when a message arrives.
		return ""
	}
	if s.Socket == "" {
		return "no messaging socket in session registry"
	}
	ok, err := isChannel(s.Socket)
	if err != nil {
		return "session messaging socket disappeared"
	}
	if !ok {
		return "session messaging socket is no longer a socket"
	}
	return "no deliverer: the machine connector does not deliver to this session (it " +
		"will be handed over on its next startup)"
}

// ExecutableName: contract.ExecutableName.
func (c *Claude) ExecutableName() string { return "claude" }
