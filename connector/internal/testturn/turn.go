package testturn

import (
	"os"
	"strings"
	"sync"
)

const (
	Launch = `launch-marker é "q" 'r'`
	Resume = `resume-marker à "q" 'r'`
)

type call struct {
	line []string
	text string
}

type Log struct {
	mu    sync.Mutex
	calls []call
}

func (l *Log) Record(argv []string, input string) {
	recorded := call{line: append([]string(nil), argv...)}
	for _, arg := range argv {
		if strings.HasSuffix(arg, ".prompt") && input == "" {
			input = arg
		}
	}
	if input != "" {
		raw, _ := os.ReadFile(input)
		recorded.text = strings.ReplaceAll(string(raw), `\"`, `"`)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, recorded)
}

func (l *Log) Check(report interface {
	Helper()
	Fatalf(format string, args ...any)
}, markers ...string) {
	report.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.calls) != len(markers) {
		report.Fatalf("%d turns started, want %d", len(l.calls), len(markers))
	}
	for i, got := range l.calls {
		if !strings.Contains(got.text, markers[i]) {
			report.Fatalf("turn %d: text %q lacks %q", i, got.text, markers[i])
		}
		if line := strings.Join(got.line, " "); strings.Contains(line, "-marker") {
			report.Fatalf("turn %d: command line %q", i, line)
		}
	}
}
