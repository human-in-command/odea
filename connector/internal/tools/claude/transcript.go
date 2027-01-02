package claude

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

type reading struct {
	transcript                string
	de                        string
	seen                      [2]int64
	hasSeen                   bool
	usage                     *usage
	account                   *tokenCount
	seenPerm                  [2]int64
	permTool, permDescription string
}

type usage struct {
	model string
	total int64
	at    string
}

type transcriptLine struct {
	Type           flexString      `json:"type"`
	IsSidechain    flexBool        `json:"isSidechain"`
	Timestamp      flexString      `json:"timestamp"`
	PermissionMode flexString      `json:"permissionMode"`
	Message        json.RawMessage `json:"message"`
}

type transcriptMessage struct {
	Model   json.RawMessage `json:"model"`
	Usage   json.RawMessage `json:"usage"`
	Content json.RawMessage `json:"content"`
}

type transcriptUsage struct {
	InputTokens              json.RawMessage `json:"input_tokens"`
	CacheReadInputTokens     json.RawMessage `json:"cache_read_input_tokens"`
	CacheCreationInputTokens json.RawMessage `json:"cache_creation_input_tokens"`
}

func TranscriptUsage(text string) (string, int64, string, bool) {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimRight(lines[i], "\r")
		if !strings.Contains(l, `"assistant"`) || !strings.Contains(l, `"usage"`) {
			continue
		}
		var d transcriptLine
		if json.Unmarshal([]byte(l), &d) != nil {
			continue
		}
		if d.Type != "assistant" || bool(d.IsSidechain) {
			continue
		}
		var m transcriptMessage
		if !unmarshalObject(d.Message, &m) {
			continue
		}
		model, ok := rawString(m.Model)
		if !ok || strings.HasPrefix(model, "<") {
			continue
		}
		var uMap map[string]json.RawMessage
		if !unmarshalObject(m.Usage, &uMap) || len(uMap) == 0 {
			continue
		}
		var u transcriptUsage
		if !unmarshalObject(m.Usage, &u) {
			continue
		}
		var total int64
		good := true
		for _, x := range []json.RawMessage{u.InputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens} {
			if !rawTruthy(x) {
				continue
			}
			n, ok := rawInt64(x)
			if !ok {
				good = false
				break
			}
			total += n
		}
		if !good {
			continue
		}
		// The value is that of this message, and its timestamp is its own: after a compaction, it dates the figure.
		return model, total, string(d.Timestamp), true
	}
	return "", 0, "", false
}

// `shell` is not a turn: the turn is over and a job runs in the background.
// A foreground command leaves `busy`.
func RegistryInTurn(e *RegistryEntry) (bool, bool) {
	if e == nil {
		return false, false
	}
	switch string(e.Status) {
	case "busy":
		return true, true
	case "idle", "waiting", "shell":
		return false, true
	}
	return false, false
}

// Only these `waitingFor` labels are repeated as they are: anything else (a tool name, a command) stays on the machine.
var waitingRe = regexp.MustCompile(`^[a-z][a-z ]{0,38}[a-z]$`)

// `statusUpdatedAt` is in milliseconds.
func RegistryActivity(e *RegistryEntry) (contract.Activity, bool) {
	if e == nil {
		return contract.Activity{}, false
	}
	var a contract.Activity
	switch string(e.Status) {
	case "busy":
		a = contract.Activity{State: contract.ActivityWorking, Detail: "tour"}
	case "shell":
		a = contract.Activity{State: contract.ActivityIdle, Detail: "job de fond", Background: true}
	case "waiting":
		a = contract.Activity{State: contract.ActivityWaiting}
		if w := string(e.WaitingFor); waitingRe.MatchString(w) {
			a.Detail = w
		}
	case "idle":
		a = contract.Activity{State: contract.ActivityIdle}
	default:
		return contract.Activity{}, false
	}
	if ms, ok := rawInt64(e.StatusUpdatedAt); ok && ms > 0 {
		a.Since = ISODate(time.UnixMilli(ms))
	}
	return a, true
}

func endOfFile(path string, size int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if _, err := f.Seek(max(0, st.Size()-size), 0); err != nil {
		return "", err
	}
	var b bytes.Buffer
	if _, err := b.ReadFrom(f); err != nil {
		return "", err
	}
	return strings.ToValidUTF8(b.String(), "�"), nil
}

func placedHook(root, evt string, re *regexp.Regexp) bool {
	b, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err != nil {
		return false
	}
	var top struct {
		Hooks json.RawMessage `json:"hooks"`
	}
	if !unmarshalObject(b, &top) {
		return false
	}
	var events map[string]json.RawMessage
	if !unmarshalObject(top.Hooks, &events) {
		return false
	}
	for _, rawGroup := range unmarshalArray(events[evt]) {
		var grp struct {
			Hooks json.RawMessage `json:"hooks"`
		}
		if !unmarshalObject(rawGroup, &grp) {
			continue
		}
		for _, rawItem := range unmarshalArray(grp.Hooks) {
			var item struct {
				Command flexString `json:"command"`
			}
			if !unmarshalObject(rawItem, &item) {
				continue
			}
			if item.Command != "" && re.MatchString(string(item.Command)) {
				return true
			}
		}
	}
	return false
}

type projectTrust struct {
	HasTrustDialogAccepted strictBool `json:"hasTrustDialogAccepted"`
}

