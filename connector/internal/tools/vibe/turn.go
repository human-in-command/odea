package vibe

// Vibe 3.1.x: `--output streaming` prints one LLMMessage per stdout line; `--output-dir` writes export.json and session/meta.json (stats.context_tokens = fill after the last call).
// Vibe 2.22.x lacks these flags: the model goes through VIBE_ACTIVE_MODEL.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"odea/connector/internal/tools/turnspine"
)

type Turn struct {
	Invite               string
	Folder               string
	Resumption           string
	Args                 []string
	Model                string
	Thinking             string
	OutputDir            string // per-turn export directory (Vibe 3.x `--output-dir`)
	MaxPrice             string
	SupportsModelFlag    bool
	SupportsOutputDir    bool
	SupportsThinkingFlag bool
}

// Options set by the connector on each turn; stripped if also present in machine `args`.
var placedOptions = []string{
	"--prompt", "-p", "--prompt-file", "--output", "--output-dir",
	"--auto-approve", "--yolo", "--trust", "--workdir",
	"--resume", "-c", "--continue", "--model", "--thinking", "--worktree",
}

var thinkingRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,19}$`)

func argsWithoutPlaced(args []string) []string {
	takesValue := map[string]bool{
		"--prompt": true, "-p": true, "--prompt-file": true, "--output": true,
		"--output-dir": true, "--workdir": true, "--resume": true,
		"--model": true, "--thinking": true, "--worktree": true,
	}
	var out []string
	for n := 0; n < len(args); n++ {
		a := args[n]
		name, _, equal := strings.Cut(a, "=")
		if slices.Contains(placedOptions, name) {
			if takesValue[name] && !equal && n+1 < len(args) && !strings.HasPrefix(args[n+1], "-") {
				n++
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func hasArg(args []string, flag string) bool {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		if name == flag {
			return true
		}
	}
	return false
}

func turnArgs(t Turn) []string {
	a := []string{
		"--prompt",
		"--output", "streaming",
		"--auto-approve",
		"--trust",
		"--workdir", t.Folder,
	}
	if t.Resumption != "" {
		a = append(a, "--resume", t.Resumption)
	} else {
		if t.Model != "" && t.SupportsModelFlag {
			a = append(a, "--model", t.Model)
		}
		if t.Thinking != "" && t.SupportsThinkingFlag {
			a = append(a, "--thinking", t.Thinking)
		}
	}
	if t.OutputDir != "" && t.SupportsOutputDir {
		a = append(a, "--output-dir", t.OutputDir)
	}
	extra := argsWithoutPlaced(t.Args)
	if t.MaxPrice != "" && !hasArg(extra, "--max-price") {
		a = append(a, "--max-price", t.MaxPrice)
	}
	return append(a, extra...)
}

func VibeCommand(goos, bin string, t Turn) ([]string, error) {
	if t.Model != "" {
		if err := ModelAllowed(t.Model); err != nil {
			return nil, err
		}
	}
	if t.Thinking != "" && !thinkingRe.MatchString(t.Thinking) {
		return nil, fmt.Errorf("unreadable thinking level %q for vibe", t.Thinking)
	}
	if t.Resumption != "" && !SessionRe.MatchString(t.Resumption) {
		return nil, fmt.Errorf("unreadable vibe session %q", t.Resumption)
	}
	if n, max := promptSize(t.Invite, goos), maxPrompt(goos); n > max {
		return nil, fmt.Errorf("prompt of %d %s exceeds limit of %d (%s): never truncated silently",
			n, promptUnit(goos), max, goos)
	}
	return append([]string{bin}, turnArgs(t)...), nil
}

// Prefers an exact message_id match in messages.jsonl: collision-free across concurrent sessions in one repository.
// Falls back to the newest unclaimed matching directory.
func FindSessionInDir(sessionsDir, folder string, since time.Time, messageIDs []string, claimed map[string]bool) Result {
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return Result{}
	}
	cleanFolder := filepath.Clean(folder)
	cutoff := since.Add(-2 * time.Second)

	type candidate struct {
		dir   string
		mtime time.Time
		meta  Result
	}
	var cands []candidate
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(sessionsDir, e.Name())
		metaPath := filepath.Join(dir, "meta.json")
		st, err := os.Stat(metaPath)
		if err != nil {
			continue
		}
		if !since.IsZero() && st.ModTime().Before(cutoff) {
			continue
		}
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		if cleanFolder != "" && !metaMatchesFolder(raw, cleanFolder) {
			continue
		}
		m := ParseSessionMeta(raw)
		if m.Session == "" {
			continue
		}
		cands = append(cands, candidate{dir: dir, mtime: st.ModTime(), meta: m})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mtime.After(cands[j].mtime) })

	if len(messageIDs) > 0 {
		for _, c := range cands {
			if messagesFileContainsAny(filepath.Join(c.dir, "messages.jsonl"), messageIDs) {
				return c.meta
			}
		}
	}
	for _, c := range cands {
		if !claimed[c.meta.Session] {
			return c.meta
		}
	}
	return Result{}
}

func metaMatchesFolder(raw []byte, cleanFolder string) bool {
	var doc struct {
		Environment struct {
			WorkingDirectory string `json:"working_directory"`
		} `json:"environment"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Environment.WorkingDirectory == "" {
		return false
	}
	return filepath.Clean(doc.Environment.WorkingDirectory) == cleanFolder
}

func messagesFileContainsAny(path string, ids []string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	content := string(b)
	for _, id := range ids {
		if id != "" && strings.Contains(content, id) {
			return true
		}
	}
	return false
}

type currentTurn = turnspine.Turn

var outputsWait = turnspine.OutputsWait

func startTurn(argv []string, folder string, env []string, input string) (currentTurn, error) {
	return turnspine.Start(argv, folder, env, input)
}

func startTurnOnFiles(argv []string, folder string, env []string, input, output, errs string) (currentTurn, error) {
	return turnspine.StartOnFiles(argv, folder, env, input, output, errs)
}

func summary(s, fallback string) string       { return turnspine.Summary(s, fallback) }
func endErrors(s string) string               { return turnspine.EndErrors(s) }
func exitCode(err error) string               { return turnspine.ExitCode(err) }
func withErrors(err error, errs string) error { return turnspine.WithErrors(err, errs) }
