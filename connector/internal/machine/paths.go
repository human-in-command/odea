package machine

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

func Expand(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home := PersonalFolder()
	if home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(home, filepath.FromSlash(p[2:]))
	}
	return strings.TrimRight(home, "/") + p[1:]
}

// On Windows always %USERPROFILE%: a HOME set by Git Bash or Cygwin is neither Claude Code's nor Odea's home.
func PersonalFolder() string {
	if runtime.GOOS != "windows" {
		if h := os.Getenv("HOME"); h != "" {
			return h
		}
	}
	h, _ := os.UserHomeDir()
	return h
}

func Canonical(path string) string { return RealPath(Expand(path)) }

func IsDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func IsRegularFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// Like Python's fnmatch.translate, but a backslash escapes nothing.
func PatternToRegexp(pattern string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString(`(?s)^`)
	r := []rune(pattern)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '[':
			j := i + 1
			if j < len(r) && r[j] == '!' {
				j++
			}
			if j < len(r) && r[j] == ']' {
				j++
			}
			for j < len(r) && r[j] != ']' {
				j++
			}
			if j >= len(r) {
				b.WriteString(`\[`)
				continue
			}
			body := string(r[i+1 : j])
			i = j
			neg := strings.HasPrefix(body, "!")
			if neg {
				body = body[1:]
			}
			var cl strings.Builder
			for _, x := range body {
				switch x {
				case '\\', ']', '[', '^':
					cl.WriteByte('\\')
				}
				cl.WriteRune(x)
			}
			if neg {
				b.WriteString("[^" + cl.String() + "]")
			} else if cl.Len() == 0 {
				b.WriteString("[^\\s\\S]")
			} else {
				b.WriteString("[" + cl.String() + "]")
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString(`$`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return regexp.MustCompile(`^` + regexp.QuoteMeta(pattern) + `$`)
	}
	return re
}

func Fnmatch(name, pattern string) bool { return PatternToRegexp(pattern).MatchString(name) }