// Reads the `projects` key of ~/.claude.json; never writes it.
func Projects(path string) map[string]projectTrust {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var f struct {
		Projects map[string]json.RawMessage `json:"projects"`
	}
	if !unmarshalObject(b, &f) || len(f.Projects) == 0 {
		return nil
	}
	out := make(map[string]projectTrust, len(f.Projects))
	for k, raw := range f.Projects {
		var t projectTrust
		if unmarshalObject(raw, &t) {
			out[k] = t
		}
	}
	return out
}

// Claude Code's trust does not propagate to subdirectories: `claude --bg` refused "Workspace not trusted" under an approved parent.
// So only the directory itself counts (`hasTrustDialogAccepted: true`), with no inheritance from an ancestor.
// Claude Code keys on Windows use forward slashes ("C:/Users/...").
func IsApproved(path string, projects map[string]projectTrust) bool {
	if path == "" || len(projects) == 0 {
		return false
	}
	clean := filepath.Clean(path)
	for _, d := range []string{path, clean, filepath.ToSlash(clean), ProjectKey(path)} {
		if projects[d].HasTrustDialogAccepted {
			return true
		}
	}
	return false
}

func readKey(s *contract.LocalSession) string { return contract.KeptKey(s, true) }

func (c *Claude) reading(s *contract.LocalSession) *reading {
	k := readKey(s)
	l := c.readings[k]
	if l == nil {
		l = &reading{}
		c.readings[k] = l
	}
	return l
}

func (c *Claude) Forget(keptList map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.readings {
		if !keptList[k] {
			delete(c.readings, k)
		}
	}
}

func (c *Claude) transcript(s *contract.LocalSession) string {
	l := c.reading(s)
	if l.de == s.Key && l.transcript != "" && exists(l.transcript) {
		return l.transcript
	}
	var foundSet []string
	if s.Key != "" {
		foundSet, _ = filepath.Glob(filepath.Join(escapedGlob(c.root, c.machine.Name()), "projects", "*", escapedGlob(s.Key, c.machine.Name())+".jsonl"))
		sort.Strings(foundSet)
	}
	l.transcript, l.de = "", s.Key
	if len(foundSet) > 0 {
		l.transcript = foundSet[0]
	}
	l.hasSeen, l.usage, l.account = false, nil, nil
	return l.transcript
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func ISODate(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func (c *Claude) usage(s *contract.LocalSession) *usage {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.transcript(s)
	l := c.reading(s)
	if path == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return l.usage
	}
	key := [2]int64{st.Size(), st.ModTime().UnixNano()}
	if !l.hasSeen || key != l.seen {
		var u *usage
		for _, end := range endTranscript {
			text, err := endOfFile(path, end)
			if err != nil {
				return l.usage
			}
			if m, t, at, ok := TranscriptUsage(text); ok {
				// no timestamp in the line — the transcript has just been written, its
				// modification date is the freshness.
				if at == "" {
					at = ISODate(st.ModTime())
				}
				u = &usage{m, t, at}
			}
			if u != nil || st.Size() <= end {
				break
			}
		}
		if u != nil {
			l.usage = u
		}
		l.seen, l.hasSeen = key, true
	}
	return l.usage
}

func (c *Claude) transcriptCondition(s *contract.LocalSession) string {
	if s == nil {
		return "unreadable session"
	}
	c.mu.Lock()
	t := c.transcript(s)
	c.mu.Unlock()
	if t == "" {
		return "transcript not found (~/.claude/projects/*/<session>.jsonl)"
	}
	return ""
}

func (c *Claude) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	if u := c.usage(s); u != nil {
		return &contract.Context{Used: u.total, At: u.at, Nature: contract.NatureFill}, nil
	}
	return nil, nil
}

func (c *Claude) ReadContextCondition(s *contract.LocalSession) string {
	return c.transcriptCondition(s)
}

func (c *Claude) ReadModel(s *contract.LocalSession) (string, error) {
	if u := c.usage(s); u != nil {
		return u.model, nil
	}
	return "", nil
}

func (c *Claude) ReadModelCondition(s *contract.LocalSession) string {
	return c.transcriptCondition(s)
}

func (c *Claude) registryEntry(s *contract.LocalSession) *RegistryEntry {
	b, err := os.ReadFile(filepath.Join(c.root, "sessions", strconv.Itoa(s.PID)+".json"))
	if err != nil {
		return nil
	}
	var e RegistryEntry
	if !unmarshalObject(b, &e) {
		return nil
	}
	return &e
}

func (c *Claude) ReadTurnState(s *contract.LocalSession) (bool, bool, error) {
	e := c.registryEntry(s)
	if e == nil {
		return false, false, nil
	}
	t, known := RegistryInTurn(e)
	return t, known, nil
}

func (c *Claude) ReadActivity(s *contract.LocalSession) (contract.Activity, bool, error) {
	e := c.registryEntry(s)
	if e == nil {
		return contract.Activity{}, false, nil
	}
	a, known := RegistryActivity(e)
	if known && a.State == contract.ActivityWaiting && (a.Detail == "permission prompt" || a.Detail == "sandbox request") {
		a.PermissionTool, a.PermissionDescription = c.requestedPermission(s)
	}
	return a, known, nil
}

func (c *Claude) ReadActivityCondition(s *contract.LocalSession) string {
	return c.ReadTurnStateCondition(s)
}

func (c *Claude) ReadTurnStateCondition(s *contract.LocalSession) string {
	if s == nil {
		return "unreadable session"
	}
	return ""
}
