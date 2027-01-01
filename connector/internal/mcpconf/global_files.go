package mcpconf

import (
	"bytes"
	"runtime"
	"slices"
	"strings"
)

type GlobalFile struct {
	Path     string
	KeyPath  []string
	Format   GlobalFormat
	Comments bool
	MaxBytes int
	Syntax   GlobalSyntax
	NameKey  string
	Off      []string
	Data     []byte
	// Its error is never repeated: it could quote the file.
	Names func([]byte) ([]string, error)
}

func (f GlobalFile) maxBytes() int {
	if f.MaxBytes > 0 {
		return f.MaxBytes
	}
	return MaxFileSize
}

func CheckGlobalFiles(files []GlobalFile, allowed []string) error {
	for _, file := range files {
		if err := checkGlobalFile(file, allowed); err != nil {
			return &GlobalRefusal{Reason: err.Error()}
		}
	}
	return nil
}

// Names match case-insensitively on Windows only.
func EnvValue(env []string, name string) string {
	for _, kv := range slices.Backward(env) {
		key, val, ok := strings.Cut(kv, "=")
		if ok && (key == name || (runtime.GOOS == "windows" && strings.EqualFold(key, name))) {
			return val
		}
	}
	return ""
}

// Only comments outside strings are removed: a `//` inside a string, such as a URL, must survive.
func StripComments(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	comma := -1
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
