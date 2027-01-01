package stale

// A pattern that Agora serves again would make a true guide look outdated: such a pattern must leave patterns.go.
// Only code and strings are read: a comment that says a name is history is not a live pattern.

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var places = map[string]bool{
	"connector/internal/stale/patterns.go":           true,
	"connector/internal/installation/legacy.go":      true,
	"connector/internal/installation/agora_skill.go": true,
	"connector/internal/hooks/old.go":                true,
	// This file may carry the old names: the installer's help lists what the installation removes.
	"connector/cmd/odea/installation.go": true,
}

func goCode(src []byte) string {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), src, nil, 0)
	var b strings.Builder
	for {
		_, tok, reads := s.Scan()
		if tok == token.EOF {
			return b.String()
		}
		b.WriteString(reads)
		b.WriteString(" ")
	}
}

func pythonCode(src []byte) string {
	var b strings.Builder
	doc := ""
	for _, l := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(l)
		if doc != "" {
			if strings.Contains(t, doc) {
				doc = ""
			}
			continue
		}
		if strings.HasPrefix(t, "#") {
			continue
		}
		for _, q := range []string{`"""`, `'''`} {
			for _, p := range []string{"", "r", "f", "rf"} {
				if strings.HasPrefix(t, p+q) {
					if !strings.Contains(t[len(p)+3:], q) {
						doc = q
					}
					t = ""
				}
			}
		}
		b.WriteString(t)
		b.WriteString("\n")
	}
	return b.String()
}

func webCode(src []byte) string {
	var b strings.Builder
	for _, l := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") {
			continue
		}
		b.WriteString(t)
		b.WriteString("\n")
	}
	return b.String()
}

func codeOf(path string, readFile func(string) ([]byte, error)) (string, bool, error) {
	var code func([]byte) string
	switch filepath.Ext(path) {
	case ".go":
		code = goCode
	case ".py":
		code = pythonCode
	case ".js", ".ts", ".html", ".css":
		code = webCode
	case ".json", ".yaml", ".md":
		code = func(src []byte) string { return string(src) }
	default:
		return "", false, nil
	}
	src, err := readFile(path)
	if err != nil {
		return "", false, err
	}
	return code(src), true, nil
}

func TestNoLivePattern(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	seenSet := 0
	for _, d := range []string{"connector", "server", "web"} {
		err := filepath.WalkDir(filepath.Join(root, d), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := e.Name()
			if e.IsDir() {
				if name == "testdata" || name == "tests" || name == "node_modules" || name == "__pycache__" {
					return filepath.SkipDir
				}
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			if places[rel] || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "test_") {
				return nil
			}
			code, read, err := codeOf(p, os.ReadFile)
			if err != nil || !read {
				return err
			}
			seenSet++
			if _, patterns := Find(code); len(patterns) > 0 {
				t.Errorf("%s : motif vivant %v — s'il est servi de nouveau, il sort de perimes.Motifs", rel, patterns)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seenSet < 100 {
		t.Fatalf("%d fichiers lus : le dépôt n'a pas été trouvé depuis %s", seenSet, root)
	}
}

func TestNoLivePatternReadsTypeScript(t *testing.T) {
	code, read, err := codeOf(filepath.Join(t.TempDir(), "a.ts"), func(string) ([]byte, error) {
		return []byte("// ex agora-hook\nexport const hook: string = \"agora-hook\";\n"), nil
	})
	if err != nil || !read {
		t.Fatalf("a .ts file is not read: %v", err)
	}
	if _, m := Find(code); len(m) != 1 {
		t.Errorf("TypeScript: the string is code: %v", m)
	}
}

func TestNoLivePatternCanSee(t *testing.T) {
	if _, m := Find(goCode([]byte("package x\n// ex agora-hook\nvar s = \"agora-hook\"\n"))); len(m) != 1 {
		t.Error("Go : la chaîne est du code")
	}
	if _, m := Find(goCode([]byte("package x\n// ex agora-hook\n/* AGORA_AUTHOR */\n"))); len(m) != 0 {
		t.Error("Go : un commentaire n'est pas du code")
	}
	py := "def f():\n    \"\"\"Doc : ~/.config/agora/token\n    suite\"\"\"\n    # agora-watch\n    return \"ok\"\n"
	if _, m := Find(pythonCode([]byte(py))); len(m) != 0 {
		t.Errorf("Python : docstring et commentaire : %v", m)
	}
	if _, m := Find(pythonCode([]byte("H = \"X-Agora-Agent\"\n"))); len(m) != 1 {
		t.Error("Python : la chaîne est du code")
	}
}
