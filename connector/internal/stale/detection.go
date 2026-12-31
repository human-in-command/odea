package stale

// Read only: a link is never followed, neither the file nor a folder on its path.
// Only the path, the line numbers and the patterns are kept: the content is neither sent nor retained.

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	KindSkill = "skill"
	KindGuide = "guide"
)

const Max = 50

const MaxRead = 1 << 20

var InstructionFiles = []string{"AGENTS.md", "CLAUDE.md", "AGENT.local.md", filepath.Join(".claude", "CLAUDE.md"), "GEMINI.md"}

// None of these is installed any more: a skill with one of these names is outdated whatever its content.
var SkillNames = []string{"agora"}

type Finding struct {
	Kind       string
	Path       string
	Repository string
	Lines      []int
	Patterns   []string
}

func Read(path string) (string, bool) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	f, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxRead))
	if err != nil {
		return "", false
	}
	return string(b), true
}

func agoraName(name string) bool {
	for _, n := range SkillNames {
		if name == n {
			return true
		}
	}
	return false
}

func Skills(folders []string) []Finding {
	var out []Finding
	seenSet := map[string]bool{}
	for _, d := range folders {
		if d == "" || seenSet[d] {
			continue
		}
		seenSet[d] = true
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() { // lstat: a link is never taken for a folder.
				continue
			}
			f := filepath.Join(d, e.Name(), "SKILL.md")
			c, ok := Read(f)
			if !ok {
				continue
			}
			lines, patterns := Find(c)
			if len(patterns) == 0 && !agoraName(e.Name()) {
				continue
			}
			out = append(out, Finding{Kind: KindSkill, Path: f, Lines: lines, Patterns: patterns})
		}
	}
	return out
}

func Guides(repos []string, home string) []Finding {
	var out []Finding
	seenSet := map[string]bool{}
	retain := func(f, content, repo string) {
		if seenSet[f] {
			return
		}
		seenSet[f] = true
		if lines, patterns := Find(content); len(patterns) > 0 {
			out = append(out, Finding{Kind: KindGuide, Path: f, Repository: repo, Lines: lines, Patterns: patterns})
		}
	}
	for _, d := range repos {
		if d == "" {
			continue
		}
		root := filepath.Clean(d)
		for _, name := range InstructionFiles {
			f := filepath.Join(root, name)
			c, ok := Read(f)
			if !ok {
				continue
			}
			retain(f, c, root)
			for _, imp := range Imports(c) {
				g, ok := importedUnder(root, filepath.Dir(f), imp)
				if !ok {
					continue
				}
				if ci, ok := Read(g); ok {
					retain(g, ci, root)
				}
			}
		}
		for p, before := filepath.Dir(root), root; p != before; p, before = filepath.Dir(p), p {
			if home != "" && (p == filepath.Clean(home) || root == filepath.Clean(home)) {
				break
			}
			for _, name := range InstructionFiles {
				f := filepath.Join(p, name)
				if c, ok := Read(f); ok {
					retain(f, c, root)
				}
			}
		}
	}
	return out
}

var (
	reImport     = regexp.MustCompile(`(?:^|\s)@([^\s]+)`)
	reInlineCode = regexp.MustCompile("`[^`]*`")
)

// Claude Code's `@path` imports: an address such as a@b is not one.
func Imports(content string) []string {
	var out []string
	inBlock := false
	for _, l := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inBlock = !inBlock
			continue
		}
		if inBlock {
			continue
		}
		for _, m := range reImport.FindAllStringSubmatch(reInlineCode.ReplaceAllString(l, " "), -1) {
			if p := strings.TrimRight(m[1], ".,;:)]»\"'"); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// A `~` is not expanded: the home directory is never under a repository.
// The import must stay under root without crossing a link.
func importedUnder(root, base, imp string) (string, bool) {
	if strings.HasPrefix(imp, "~") {
		return "", false
	}
	p := imp
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	p = filepath.Clean(p)
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	cur := root
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if err != nil || !st.IsDir() {
			return "", false
		}
	}
	return p, true
}
