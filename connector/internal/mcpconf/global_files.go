package mcpconf

import (
	"bytes"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// GlobalFormat is the closed list of ways a tool's global configuration file
// says whether a server entry is active.
type GlobalFormat int

const (
	// FormatDisabledKey: `"disabled": true` turns an entry off.
	FormatDisabledKey GlobalFormat = iota
	// FormatEnabledKey: `"enabled": false` turns an entry off.
	FormatEnabledKey
	// FormatEveryEntry: the tool has no off switch, every entry is loaded.
	FormatEveryEntry
)

// GlobalSyntax is the closed list of syntaxes of a global configuration file.
type GlobalSyntax int

const (
	// SyntaxJSON: a JSON object.
	SyntaxJSON GlobalSyntax = iota
	// SyntaxTOML: a TOML document.
	SyntaxTOML
)

// GlobalFile locates the active MCP servers inside one global configuration
// source of a tool.
type GlobalFile struct {
	Path    string
	KeyPath []string
	Format  GlobalFormat
	// Comments: the tool accepts comments and trailing commas in this file.
	Comments bool
	// MaxBytes bounds the file read; 0 means MaxFileSize.
	MaxBytes int
	Syntax   GlobalSyntax
	// NameKey: KeyPath designates a list of entries, each named by this key,
	// rather than a table keyed by server name.
	NameKey string
	// Off: names the tool switches off from elsewhere in its configuration.
	Off []string
	// Data replaces the content of the file at Path, which is then only the
	// label of the source (an environment variable).
	Data []byte
	// Names reads the active server names for a format only the tool's adapter
	// knows. Its error is never repeated: it could quote the file.
	Names func([]byte) ([]string, error)
}

func (f GlobalFile) maxBytes() int {
	if f.MaxBytes > 0 {
		return f.MaxBytes
	}
	return MaxFileSize
}

// CheckGlobalFiles audits every file against `allowed`, in order, with the
// same rule as CheckGlobalJSONFile.
func CheckGlobalFiles(files []GlobalFile, allowed []string) error {
	for _, f := range files {
		if err := checkGlobalFile(f, allowed); err != nil {
			return &GlobalRefusal{Reason: err.Error()}
		}
	}
	return nil
}

// GlobalAllowlist holds the machine allowlist the connector wires into a tool.
// Embedded in an adapter, it implements contract.GlobalMCPPolicy.
type GlobalAllowlist struct {
	mu    sync.Mutex
	wired []string
}

// WireAllowedGlobalMCPs: contract.GlobalMCPPolicy.
func (g *GlobalAllowlist) WireAllowedGlobalMCPs(allowed []string) {
	g.mu.Lock()
	g.wired = CloneAllowedGlobals(allowed)
	g.mu.Unlock()
}

// Audit checks files against the union of the wired list and the tool's own
// `allowed_global_mcps` (local, nil when the key is absent).
func (g *GlobalAllowlist) Audit(local *[]string, files []GlobalFile) error {
	g.mu.Lock()
	wired := CloneAllowedGlobals(g.wired)
	g.mu.Unlock()
	return CheckGlobalFiles(files, MergeAllowedGlobals(wired, ReadAllowedGlobals(local)))
}

// EnvValue returns the last value of name in a `K=V` environment
// (case-insensitive on Windows), "" when absent.
func EnvValue(env []string, name string) string {
	for _, kv := range slices.Backward(env) {
		k, v, ok := strings.Cut(kv, "=")
		if ok && (k == name || (runtime.GOOS == "windows" && strings.EqualFold(k, name))) {
			return v
		}
	}
	return ""
}

// stripComments turns JSON with comments and trailing commas into plain JSON,
// leaving string contents untouched. Pure.
func stripComments(b []byte) []byte {
	out := make([]byte, 0, len(b))
	comma := -1 // position in out of a comma not yet followed by a value
	for i := 0; i < len(b); {
		if end := commentEnd(b, i); end > i {
			out = append(out, ' ')
			i = end
			continue
		}
		end := i + 1
		switch b[i] {
		case '"':
			end, comma = stringEnd(b, i), -1
		case ',':
			comma = len(out)
		case ' ', '\t', '\r', '\n':
		case '}', ']':
			if comma >= 0 {
				out[comma] = ' '
			}
			comma = -1
		default:
			comma = -1
		}
		out = append(out, b[i:end]...)
		i = end
	}
	return out
}

// commentEnd returns the index after the comment that opens at i (the line
// break of a line comment stays), or i when none opens there.
func commentEnd(b []byte, i int) int {
	if i+1 >= len(b) || b[i] != '/' {
		return i
	}
	switch b[i+1] {
	case '/':
		if n := bytes.IndexByte(b[i:], '\n'); n >= 0 {
			return i + n
		}
		return len(b)
	case '*':
		if n := bytes.Index(b[i+2:], []byte("*/")); n >= 0 {
			return i + 2 + n + 2
		}
		return len(b)
	}
	return i
}

// stringEnd returns the index after the closing quote of the string that opens
// at i, or len(b) when it never closes.
func stringEnd(b []byte, i int) int {
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return len(b)
}
