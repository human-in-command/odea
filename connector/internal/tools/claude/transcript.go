// Reading the registry and the transcript of a session: context, model, turn
// state, and whether a hook is set.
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
	transcript string
	de         string
	seen       [2]int64
	hasSeen    bool
	usage      *usage
	account    *tokenCount
	// the requested permission, read for this (size, date) of the transcript.
	seenPerm                  [2]int64
	permTool, permDescription string
}

type usage struct {
	model string
	total int64
	at    string // when the value was taken (ISO)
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

// TranscriptUsage follows `usage_du_transcript`: (model, context, date) of
// the LAST assistant message of a transcript tail; ok false otherwise.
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
		// the value is that of THIS message — its timestamp is its own (after a
		// compaction, it is what dates the figure).
		return model, total, string(d.Timestamp), true
	}
	return "", 0, "", false
}

// RegistryInTurn follows `en_tour_du_registre`: busy → true; idle, waiting
// (the session waits for someone) and shell → false, otherwise unknown. Claude
// Code also writes `shell` and `waiting`. `shell` is not a turn — the turn is
// over, a job runs in the background (a foreground command leaves `busy`,
// checked).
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

// waitingRe: a `waitingFor` that is repeated as is ("dialog open", "input
// needed", "sandbox request"); anything else — a tool name, a command — does not
// leave the machine.
var waitingRe = regexp.MustCompile(`^[a-z][a-z ]{0,38}[a-z]$`)

// RegistryActivity: the activity of a registry entry. busy → working
// ("tour"), shell → inactive ("job de fond": turn over, a job runs in the
// background), waiting → waiting (its `waitingFor` if it is a plain label), idle
// → inactive; otherwise unknown. Since: `statusUpdatedAt`, in milliseconds.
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

// placedHook: is a hook of the event `evt` whose command matches `re` set in
// `<root>/settings.json`?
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

// Projects follows `projets`: `~/.claude.json` `projects` key, only READ.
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

// IsApproved: the directory ITSELF has `hasTrustDialogAccepted: true` in
// `projects`. Claude Code's trust does not propagate to subdirectories
// (`claude --bg` refused with "Workspace not trusted" in a repository of
// ~/projects while ~/projects is approved) — no more inheritance from an
// ancestor. The path is compared as is, cleaned (trailing separator), and with
// forward slashes (Claude Code's keys on Windows: "C:/Users/…").
func IsApproved(path string, projects map[string]projectTrust) bool {
	if path == "" || len(projects) == 0 {
		return false
	}
	clean := filepath.Clean(path)
	for _, d := range []string{path, clean, filepath.ToSlash(clean)} {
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

// Forget: the reads of the sessions that are no longer followed.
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

// ISODate: an instant in ISO 8601 UTC, the form Odea reads back (the fallback
// for a transcript without a timestamp: its modification date).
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

// ReadContext: the usage of the last assistant message, and when it was taken —
// a fill level, read from the transcript.
func (c *Claude) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	if u := c.usage(s); u != nil {
		return &contract.Context{Used: u.total, At: u.at, Nature: contract.NatureFill}, nil
	}
	return nil, nil
}

func (c *Claude) ReadContextCondition(s *contract.LocalSession) string {
	return c.transcriptCondition(s)
}

// ReadModel: the model of the last assistant message.
func (c *Claude) ReadModel(s *contract.LocalSession) (string, error) {
	if u := c.usage(s); u != nil {
		return u.model, nil
	}
	return "", nil
}

func (c *Claude) ReadModelCondition(s *contract.LocalSession) string {
	return c.transcriptCondition(s)
}

// registryEntry: `~/.claude/sessions/<pid>.json`, nil if unreadable.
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

// ReadTurnState: `status` from the registry.
func (c *Claude) ReadTurnState(s *contract.LocalSession) (bool, bool, error) {
	e := c.registryEntry(s)
	if e == nil {
		return false, false, nil
	}
	t, known := RegistryInTurn(e)
	return t, known, nil
}

// ReadActivity: contract.ReadsActivity, `status` and `waitingFor` from the
// registry.
func (c *Claude) ReadActivity(s *contract.LocalSession) (contract.Activity, bool, error) {
	e := c.registryEntry(s)
	if e == nil {
		return contract.Activity{}, false, nil
	}
	a, known := RegistryActivity(e)
	if known && a.State == contract.ActivityWaiting && (a.Detail == "permission prompt" || a.Detail == "sandbox request") {
		// what the session is asking for, read from the transcript.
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
