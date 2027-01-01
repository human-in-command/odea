package cursor

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/shim"
	"odea/connector/internal/tools/turnspine"
)

const (
	IDETool   = "cursor-ide"
	AgentTool = "cursor-agent"
	Provider  = "cursor"
)

var (
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	// The CLI's dated version tells it from the IDE in `cursor_version`.
	cliVersionRe   = regexp.MustCompile(`^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9A-Za-z]+$`)
	ConversationRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{7,63}$`)
)

func IsCLIVersion(v string) bool { return cliVersionRe.MatchString(strings.TrimSpace(v)) }

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// The IDE gives `workspace_roots` as a URI (`/c:/…`), the CLI as a Windows path (`C:\\…`): the drive letter's case follows the caller.
func NormalizeRoot(r, goos string) string {
	r = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r), "file://"))
	if r == "" {
		return ""
	}
	if strings.Contains(strings.ToLower(r), "%3a") {
		if u, err := url.PathUnescape(r); err == nil {
			r = u
		}
	}
	if goos != "windows" {
		if r != "/" {
			r = strings.TrimRight(r, "/")
		}
		return r
	}
	r = strings.ReplaceAll(r, "/", `\`)
	if len(r) >= 3 && r[0] == '\\' && isLetter(r[1]) && r[2] == ':' {
		r = r[1:]
	}
	if len(r) >= 2 && isLetter(r[0]) && r[1] == ':' {
		r = strings.ToUpper(r[:1]) + r[1:]
		if len(r) == 2 {
			r += `\`
		}
		if len(r) > 3 {
			r = strings.TrimRight(r, `\`)
		}
	}
	return r
}

type hookInput struct {
	ConversationID    string          `json:"conversation_id"`
	CursorVersion     string          `json:"cursor_version"`
	IsBackgroundAgent bool            `json:"is_background_agent"`
	Status            string          `json:"status"`
	LoopCount         json.RawMessage `json:"loop_count"`
	WorkspaceRoots    []string        `json:"workspace_roots"`
}

func parseHookInput(stdin []byte) (hookInput, bool) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(stdin, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return hookInput{}, false
	}
	var in hookInput
	if json.Unmarshal(trimmed, &in) != nil {
		return hookInput{}, false
	}
	return in, true
}

// Never the hook's current directory: it is `~/.cursor` (measured).
func HookRoot(data hookInput, env map[string]string, goos string) string {
	for _, s := range data.WorkspaceRoots {
		if r := NormalizeRoot(s, goos); r != "" {
			return r
		}
	}
	return NormalizeRoot(env["CURSOR_PROJECT_DIR"], goos)
}

func anyBase(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// Never a CLI process: the CLI runs as `node`.
func IsCursorProcess(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	b := strings.TrimSuffix(strings.ToLower(anyBase(argv[0])), ".exe")
	return b == "cursor" || strings.HasPrefix(b, "cursor helper")
}

// The farthest of a run of Cursor processes in the ancestry (the hook is a child of powershell, itself of the window's Node service).
func pidCursor(m contract.Machine, start int) int {
	pid, found := start, 0
	for i := 0; i < shim.MaxAncestors && pid > 1; i++ {
		argv, err := m.CommandLine(pid)
		if err == nil && IsCursorProcess(argv) {
			found = pid
		} else if found != 0 {
			return found
		}
		p, err := m.Parent(pid)
		if err != nil {
			break
		}
		pid = p
	}
	return found
}

func joinPath(goos string, parts ...string) string {
	if goos == "windows" {
		for i := range parts {
			if i > 0 {
				parts[i] = strings.Trim(parts[i], `\`)
			} else {
				parts[i] = strings.TrimRight(parts[i], `\`)
			}
		}
		return strings.Join(parts, `\`)
	}
	return filepath.Join(parts...)
}

func cursorFolder() string { return filepath.Join(machine.PersonalFolder(), ".cursor") }

// Cursor also lists the legacy `~/.claude/skills`, and `synced/<bucket>/<name>/SKILL.md` one level lower.
// A bucket that is a link is not followed.
func SkillDirs(home string) []string {
	synced := filepath.Join(home, ".claude", "skills", "synced")
	out := []string{filepath.Join(home, ".cursor", "skills"), filepath.Join(home, ".claude", "skills"), synced}
	if buckets, err := os.ReadDir(synced); err == nil {
		for _, s := range buckets {
			if s.IsDir() {
				out = append(out, filepath.Join(synced, s.Name()))
			}
		}
	}
	return out
}

func (*IDE) SkillDirs() []string   { return SkillDirs(machine.PersonalFolder()) }
func (*Agent) SkillDirs() []string { return SkillDirs(machine.PersonalFolder()) }

func firstFile(candidates []string) string {
	for _, c := range candidates {
		if c != "" && machine.IsRegularFile(c) {
			return c
		}
	}
	return ""
}

// `--version` starts Node: the version is kept while the binary does not change (one hour at most).
type versionCache struct {
	binary  string
	modTime time.Time
	readOne time.Time
	version string
}

func (v *versionCache) read(binary string, read func() string) string {
	st, err := os.Stat(binary)
	if err != nil {
		return ""
	}
	if v.binary == binary && v.modTime.Equal(st.ModTime()) && time.Since(v.readOne) < time.Hour {
		return v.version
	}
	v.binary, v.modTime, v.readOne, v.version = binary, st.ModTime(), time.Now(), read()
	return v.version
}

func versionOf(binary string, args ...string) string {
	cmd, end := machine.CommandWithTimeout(20*time.Second, binary, append(args, "--version")...)
	defer end()
	turnspine.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	if l := strings.Fields(string(out)); len(l) > 0 && VersionRe.MatchString(l[0]) {
		return l[0]
	}
	return ""
}
