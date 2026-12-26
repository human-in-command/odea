package mcpconf

import (
	"bytes"
	"runtime"
	"slices"
	"strings"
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
	for _, file := range files {
		if err := checkGlobalFile(file, allowed); err != nil {
			return &GlobalRefusal{Reason: err.Error()}
		}
	}
	return nil
}

// EnvValue returns the last value of name in a `K=V` environment
// (case-insensitive on Windows), "" when absent.
func EnvValue(env []string, name string) string {
	for _, kv := range slices.Backward(env) {
		key, val, ok := strings.Cut(kv, "=")
		if ok && (key == name || (runtime.GOOS == "windows" && strings.EqualFold(key, name))) {
			return val
		}
	}
	return ""
}

// stripComments turns JSON with comments and trailing commas into plain JSON,
// leaving string contents untouched. Pure.
func stripComments(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	comma := -1 // position in out of a comma not yet followed by a value
	for idx := 0; idx < len(raw); {
		if end := commentEnd(raw, idx); end > idx {
			out = append(out, ' ')
			idx = end
			continue
		}
		end := idx + 1
		switch raw[idx] {
		case '"':
			end, comma = stringEnd(raw, idx), -1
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
		out = append(out, raw[idx:end]...)
		idx = end
	}
	return out
}

// commentEnd returns the index after the comment that opens at start (the line
// break of a line comment stays), or start when none opens there.
func commentEnd(raw []byte, start int) int {
	if start+1 >= len(raw) || raw[start] != '/' {
		return start
	}
	switch raw[start+1] {
	case '/':
		if nl := bytes.IndexByte(raw[start:], '\n'); nl >= 0 {
			return start + nl
		}
		return len(raw)
	case '*':
		if end := bytes.Index(raw[start+2:], []byte("*/")); end >= 0 {
			return start + 2 + end + 2
		}
		return len(raw)
	}
	return start
}

// stringEnd returns the index after the closing quote of the string that opens
// at start, or len(raw) when it never closes.
func stringEnd(raw []byte, start int) int {
	for idx := start + 1; idx < len(raw); idx++ {
		switch raw[idx] {
		case '\\':
			idx++
		case '"':
			return idx + 1
		}
	}
	return len(raw)
}
